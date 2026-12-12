package ebaymatch

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The database clocks the recorder's reads carry in their last column; each
// save must bind its own read's as matched_at ($17).
var (
	listingReadTime = time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	productReadTime = time.Date(2026, 12, 7, 10, 5, 0, 0, time.UTC)
	groupsReadTime  = time.Date(2026, 12, 7, 10, 9, 0, 0, time.UTC)
	datastoreDay    = time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
)

// recorder is a database/sql driver that answers each read with the rows it
// holds for it (the first page only: a page after a key is empty) and logs
// every call it gets, so a test can pin what Run sends the database and in
// what order. Its rows are written by the tests, never read from eBay.
type recorder struct {
	mu     sync.Mutex
	events []string
	// listings, products and groups are the rows the listing pending read,
	// the product pending read and the product groups read answer.
	listings, products, groups [][]driver.Value
	// groupsFor, when set, answers the groups read in place of groups, from
	// the matcher version and datastore date it is given.
	groupsFor func(version string, date time.Time) [][]driver.Value
	// written is how many rows each save reports it wrote; -1 is all.
	written int64
	// onEvent, when set, is called after each event is logged.
	onEvent func(event string)
}

func (r *recorder) log(format string, args ...any) {
	event := fmt.Sprintf(format, args...)
	r.mu.Lock()
	r.events = append(r.events, event)
	hook := r.onEvent
	r.mu.Unlock()
	if hook != nil {
		hook(event)
	}
}

// saves answers the save events.
func (r *recorder) saves() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, event := range r.events {
		if strings.HasPrefix(event, "save ") {
			out = append(out, event)
		}
	}
	return out
}

type recConn struct{ r *recorder }

func (r *recorder) Open(string) (driver.Conn, error) { return recConn{r}, nil }

func (recConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (recConn) Close() error                        { return nil }
func (c recConn) Begin() (driver.Tx, error) {
	c.r.log("begin")
	return nil, errors.New("no transactions here")
}

func (c recConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	switch query {
	case saveQuery:
		values := make([]any, len(args))
		for i, arg := range args {
			values[i] = arg.Value
		}
		c.r.log("save %v %d args: ids %v statuses %v products %v printings %v methods %v reasons %v "+
			"candidates %v, version %v, date %v, matched_at %v",
			values[0], len(args), values[2], values[3], values[4], values[5], values[10], values[11], values[13],
			values[14], values[15], values[16])
		written := c.r.written
		if written < 0 {
			written = int64(strings.Count(fmt.Sprint(values[2]), `"`) / 2)
		}
		return driver.RowsAffected(written), nil
	case pruneListingsQuery:
		c.r.log("prune listing %d args: %v %v", len(args), args[0].Value, args[1].Value)
		return driver.RowsAffected(2), nil
	case pruneProductsQuery:
		c.r.log("prune product %d args: %v %v", len(args), args[0].Value, args[1].Value)
		return driver.RowsAffected(5), nil
	}
	c.r.log("unknown exec")
	return nil, errors.New("unknown exec")
}

func (c recConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	switch query {
	case pendingListingsQuery, pendingProductsQuery:
		name, held, cols := "listing", c.r.listings, listingColumns
		if query == pendingProductsQuery {
			name, held, cols = "product", c.r.products, productColumns
		}
		c.r.log("pending %s %d args: game %v after %q all %v family %v limit %v date %v count %v", name, len(args),
			args[0].Value, args[2].Value, args[3].Value, args[4].Value, args[5].Value, args[6].Value, args[7].Value)
		rows := &recRows{cols: cols}
		if args[2].Value == "" {
			rows.rows = held
		}
		return rows, nil
	case productGroupsQuery:
		c.r.log("groups product %d args: game %v version %v date %v", len(args), args[0].Value, args[1].Value,
			args[2].Value)
		held := c.r.groups
		if c.r.groupsFor != nil {
			version, isText := args[1].Value.(string)
			date, isTime := args[2].Value.(time.Time)
			if !isText || !isTime {
				return nil, fmt.Errorf("groups read bound %T and %T, want a version and a date", args[1].Value,
					args[2].Value)
			}
			held = c.r.groupsFor(version, date)
		}
		return &recRows{cols: groupColumns, rows: held}, nil
	}
	c.r.log("unknown query")
	return nil, errors.New("unknown query")
}

var (
	listingColumns = []string{"source", "item_id", "title", "grader", "grade", "card_number", "year", "read_at"}
	productColumns = []string{"epid", "title", "card_number", "set_name", "card_name", "finish", "language", "read_at"}
	groupColumns   = []string{"epid", "product", "printing", "card_id", "listings", "titles", "read_at"}
)

type recRows struct {
	cols []string
	rows [][]driver.Value
	next int
}

func (r *recRows) Columns() []string { return r.cols }
func (*recRows) Close() error        { return nil }
func (r *recRows) Next(dest []driver.Value) error {
	if r.next >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.next])
	r.next++
	return nil
}

