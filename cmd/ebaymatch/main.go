// Command ebaymatch matches the eBay listings and products stored in the
// newspaper database to cards, and the sealed listings to sealed products,
// and writes one verdict per row back to it.
//
// The newspaper's eBay job stores every live listing raw, with its title and
// its eBay product id (epid), and the record eBay keeps for some products.
// This command reads those rows, runs slabtitle's marketplace matcher for
// the game against the game's datastore, and upserts ebaymatchmodel. It
// writes no other table, so a matcher fix or a new set is a re-run here,
// never a re-crawl.
//
// Usage:
//
//	AUCTION_DSN=postgres://... ebaymatch match -game pokemon -datastore pokemon.json
//	AUCTION_DSN=postgres://... ebaymatch match -game pokemon -datastore pokemon.json -kind listing -all
//	AUCTION_DSN=postgres://... ebaymatch report -game pokemon
//	AUCTION_DSN=postgres://... ebaymatch match -game magic -datastore AllPrintings.json
//	AUCTION_DSN=postgres://... ebaymatch match -game yugioh -datastore yugioh.json
//	AUCTION_DSN=postgres://... ebaymatch match -game onepiece -datastore onepiece.json
//	AUCTION_DSN=postgres://... ebaymatch match -kind sealed -game pokemon -datastore pokemon.json
//	AUCTION_DSN=postgres://... ebaymatch report -kind sealed -game pokemon
//
// match reads the rows that need a verdict (package ebaymatch says which).
// A rule of the matcher's data the datastore does not bear out (a Pokemon
// promo set series, a Yu-Gi-Oh! set wording) is not read, and is printed once
// before the run (CatalogProblems).
// -kind picks listings, products or both (the default: listings first, as the
// products without an eBay record read the listing verdicts, and a run of
// either alone leaves those as they are); -all reads every row of the kinds
// picked; -dry-run matches and prints the counts without saving or deleting,
// and skips the products without a record, read from saved listing verdicts.
// An interrupt or SIGTERM stops a pass between batches. report prints the
// verdicts of the game's live listings and of their products by kind, status
// and reason, the share of live listings with an effective match (a listing's
// verdict combined with its product's) and the route of each (its own title,
// or its product's verdict by method), why the others have none, and the
// titles that most often end without a card: the worklist for new aliases and
// reject phrases. Its output holds real titles and is for the terminal only.
//
// -kind sealed is a pass of its own, never part of both: match reads the
// game's sealed listings (ebaysealedlistingmodel) with sealedtitle's matcher,
// built from the datastore's catalogue alone, and saves verdicts of kind
// sealed (ebaymatch.RunSealed); its games are sealedtitle.Games(). report
// -kind sealed prints the sealed verdicts of the game's live sealed listings
// by status and reason.
//
// The database role needs SELECT on ebaylistingmodel, ebayproductmodel and
// ebaysealedlistingmodel, and SELECT, INSERT, UPDATE and DELETE on
// ebaymatchmodel.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	_ "github.com/joho/godotenv/autoload"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/ebaymatch"
	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/gundam"
	_ "github.com/mtgban/go-mtgban/matcher/lorcana"
	_ "github.com/mtgban/go-mtgban/matcher/magic"
	_ "github.com/mtgban/go-mtgban/matcher/onepiece"
	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
	_ "github.com/mtgban/go-mtgban/matcher/riftbound"
	_ "github.com/mtgban/go-mtgban/matcher/yugioh"
	"github.com/mtgban/go-mtgban/sealedtitle"
	"github.com/mtgban/go-mtgban/slabtitle"
)

const (
	cmdMatch  = "match"
	cmdReport = "report"
	envDSN    = "AUCTION_DSN"
	kindBoth  = "both"
	logPrefix = "[EBAYMATCH] "

	exitFailed = 1
	exitUsage  = 2
)

// kindsOf maps a -kind to the kinds of verdict match reads, in the order it
// reads them.
var kindsOf = map[string][]string{
	ebaymatch.KindListing: {ebaymatch.KindListing},
	ebaymatch.KindProduct: {ebaymatch.KindProduct},
	kindBoth:              {ebaymatch.KindListing, ebaymatch.KindProduct},
}

