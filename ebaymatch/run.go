package ebaymatch

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// Options says which rows a run takes. The zero value matches the pending
// listings, then the products.
type Options struct {
	Kinds  []string                         // KindListing, KindProduct; empty means both, listings first
	All    bool                             // every live listing and product with a record, not only the pending ones
	DryRun bool                             // match and count, save and prune nothing
	Batch  int                              // rows per page and per save; 0 means matchrun.DefaultBatch
	Log    func(format string, args ...any) // nil is silent
}

// Counts are one family's counts in a run: the rows read, each status, the
// rows not saved because a newer verdict holds them, and the verdicts the
// prunes removed.
type Counts = matchrun.Result

// Result counts one run: the listings, and the products (those with a record
// and those worked out from their listings together), with how many of each
// sort of product were read.
type Result struct {
	Listings, Products                       Counts
	ProductsFromRecord, ProductsFromListings int
}

// Run matches one game's stored eBay listings and products in db and saves
// their verdicts under slabtitle.MarketplaceVersion(game); it opens and closes
// nothing. m reads the listings' titles and pm the products' records; each is
// needed only when its family is run. datastoreDate is the datastore's own
// date, stored on each verdict: a verdict carrying an older one is pending
// again.
//
// The listings come first: their pending page by page through matchrun, then,
// unless DryRun, the removal of the verdicts of listings the crawl deleted.
// Then the products, which read the listing verdicts just written: those with
// a record through matchrun, matched by pm alone; those without, worked out
// from their live listings' fresh verdicts (fromListings) on every run that
// matched the listings, in one unpaged read held in memory, and saved through
// matchrun's loop Batch at a time, each stamped with that read's clock; then,
// unless DryRun, the removal of the verdicts of products no live listing
// names. A run of the products alone leaves those without a record as they
// are: the listing verdicts they are read from may be of an older version or
// datastore, which would leave each of them unmatched. A dry run counts
// everything else, but not those: they are read from the listing verdicts it
// did not save. A cancelled ctx stops Run between batches and between these
// steps with the counts so far; a save or removal that has begun finishes.
// Run stops at the first error, a prune's included: the steps after it did
// not run, and the Result counts what ran before it.
func Run(ctx context.Context, db *sql.DB, game matcher.Game, m slabtitle.Matcher, pm slabtitle.ProductMatcher,
	datastoreDate time.Time, opts Options) (Result, error) {
	if db == nil {
		return Result{}, errors.New("ebaymatch: no database")
	}
	stored, known := auctionmatch.StoredName(game)
	if !known {
		return Result{}, fmt.Errorf("ebaymatch: game %q is not stored by the newspaper", game)
	}
	version := slabtitle.MarketplaceVersion(game)
	if version == "" {
		return Result{}, fmt.Errorf("ebaymatch: game %q has no marketplace reading", game)
	}
	family, _, err := slabtitle.SplitVersion(version)
	if err != nil {
		return Result{}, err
	}
	kinds, err := kindsRun(opts.Kinds)
	if err != nil {
		return Result{}, err
	}
	listings, products := slices.Contains(kinds, KindListing), slices.Contains(kinds, KindProduct)
	if listings && m == nil {
		return Result{}, errors.New("ebaymatch: no listing matcher")
	}
	if products && pm == nil {
		return Result{}, errors.New("ebaymatch: no product matcher")
	}
	logf := opts.Log
	if logf == nil {
		logf = func(string, ...any) {}
	}
	r := &runner{db: db, stored: stored, version: version, family: family, datastoreDate: datastoreDate,
		kindOpts: matchrun.Options{All: opts.All, DryRun: opts.DryRun, Batch: opts.Batch, Log: opts.Log}, logf: logf}
	if listings {
		err := r.listings(ctx, m)
		if err != nil {
			return r.result, err
		}
	}
	if products {
		err := r.products(ctx, pm, listings)
		if err != nil {
			return r.result, err
		}
	}
	return r.result, nil
}

// kindsRun answers the families a run reads, listings before products, each once.
func kindsRun(asked []string) ([]string, error) {
	if len(asked) == 0 {
		return []string{KindListing, KindProduct}, nil
	}
	for _, kind := range asked {
		if kind != KindListing && kind != KindProduct {
			return nil, fmt.Errorf("ebaymatch: %q is not a kind; want %q or %q", kind, KindListing, KindProduct)
		}
	}
	var kinds []string
	for _, kind := range []string{KindListing, KindProduct} {
		if slices.Contains(asked, kind) {
			kinds = append(kinds, kind)
		}
	}
	return kinds, nil
}

// runner is one run's state.
type runner struct {
	db                      *sql.DB
	stored, version, family string // the game's stored name, matcher version and its family
	datastoreDate           time.Time
	kindOpts                matchrun.Options
	logf                    func(format string, args ...any)
	result                  Result
}

// listings matches the pending listings and, unless a dry run, prunes the
// verdicts of listings no longer stored.
func (r *runner) listings(ctx context.Context, m slabtitle.Matcher) error {
	return matchrun.RunKind(ctx, r.db, listingKind(m.Match), r.stored, r.version, r.datastoreDate, r.kindOpts,
		&r.result.Listings)
}