// listingRow is a pending listing as the listing read answers it.
func listingRow(id, title string) []driver.Value {
	return []driver.Value{"ebay", id, title, "", int64(0), "", int64(0), listingReadTime}
}

// productRow is a pending product with a record as the product read answers it.
func productRow(epid string) []driver.Value {
	return []driver.Value{epid, "Pikachu 58/102 Base Set", "58/102", "Base Set", "Pikachu", "Normal", "English",
		productReadTime}
}

// groupRow is one group of a product's live listings as the groups read
// answers it; a product of 0 is a group of NULLs (no matched listing).
func groupRow(epid string, product int64, printing string, listings, titles int64) []driver.Value {
	if product == 0 {
		return []driver.Value{epid, nil, nil, nil, listings, int64(0), groupsReadTime}
	}
	return []driver.Value{epid, product, printing, "card-" + printing, listings, titles, groupsReadTime}
}

// listingMatcher matches every listing title to product 42, Holofoil.
type listingMatcher struct{}

func (listingMatcher) Match(row slabtitle.Row) slabtitle.Verdict {
	if row.Kind != KindListing || row.Source != "ebay" || row.Grader != "" || row.Number != "" {
		return slabtitle.Verdict{Status: slabtitle.Rejected, Reason: "not read as a listing"}
	}
	return slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 42, Printing: "Holofoil", Method: "number_name"}
}

// recordMatcher answers every product record unmatched, as a record whose
// number names no card would be.
type recordMatcher struct{}

func (recordMatcher) Match(slabtitle.ProductRow) slabtitle.Verdict {
	return slabtitle.Verdict{Status: slabtitle.Unmatched, Reason: slabtitle.ReasonNoCard, Method: "product_record"}
}

