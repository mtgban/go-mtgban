package ebaymatch

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/matchrun"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// The patterns the statements split a stored matcher version with, as
// auctionmatch's do.
const (
	familyPattern = `^(.*)-[0-9]+$`
	countPattern  = `-([0-9]+)$`
)

// versionClause is the version-order clause of a pending statement whose
// row last changed at the column given.
func versionClause(changedAt string) []string {
	return []string{
		"$4 OR m.item_id IS NULL",
		"substring(m.matcher_version from '" + familyPattern + "') IS DISTINCT FROM $5",
		"substring(m.matcher_version from '" + countPattern + "')::numeric < $8",
		"(substring(m.matcher_version from '" + countPattern + "')::numeric = $8",
		"AND (m.datastore_date < $7 OR (m.datastore_date <= $7::date + 1 AND m.matched_at < " + changedAt + "))))",
	}
}

func mustContain(t *testing.T, name, query string, wants []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(query, want) {
			t.Errorf("%s lacks %q:%s", name, want, query)
		}
	}
}

func TestListingPendingReadsLiveListingsOfTheGame(t *testing.T) {
	mustContain(t, "pendingListingsQuery", pendingListingsQuery, append([]string{
		"SELECT 'ebay', l.item_id, l.title, '', 0, '', 0, statement_timestamp() - interval '5 minutes'\n",
		"FROM ebaylistingmodel l",
		"LEFT JOIN ebaymatchmodel m ON m.kind = 'listing' AND m.item_id = l.item_id",
		"WHERE l.game = $1",
		"AND l.status = 'live'",
		"AND $2::text IS NOT NULL AND l.item_id > $3",
		"ORDER BY l.item_id\nLIMIT $6",
	}, versionClause("l.title_changed_at")...))
	if strings.Contains(pendingListingsQuery, "m.status") || strings.Contains(pendingListingsQuery, "m.source") {
		t.Error("the listing read leaves matched rows or names a source column ebaymatchmodel lacks")
	}
}

// A listing is read again when its title (or epid) changed, never because it
// was seen again or its price moved.
func TestListingPendingUsesTitleChangedAt(t *testing.T) {
	if !strings.Contains(pendingListingsQuery, "m.matched_at < l.title_changed_at") {
		t.Error("the listing read does not compare matched_at with title_changed_at")
	}
	for _, unwanted := range []string{"last_seen_at", "price", "updated_at", "first_seen_at"} {
		if strings.Contains(pendingListingsQuery, unwanted) {
			t.Errorf("the listing read names %s", unwanted)
		}
	}
}

// A crawl's upsert sets title_changed_at to its statement's start and commits
// later: a read starting in between sees the old title. Every read's clock,
// which its verdicts are stamped with, is set five minutes back, longer than
// any crawl statement runs, so that such a verdict is never newer than the
// change it missed.
func TestEveryReadClockIsFiveMinutesBack(t *testing.T) {
	for name, query := range map[string]string{
		"pendingListingsQuery": pendingListingsQuery, "pendingProductsQuery": pendingProductsQuery,
		"productGroupsQuery": productGroupsQuery,
	} {
		got := strings.Count(query, "statement_timestamp() - interval '5 minutes'\nFROM")
		if got != 1 {
			t.Errorf("%s selects the clock five minutes back %d times, want once as its last column", name, got)
		}
		if strings.Count(query, "statement_timestamp()") != 1 || strings.Contains(query, "now()") {
			t.Errorf("%s reads another clock", name)
		}
	}
}

func TestSaveWritesNoSourceColumnAndConflictsOnKindAndItem(t *testing.T) {
	want := `
INSERT INTO ebaymatchmodel AS m (
  kind, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
  method, reason, score, candidates, matcher_version, datastore_date, matched_at
)
SELECT v.kind, v.item_id, v.status, v.tcgplayer_product_id, v.printing, v.card_id,
       v.grader, v.grade, v.grade_label,
       v.method, v.reason, v.score, v.candidates, $15::text, $16::date, $17::timestamptz
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[], $5::bigint[], $6::text[], $7::text[], $8::text[],
            $9::numeric[], $10::text[], $11::text[], $12::text[], $13::float8[], $14::jsonb[])
  AS v(kind, source, item_id, status, tcgplayer_product_id, printing, card_id, grader, grade, grade_label,
       method, reason, score, candidates)
ON CONFLICT (kind, item_id) DO UPDATE SET
  status = EXCLUDED.status,
  tcgplayer_product_id = EXCLUDED.tcgplayer_product_id,
  printing = EXCLUDED.printing,
  card_id = EXCLUDED.card_id,
  grader = EXCLUDED.grader,
  grade = EXCLUDED.grade,
  grade_label = EXCLUDED.grade_label,
  method = EXCLUDED.method,
  reason = EXCLUDED.reason,
  score = EXCLUDED.score,
  candidates = EXCLUDED.candidates,
  matcher_version = EXCLUDED.matcher_version,
  datastore_date = EXCLUDED.datastore_date,
  matched_at = EXCLUDED.matched_at
WHERE substring(m.matcher_version from '^(.*)-[0-9]+$') IS DISTINCT FROM $18
   OR substring(m.matcher_version from '-([0-9]+)$')::numeric < $19
   OR (substring(m.matcher_version from '-([0-9]+)$')::numeric = $19 AND m.datastore_date <= $16::date + 1)`
	if saveQuery != want {
		t.Errorf("saveQuery =\n%s\nwant\n%s", saveQuery, want)
	}
	if strings.Contains(saveQuery, "v.source") || strings.Contains(saveQuery, "auctionmatchmodel") {
		t.Error("the save writes a source column or another table")
	}
	// The save takes matchrun.SaveArgs's 19 arguments, the source array among them.
	args, err := matchrun.SaveArgs(KindListing, []matchrun.Key{{Source: "ebay", ID: "v1|1|0"}},
		[]slabtitle.Verdict{{Status: slabtitle.Matched, ProductID: 1}}, "ebay-pokemon-1", datastoreDay, listingReadTime)
	if err != nil {
		t.Fatal(err)
	}
	got := placeholders(saveQuery)
	if !slices.Equal(got, numbered(len(args))) {
		t.Errorf("the save references %v, want $1 to $%d", got, len(args))
	}
}