// deps is what run reaches outside itself for, so tests can stand in for it.
type deps struct {
	getenv func(string) string
	open   func(dsn string) (*sql.DB, error)
	// load builds the game's matchers from its datastore and answers the date
	// of that datastore; the product matcher is built only when products is
	// true, and is nil otherwise.
	load  func(game, path string, products bool) (slabtitle.Matcher, slabtitle.ProductMatcher, time.Time, error)
	match func(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, pm slabtitle.ProductMatcher,
		datastoreDate time.Time, opts ebaymatch.Options) (ebaymatch.Result, error)
	report func(ctx context.Context, db *sql.DB, game string) (reportData, error)
	// sealedLoad builds the game's sealed matcher from its datastore's
	// catalogue and answers the date of that datastore; sealedMatch and
	// sealedReport are the sealed pass's run and report.
	sealedLoad  func(game, path string) (*sealedtitle.Matcher, time.Time, error)
	sealedMatch func(ctx context.Context, db *sql.DB, game matcher.Game, m *sealedtitle.Matcher,
		datastoreDate time.Time, opts ebaymatch.Options) (ebaymatch.Counts, error)
	sealedReport func(ctx context.Context, db *sql.DB, game string) ([]reportLine, error)
	out          io.Writer
}

func main() {
	ctx, stop := matchrun.NotifyContext(context.Background(), signal.NotifyContext)
	code := run(ctx, os.Args[1:], &deps{
		getenv: os.Getenv, open: openDB, load: loadMatchers,
		match: ebaymatch.Run, report: queryReport,
		sealedLoad: loadSealedMatcher, sealedMatch: ebaymatch.RunSealed, sealedReport: querySealedReport,
		out: os.Stdout,
	})
	stop()
	os.Exit(code)
}

// loadMatchers reads the datastore and builds the game's marketplace
// matchers. The listing matcher is always built: the product matcher is made
// from it, so a run of products alone builds it too. The date is the
// datastore's own meta.date.
func loadMatchers(game, path string, products bool) (slabtitle.Matcher, slabtitle.ProductMatcher, time.Time, error) {
	backend, date, err := datastore.ReadDated(matcher.Game(game), path)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	titles, err := slabtitle.NewMarketplace(matcher.Game(game), backend)
	if err != nil {
		return nil, nil, time.Time{}, fmt.Errorf("%s: %w", path, err)
	}
	if !products {
		return titles, nil, date, nil
	}
	records, err := slabtitle.NewMarketplaceProduct(matcher.Game(game), titles)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	return titles, records, date, nil
}

// loadSealedMatcher reads the datastore and builds the game's sealed matcher
// from its catalogue alone; the slab matchers are not built. The date is the
// datastore's own meta.date.
func loadSealedMatcher(game, path string) (*sealedtitle.Matcher, time.Time, error) {
	backend, date, err := datastore.ReadDated(matcher.Game(game), path)
	if err != nil {
		return nil, time.Time{}, err
	}
	m, err := sealedtitle.New(matcher.Game(game), backend)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%s: %w", path, err)
	}
	return m, date, nil
}

// openDB opens the newspaper database; the command owns it and closes it,
// the package only uses it.
func openDB(dsn string) (*sql.DB, error) {
	return matchrun.OpenDB(envDSN, dsn)
}

// run is the command with its arguments; ctx ends a match pass early (main
// cancels it on an interrupt or SIGTERM). It answers the exit code: 0, 1 for
// a failure, 2 for a usage error.
func run(ctx context.Context, args []string, d *deps) int {
	if len(args) == 0 {
		fmt.Fprintln(d.out, "usage: ebaymatch match|report -game GAME [-datastore PATH]"+
			" [-kind listing|product|both|sealed] [-all] [-dry-run] [-batch N]\n"+
			"exit 0, 1 on a failure, 2 on a usage error")
		return exitUsage
	}
	if args[0] != cmdMatch && args[0] != cmdReport {
		fmt.Fprintf(d.out, "unknown command %q; want %s or %s\n", args[0], cmdMatch, cmdReport)
		return exitUsage
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(d.out)
	game := flags.String("game", "", fmt.Sprintf("game to match: one of %v; under -kind sealed, one of %v",
		marketplaceGames(), sealedGames()))
	path := flags.String("datastore", "",
		"the game's datastore: a file, a b2:// object or an http(s):// URL, .xz or not (match only)")
	kind := flags.String("kind", kindBoth, "verdicts to match: listing, product or both, which reads listings "+
		"first; or sealed, the sealed listings, a pass of its own")
	all := flags.Bool("all", false,
		"match every row of the kinds picked again, not only those without a current verdict")
	dryRun := flags.Bool("dry-run", false, "match and print the counts without saving verdicts or deleting stale ones")
	batch := flags.Int("batch", matchBatch, "rows matched and saved at a time")
	err := flags.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return exitUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(d.out, "unexpected %q: flags go before any other word\n", flags.Arg(0))
		return exitUsage
	}
	// The sealed pass has its own games, matcher, run and report.
	sealed := *kind == ebaymatch.KindSealed
	switch {
	case sealed && sealedtitle.Version(matcher.Game(*game)) == "":
		fmt.Fprintf(d.out, "-game %q has no sealed reading; games with one: %v\n", *game, sealedGames())
		return exitUsage
	case !sealed && slabtitle.MarketplaceVersion(matcher.Game(*game)) == "":
		fmt.Fprintf(d.out, "-game %q has no marketplace reading; games with one: %v\n", *game, marketplaceGames())
		return exitUsage
	}
	// Every game with a marketplace or a sealed reading is stored (tests hold
	// it to that).
	stored, _ := auctionmatch.StoredName(matcher.Game(*game))
	kinds, known := kindsOf[*kind]
	if !known && !sealed {
		fmt.Fprintf(d.out, "-kind %q is not a kind; want %s, %s, %s or %s\n", *kind,
			ebaymatch.KindListing, ebaymatch.KindProduct, kindBoth, ebaymatch.KindSealed)
		return exitUsage
	}
	if args[0] == cmdMatch && (*path == "" || *batch < 1) {
		fmt.Fprintln(d.out, "match needs -datastore and a -batch of at least 1")
		return exitUsage
	}
	dsn := d.getenv(envDSN)
	if dsn == "" {
		fmt.Fprintf(d.out, "%s is not set; it is the connection string of the newspaper database\n", envDSN)
		return exitFailed
	}

	opts := ebaymatch.Options{Kinds: kinds, All: *all, DryRun: *dryRun, Batch: *batch}
	switch {
	case args[0] == cmdReport && sealed:
		err = reportSealed(ctx, d, dsn, stored)
	case args[0] == cmdReport:
		err = report(ctx, d, dsn, stored)
	case sealed:
		err = matchSealed(ctx, d, dsn, matcher.Game(*game), *path, opts)
	default:
		err = match(ctx, d, dsn, matcher.Game(*game), *path, opts)
	}
	if err != nil {
		fmt.Fprintf(d.out, "%s%s\n", logPrefix, strings.ReplaceAll(err.Error(), dsn, "<dsn>"))
		return exitFailed
	}
	return 0
}