// openRecorder opens a database over a recorder, whose saves report writing
// every row they are given.
func openRecorder(t *testing.T) (*sql.DB, *recorder) {
	t.Helper()
	rec := &recorder{written: -1}
	// A name of its own for each run: a driver's name cannot be registered
	// twice, and -count=2 runs a test twice in one process.
	name := fmt.Sprintf("ebaymatch-recorder-%p", rec)
	sql.Register(name, rec)
	db, err := sql.Open(name, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // a run that held a second connection would hang here
	return db, rec
}

// The real statements, through database/sql, in this order with these
// arguments: listings, their save and prune, then products with a record and
// their save, the groups of the products without one and their save, and the
// product prune. A run needs one connection at a time and no transaction.
func TestRunIssuesTheRealQueriesInOrder(t *testing.T) {
	db, rec := openRecorder(t)
	rec.listings = [][]driver.Value{listingRow("L1", "a seller's title")}
	rec.products = [][]driver.Value{productRow("100")}
	rec.groups = [][]driver.Value{groupRow("200", 42, "Holofoil", 3, 2)}
	result, err := Run(context.Background(), db, matcher.GamePokemon, listingMatcher{}, recordMatcher{}, datastoreDay,
		Options{})
	if err != nil {
		t.Fatal(err)
	}
	version := slabtitle.MarketplaceVersion(matcher.GamePokemon)
	family, count, err := slabtitle.SplitVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	pending := func(kind, after string) string {
		return fmt.Sprintf("pending %s 8 args: game Pokemon after %q all false family %s limit 1000 date %v count %d",
			kind, after, family, datastoreDay, count)
	}
	save := func(kind, id, status, product, printing, method, reason string, at time.Time) string {
		return fmt.Sprintf(`save {"%s"} 19 args: ids {"%s"} statuses {"%s"} products {%s} printings {%s} `+
			`methods {%s} reasons {%s} candidates {NULL}, version %s, date %v, matched_at %v`,
			kind, id, status, product, printing, method, reason, version, datastoreDay, at)
	}
	pattern := matchrun.VersionPattern(family)
	want := []string{
		pending("listing", ""),
		save("listing", "L1", "matched", "42", `"Holofoil"`, `"number_name"`, "NULL", listingReadTime),
		pending("listing", "L1"),
		"prune listing 2 args: Pokemon " + pattern,
		pending("product", ""),
		save("product", "100", "unmatched", "NULL", "NULL", `"product_record"`, `"no_card"`, productReadTime),
		pending("product", "100"),
		fmt.Sprintf("groups product 3 args: game Pokemon version %s date %v", version, datastoreDay),
		save("product", "200", "matched", "42", `"Holofoil"`, `"listings_agree"`, "NULL", groupsReadTime),
		"prune product 2 args: Pokemon " + pattern,
	}
	if !slices.Equal(rec.events, want) {
		t.Errorf("events\n%s\nwant\n%s", strings.Join(rec.events, "\n"), strings.Join(want, "\n"))
	}
	wantResult := Result{
		Listings:             matchrun.Result{Read: 1, Matched: 1, Pruned: 2},
		Products:             matchrun.Result{Read: 2, Matched: 1, Unmatched: 1, Pruned: 5},
		ProductsFromRecord:   1,
		ProductsFromListings: 1,
	}
	if result != wantResult {
		t.Errorf("result %+v, want %+v", result, wantResult)
	}
}

// Each game is its own writer: a run of Magic, Yu-Gi-Oh! or One Piece reads
// and saves that game's rows under its marketplace version, and its prunes
// take only its family, so that a run of one game never removes another's
// verdicts.
func TestARunOfAnotherGameWritesOnlyItsOwnVerdicts(t *testing.T) {
	for _, tc := range []struct {
		game           matcher.Game
		stored, family string
	}{
		{matcher.GameMagic, "Magic", "ebay-magic"},
		{matcher.GameYuGiOh, "Yugioh", "ebay-yugioh"},
		{matcher.GameOnePiece, "One-Piece", "ebay-onepiece"},
	} {
		t.Run(string(tc.game), func(t *testing.T) {
			db, rec := openRecorder(t)
			rec.listings = [][]driver.Value{listingRow("L1", "a seller's title")}
			_, err := Run(context.Background(), db, tc.game, listingMatcher{}, recordMatcher{}, datastoreDay,
				Options{Kinds: []string{KindListing}})
			if err != nil {
				t.Fatal(err)
			}
			version := slabtitle.MarketplaceVersion(tc.game)
			family, _, err := slabtitle.SplitVersion(version)
			if err != nil {
				t.Fatal(err)
			}
			if family != tc.family {
				t.Fatalf("the marketplace family of %s is %q", tc.game, family)
			}
			pattern := matchrun.VersionPattern(family)
			saved := false
			for _, event := range rec.events {
				switch {
				case strings.HasPrefix(event, "pending ") && !strings.Contains(event, "game "+tc.stored+" "):
					t.Errorf("a read of another game: %s", event)
				case strings.HasPrefix(event, "save "):
					saved = true
					if !strings.Contains(event, "version "+version+",") {
						t.Errorf("a save under another version: %s", event)
					}
				case strings.HasPrefix(event, "prune ") && event != "prune listing 2 args: "+tc.stored+" "+pattern:
					t.Errorf("a prune of another family: %s", event)
				}
			}
			if !saved {
				t.Errorf("no save: %q", rec.events)
			}
			taken := regexp.MustCompile(pattern)
			for _, other := range slabtitle.MarketplaceGames() {
				theirs := slabtitle.MarketplaceVersion(other)
				if taken.MatchString(theirs) != (other == tc.game) {
					t.Errorf("%s's prune pattern %s takes %s: %v", tc.game, pattern, theirs, taken.MatchString(theirs))
				}
			}
		})
	}
}