func TestListingPruneKeepsAGoneListingsVerdict(t *testing.T) {
	want := `
DELETE FROM ebaymatchmodel m
WHERE $1::text IS NOT NULL
  AND m.kind = 'listing'
  AND m.matcher_version ~ $2
  AND NOT EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.item_id = m.item_id)`
	if pruneListingsQuery != want {
		t.Errorf("pruneListingsQuery =\n%s\nwant\n%s", pruneListingsQuery, want)
	}
	// A gone listing still has its row: the prune tests that the row
	// exists, never its status.
	if strings.Contains(pruneListingsQuery, "status") || strings.Contains(pruneListingsQuery, "'product'") {
		t.Error("the listing prune reads a status or reaches product verdicts")
	}
}

func TestProductPendingNeedsARecordAndALiveListing(t *testing.T) {
	mustContain(t, "pendingProductsQuery", pendingProductsQuery, append([]string{
		"SELECT p.epid, coalesce(p.title, ''), coalesce(p.card_number, ''), coalesce(p.set_name, ''),\n" +
			"  coalesce(p.card_name, ''), coalesce(p.finish, ''), coalesce(p.language, ''),\n" +
			"  statement_timestamp() - interval '5 minutes'\n",
		"FROM ebayproductmodel p",
		"LEFT JOIN ebaymatchmodel m ON m.kind = 'product' AND m.item_id = p.epid",
		"WHERE p.game = $1",
		"AND p.card_number IS NOT NULL",
		"AND EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.epid = p.epid AND l.status = 'live')",
		"AND $2::text IS NOT NULL AND p.epid > $3",
		"ORDER BY p.epid\nLIMIT $6",
	}, versionClause("p.record_changed_at")...))
	if strings.Contains(pendingProductsQuery, "'listing'") {
		t.Error("the product read reads listing verdicts")
	}
}

// The products without a record are read whole each run, from the fresh
// matched verdicts of their live listings (made since the title last changed,
// by this run's matcher version, on this run's datastore or a newer), one row
// per product and agreeing group, and one row of NULLs for a product none of
// whose live listings is matched. Their own verdicts are not read: they are
// worked out every run.
func TestProductGroupsReadFreshListingVerdictsOfProductsWithoutARecord(t *testing.T) {
	want := `
SELECT p.epid, m.tcgplayer_product_id, m.printing, min(m.card_id), count(*), count(DISTINCT l.title),
  statement_timestamp() - interval '5 minutes'
FROM ebayproductmodel p
JOIN ebaylistingmodel l ON l.epid = p.epid AND l.status = 'live'
LEFT JOIN ebaymatchmodel m ON m.kind = 'listing' AND m.item_id = l.item_id
  AND m.status = 'matched' AND m.matched_at >= l.title_changed_at
  AND m.matcher_version = $2::text AND m.datastore_date >= $3::date
WHERE p.game = $1
  AND p.card_number IS NULL
GROUP BY p.epid, m.tcgplayer_product_id, m.printing
ORDER BY p.epid, m.tcgplayer_product_id, m.printing`
	if productGroupsQuery != want {
		t.Errorf("productGroupsQuery =\n%s\nwant\n%s", productGroupsQuery, want)
	}
	if strings.Contains(productGroupsQuery, "'product'") || strings.Contains(productGroupsQuery, "LIMIT") {
		t.Error("the groups read reads product verdicts or pages")
	}
}

