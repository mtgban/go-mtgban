// Command auctionmatch matches the auction sales and live lots stored in the
// newspaper database to cards, and writes one verdict per row back to it.
//
// The newspaper's auctions job stores every sold lot and every lot on sale
// raw, with the house's title and the card number and year it states. This
// command reads those rows, runs slabtitle's matcher for the game against
// the game's datastore, and upserts auctionmatchmodel. After the lot pass it
// deletes, from that same table, the verdicts of lots no longer live, which
// no run reads again. It writes no other table, so a matcher fix or a new
// set is a re-run here, never a re-crawl.
//
// Usage:
//
//	AUCTION_DSN=postgres://... auctionmatch match -game pokemon -datastore pokemon.json
//	AUCTION_DSN=postgres://... auctionmatch match -game pokemon -datastore pokemon.json -kind lot -all
//	AUCTION_DSN=postgres://... auctionmatch report -game pokemon
//	AUCTION_DSN=postgres://... auctionmatch match -game onepiece -datastore onepiece.json
//	AUCTION_DSN=postgres://... auctionmatch match -game yugioh -datastore b2://mtgban-datastore/yugioh/yugioh.json.xz
//	AUCTION_DSN=postgres://... auctionmatch match -game lorcana -datastore lorcana.json
//
// Each game has its own matcher version (slabtitle.Version): a run for one
// game reads, writes and removes only that game's verdicts, and compares
// them against that game's version. A rule of a game's data that the
// datastore does not bear out (a series' run, a winner label, a promo set) is
// not read, and is printed once before the run (CatalogProblems).
//
// match reads the rows that need a verdict: those with none, with one from
// another family of matcher versions or a lower version of the game's own
// (never one from a higher version, which stands), with one older than the
// row's last change, and with one made against an older datastore than the one
// given, whose date is its own meta.date: when that date moves, every verdict
// of the game is matched again. A datastore dated the day after the one given
// counts as the same one; a verdict made against one dated two or more days
// later stands, even after its row changes. Of sales it reads only those not
// removed, of lots only those still live. -kind picks sales, lots or both (the
// default: sales first, then lots); -all reads every row of the kinds picked;
// -dry-run matches and prints the counts without saving or deleting. An
// interrupt or SIGTERM stops a pass between batches: a batch already matched
// is saved whole, a removal already begun finishes, and the command exits 1
// saying how far it got. report prints the counts of the kinds picked by kind,
// source and outcome, and the titles that most often end without a card: the
// worklist for new aliases and reject phrases.
//
// The run itself is package auctionmatch, which the website also calls: this
// command opens the database, loads the datastore, and prints.
//
// The database role needs SELECT on auctionsalemodel and auctionlotmodel,
// and SELECT, INSERT, UPDATE and DELETE on auctionmatchmodel.
//
// The newspaper's auction sales and lots jobs must have run on the database
// first: its sales job adds auctionsalemodel.card_number, which the sale
// pass reads, and its lots job creates auctionlotmodel, which the lot pass
// and the default -kind both read. -kind sale needs only the first.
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
	"syscall"
	"time"

	_ "github.com/joho/godotenv/autoload"
	// The newspaper database is PostgreSQL.
	_ "github.com/lib/pq"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/gundam"
	_ "github.com/mtgban/go-mtgban/matcher/lorcana"
	_ "github.com/mtgban/go-mtgban/matcher/magic"
	_ "github.com/mtgban/go-mtgban/matcher/onepiece"
	_ "github.com/mtgban/go-mtgban/matcher/pokemon"
	_ "github.com/mtgban/go-mtgban/matcher/riftbound"
	_ "github.com/mtgban/go-mtgban/matcher/yugioh"
	"github.com/mtgban/go-mtgban/slabtitle"
)

const (
	cmdMatch  = "match"
	cmdReport = "report"
	envDSN    = "AUCTION_DSN"
	kindBoth  = "both"
	logPrefix = "[AUCTIONMATCH] "
)

// kindsOf maps a -kind to the kinds of row match reads, in the order it
// reads them.
var kindsOf = map[string][]string{
	kindSale: {kindSale},
	kindLot:  {kindLot},
	kindBoth: {kindSale, kindLot},
}

// deps is what run reaches outside itself for, so tests can stand in for it.
type deps struct {
	getenv func(string) string
	open   func(dsn string) (*sql.DB, error)
	// load builds the game's matcher from its datastore and answers the
	// date of that datastore.
	load  func(game, path string) (slabtitle.Matcher, time.Time, error)
	match func(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, datastoreDate time.Time,
		opts auctionmatch.Options) (auctionmatch.Result, error)
	report func(ctx context.Context, db *sql.DB, game string, kinds []string) ([]reportLine, []titleCount, error)
	out    io.Writer
}

func main() {
	ctx, stop := notifyContext(context.Background(), signal.NotifyContext)
	code := run(ctx, os.Args[1:], &deps{
		getenv: os.Getenv, open: openDB, load: loadMatcher,
		match: auctionmatch.Run, report: queryReport, out: os.Stdout,
	})
	stop()
	os.Exit(code)
}

// catalogProblems is a matcher that reports the parts of its data the
// datastore does not bear out.
type catalogProblems interface {
	CatalogProblems() []string
}

// These matchers report them: a rename fails the build rather than silently
// stopping the print.
var (
	_ catalogProblems = (*slabtitle.Gundam)(nil)
	_ catalogProblems = (*slabtitle.Lorcana)(nil)
	_ catalogProblems = (*slabtitle.OnePiece)(nil)
	_ catalogProblems = (*slabtitle.Pokemon)(nil)
	_ catalogProblems = (*slabtitle.Riftbound)(nil)
	_ catalogProblems = (*slabtitle.YuGiOh)(nil)
)

