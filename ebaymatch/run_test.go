package ebaymatch

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// fullData fills a recorder with a listing, a product with a record and the
// groups of two products without one: 200 whose live listings agree (and one
// that is not matched), 300 none of whose live listings is matched.
func fullData(rec *recorder) {
	rec.listings = [][]driver.Value{listingRow("L1", "a seller's title"), listingRow("L2", "another title")}
	rec.products = [][]driver.Value{productRow("100")}
	rec.groups = [][]driver.Value{
		groupRow("200", 0, "", 1, 0), groupRow("200", 42, "Holofoil", 3, 2),
		groupRow("300", 0, "", 4, 0),
	}
}

// run runs Pokemon over a database answering with rec's rows, whose saves
// report writing every row, and leaves the events in rec.
func run(ctx context.Context, t *testing.T, rec *recorder, opts Options) (Result, error) {
	t.Helper()
	db, opened := openRecorder(t)
	opened.listings, opened.products, opened.groups, opened.onEvent = rec.listings, rec.products, rec.groups, rec.onEvent
	result, err := Run(ctx, db, matcher.GamePokemon, listingMatcher{}, recordMatcher{}, datastoreDay, opts)
	rec.events = opened.events
	return result, err
}

// The log says what each step did in words that are true of it: a listing
// prune removes the verdicts of listings no longer stored (a gone listing
// keeps its verdict), a product prune those of products no live listing
// names. A dry run still reports its counts.
func TestTheLogSaysWhatEachStepDid(t *testing.T) {
	var lines []string
	logf := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	rec := &recorder{}
	fullData(rec)
	_, err := run(context.Background(), t, rec, Options{Log: logf})
	if err != nil {
		t.Fatal(err)
	}
	version := slabtitle.MarketplaceVersion(matcher.GamePokemon)
	for _, want := range []string{
		"Pokemon: 2 listings matched with " + version + " (saved)",
		"Pokemon: 2 verdicts of listings no longer stored removed",
		"Pokemon: 1 products with a record matched with " + version + " (saved)",
		"Pokemon: 2 products without a record matched with " + version + " (saved)",
		"  matched                      1",
		"  unmatched no_card            1",
		"Pokemon: 5 verdicts of products no live listing names removed",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("log lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	// The groups read says how many rows and products it held, and how long it took.
	if !slices.ContainsFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, "Pokemon: read 3 rows of listing groups for 2 products without a record in ")
	}) {
		t.Errorf("log lacks the groups read:\n%s", strings.Join(lines, "\n"))
	}
	for _, line := range lines {
		if strings.Contains(line, "no longer live") {
			t.Errorf("log line %q says no longer live", line)
		}
	}

	lines = nil
	rec = &recorder{}
	fullData(rec)
	_, err = run(context.Background(), t, rec, Options{Log: logf, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "Pokemon: products without a record not counted: a dry run saved no listing verdicts"
	if !slices.Contains(lines, want) || slices.ContainsFunc(lines, func(line string) bool {
		return strings.Contains(line, "removed")
	}) {
		t.Errorf("dry-run log:\n%s\nwant %q and nothing removed", strings.Join(lines, "\n"), want)
	}
}

// position answers the index of the first event that starts with prefix, -1 for none.
func position(events []string, prefix string) int {
	return slices.IndexFunc(events, func(event string) bool { return strings.HasPrefix(event, prefix) })
}

func TestRunMatchesListingsBeforeProducts(t *testing.T) {
	rec := &recorder{}
	fullData(rec)
	_, err := run(context.Background(), t, rec, Options{})
	if err != nil {
		t.Fatal(err)
	}
	lastListing, firstProduct := -1, len(rec.events)
	for i, event := range kindsOf(rec.events) {
		switch {
		case strings.Contains(event, "listing"):
			lastListing = i
		case strings.Contains(event, "product") && i < firstProduct:
			firstProduct = i
		}
	}
	if lastListing < 0 || lastListing > firstProduct {
		t.Errorf("a listing statement after a product one:\n%s", strings.Join(rec.events, "\n"))
	}
	if position(rec.events, "prune listing") > position(rec.events, "pending product") {
		t.Error("the listing prune runs after the products are read")
	}
}

// A product with a record gets the record's verdict, whatever its listings
// say: the record here names no card, and the groups read (which takes only
// products with no card number) has no row for it, though its listings agree.
func TestAProductWithARecordIsNotJudgedByItsListings(t *testing.T) {
	rec := &recorder{}
	rec.products = [][]driver.Value{productRow("100")}
	rec.groups = [][]driver.Value{groupRow("200", 42, "Holofoil", 3, 2)}
	result, err := run(context.Background(), t, rec, Options{})
	if err != nil {
		t.Fatal(err)
	}
	saves := rec.saves()
	if len(saves) != 2 || !strings.Contains(saves[0], `ids {"100"} statuses {"unmatched"}`) ||
		!strings.Contains(saves[0], `methods {"product_record"}`) || strings.Contains(saves[1], `"100"`) {
		t.Errorf("saves:\n%s\nwant 100 saved once, unmatched by its record", strings.Join(saves, "\n"))
	}
	if !strings.Contains(pendingProductsQuery, "p.card_number IS NOT NULL") ||
		!strings.Contains(productGroupsQuery, "p.card_number IS NULL") {
		t.Error("the record read and the groups read do not split the products by their card number")
	}
	if result.ProductsFromRecord != 1 || result.ProductsFromListings != 1 {
		t.Errorf("result %+v, want one product from its record and one from its listings", result)
	}
}

// The products without a record are worked out from their listings on every
// run, whatever verdict they hold, and saved with the groups read's clock as
// matched_at. A product none of whose live listings is matched arrives as a
// row of NULLs and is unmatched; a row of NULLs beside agreeing groups (a
// listing not matched) is no dissent.
func TestProductsWithoutARecordAreWorkedOutEveryRun(t *testing.T) {
	for range 2 {
		rec := &recorder{}
		fullData(rec)
		rec.listings, rec.products = nil, nil
		result, err := run(context.Background(), t, rec, Options{})
		if err != nil {
			t.Fatal(err)
		}
		saves := rec.saves()
		if len(saves) != 1 {
			t.Fatalf("saves:\n%s\nwant one", strings.Join(saves, "\n"))
		}
		for _, want := range []string{
			`ids {"200","300"} statuses {"matched","unmatched"} products {42,NULL} printings {"Holofoil",NULL}`,
			`methods {"listings_agree",NULL} reasons {NULL,"no_card"}`,
			"matched_at " + groupsReadTime.String(),
		} {
			if !strings.Contains(saves[0], want) {
				t.Errorf("save %s\nlacks %s", saves[0], want)
			}
		}
		if result.ProductsFromListings != 2 || result.Products.Read != 2 || result.Products.Matched != 1 ||
			result.Products.Unmatched != 1 {
			t.Errorf("result %+v, want two products from their listings, one matched", result)
		}
	}
	if strings.Contains(productGroupsQuery, "m.kind = 'product'") {
		t.Error("the groups read reads product verdicts: it would skip products whose verdict is fresh")
	}
}

// A verdict the save did not write (a higher matcher version holds the row)
// is counted as skipped, for the products from their listings too.
func TestProductsTheSaveDidNotWriteAreSkipped(t *testing.T) {
	rec := &recorder{}
	fullData(rec)
	db, opened := openRecorder(t)
	opened.listings, opened.products, opened.groups, opened.written = rec.listings, rec.products, rec.groups, 0
	result, err := Run(context.Background(), db, matcher.GamePokemon, listingMatcher{}, recordMatcher{}, datastoreDay,
		Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Listings.Skipped != 2 || result.Products.Skipped != 3 {
		t.Errorf("result %+v, want 2 listings and 3 products skipped", result)
	}
}

func TestDryRunSavesAndPrunesNothing(t *testing.T) {
	rec := &recorder{}
	fullData(rec)
	result, err := run(context.Background(), t, rec, Options{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pending listing", "pending listing", "pending product", "pending product"}
	got := kindsOf(rec.events)
	if !slices.Equal(got, want) {
		t.Errorf("events %q, want %q", got, want)
	}
	wantResult := Result{
		Listings:           Counts{Read: 2, Matched: 2},
		Products:           Counts{Read: 1, Unmatched: 1},
		ProductsFromRecord: 1,
	}
	if result != wantResult {
		t.Errorf("result %+v, want %+v", result, wantResult)
	}
}

// kindsOf answers each event's first two words.
func kindsOf(events []string) []string {
	out := make([]string, len(events))
	for i, event := range events {
		words := strings.Fields(event)
		out[i] = strings.Join(words[:min(2, len(words))], " ")
	}
	return out
}

func TestKindsRestrictTheRun(t *testing.T) {
	listings := []string{"pending listing", "save {\"listing\",\"listing\"}", "pending listing", "prune listing"}
	products := []string{"pending product", "save {\"product\"}", "pending product", "groups product",
		"save {\"product\",\"product\"}", "prune product"}
	// Products alone leave those without a record: the prune follows the others.
	productsAlone := []string{"pending product", "save {\"product\"}", "pending product", "prune product"}
	for _, tt := range []struct {
		kinds []string
		want  []string
	}{
		{nil, append(slices.Clone(listings), products...)},
		{[]string{KindListing}, listings},
		{[]string{KindProduct}, productsAlone},
		{[]string{KindProduct, KindListing}, append(slices.Clone(listings), products...)},
	} {
		rec := &recorder{}
		fullData(rec)
		_, err := run(context.Background(), t, rec, Options{Kinds: tt.kinds})
		if err != nil {
			t.Fatal(err)
		}
		got := kindsOf(rec.events)
		if !slices.Equal(got, tt.want) {
			t.Errorf("kinds %v: events %q, want %q", tt.kinds, got, tt.want)
		}
	}
	rec := &recorder{}
	_, err := run(context.Background(), t, rec, Options{Kinds: []string{"both"}})
	if err == nil || len(rec.events) > 0 {
		t.Errorf("kind both: err %v, events %q; want a refusal before the database", err, rec.events)
	}
}

// A run that reads only products needs no listing matcher, and one that
// reads only listings no product matcher; a missing database or a matcher the
// run needs, and a negative batch (by matchrun), are refused before the
// database is touched.
func TestRunRefusesWhatItCannotRun(t *testing.T) {
	db, rec := openRecorder(t)
	ctx := context.Background()
	if _, err := Run(ctx, db, matcher.GamePokemon, nil, recordMatcher{}, datastoreDay,
		Options{Kinds: []string{KindProduct}}); err != nil {
		t.Errorf("products without a listing matcher: %v", err)
	}
	if _, err := Run(ctx, db, matcher.GamePokemon, listingMatcher{}, nil, datastoreDay,
		Options{Kinds: []string{KindListing}}); err != nil {
		t.Errorf("listings without a product matcher: %v", err)
	}
	rec.events = nil
	if _, err := Run(ctx, db, matcher.GamePokemon, listingMatcher{}, recordMatcher{}, datastoreDay,
		Options{Batch: -1}); err == nil || !strings.Contains(err.Error(), "batch -1 is negative") {
		t.Errorf("negative batch: err %v, want it refused", err)
	}
	for _, tt := range []struct {
		db   *sql.DB
		m    slabtitle.Matcher
		pm   slabtitle.ProductMatcher
		want string
	}{
		{nil, listingMatcher{}, recordMatcher{}, "no database"},
		{db, nil, recordMatcher{}, "no listing matcher"},
		{db, listingMatcher{}, nil, "no product matcher"},
	} {
		_, err := Run(ctx, tt.db, matcher.GamePokemon, tt.m, tt.pm, datastoreDay, Options{})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("err %v, want %q", err, tt.want)
		}
	}
	if len(rec.events) > 0 {
		t.Errorf("a refused run reached the database: %q", rec.events)
	}
}

func TestRunRefusesAGameWithoutAMarketplaceReading(t *testing.T) {
	// Gundam is stored by the auctions (auctionmatch.StoredName knows it)
	// but has no marketplace reading; the last is no game at all.
	for _, game := range []matcher.Game{matcher.GameGundam, "nogame"} {
		db, rec := openRecorder(t)
		_, err := Run(context.Background(), db, game, listingMatcher{}, recordMatcher{}, datastoreDay, Options{})
		if err == nil {
			t.Errorf("%s: no error", game)
		}
		if len(rec.events) > 0 {
			t.Errorf("%s: the run reached the database: %q", game, rec.events)
		}
	}
}

// A stop between the listing family and the product family ends the run
// there: the listings are saved and pruned, no product is read.
func TestACancelledRunStopsBetweenThePasses(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec := &recorder{}
	fullData(rec)
	rec.onEvent = func(event string) {
		if strings.HasPrefix(event, "prune listing") {
			cancel()
		}
	}
	result, err := run(ctx, t, rec, Options{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want the cancel", err)
	}
	if position(rec.events, "pending product") >= 0 || position(rec.events, "groups") >= 0 {
		t.Errorf("products read after the stop: %q", rec.events)
	}
	if result.Listings.Read != 2 || result.Listings.Pruned != 2 {
		t.Errorf("result %+v, want the listings' counts kept", result)
	}
}

// The products from their listings are saved Batch at a time, and a stop
// ends the pass between two batches: the batch saved is kept, nothing more is
// saved and the product prune does not run.
func TestProductsFromListingsAreSavedInBatchesAndStopBetweenThem(t *testing.T) {
	rec := &recorder{}
	fullData(rec)
	rec.listings, rec.products = nil, nil
	_, err := run(context.Background(), t, rec, Options{Batch: 1})
	if err != nil {
		t.Fatal(err)
	}
	saves := rec.saves()
	if len(saves) != 2 || !strings.Contains(saves[0], `ids {"200"}`) ||
		!strings.Contains(saves[1], `ids {"300"}`) {
		t.Errorf("saves:\n%s\nwant 200 then 300, one per batch", strings.Join(saves, "\n"))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	rec = &recorder{}
	fullData(rec)
	rec.listings, rec.products = nil, nil
	rec.onEvent = func(event string) {
		if strings.HasPrefix(event, `save {"product"}`) {
			cancel()
		}
	}
	result, err := run(ctx, t, rec, Options{Batch: 1})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v, want the cancel", err)
	}
	saves = rec.saves()
	if len(saves) != 1 || position(rec.events, "prune product") >= 0 {
		t.Errorf("events after the stop: %q", rec.events)
	}
	if result.ProductsFromListings != 1 || result.Products.Read != 1 {
		t.Errorf("result %+v, want the one product saved counted", result)
	}
}

// A product is not matched from listing verdicts of another version than the
// run's, nor from verdicts made on an older datastore: only fresh ones count.
// The recorder answers the groups read as the statement's join would, from
// the version and date it is given: the product's three agreeing listing
// verdicts are of the old version (or an older datastore), so the read finds
// them stale and gives a row of NULLs.
func TestOldListingVerdictsDoNotMakeAProductsVerdict(t *testing.T) {
	version := slabtitle.MarketplaceVersion(matcher.GamePokemon)
	family, count, err := slabtitle.SplitVersion(version)
	if err != nil {
		t.Fatal(err)
	}
	older := fmt.Sprintf("%s-%d", family, count-1)
	for name, stored := range map[string]struct {
		version string
		date    time.Time
	}{
		"older version":   {older, datastoreDay},
		"older datastore": {version, datastoreDay.AddDate(0, 0, -1)},
	} {
		db, rec := openRecorder(t)
		rec.groupsFor = func(runVersion string, runDate time.Time) [][]driver.Value {
			if stored.version == runVersion && !stored.date.Before(runDate) {
				return [][]driver.Value{groupRow("200", 42, "Holofoil", 3, 2)}
			}
			return [][]driver.Value{groupRow("200", 0, "", 3, 0)}
		}
		result, err := Run(context.Background(), db, matcher.GamePokemon, listingMatcher{}, recordMatcher{},
			datastoreDay, Options{})
		if err != nil {
			t.Fatal(err)
		}
		saves := rec.saves()
		if len(saves) != 1 || !strings.Contains(saves[0], `ids {"200"} statuses {"unmatched"}`) {
			t.Errorf("%s: saves %q, want 200 unmatched", name, saves)
		}
		if result.Products.Matched != 0 {
			t.Errorf("%s: result %+v, want nothing matched", name, result)
		}
	}
}

// The store of the products without a record pages what the groups read
// held, in its order, by the key of the last row it gave, each page carrying
// the read's clock, and saves through the shared save.
func TestTheGroupsStorePagesItsProductsByKey(t *testing.T) {
	keys := []matchrun.Key{{Source: "ebay", ID: "300"}, {Source: "ebay", ID: "1000"}, {Source: "ebay", ID: "20"}}
	verdicts := make([]slabtitle.Verdict, len(keys))
	store := newGroupsStore(nil, keys, verdicts, groupsReadTime, "", "", "", time.Time{})
	var got []string
	after := matchrun.Key{}
	for {
		page, readAt, err := store.Pending(context.Background(), after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			if !readAt.IsZero() {
				t.Errorf("an empty page carries %v", readAt)
			}
			break
		}
		if readAt != groupsReadTime {
			t.Errorf("page read at %v, want %v", readAt, groupsReadTime)
		}
		for _, row := range page {
			got = append(got, row.Key.ID)
		}
		after = page[len(page)-1].Key
	}
	// The read's order (the database's), not Go's.
	if want := []string{"300", "1000", "20"}; !slices.Equal(got, want) {
		t.Errorf("paged %v, want %v", got, want)
	}
}