func TestProductPruneIsScopedToTheGamesVersions(t *testing.T) {
	want := `
DELETE FROM ebaymatchmodel m
WHERE $1::text IS NOT NULL
  AND m.kind = 'product'
  AND m.matcher_version ~ $2
  AND NOT EXISTS (SELECT 1 FROM ebaylistingmodel l WHERE l.epid = m.item_id AND l.status = 'live')`
	if pruneProductsQuery != want {
		t.Errorf("pruneProductsQuery =\n%s\nwant\n%s", pruneProductsQuery, want)
	}
	family, _, err := slabtitle.SplitVersion(slabtitle.MarketplaceVersion(matcher.GamePokemon))
	if err != nil {
		t.Fatal(err)
	}
	args := matchrun.PruneArgs("Pokemon", family)
	pattern := regexp.MustCompile(args[1].(string))
	for version, want := range map[string]bool{
		"ebay-pokemon-1": true, "ebay-pokemon-12": true, "pokemon-1": false, "ebay-pokemon-jp-1": false,
		"ebay-onepiece-1": false, "ebay-pokemon-": false, "xebay-pokemon-1": false, "ebay-pokemon-1x": false,
	} {
		if pattern.MatchString(version) != want {
			t.Errorf("pattern %s takes %q: %v, want %v", pattern, version, !want, want)
		}
	}
}

// The pages start from the key itself, not from a row comparison whose first
// element is the constant source: that one PostgreSQL cannot start from the
// primary key, and every page would scan the game's live rows again.
func TestPagesStartFromThePrimaryKey(t *testing.T) {
	for name, query := range map[string]string{
		"pendingListingsQuery": pendingListingsQuery, "pendingProductsQuery": pendingProductsQuery,
	} {
		if strings.Contains(query, "('ebay',") || strings.Contains(query, "($2, $3)") {
			t.Errorf("%s pages by a row comparison with the source", name)
		}
	}
}

// PostgreSQL cannot type a parameter no statement names, so each statement
// names every argument it is given, and no other.
func TestEveryStatementNamesEachOfItsArguments(t *testing.T) {
	for name, tt := range map[string]struct {
		query string
		args  int
	}{
		"pendingListingsQuery": {pendingListingsQuery, 8},
		"pendingProductsQuery": {pendingProductsQuery, 8},
		"pruneListingsQuery":   {pruneListingsQuery, len(matchrun.PruneArgs("Pokemon", "ebay-pokemon"))},
		"pruneProductsQuery":   {pruneProductsQuery, len(matchrun.PruneArgs("Pokemon", "ebay-pokemon"))},
		"productGroupsQuery":   {productGroupsQuery, 3},
	} {
		got := placeholders(tt.query)
		if !slices.Equal(got, numbered(tt.args)) {
			t.Errorf("%s names %v, want $1 to $%d", name, got, tt.args)
		}
	}
}

// placeholders answers the distinct $n a statement names, in order.
func placeholders(query string) []string {
	found := regexp.MustCompile(`\$[0-9]+`).FindAllString(query, -1)
	number := func(placeholder string) int {
		n, err := strconv.Atoi(placeholder[1:])
		if err != nil {
			panic(err)
		}
		return n
	}
	slices.SortFunc(found, func(a, b string) int { return number(a) - number(b) })
	return slices.Compact(found)
}

// numbered answers $1 to $n.
func numbered(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("$%d", i+1)
	}
	return out
}

// Each kind reads with its own statement (the products without a record
// from memory, after one read), saves with the shared one and is keyed by
// source ebay and its id. The listings prune after their pass, and the
// products after the products without a record, each prune worded as what it
// removes.
func TestTheKindsNameTheirStatementsAndKeys(t *testing.T) {
	kind := listingKind(listingMatcher{}.Match)
	if kind.Name != KindListing || kind.Pending != pendingListingsQuery || kind.Save != saveQuery ||
		kind.Prune != pruneListingsQuery || kind.PruneOf != "listings no longer stored" {
		t.Errorf("listing kind %s: wrong statements", kind.Name)
	}
	row := slabtitle.Row{Kind: KindListing, Source: "ebay", ID: "v1|7|0"}
	if kind.Key(row) != (matchrun.Key{Source: "ebay", ID: "v1|7|0"}) {
		t.Errorf("key %+v", kind.Key(row))
	}
	products := productKind(recordMatcher{}.Match)
	if products.Name != KindProduct || products.Pending != pendingProductsQuery || products.Save != saveQuery ||
		products.Prune != "" {
		t.Errorf("product kind %s: wrong statements", products.Name)
	}
	if products.Key(slabtitle.ProductRow{ID: "100"}) != (matchrun.Key{Source: "ebay", ID: "100"}) {
		t.Errorf("product key %+v", products.Key(slabtitle.ProductRow{ID: "100"}))
	}
	grouped := fromListingsKind()
	if grouped.Name != KindProduct || grouped.Pending != "" || grouped.Save != saveQuery ||
		grouped.Prune != pruneProductsQuery || grouped.PruneOf != "products no live listing names" {
		t.Errorf("products without a record %s: wrong statements", grouped.Name)
	}
	verdict := slabtitle.Verdict{Status: slabtitle.Matched, ProductID: 42}
	item := groupedProduct{Key: matchrun.Key{Source: "ebay", ID: "200"}, Verdict: verdict}
	if grouped.Key(item) != item.Key || grouped.Match(item).ProductID != 42 {
		t.Errorf("products without a record: key %+v, verdict %+v", grouped.Key(item), grouped.Match(item))
	}
}