// matchBatch is the default of -batch: the rows matched and saved at a time.
const matchBatch = 1000

func marketplaceGames() []string {
	var out []string
	for _, game := range slabtitle.MarketplaceGames() {
		out = append(out, string(game))
	}
	slices.Sort(out)
	return out
}

// sealedGames are the games of the sealed pass, sorted.
func sealedGames() []string {
	var out []string
	for _, game := range sealedtitle.Games() {
		out = append(out, string(game))
	}
	slices.Sort(out)
	return out
}

// catalogProblems is a matcher that reports the parts of its data the
// datastore does not bear out.
type catalogProblems interface {
	CatalogProblems() []string
}

// These marketplace matchers report them: a rename fails the build rather
// than silently stopping the print.
var (
	_ catalogProblems = (*slabtitle.OnePieceMarket)(nil)
	_ catalogProblems = (*slabtitle.PokemonMarket)(nil)
	_ catalogProblems = (*slabtitle.YuGiOhMarket)(nil)
)

// match loads the game's matchers and runs the package's pass over the
// verdicts asked for, printing what the run logs.
func match(ctx context.Context, d *deps, dsn string, game matcher.Game, path string, opts ebaymatch.Options) error {
	m, pm, datastoreDate, err := d.load(string(game), path, slices.Contains(opts.Kinds, ebaymatch.KindProduct))
	if err != nil {
		return fmt.Errorf("datastore: %w", err)
	}
	// A rule of the matcher's data the datastore does not bear out is not
	// read; the run goes on, and says so once.
	if troubled, ok := m.(catalogProblems); ok {
		for _, problem := range troubled.CatalogProblems() {
			fmt.Fprintf(d.out, "%s%s datastore: %s\n", logPrefix, game, problem)
		}
	}
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	opts.Log = printLog(d.out)
	_, err = d.match(ctx, db, game, m, pm, datastoreDate, opts)
	return err
}

// matchSealed loads the game's sealed matcher from its datastore's catalogue
// and runs the sealed pass, printing what the run logs.
func matchSealed(ctx context.Context, d *deps, dsn string, game matcher.Game, path string,
	opts ebaymatch.Options) error {
	m, datastoreDate, err := d.sealedLoad(string(game), path)
	if err != nil {
		return fmt.Errorf("datastore: %w", err)
	}
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	opts.Log = printLog(d.out)
	_, err = d.sealedMatch(ctx, db, game, m, datastoreDate, opts)
	return err
}

// printLog answers a run's Log, printing each line to out: a heading with
// the prefix, the counts under it, which are indented, without.
func printLog(out io.Writer) func(format string, args ...any) {
	return func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		if !strings.HasPrefix(line, " ") {
			line = logPrefix + line
		}
		fmt.Fprintln(out, line)
	}
}
