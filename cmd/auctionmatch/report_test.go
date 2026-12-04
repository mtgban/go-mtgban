package main

import (
	"strings"
	"testing"
)

func TestTheReportCountsEachKindApart(t *testing.T) {
	saleBranch := `
  SELECT 'sale' AS kind, s.source, coalesce(m.status, 'not matched yet') AS status, coalesce(m.reason, '') AS reason
  FROM auctionsalemodel s
  LEFT JOIN auctionmatchmodel m ON m.kind = 'sale' AND m.source = s.source AND m.item_id = s.sale_id
  WHERE $2 AND s.game = $1 AND s.removed_at IS NULL
`
	// A lot is counted while it is live, as the pending query reads it; the
	// verdicts of the others are removed after each lot pass.
	lotBranch := `
  SELECT 'lot' AS kind, l.source, coalesce(m.status, 'not matched yet'), coalesce(m.reason, '')
  FROM auctionlotmodel l
  LEFT JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id
  WHERE $3 AND l.game = $1 AND l.status = 'live' AND l.ends_at > now()
`
	for _, want := range []string{saleBranch, "  UNION ALL\n", lotBranch, "GROUP BY 1, 2, 3, 4"} {
		if !strings.Contains(reportCountsQuery, want) {
			t.Errorf("reportCountsQuery lacks %q", want)
		}
	}
	for _, want := range []string{
		"SELECT kind, title, count(*) FROM (",
		"SELECT 'sale' AS kind, s.title",
		"WHERE $2 AND s.game = $1 AND s.removed_at IS NULL\n" +
			"    AND (m.status IN ('unmatched', 'ambiguous') OR m.reason = 'no_set_overlap')",
		"SELECT 'lot' AS kind, l.title",
		"JOIN auctionmatchmodel m ON m.kind = 'lot' AND m.source = l.source AND m.item_id = l.lot_id",
		"WHERE $3 AND l.game = $1 AND l.status = 'live' AND l.ends_at > now()\n" +
			"    AND (m.status IN ('unmatched', 'ambiguous') OR m.reason = 'no_set_overlap')",
		"GROUP BY 1, 2",
		"LIMIT $4",
	} {
		if !strings.Contains(reportTitlesQuery, want) {
			t.Errorf("reportTitlesQuery lacks %q", want)
		}
	}
}

func TestReportArgsFilterByKind(t *testing.T) {
	for _, tt := range []struct {
		kinds      []string
		sale, lots bool
	}{
		{[]string{"sale", "lot"}, true, true},
		{[]string{"sale"}, true, false},
		{[]string{"lot"}, false, true},
	} {
		sales, lots := reportKinds(tt.kinds)
		if sales != tt.sale || lots != tt.lots {
			t.Errorf("reportKinds(%v) = %v %v, want %v %v", tt.kinds, sales, lots, tt.sale, tt.lots)
		}
	}
}
