// Command gradermatch matches the cards the grading companies list, stored in
// the newspaper database, to cards, and writes one verdict per card back to
// it.
//
// The newspaper's graders job stores every card CGC's population service and
// PSA's public API list, with the words the grader uses for it (set name,
// name, number, year, variant). This command reads those cards, writes each
// as the slab title an auction house would give it, runs slabtitle's title
// matcher for the game against the game's datastore and upserts
// gradercardmatchmodel. It writes no other table, so a matcher fix or a new
// set is a re-run here, never a re-crawl. SPECIFICATIONS.md §2.10 and package
// gradermatch say how a card becomes a title and when a card is matched
// again.
//
// Usage:
//
//	AUCTION_DSN=postgres://... gradermatch match -game magic -datastore AllPrintings.json
//	AUCTION_DSN=postgres://... gradermatch match -game pokemon -datastore pokemon.json -all
//	AUCTION_DSN=postgres://... gradermatch match -game onepiece -datastore onepiece.json -dry-run
//	AUCTION_DSN=postgres://... gradermatch report -game magic
//
// match reads the cards that need a verdict (package gradermatch says which);
// -all reads every card of the game; -dry-run matches and prints the counts
// without saving; -batch is how many cards are read, matched and saved at a
// time. An interrupt or SIGTERM stops a pass between batches. report prints
// the game's verdicts by grader, status and reason, and the set names that
// most often end without a card: the worklist for data/set_names.json.
//
// Where gradercardmodel is not in the database yet (the graders job has not
// run), match and report say so and exit 0: the cron may reach this binary
// before the table exists. A missing gradercardmatchmodel or any other
// missing table is a failure.
//
// The database role needs SELECT on gradercardmodel, and SELECT, INSERT and
// UPDATE on gradercardmatchmodel. The graders' figures are display-only: this
// command's output is for the terminal and the log.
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
	"regexp"
	"slices"
	"strings"
	"time"

	_ "github.com/joho/godotenv/autoload"
	"github.com/lib/pq"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/gradermatch"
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
	"github.com/mtgban/go-mtgban/slabtitle"
)

const (
	cmdMatch  = "match"
	cmdReport = "report"
	envDSN    = "AUCTION_DSN"
	logPrefix = "[GRADERMATCH] "

	exitFailed = 1
	exitUsage  = 2

	// matchBatch is the default of -batch: the cards matched and saved at a
	// time.
	matchBatch = 1000

	// sqlstateUndefinedTable is the code PostgreSQL answers for a table that
	// does not exist.
	sqlstateUndefinedTable = "42P01"

	// cardsTable is the table the graders job creates first: only its absence
	// means the job has not run yet.
	cardsTable = "gradercardmodel"

	noTablesNotice = "the graders' tables are not there yet"
)

// deps is what run reaches outside itself for, so tests can stand in for it.
type deps struct {
	getenv func(string) string
	open   func(dsn string) (*sql.DB, error)
	// load builds the game's title matcher from its datastore and answers the
	// date of that datastore.
	load  func(game, path string) (slabtitle.Matcher, time.Time, error)
	match func(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, datastoreDate time.Time,
		opts gradermatch.Options) (gradermatch.Result, error)
	report func(ctx context.Context, db *sql.DB, game matcher.Game) (reportData, error)
	out    io.Writer
}

func main() {
	ctx, stop := matchrun.NotifyContext(context.Background(), signal.NotifyContext)
	code := run(ctx, os.Args[1:], &deps{
		getenv: os.Getenv, open: openDB, load: loadMatcher,
		match: gradermatch.Run, report: queryReport,
		out: os.Stdout,
	})
	stop()
	os.Exit(code)
}