// notifyFunc is signal.NotifyContext's shape, so tests can stand in for it.
type notifyFunc func(context.Context, ...os.Signal) (context.Context, context.CancelFunc)

// notifyContext answers a context an interrupt or SIGTERM cancels, and the
// function that stops listening. The first signal also stops listening:
// save and prune run under context.WithoutCancel, so one that hangs would
// otherwise outlive every later signal, which NotifyContext keeps
// swallowing until stop runs. With the default handling back, a second
// signal kills the process.
func notifyContext(parent context.Context, notify notifyFunc) (context.Context, context.CancelFunc) {
	ctx, stop := notify(parent, os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	return ctx, stop
}

// loadMatcher reads the datastore and builds the game's matcher. The date is
// the datastore's own meta.date, the day its catalog was current.
func loadMatcher(game, path string) (slabtitle.Matcher, time.Time, error) {
	backend, date, err := datastore.ReadDated(matcher.Game(game), path)
	if err != nil {
		return nil, time.Time{}, err
	}
	titles, err := slabtitle.New(matcher.Game(game), backend)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%s: %w", path, err)
	}
	return titles, date, nil
}

// openDB opens the newspaper database and checks it answers; the command
// owns it and closes it, the package only uses it.
func openDB(dsn string) (*sql.DB, error) {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, err
	}
	err = db.Ping()
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// run is the command with its arguments; ctx ends a match pass early
// (main cancels it on an interrupt or SIGTERM).
func run(ctx context.Context, args []string, d *deps) int {
	if len(args) == 0 {
		fmt.Fprintln(d.out, "usage: auctionmatch match|report -game GAME [-datastore PATH]"+
			" [-kind sale|lot|both] [-all] [-dry-run] [-batch N]")
		return 1
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(d.out)
	game := flags.String("game", "", fmt.Sprintf("game to match: one of %v", gamesWithMatcher()))
	path := flags.String("datastore", "",
		"the game's datastore: a file, a b2:// object or an http(s):// URL, .xz or not (match only)")
	kind := flags.String("kind", kindBoth, "rows to match or report: sale, lot or both; match reads sales first")
	all := flags.Bool("all", false,
		"match every row of the kinds picked again, not only those without a current verdict")
	dryRun := flags.Bool("dry-run", false, "match and print the counts without saving verdicts or deleting stale ones")
	batch := flags.Int("batch", auctionmatch.DefaultBatch, "rows matched and saved at a time")
	if args[0] != cmdMatch && args[0] != cmdReport {
		fmt.Fprintf(d.out, "unknown command %q; want %s or %s\n", args[0], cmdMatch, cmdReport)
		return 1
	}
	err := flags.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 1
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(d.out, "unexpected %q: flags go before any other word\n", flags.Arg(0))
		return 1
	}
	stored, known := auctionmatch.StoredName(matcher.Game(*game))
	if !known {
		fmt.Fprintf(d.out, "-game %q has no title matcher; games with one: %v\n", *game, gamesWithMatcher())
		return 1
	}
	kinds, known := kindsOf[*kind]
	if !known {
		fmt.Fprintf(d.out, "-kind %q is not a kind; want %s, %s or %s\n", *kind, kindSale, kindLot, kindBoth)
		return 1
	}
	dsn := d.getenv(envDSN)
	if dsn == "" {
		fmt.Fprintf(d.out, "%s is not set; it is the connection string of the newspaper database\n", envDSN)
		return 1
	}

	if args[0] == cmdReport {
		err = report(ctx, d, dsn, stored, kinds)
	} else {
		if *path == "" || *batch < 1 {
			fmt.Fprintln(d.out, "match needs -datastore and a -batch of at least 1")
			return 1
		}
		err = match(ctx, d, dsn, matcher.Game(*game), *path,
			auctionmatch.Options{Kinds: kinds, All: *all, DryRun: *dryRun, Batch: *batch})
	}
	if err != nil {
		fmt.Fprintf(d.out, "[AUCTIONMATCH] %v\n", err)
		return 1
	}
	return 0
}

func gamesWithMatcher() []string {
	var out []string
	for _, game := range slabtitle.Games() {
		_, known := auctionmatch.StoredName(game)
		if known {
			out = append(out, string(game))
		}
	}
	slices.Sort(out)
	return out
}

// match loads the game's matcher and runs the package's pass over the rows
// of the kinds asked for, printing what the run logs.
func match(ctx context.Context, d *deps, dsn string, game matcher.Game, path string, opts auctionmatch.Options) error {
	m, datastoreDate, err := d.load(string(game), path)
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
	opts.Log = func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		// The counts under a heading are indented and carry no prefix.
		if !strings.HasPrefix(line, " ") {
			line = logPrefix + line
		}
		fmt.Fprintln(d.out, line)
	}
	_, err = d.match(ctx, db, game, m, datastoreDate, opts)
	return err
}

func report(ctx context.Context, d *deps, dsn, stored string, kinds []string) error {
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	lines, titles, err := d.report(ctx, db, stored, kinds)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		fmt.Fprintf(d.out,
			"[AUCTIONMATCH] nothing stored for %s: no sales and no live lots of the kinds asked for\n", stored)
		return nil
	}
	fmt.Fprintf(d.out, "[AUCTIONMATCH] %s rows by kind, source and outcome (lots: the live ones)\n", stored)
	for _, line := range lines {
		fmt.Fprintf(d.out, "  %-4s %-10s %-16s %-16s %d\n", line.kind, line.source, line.status,
			line.reason, line.count)
	}
	fmt.Fprintln(d.out, "[AUCTIONMATCH] titles that most often end without a card")
	for _, title := range titles {
		fmt.Fprintf(d.out, "  %4d  %-4s  %s\n", title.count, title.kind, title.title)
	}
	return nil
}