// products matches the pending products with a record, then, where the run
// matched the listings (listed) and is not a dry run, works out those without
// one, and, unless a dry run, prunes the verdicts of products no live listing names.
func (r *runner) products(ctx context.Context, pm slabtitle.ProductMatcher, listed bool) error {
	kind := productKind(pm.Match)
	if !listed {
		// The prune follows the products with a record instead.
		prune := fromListingsKind()
		kind.Prune, kind.PruneOf = prune.Prune, prune.PruneOf
	}
	before := r.result.Products.Read
	err := matchrun.RunKind(ctx, r.db, kind, r.stored, r.version, r.datastoreDate, r.kindOpts, &r.result.Products)
	r.result.ProductsFromRecord += r.result.Products.Read - before
	if err != nil {
		return err
	}
	if !listed {
		r.logf("%s: products without a record left as they are: this run matched no listings", r.stored)
		return nil
	}
	if r.kindOpts.DryRun {
		r.logf("%s: products without a record not counted: a dry run saved no listing verdicts", r.stored)
		return nil
	}
	if ctx.Err() != nil {
		return fmt.Errorf("interrupted before reading the products without a record: %w", ctx.Err())
	}
	store, err := r.readProductGroups(ctx)
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("interrupted before reading the products without a record: %w", ctx.Err())
	}
	if err != nil {
		return fmt.Errorf("reading the products without a record: %w", err)
	}
	before = r.result.Products.Read
	err = matchrun.RunStore(ctx, store, fromListingsKind(), r.stored, r.version, r.kindOpts, &r.result.Products)
	r.result.ProductsFromListings += r.result.Products.Read - before
	return err
}

// readProductGroups runs productGroupsQuery, one unpaged read of every
// product of the game without a record that has a live listing, and answers a
// store holding each product's key and verdict in memory, in the read's
// (epid) order, with the read's clock. The rows are read whole and the
// statement closed before anything is saved, so that a run needs one
// connection at a time. A group of NULLs (live listings with no fresh matched
// verdict) is no group: neither agreement nor dissent. It logs how many rows
// and products it read and how long it took.
func (r *runner) readProductGroups(ctx context.Context) (*groupsStore, error) {
	started := time.Now()
	found, err := r.db.QueryContext(ctx, productGroupsQuery, r.stored, r.version, r.datastoreDate)
	if err != nil {
		return nil, err
	}
	defer found.Close()
	var (
		keys     []matchrun.Key
		verdicts []slabtitle.Verdict
		readAt   time.Time
		epid     string
		groups   []listingGroup
		rows     int
	)
	finish := func() {
		keys = append(keys, matchrun.Key{Source: source, ID: epid})
		verdicts = append(verdicts, fromListings(groups))
	}
	for found.Next() {
		var (
			id               string
			product          sql.NullInt64
			printing, cardID sql.NullString
			listings, titles int
			at               time.Time
		)
		err := found.Scan(&id, &product, &printing, &cardID, &listings, &titles, &at)
		if err != nil {
			return nil, err
		}
		if rows > 0 && id != epid {
			finish()
			groups = nil
		}
		epid, readAt = id, at
		rows++
		if product.Valid {
			groups = append(groups, listingGroup{ProductID: product.Int64, Printing: printing.String,
				CardID: cardID.String, Listings: listings, Titles: titles})
		}
	}
	err = found.Err()
	if err != nil {
		return nil, err
	}
	if rows > 0 {
		finish()
	}
	r.logf("%s: read %d rows of listing groups for %d products without a record in %s", r.stored, rows, len(keys),
		time.Since(started).Round(time.Millisecond))
	return newGroupsStore(r.db, keys, verdicts, readAt, r.stored, r.version, r.family, r.datastoreDate), nil
}

// groupsStore is the matchrun.Store of the products without a record: it
// pages the verdicts the groups read worked out, saves them through the
// shared save and prunes the verdicts of products no live listing names.
type groupsStore struct {
	db                      *sql.DB
	items                   []groupedProduct
	index                   map[matchrun.Key]int // each item's position in items
	readAt                  time.Time            // the groups read's clock
	stored, version, family string
	datastoreDate           time.Time
}

// newGroupsStore holds the keys and verdicts given, in their order.
func newGroupsStore(db *sql.DB, keys []matchrun.Key, verdicts []slabtitle.Verdict, readAt time.Time,
	stored, version, family string, datastoreDate time.Time) *groupsStore {
	store := &groupsStore{db: db, items: make([]groupedProduct, len(keys)), index: make(map[matchrun.Key]int, len(keys)),
		readAt: readAt, stored: stored, version: version, family: family, datastoreDate: datastoreDate}
	for i, key := range keys {
		store.items[i] = groupedProduct{Key: key, Verdict: verdicts[i]}
		store.index[key] = i
	}
	return store
}

// Pending answers the items after the key given, in the read's order (the
// database's collation, which Go's string order need not follow), at most
// limit; the zero key is the start. after is always a key of a page it gave.
func (s *groupsStore) Pending(_ context.Context, after matchrun.Key, limit int) ([]groupedProduct, time.Time, error) {
	start := 0
	if after != (matchrun.Key{}) {
		start = s.index[after] + 1
	}
	page := s.items[start:min(start+limit, len(s.items))]
	if len(page) == 0 {
		return nil, time.Time{}, nil
	}
	return page, s.readAt, nil
}

// Save writes a page's verdicts through the shared save, matched_at the
// groups read's clock.
func (s *groupsStore) Save(ctx context.Context, rows []groupedProduct, verdicts []slabtitle.Verdict,
	readAt time.Time) (int, error) {
	keys := make([]matchrun.Key, len(rows))
	for i, row := range rows {
		keys[i] = row.Key
	}
	return matchrun.SaveBatch(ctx, s.db, saveQuery, KindProduct, keys, verdicts, s.version, s.datastoreDate, readAt)
}

// Prune removes the verdicts of products no live listing names.
func (s *groupsStore) Prune(ctx context.Context) (int64, error) {
	done, err := s.db.ExecContext(ctx, pruneProductsQuery, matchrun.PruneArgs(s.stored, s.family)...)
	if err != nil {
		return 0, err
	}
	return done.RowsAffected()
}