// loadMatcher reads the datastore and builds the game's title matcher. The
// date is the datastore's own meta.date.
func loadMatcher(game, path string) (slabtitle.Matcher, time.Time, error) {
	backend, date, err := datastore.ReadDated(matcher.Game(game), path)
	if err != nil {
		return nil, time.Time{}, err
	}
	m, err := slabtitle.New(matcher.Game(game), backend)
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

// games are the games the command runs: those with a title matcher that the
// newspaper stores under a name, sorted.
func games() []string {
	var out []string
	for _, game := range slabtitle.Games() {
		_, stored := auctionmatch.StoredName(game)
		if stored && gradermatch.Version(game) != "" {
			out = append(out, string(game))
		}
	}
	slices.Sort(out)
	return out
}

// missingRelation matches the relation PostgreSQL's undefined_table message
// names, `relation "x" does not exist`, with or without a schema before it.
var missingRelation = regexp.MustCompile(`^relation "(?:[^".]+\.)?([^"]+)" does not exist`)

// graderTablesMissing reports whether err, wrapped or not, is PostgreSQL's
// answer that gradercardmodel does not exist. A missing verdict table or any
// other relation is a real failure. The relation is read from the message:
// for an undefined_table raised while a statement is parsed PostgreSQL sets
// no table_name field, so pq.Error.Table is empty.
func graderTablesMissing(err error) bool {
	var pgErr *pq.Error
	if !errors.As(err, &pgErr) || pgErr.Code != sqlstateUndefinedTable {
		return false
	}
	found := missingRelation.FindStringSubmatch(pgErr.Message)
	return found != nil && found[1] == cardsTable
}

// run is the command with its arguments; ctx ends a match pass early (main
// cancels it on an interrupt or SIGTERM). It answers the exit code: 0, 1 for
// a failure, 2 for a usage error.
func run(ctx context.Context, args []string, d *deps) int {
	if len(args) == 0 {
		fmt.Fprintln(d.out, "usage: gradermatch match|report -game GAME [-datastore PATH] [-all] [-dry-run] [-batch N]\n"+
			"exit 0, 1 on a failure, 2 on a usage error")
		return exitUsage
	}
	if args[0] != cmdMatch && args[0] != cmdReport {
		fmt.Fprintf(d.out, "unknown command %q; want %s or %s\n", args[0], cmdMatch, cmdReport)
		return exitUsage
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(d.out)
	game := flags.String("game", "", fmt.Sprintf("game to match: one of %v", games()))
	path := flags.String("datastore", "",
		"the game's datastore: a file, a b2:// object or an http(s):// URL, .xz or not (match only)")
	all := flags.Bool("all", false, "match every card of the game again, not only those without a current verdict")
	dryRun := flags.Bool("dry-run", false, "match and print the counts without saving verdicts")
	batch := flags.Int("batch", matchBatch, "cards read, matched and saved at a time")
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
	if !slices.Contains(games(), *game) {
		fmt.Fprintf(d.out, "-game %q has no graders' reading; games with one: %v\n", *game, games())
		return exitUsage
	}
	// games() holds only stored games.
	stored, _ := auctionmatch.StoredName(matcher.Game(*game))
	if args[0] == cmdMatch && (*path == "" || *batch < 1) {
		fmt.Fprintln(d.out, "match needs -datastore and a -batch of at least 1")
		return exitUsage
	}
	dsn := d.getenv(envDSN)
	if dsn == "" {
		fmt.Fprintf(d.out, "%s is not set; it is the connection string of the newspaper database\n", envDSN)
		return exitFailed
	}

	if args[0] == cmdReport {
		err = report(ctx, d, dsn, matcher.Game(*game), stored)
	} else {
		opts := gradermatch.Options{All: *all, DryRun: *dryRun, Batch: *batch}
		err = match(ctx, d, dsn, matcher.Game(*game), *path, opts)
	}
	if graderTablesMissing(err) {
		fmt.Fprintf(d.out, "%s%s\n", logPrefix, noTablesNotice)
		return 0
	}
	if err != nil {
		fmt.Fprintf(d.out, "%s%s\n", logPrefix, strings.ReplaceAll(err.Error(), dsn, "<dsn>"))
		return exitFailed
	}
	return 0
}

// match loads the game's matcher and runs the package's pass, printing what
// the run logs.
func match(ctx context.Context, d *deps, dsn string, game matcher.Game, path string,
	opts gradermatch.Options) error {
	m, datastoreDate, err := d.load(string(game), path)
	if err != nil {
		return fmt.Errorf("datastore: %w", err)
	}
	db, err := d.open(dsn)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer db.Close()
	opts.Log = printLog(d.out)
	_, err = d.match(ctx, db, game, m, datastoreDate, opts)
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
