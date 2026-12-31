package slabtitle

import (
	"embed"
	"fmt"
	"testing"
)

//go:embed testdata/trailing_data.json
var trailingData embed.FS

// runCase is a row and the verdict its game's matcher answers (verdictLine),
// so a gate the run reads out of order shows here even where no golden row
// reaches it.
type runCase struct {
	source, title, grader string
	grade                 float64
	number                string
	year                  int
	want                  string
}

// verdictLine writes every field of a verdict on one line.
func verdictLine(v Verdict) string {
	return fmt.Sprintf("%s|%s|%d|%s|%s|%s|%g|%s|%s|%g|%v", v.Status, v.Reason, v.ProductID, v.Printing, v.CardID,
		v.Grader, v.Grade, v.GradeLabel, v.Method, v.Score, v.Candidates)
}

// expectRun checks each case's verdict line.
func expectRun(t *testing.T, m Matcher, cases []runCase) {
	t.Helper()
	for _, c := range cases {
		row := Row{Kind: "sale", Source: c.source, ID: "x", Title: c.title, Grader: c.grader, Grade: c.grade,
			Number: c.number, Year: c.year}
		got := verdictLine(m.Match(row))
		if got != c.want {
			t.Errorf("%q (%s %g %q %d %s):\n got %s\nwant %s", c.title, c.grader, c.grade, c.number, c.year, c.source,
				got, c.want)
		}
	}
}

const gundamBase = "2026 Gundam Card Game Steel Requiem Red Gundam"

// gundamRunCases exercise each of Gundam's gates in turn.
var gundamRunCases = []runCase{
	{"fanatics", gundamBase + " #GD03-039 CGC 10 GEM MINT", "CGC", 10, "GD03-039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10|gemMint|number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10 GEM MINT", "", 0, "", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10|gemMint|number_name_set|1|[]"},
	{"fanatics", gundamBase + " Booster Box #GD03-039 CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", "Gundam Card Game Lot of 3 Red Gundam #GD03-039 CGC 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 (3 Cards) CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 Aile Strike Gundam #GD03-072 CGC 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 #GD03039 CGC 10", "", 0, "", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #0 #GD03-039 CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #00 #GD03-039 CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 #000 CGC 10", "", 0, "GD03-039", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " Signed #GD03-039 CGC 10", "CGC", 10, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", gundamBase + " Error #GD03-039 CGC 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 12/50 CGC 10", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10 23/24", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", "2023/24 Gundam Card Game Steel Requiem Red Gundam #GD03-039 CGC 10", "", 0, "", 0,
		"ambiguous|year|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 /100 CGC 10", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", "2026 Gundam Card Game Japanese Steel Requiem Red Gundam #GD03-039 CGC 10", "CGC", 10, "", 0,
		"rejected|language|0|||CGC|10|||0|[]"},
	{"fanatics", "2026 Gundam Card Game Japanese Booster Box Red Gundam #GD03-039 CGC 10", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", gundamBase + " 赤 #GD03-039 CGC 10", "", 0, "", 0, "rejected|language|0|||CGC|10|||0|[]"},
	{"fanatics", "2026 Gundam Card Game Japanese Steel Requiem Red Gundam #GD03-039 CGC 10", "CGC", 9, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2026 Gundam Card Game Japanese Steel Requiem Red Gundam #GD03-039 CGC 9 (OC)", "", 0, "", 0,
		"rejected|language|0|||CGC|0|||0|[]"},
	{"fanatics", gundamBase + " Signed Japanese #GD03-039 CGC 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 PSA 10", "CGC", 10, "", 0, "rejected|grade_mismatch|0|||CGC|0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039", "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039", "PSA", 10, "", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 9 (OC)", "", 0, "", 0, "rejected|qualified_grade|0|||CGC|0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC AUTH", "", 0, "", 0, "rejected|no_grade|0|||CGC|0|||0|[]"},
	{"fanatics", gundamBase + " Altered #GD03-039 CGC 10", "", 0, "", 0, "rejected|variant|0|||CGC|10|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10", "CGC", 9, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 9.5", "CGC", 10, "", 0,
		"matched|grade_mismatch|670508|Holofoil|gd03-039_670508_holofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10", "", 0, "GD03-039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10", "", 0, "GD03-072", 0,
		"ambiguous|number_mismatch|0|||CGC|10|||0|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10", "", 0, "039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10", "", 0, "040", 0,
		"ambiguous|number_mismatch|0|||CGC|10|||0|[670508]"},
	{"fanatics", gundamBase + " CGC 10", "", 0, "GD03-039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03 CGC 10", "", 0, "GD03-039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD07-039 CGC 10", "", 0, "039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD07-040 CGC 10", "", 0, "GD03-039", 0,
		"ambiguous|number_mismatch|0|||CGC|10|||0|[670508]"},
	{"fanatics", gundamBase + " #039 CGC 10", "", 0, "", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #039 CGC 10", "", 0, "GD03-039", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10 GEM MINT Alt Art", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|10|gemMint|number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 PSA 10 Pop 2", "", 0, "", 0,
		"matched||670508|Holofoil|gd03-039_670508_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10 Japanese", "", 0, "", 0, "rejected|language|0|||CGC|10|||0|[]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10", "", 0, "", 2019,
		"ambiguous|year|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 12/50 CGC 10 Japanese", "CGC", 10, "", 0,
		"rejected|language|0|||CGC|10|||0|[]"},
	{"fanatics", "", "PSA", 10, "GD03-039", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "CGC", "", 0, "GD03-039", 0, "rejected|no_grade|0|||CGC|0|||0|[]"},
	{"fanatics", "Gundam Card Game", "PSA", 10, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "2024 Gundam Beta Alternate Art Guncannon #GD01-004", "PSA", 10, "GD01-004", 0,
		"matched||616631|Normal|gd01-004_616631|PSA|10||number_name_set|1|[]"},
	{"fanatics", "2025 Gundam Store Tournament Pack 02 Winner Shuji Ito #ST06-010", "PSA", 10, "ST06-010", 0,
		"matched||659392|Holofoil|st06-010_659392_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", "2026 Gundam Card Game Freedom Ascension Ex Resource #EXR010", "PSA", 10, "EXR010", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[707585]"},
	{"fanatics", "2025 Gundam Newtype Rising Uncommon+ Overflowing Affection #GD01-118", "BGS", 10, "GD01-118", 0,
		"matched||646003|Holofoil|gd01-118_646003_holofoil|BGS|10||number_name_set|1|[]"},
	{"fanatics", "2026 Gundam Card Game Steel Requiem R+ Improved Technique #GD03-109 PSA 10 GEM MINT",
		"PSA", 10, "109", 0, "matched||675701|Holofoil|gd03-109_675701_holofoil|PSA|10|gemMint|number_name_set|1|[]"},
}

const riftboundBase = "2025 Riftbound League Of Legends LoL Origins Yasuo"

const riftboundVayne = "2026 Riftbound League Of Legends Spiritforged Signature Overnumber Vayne"

// riftboundRunCases exercise each of Riftbound's gates in turn.
var riftboundRunCases = []runCase{
	{"fanatics", riftboundBase + " #259 CGC 9 MINT", "CGC", 9, "259", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9 MINT", "", 0, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " Booster Box #259 CGC 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " Playmat #259 CGC 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 (3) CGC 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 Complete Set CGC 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 Leona #261 CGC 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 #0259 CGC 9", "", 0, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||CGC|9||number_name_set|1|[653057]"},
	{"fanatics", riftboundBase + " Sample #259 CGC 9", "CGC", 9, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " Trial Deck #259 CGC 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 12/50 CGC 9", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|9||number_name_set|1|[653057]"},
	{"fanatics", riftboundBase + " #259/298 CGC 9", "", 0, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259/24 CGC 9", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|9||number_name_set|1|[653057]"},
	{"fanatics", riftboundBase + " #259 /100 CGC 9", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|9||number_name_set|1|[653057]"},
	{"fanatics", riftboundBase + " #259 CGC 9 23/24", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|9||number_name_set|1|[653057]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Japanese Yasuo #259 CGC 9", "CGC", 9, "", 0,
		"rejected|language|0|||CGC|9|||0|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Japanese Booster Box Yasuo #259 CGC 9", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Japanese Sample Yasuo #259 CGC 9", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Japanese Yasuo #259 CGC 9 (OC)", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Japanese Yasuo #259 CGC 9", "", 0, "260", 0,
		"rejected|language|0|||CGC|9|||0|[]"},
	{"fanatics", riftboundBase + " #259 PSA 9", "CGC", 9, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259", "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259", "PSA", 10, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9 (OC)", "", 0, "", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 CGC AUTH", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " Altered #259 CGC 9", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9", "CGC", 8, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9", "", 0, "259", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9", "", 0, "260", 0, "ambiguous|number_mismatch|0|||CGC|9|||0|[653057]"},
	{"fanatics", riftboundBase + " CGC 9", "", 0, "259", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #999 CGC 9", "", 0, "259", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #OGN-259 CGC 9", "", 0, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #OGN-259 CGC 9", "", 0, "259", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #SFD-259 CGC 9", "", 0, "OGN-259", 0, "ambiguous|number_mismatch|0|||CGC|9|||0|[]"},
	{"fanatics", riftboundBase + " #SFD-259 CGC 9", "", 0, "", 0, "ambiguous|number_mismatch|0|||CGC|9|||0|[653057]"},
	{"fanatics", riftboundBase + " #259 CGC 9", "", 0, "OGN-259", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9", "", 0, "SFD-259", 0,
		"ambiguous|number_mismatch|0|||CGC|9|||0|[653057]"},
	{"fanatics", riftboundBase + " #259 CGC 9 MINT Foil", "", 0, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9 MINT Japanese", "", 0, "", 0, "rejected|language|0|||CGC|9|||0|[]"},
	{"fanatics", riftboundVayne + " #223* PSA 10 GEM MINT", "PSA", 10, "223*", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10|gemMint|number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " #223 PSA 10", "", 0, "223*", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"alt", riftboundVayne + " #223 PSA 10", "", 0, "223*", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", "2026 Riftbound League Of Legends Spiritforged Overnumber Vayne #223 PSA 10", "", 0, "223*", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"alt", "2026 Riftbound League Of Legends Spiritforged Overnumber Vayne #223 PSA 10", "", 0, "223*", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[664937 664938]"},
	{"fanatics", riftboundVayne + " #223* PSA 10", "", 0, "223", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " #223 * PSA 10", "", 0, "", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " #223★ PSA 10", "", 0, "", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " #223 (*) PSA 10", "", 0, "", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " * #223 PSA 10", "", 0, "", 0, "ambiguous|variant|0|||PSA|10|||0|[]"},
	{"fanatics", riftboundVayne + " #223 © PSA 10", "", 0, "", 0, "ambiguous|variant|0|||PSA|10|||0|[]"},
	{"fanatics", riftboundVayne + " #223 PSA 10", "", 0, "223©", 0, "ambiguous|variant|0|||PSA|10|||0|[]"},
	{"fanatics", riftboundVayne + " #223 PSA 10", "", 0, "*223", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " #SFD-223* PSA 10", "", 0, "", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", riftboundVayne + " PSA 10", "", 0, "SFD-223*/221", 0,
		"matched||664938|Foil|sfd-223-star-221_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", "", "PSA", 10, "259", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "CGC", "", 0, "259", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", "2026 Riftbound LoL Tournament Promo Spiritforged Nexus Night Fury Rune #R01b CGC 10",
		"", 0, "R01b", 0, "ambiguous|unexplained_words|0|||CGC|10||number_name_set|1|[680274]"},
	{"fanatics", "2026 Riftbound LoL Tournament Promo Spiritforged Fury Rune #R01b CGC 10",
		"", 0, "R01b", 0, "matched||680274|Foil|sfd-680274_foil|CGC|10||number_name_set|1|[]"},
	{"alt", "2026 Riftbound League of Legends T1 Worlds Champion Player Bundle Ambessa the Wolf #001",
		"BGS", 10, "001", 0, "matched||716010|Foil|t12025-716010_foil|BGS|10||number_name_set|1|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Release Event Prize Pack Lee Sin Ascetic PSA 9",
		"PSA", 9, "078", 0, "ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[652856 662884]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Promo Lee Sin Ascetic PSA 9",
		"PSA", 9, "078", 0, "matched||662884|Foil|opp-662884_foil|PSA|9||number_name_set|1|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Alt Art Lee Sin #078a PSA 10 GEM MINT",
		"PSA", 10, "078a", 0, "matched||652857|Foil|ogn-078a-298_foil|PSA|10|gemMint|number_name_set|1|[]"},
	{"fanatics", "2024 Riftbound League Of Legends LoL Promo Trial Deck Sample Physical Rune #FND-135 CGC 10 GEM",
		"CGC", 10, "FND-135", 0, "rejected|non_set_product|0||||0|||0|[]"},
}

const (
	magicLotus   = "1993 Magic The Gathering MTG Unlimited Black Lotus"
	magicLiliana = "2019 Magic The Gathering War of the Spark Foil Liliana, Dreadhorde General"
	magicSignet  = "2023 MTG Commander Masters Foil Borderless Arcane Signet"
)

// magicRunCases exercise each of Magic's gates, and two at once where their
// order or keying decides.
var magicRunCases = []runCase{
	{"fanatics", magicLotus + " BGS 9 MINT", "BGS", 9, "", 0,
		"matched||8989|Normal|e6c9fe58-bc4f-529d-a387-77d61af87de4_n|BGS|9||name_set|1|[]"},
	{"fanatics", magicLotus + " #232 BGS 9 MINT", "", 0, "", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #999 BGS 9 MINT", "", 0, "", 0, "unmatched|no_card|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 BGS 9", "", 0, "232", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 BGS 9", "", 0, "233", 0, "ambiguous|number_mismatch|0|||BGS|9|||0|[8989]"},
	{"fanatics", magicLotus + " BGS 9", "", 0, "232", 0,
		"matched||8989|Normal|e6c9fe58-bc4f-529d-a387-77d61af87de4_n|BGS|9||name_set|1|[]"},
	{"fanatics", magicLotus + " #999 BGS 9", "", 0, "232", 0,
		"matched||8989|Normal|e6c9fe58-bc4f-529d-a387-77d61af87de4_n|BGS|9||name_set|1|[]"},
	{"fanatics", magicLotus + " #232 #0232 BGS 9", "", 0, "", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 #0 BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " #0 #00 BGS 9", "", 0, "", 0, "unmatched|no_card|0|||BGS|9|||0|[]"},
	{"fanatics", "1993 Magic The Gathering MTG Beta #233 Black Lotus #8 Mox Pearl BGS 9", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Booster Box BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Japanese Booster Box BGS 9", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Test Print BGS 9", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Print BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Signed Lot of 2 BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Signed (3 Cards) BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Signed #232 #233 BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Japanese Signed BGS 9", "BGS", 9, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", magicLotus + " BGS 9 Altered", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Japanese BGS 9 Altered", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", magicLotus + " BGS 9 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " #232 BGS 9 Pop #3", "", 0, "", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 BGS 9 MINT #233", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " BGS 9 MINT 232", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " 232 BGS 9", "", 0, "", 0, "ambiguous|unexplained_words|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " #232/302 BGS 9", "", 0, "", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232/500 BGS 9", "", 0, "", 0, "ambiguous|variant|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " (#122/500) BGS 9", "", 0, "", 0, "ambiguous|variant|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " /500 BGS 9", "", 0, "", 0, "ambiguous|variant|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " BGS 9 23/24", "", 0, "", 0, "ambiguous|variant|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", "1993/94 Magic The Gathering MTG Unlimited Black Lotus BGS 9", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||BGS|9||name_set|1|[8989]"},
	{"goldin", "2024 Magic The Gathering Ravnica Remastered Retro Frame-Foil-Serialized #319 Spark Double " +
		"(#122/500) – PSA MINT 9",
		"", 0, "", 0,
		"ambiguous|variant|0|||PSA|9||name_set|1|[531360]"},
	{"goldin", "2023 Magic The Gathering Commander Masters #653/1067 Jeweled Lotus PSA 10", "", 0, "", 0,
		"unmatched|no_card|0|||PSA|10|||0|[]"},
	{"goldin", "2023 Magic The Gathering Commander Masters Jeweled Lotus #653/1067 Serialized PSA 10", "", 0, "653", 0,
		"unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", magicLiliana + " #97★ PSA 9", "", 0, "", 0,
		"matched||189007|Foil|09683aa4-d39d-518d-8e22-d13c129f3ecc_f|PSA|9||name_set|1|[]"},
	{"fanatics", magicLiliana + " #97 PSA 9", "", 0, "97★", 0,
		"matched||187117|Foil|8f8ae2ff-0bcc-575d-bb3e-4f26b0bc7b62_f|PSA|9||name_set|1|[]"},
	{"fanatics", magicLiliana + " #97★ PSA 9", "", 0, "97", 0,
		"matched||189007|Foil|09683aa4-d39d-518d-8e22-d13c129f3ecc_f|PSA|9||name_set|1|[]"},
	{"fanatics", magicLiliana + " PSA 9", "", 0, "97★", 0,
		"matched||189007|Foil|09683aa4-d39d-518d-8e22-d13c129f3ecc_f|PSA|9||name_set|1|[]"},
	{"fanatics", "2019 Magic The Gathering War of the Spark Japanese Alternate Art #97 " +
		"Liliana, Dreadhorde General - PSA MINT 9",
		"", 0, "", 0,
		"ambiguous|printing|0|||PSA|9||name_set|1|[189007]"},
	{"fanatics", "2019 Magic The Gathering War of the Spark Japanese Alternate Art #97 " +
		"Liliana, Dreadhorde General - PSA MINT 9",
		"", 0, "97★", 0,
		"ambiguous|printing|0|||PSA|9||name_set|1|[189007]"},
	{"fanatics", "2021 Magic The Gathering MTG Strixhaven Mystical Archive Japanese Foil #85 Time Warp CGC 10",
		"", 0, "", 0, "matched||235153|Foil|1701ae3a-110d-5281-946a-cae994a333d0_f|CGC|10||name_set|1|[]"},
	{"fanatics", "2026 MTG Japanese Strixhaven Mystical Archive Glimpse Of Nature #118 CGC 10 GEM MINT",
		"CGC", 10, "0118", 0,
		"matched||688856|Normal|f8b4b7ae-e452-55c9-bf92-135b54265477_n|CGC|10|gemMint|name_set|1|[]"},
	{"fanatics", "2026 MTG Japanese Strixhaven Mystical Archive Glimpse Of Nature #118 CGC 10 GEM MINT",
		"CGC", 10, "0119", 0, "ambiguous|number_mismatch|0|||CGC|10|gemMint||0|[688856]"},
	{"fanatics", "2012 Magic The Gathering Return to Ravnica Foil Fencing Ace PSA 10", "", 0, "", 0,
		"matched||66381|Foil|6125dc0e-1b9d-50a4-8658-5412e45358b1_f|PSA|10||name_set|1|[]"},
	{"fanatics", "2012 Magic The Gathering Return to Ravnica Foil Fencing Ace", "PSA", 10, "", 0,
		"matched||66381|Foil|6125dc0e-1b9d-50a4-8658-5412e45358b1_f|PSA|10||name_set|1|[]"},
	{"fanatics", "2012 Magic The Gathering Return to Ravnica Foil Fencing Ace ACE 10", "", 0, "", 0,
		"matched||66381|Foil|6125dc0e-1b9d-50a4-8658-5412e45358b1_f|ACE|10||name_set|1|[]"},
	{"fanatics", magicLotus + " PSA 9", "BGS", 9, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", magicLotus, "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", magicLotus + " BGS 9 (OC)", "", 0, "", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", magicLotus + " BGS AUTH", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"goldin", "1993 Magic: The Gathering Unlimited Black Lotus Signed by Christopher Rush - PSA VG 3", "", 0, "", 0,
		"rejected|variant|0||||0|||0|[]"},
	{"goldin", "1998 Magic The Gathering Unglued #70 Blacker Lotus - PSA MT 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||name_set|1|[830]"},
	{"goldin", "2022 Magic The Gathering 30th Anniversary #228 Black Lotus - BGS MINT 9", "", 0, "", 0,
		"matched||449115|Normal|d710e0f5-4d66-594e-9317-a61a1673262b_n|BGS|9||name_set|1|[]"},
	{"goldin", "2022 Magic The Gathering 30th Anniversary Foil #228 Black Lotus - BGS MINT 9", "", 0, "525", 0,
		"ambiguous|printing|0|||BGS|9||name_set|1|[449115 449429]"},
	{"fanatics", "", "PSA", 10, "232", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", magicLotus + " Foil Japan Showcase BGS 9", "", 0, "", 0,
		"ambiguous|variant|0|||BGS|9||name_set|1|[8989]"},
	{"fanatics", magicLotus + " Japanese BGS 9", "", 0, "232", 0, "rejected|language|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 BGS 9 MINT 9.5", "", 0, "", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 BGS 9 Black Label", "", 0, "", 0,
		"rejected|no_set_overlap|0|||BGS|9|blackLabel||0|[]"},
	{"fanatics", "1993 Magic The Gathering MTG Alpha Dual Land Bayou BGS 8 NM-MT", "", 0, "", 1993,
		"matched||91367|Normal|02748612-1f51-5ead-ac83-ad4b99ab7e47_n|BGS|8||name_set|1|[]"},
	{"fanatics", magicLotus + " #232 BGS 9", "", 0, "#232/302", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " Pair BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " BGS 9 Topps", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", magicLotus + " Error #232 Lot of 3 BGS 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", "1993 Magic The Gathering MTG Beta Black Lotus BGS 9 MINT", "", 0, "233", 1993,
		"matched||8687|Normal|7415e72a-f2f7-53e5-bcec-0a8c61ff3a15_n|BGS|9||name_set|1|[]"},
	{"fanatics", magicLotus + " #232 Japanese BGS 9", "", 0, "233", 0, "rejected|language|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " #232 BGS 9 MINT 10", "", 0, "", 0, "rejected|no_set_overlap|0|||BGS|9|||0|[]"},
	{"fanatics", magicLotus + " Signed BGS 9 Japanese 1/1", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", magicSignet + " #653/1067 CGC 10", "", 0, "", 0,
		"matched||503407|Foil|306bac0e-10b2-5db3-9e4b-a36dea8336ac_f|CGC|10||name_set|1|[]"},
	{"fanatics", magicSignet + " #653/1067 CGC 10", "", 0, "0630", 0,
		"ambiguous|number_mismatch|0|||CGC|10|||0|[503407]"},
	{"fanatics", magicSignet + " #653/500 CGC 10", "", 0, "", 0,
		"matched||503407|Foil|306bac0e-10b2-5db3-9e4b-a36dea8336ac_f|CGC|10||name_set|1|[]"},
	{"fanatics", magicSignet + " (#12/1067) CGC 10", "", 0, "", 0, "unmatched|no_card|0|||CGC|10|||0|[]"},
	{"fanatics", magicSignet + " #0653 /1067 CGC 10", "", 0, "", 0,
		"ambiguous|variant|0|||CGC|10||name_set|1|[503407]"},
	{"fanatics", "2023 MTG Commander Masters Foil Bribery #0653 CGC 10", "", 0, "0077", 0,
		"matched||504562|Foil|c547b61c-d368-5a60-a6ce-59a7a3bb3367_f|CGC|10||name_set|1|[]"},
	{"fanatics", magicSignet + " #653★ CGC 10", "", 0, "", 0, "unmatched|no_card|0|||CGC|10|||0|[]"},
	{"fanatics", magicSignet + " CGC 10", "", 0, "653/1067", 0,
		"matched||503407|Foil|306bac0e-10b2-5db3-9e4b-a36dea8336ac_f|CGC|10||name_set|1|[]"},
	{"fanatics", magicSignet + " #0653 Japanese CGC 10", "", 0, "0653", 0,
		"ambiguous|variant|0|||CGC|10||name_set|1|[503407]"},
}

const (
	onePieceZoro  = "2022 One Piece Romance Dawn Alt Art Leader Roronoa Zoro"
	onePieceAce   = "2026 One Piece The Time Of Battle Alt Art Portgas D. Ace L"
	onePieceLuffy = "2024 One Piece Emperors In The New World Alt Art Monkey D. Luffy"
)

// onePieceRunCases exercise each of One Piece's gates, and two at once where
// their order or keying decides.
var onePieceRunCases = []runCase{
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 GEM MINT", "PSA", 10, "", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10|gemMint|number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "", 0, "OP01-001", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "", 0, "001", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "", 0, "OP01-002", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "", 0, "OP99-999", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[454513]"},
	{"fanatics", onePieceZoro + " PSA 10", "", 0, "OP01-001", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01 PSA 10", "", 0, "OP01-001", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 #OP01001 PSA 10", "", 0, "", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 #0 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #0 #00 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 Nami #OP01-016 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Booster Box #OP01-001 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Japanese Booster Box #OP01-001 PSA 10", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Japanese #OP01-001 PSA 10", "", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", onePieceZoro + " Japanese #OP01-001 PSA 10", "PSA", 10, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", onePieceZoro + " Signed #OP01-001 PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Signed Lot of 2 #OP01-001 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Prize (3 Cards) #OP01-001 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Error #OP01-001 #OP01-002 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Japanese Signed #OP01-001 PSA 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 Altered", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Japanese #OP01-001 PSA 10 Altered", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 Legacy #7", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 #OP01-002", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 670/1000 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 23/50", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 23/24 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 23/24", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " (#001/077) PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 /2700 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " #OP01-001 BGS 9.5/10", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 50/23 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceAce + " #OP16-001 CGC 10 PRISTINE", "", 0, "", 0,
		"matched||693418|Foil|op16-001_693418_foil|CGC|10|pristine|number_name_set|1|[]"},
	{"fanatics", onePieceAce + " #OP16-001", "CGC", 10, "", 0,
		"matched||693418|Foil|op16-001_693418_foil|CGC|10||number_name_set|1|[]"},
	{"fanatics", onePieceAce + " #OP16-001 ACE 10", "", 0, "", 0,
		"matched||693418|Foil|op16-001_693418_foil|ACE|10||number_name_set|1|[]"},
	{"fanatics", "2026 One Piece The Time Of Battle Alt Art Portgas D. Ace #OP16-001 PSA 10", "", 0, "", 0,
		"matched||693418|Foil|op16-001_693418_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "CGC", 10, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001", "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 (OC)", "", 0, "", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA AUTH", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "PSA", 9, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 GEM MINT Japanese", "", 0, "", 0,
		"rejected|language|0|||PSA|10|gemMint||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 Japanese PSA 10", "", 0, "OP01-002", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", onePieceZoro + " #001 PSA 10", "", 0, "", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #001 PSA 10", "", 0, "OP01-001", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #016 PSA 10", "", 0, "OP01-001", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[454513]"},
	{"fanatics", onePieceLuffy + " #OP09-119 CGC 10 GEM MINT", "", 0, "", 0,
		"matched||597069|Foil|op09-119_597069_foil|CGC|10|gemMint|number_name_set|1|[]"},
	{"fanatics", onePieceLuffy + " #OP09-119 CGC 10", "", 0, "OP05-119", 0,
		"ambiguous|number_mismatch|0|||CGC|10|||0|[596915 597069]"},
	{"fanatics", onePieceLuffy + " #119 CGC 10", "", 0, "119", 0,
		"matched||597069|Foil|op09-119_597069_foil|CGC|10||number_name_set|1|[]"},
	{"fanatics", "2022 One Piece Promotion Pack I Smell Adventure Ahead #P-002", "PSA", 10, "P-002", 0,
		"matched||450302|Normal|p-002_450302|PSA|10||number_name_set|1|[]"},
	{"fanatics", "2022-23 One Piece Winner Pack Vol. 4 #ST06006 Tashigi - BGS PRISTINE 10 Black Label", "", 0, "", 0,
		"matched||503250|Foil|st06-006_503250_foil|BGS|10|blackLabel|number_name_set|1|[]"},
	{"fanatics", "2025 One Piece A Fist of Divine Speed Alternate Art #080 Gear Two - BGS GEM MINT 9.5 - True Gem+",
		"", 0, "", 0, "matched||632453|Foil|op11-080_632453_foil|BGS|9.5|gemMint|number_name_set|1|[]"},
	{"fanatics", "", "PSA", 10, "OP01-001", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", onePieceZoro + " PSA Magazine #OP01-001 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " Pair #OP01-001 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " Gundam #OP01-001 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " English #OP01-001 PSA 10", "", 0, "", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 Japan PSA 10", "", 0, "", 2022, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", "2024 One Piece Emperors In the New World 2nd Anniversary Tournament Nico Robin #OP09-071 PSA 10",
		"", 0, "", 0, "matched||600738|Normal|op09-071_600738|PSA|10||number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10 Black Label", "", 0, "", 0,
		"matched||454513|Foil|op01-001_454513_foil|PSA|10|blackLabel|number_name_set|1|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 Lottery Prize PSA 10", "", 0, "OP01-002", 0,
		"rejected|variant|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 (#12/50) PSA 10", "", 0, "OP01-001", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454513]"},
	{"fanatics", onePieceZoro + " Complete Set #OP01-001 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 Collection (24) PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", onePieceZoro + " #OP01-001 PSA 10", "", 0, "OP01-001", 2019,
		"ambiguous|year|0|||PSA|10||number_name_set|1|[454512 454513]"},
	{"fanatics", onePieceZoro + " #OP01-016 PSA 10", "", 0, "OP01-002", 0,
		"unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", onePieceZoro + " #016 PSA 10", "", 0, "002", 0, "ambiguous|number_mismatch|0|||PSA|10|||0|[]"},
}

const yugiohStardust = "2008 Yu-Gi-Oh! TDGS 1st Edition Ghost Rare Stardust Dragon"

const yugiohPot = "2002 Yu-Gi-Oh! Legend Of Blue Eyes White Dragon 1st Edition Pot Of Greed"

const yugiohBewd = "2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon"

const yugiohDama = "2021 Yu-Gi-Oh! DAMA Starlight Rare Stardust Dragon"

const yugiohCycroid = "2014 Yu-Gi-Oh! Dragons of Legend 1st Edition Super Rare Pair Cycroid"

const yugiohShipping = "2025 Yu-Gi-Oh! Duelist's Advance 1st Edition Shipping Error"

const yugiohZombie = "2002 Yu-Gi-Oh! Mrd-Metal Raiders 1st Edition"

const yugiohKagari = "2018 Yu-Gi-Oh! OTS Tournament Pack 8 Sky Striker Ace - Kagari"

const yugiohRa = "2018 Yu-Gi-Oh! World Championship"

// yugiohRunCases exercise each of Yu-Gi-Oh!'s gates in turn, and two at once.
var yugiohRunCases = []runCase{
	{"fanatics", yugiohStardust + " #TDGS-EN040 BGS 9.5 GEM MINT", "", 0, "", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|BGS|9.5|gemMint|number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "PSA", 10, "TDGS-EN040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "", 0, "040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "", 0, "TDGS-EN40", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #040 PSA 10", "", 0, "TDGS-EN040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #EN040 PSA 10", "", 0, "TDGS-EN040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " PSA 10", "", 0, "TDGS-EN040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS PSA 10", "", 0, "TDGS-EN040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "", 0, "TDGS-EN041", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[57793]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "", 0, "TDGS-JP040", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-JP040 PSA 10", "", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-JP040 PSA 10", "", 0, "TDGS-EN040", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-G040 PSA 10", "", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " PSA 10", "", 0, "TDGS-JP040", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #ZZZZ-EN999 PSA 10", "", 0, "YYYY-EN998", 0,
		"unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #999 PSA 10", "", 0, "TDGS-EN040", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "", 0, "N/A", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohPot + " #LOB-119 PSA 9 MINT", "", 0, "119", 0,
		"matched||22310|1st Edition|lob-119_22310_1stedition|PSA|9||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohPot + " #LOB-119 PSA 9 MINT", "", 0, "LOB-053", 0,
		"ambiguous|number_mismatch|0|||PSA|9|||0|[22310]"},
	{"fanatics", yugiohPot + " #119 PSA 9 MINT", "", 0, "LOB-119", 0,
		"matched||22310|1st Edition|lob-119_22310_1stedition|PSA|9||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohPot + " #119 PSA 9 MINT", "", 0, "LOB-EN119", 0, "rejected|no_set_overlap|0|||PSA|9|||0|[]"},
	{"fanatics", yugiohBewd + " #001 PSA 9 MINT", "", 0, "SDK-001", 0, "rejected|no_set_overlap|0|||PSA|9|||0|[]"},
	{"fanatics", yugiohBewd + " #001 PSA 9 MINT", "", 0, "LOB-001", 0,
		"matched||21792|1st Edition|lob-001_21792_1stedition|PSA|9||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohBewd + " #001 PSA 9 MINT", "", 0, "LOB-EN001", 0, "rejected|no_set_overlap|0|||PSA|9|||0|[]"},
	{"fanatics", yugiohBewd + " #LOB-001 PSA 9 MINT", "", 0, "LOB-G001", 0, "rejected|language|0|||PSA|9|||0|[]"},
	{"fanatics", yugiohDama + " #DAMA100 PSA 9 MINT", "", 0, "DAMA-JP100", 0, "rejected|language|0|||PSA|9|||0|[]"},
	{"fanatics", yugiohDama + " #DAMA-JP100 PSA 9 MINT", "", 0, "DAMA100", 0, "rejected|language|0|||PSA|9|||0|[]"},
	{"fanatics", yugiohDama + " #DAMA-KR100 Lot of 2 PSA 9", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", "2021 Yu-Gi-Oh! DAMA 1st Edition Starlight Stardust Dragon #DAMA-EN100 PSA 9",
		"", 0, "DAMA100", 0,
		"matched||245854|1st Edition|dama-en100_245854_1stedition|PSA|9||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 #TDGSEN040 PSA 10", "", 0, "", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 #tdgs-en-0040 PSA 10", "", 0, "", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 #0 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #0 #00 PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set_rarity|1|[57793]"},
	{"fanatics", yugiohStardust + " Pop #3 #TDGS-EN040 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set_rarity|1|[57793]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 #TDGS-EN041 Japanese PSA 10", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2008 Yu-Gi-Oh! TDGS Japanese Booster Box PSA 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", "2008 Yu-Gi-Oh! TDGS Booster Box PSA 10", "", 0, "TDGS-JP040", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", yugiohCycroid + " #DRLG-EN019 PSA 10", "", 0, "", 0,
		"matched||82573|1st Edition|drlg-en019_82573_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohCycroid + " #DRLG-EN019 Error PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", yugiohCycroid + " #DRLG-EN019 Pair PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", yugiohCycroid + " #DRLG-EN019 Japanese PSA 10", "", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohShipping + " #DUAD-EN079 PSA 10", "", 0, "", 0,
		"matched||639416|1st Edition|duad-en079_639416_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohShipping + " #DUAD-EN079 Signed PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", yugiohShipping + " #DUAD-EN079 /100 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set_rarity|1|[639416]"},
	{"fanatics", yugiohStardust + " Signed #TDGS-EN040 (3 Cards) PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " Error #TDGS-EN040 #TDGS-EN041 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " Signed #TDGS-JP040 PSA 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 /100 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set_rarity|1|[57793]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 /100 Japanese PSA 10", "", 0, "", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 12/50 Signed PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 23/24 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set_rarity|1|[57793]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10 23/24", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set_rarity|1|[57793]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 /100 Lot of 2 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 /100 PSA 9 (OC)", "", 0, "", 0,
		"rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " Japanese #TDGS-EN040", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 Japanese PSA 10", "CGC", 10, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " Altered #TDGS-EN040 Japanese PSA 10", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 Japanese PSA 10", "", 0, "TDGS-EN040", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 Japanese PSA 10", "", 0, "TDGS-EN041", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " English #TDGS-EN040 PSA 10", "", 0, "", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " Altered #TDGS-EN040 PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 9 (OC)", "", 0, "", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040", "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040", "PSA", 10, "", 0,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "CGC", 10, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 CGC 9.5", "CGC", 10, "", 0,
		"matched|grade_mismatch|57793|1st Edition|tdgs-en040_57793_1stedition|CGC|9.5||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA AUTH", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", yugiohStardust + " PSA 10 #TDGS-EN040", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohStardust + " #TDGS-EN040 PSA 10", "", 0, "", 2002,
		"matched||57793|1st Edition|tdgs-en040_57793_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"alt", yugiohKagari + " #OP08-EN002", "PSA", 9, "", 0,
		"matched||174405|Unlimited|op08-en002_174405_unlimited|PSA|9||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohKagari + " #OP08-EN002 PSA 10", "", 0, "", 0,
		"matched||174405|Unlimited|op08-en002_174405_unlimited|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohKagari + " #OP08-EN002 ACE 10", "", 0, "", 0,
		"matched||174405|Unlimited|op08-en002_174405_unlimited|ACE|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohKagari + " #OP08-EN002 PSA 10", "", 0, "OP08-EN003", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[174405]"},
	{"fanatics", yugiohZombie + " 013 Armored Zombie PSA GEM MT 10", "", 0, "", 0,
		"matched||21755|1st Edition|mrd-013_21755_1stedition|PSA|10|gemMint|number_name_set_rarity|1|[]"},
	{"fanatics", yugiohZombie + " 013 Armored Zombie PSA GEM MT 10", "", 0, "MRD-013", 0,
		"ambiguous|unexplained_words|0|||PSA|10|gemMint|number_name_set_rarity|1|[21755]"},
	{"fanatics", yugiohZombie + " 013 Armored Zombie PSA GEM MT 10", "", 0, "MRD-014", 0,
		"unmatched|no_card|0|||PSA|10|gemMint||0|[]"},
	{"fanatics", yugiohZombie + " 013 014 Armored Zombie PSA GEM MT 10", "", 0, "", 0,
		"unmatched|no_card|0|||PSA|10|gemMint||0|[]"},
	{"fanatics", yugiohZombie + " Japanese 013 Armored Zombie PSA 10", "", 0, "", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohZombie + " Armored Zombie PSA 10 013", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohRa + " JPP Cards Parallel Rare Blue-Eyes White Dragon #2018-JPP01 PSA 10",
		"", 0, "JPP01", 0, "matched||178044|Limited|2018-jpp01_178044_limited|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", yugiohRa + " 2018 Parallel Rare Blue-Eyes White Dragon #2018-JPP01 PSA 10", "", 0, "JPP01", 0,
		"rejected|no_set_overlap|0|||PSA|10|||0|[]"},
	{"fanatics", yugiohRa + " JPP Cards Parallel Rare Blue-Eyes White Dragon PSA 10", "", 0, "JPP01", 0,
		"matched||178044|Limited|2018-jpp01_178044_limited|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", "2026 Yu-Gi-Oh! Limit Over Collection the Heroes Dark Magician #LOCHJP001 PSA 10", "", 0, "", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", "2002 Yu-Gi-Oh! Starter Deck Kaiba Asian 1st Edition Blue-Eyes White Dragon #SDK-001 PSA 10",
		"", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", "2003 Yu-Gi-Oh! Tournament Pack 4 Megamorph #TP4-003 PSA 8 NM-MT", "", 0, "003", 0,
		"matched||22774|Unlimited|tp4-003_22774_unlimited|PSA|8||number_name_set_rarity|1|[]"},
	{"fanatics", "2012 Yu-Gi-Oh! Gold Series Haunted Mine Ghost Rare Mystical Space Typhoon PSA 5 EX",
		"", 0, "EN038", 0, "matched||59765|Limited|gld5-en038_59765_limited|PSA|5||number_name_set_rarity|1|[]"},
	{"fanatics", "2017 Yu-Gi-Oh! Metal Raiders Reprint Kuriboh #MRD-071 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set_rarity|1|[22136]"},
	{"fanatics", "2002 Yu-Gi-Oh! Metal Raiders 1st Edition Kuriboh #MRD-071 PSA 10 Signed", "", 0, "", 0,
		"rejected|variant|0||||0|||0|[]"},
	{"fanatics", "2007 Yu-Gi-Oh Force of the Breaker 1st Edition Zeradias, Herald of Heaven #FOTB-EN018 PSA 10",
		"", 0, "", 0, "ambiguous|several_cards|0|||PSA|10||number_name_set_rarity|1|[25742 58602]"},
	{"fanatics", "2007 Yu-Gi-Oh Force of the Breaker 1st Edition Rare Zeradias, Herald of Heaven #018 PSA 10",
		"", 0, "FOTB-EN018", 0,
		"matched||25742|1st Edition|fotb-en018_25742_1stedition|PSA|10||number_name_set_rarity|1|[]"},
	{"fanatics", "2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition #LOB-120 #LOB-121 Exodia Legs PSA 9",
		"", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", "2002 Yu-Gi-Oh! Legend of Blue Eyes 1st Edition Flying Kamakiri #1 #LOB-064 PSA 10",
		"", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "", "PSA", 10, "TDGS-EN040", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
}

const lorcanaElsa = "2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter"

const lorcanaTink = "2026 Disney Lorcana Promo Set Championship Tinker Bell Snowflake Collector"

const lorcanaHiro = "2025 Disney Lorcana Tournament Promo Top 8 Hiro Hamada Armor Designer"

const lorcanaMickey = "2022 Disney Lorcana D23 Expo Mickey Mouse"

const lorcanaPair = "2026 Disney Lorcana Attack of the Vine Rapunzel & Flynn Rider Unlikely Pair"

const lorcanaContract = "2024 Disney Lorcana Ursula's Return Signed Contract"

const lorcanaSnow = "2026 Disney Lorcana Wilds Unknown Snow White Merry As The Morning"

const lorcanaTrueFriend = "2024 Disney Lorcana Promo Mickey Mouse True Friend"

// lorcanaRunCases exercise each of Lorcana's gates in turn, and two at once.
var lorcanaRunCases = []runCase{
	{"fanatics", lorcanaElsa + " #42 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10 GEM MINT", "PSA", 10, "42", 0,
		"ambiguous|printing|0|||PSA|10|gemMint|number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10", "", 0, "042", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10", "", 0, "43", 0, "ambiguous|number_mismatch|0|||PSA|10|||0|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10", "", 0, "207", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[507512 510153]"},
	{"fanatics", lorcanaElsa + " PSA 10", "", 0, "42", 0, "ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #999 PSA 10", "", 0, "42", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42/204 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42/204 PSA 10", "", 0, "43", 0, "ambiguous|number_mismatch|0|||PSA|10|||0|[507512]"},
	{"fanatics", lorcanaElsa + " #12/204 PSA 10", "", 0, "42", 0, "ambiguous|number_mismatch|0|||PSA|10|||0|[507512]"},
	{"fanatics", lorcanaElsa + " 42/204 CGC 10", "", 0, "", 0, "unmatched|no_card|0|||CGC|10|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 12/50 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10 12/50", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 /900 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 /204 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 /100 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 23/24 PSA 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 /100 Japanese PSA 10", "", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 /900 Lot of 2 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"alt", lorcanaMickey + " #1 /900", "PSA", 10, "1", 0, "matched||454233|Normal|659|PSA|10||number_name_set|1|[]"},
	{"alt", lorcanaMickey + " #1 /900", "PSA", 10, "", 0, "matched||454233|Normal|659|PSA|10||number_name_set|1|[]"},
	{"alt", lorcanaMickey + " #1 /900 12/50", "PSA", 10, "1", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454233]"},
	{"alt", lorcanaMickey + " #1 (#12/900)", "PSA", 10, "1", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[454233]"},
	{"alt", lorcanaMickey + " #1/P1 /900", "PSA", 10, "", 0, "matched||454233|Normal|659|PSA|10||number_name_set|1|[]"},
	{"alt", lorcanaMickey + " #1 /900 Signed", "PSA", 10, "1", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", lorcanaTink + " #33P3 CGC 10", "", 0, "33", 0,
		"matched||673334|Normal|2711|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTink + " #33P5 CGC 10", "", 0, "33", 0, "unmatched|no_card|0|||CGC|10|||0|[]"},
	{"fanatics", lorcanaTink + " #33P5 CGC 10", "", 0, "34", 0,
		"matched||673333|Holofoil|2712_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTink + " #33P3 CGC 10", "", 0, "33P3", 0,
		"matched||673334|Normal|2711|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTink + " #33P3 CGC 10", "", 0, "33/P3", 0,
		"matched||673334|Normal|2711|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTink + " #33 CGC 10", "", 0, "33P3", 0,
		"matched||673334|Normal|2711|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTink + " #33/P3 CGC 10", "", 0, "", 0,
		"matched||673334|Normal|2711|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTink + " #33P3 #33 CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaTink + " #33P3 #34P3 CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaHiro + " #24B/P2 CGC 10 GEM MINT", "", 0, "24B", 0,
		"matched||620276|Holofoil|1662_holofoil|CGC|10|gemMint|number_name_set|1|[]"},
	{"fanatics", lorcanaHiro + " #24B/P2 CGC 10 GEM MINT", "", 0, "24A", 0,
		"ambiguous|number_mismatch|0|||CGC|10|gemMint||0|[620276 620277]"},
	{"fanatics", lorcanaHiro + " #24B/P2 CGC 10 GEM MINT", "", 0, "24", 0,
		"matched||620276|Holofoil|1662_holofoil|CGC|10|gemMint|number_name_set|1|[]"},
	{"fanatics", lorcanaHiro + " #24 CGC 10", "", 0, "24B", 0,
		"ambiguous|several_cards|0|||CGC|10||number_name_set|1|[620276 620277]"},
	{"fanatics", lorcanaHiro + " #24B #24A CGC 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 #042 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 #0 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #0 #000 PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 #43 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42/204 #42 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 #43 Japanese PSA 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42★ PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10||number_name_set|1|[]"},
	{"fanatics", lorcanaSnow + " #37★ CGC 10", "", 0, "", 0,
		"matched||692015|Cold Foil|2752_coldfoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaSnow + " CGC 10", "", 0, "37★", 0,
		"matched||692015|Cold Foil|2752_coldfoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaSnow + " CGC 10", "", 0, "37*", 0,
		"matched||692015|Cold Foil|2752_coldfoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaSnow + " #37 CGC 10", "", 0, "37★", 0,
		"matched||692015|Cold Foil|2752_coldfoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaSnow + " #37★ CGC 10", "", 0, "37", 0,
		"matched||692015|Cold Foil|2752_coldfoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", lorcanaSnow + " #37★ CGC 10", "", 0, "38★", 0, "ambiguous|number_mismatch|0|||CGC|10|||0|[692015]"},
	{"fanatics", lorcanaSnow + " Non Foil #37★ CGC 10", "", 0, "", 0,
		"ambiguous|printing|0|||CGC|10||number_name_set|1|[692015]"},
	{"fanatics", lorcanaSnow + " #37★ Japanese CGC 10", "", 0, "", 0, "rejected|language|0|||CGC|10|||0|[]"},
	{"fanatics", lorcanaPair + " #100 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[702656]"},
	{"fanatics", lorcanaPair + " #100 Pair PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaPair + " #100 Signed PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", lorcanaPair + " #100 Altered PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", lorcanaPair + " #100 Japanese PSA 10", "", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", lorcanaContract + " #99 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[547679]"},
	{"fanatics", lorcanaContract + " #99 Signed PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", lorcanaContract + " #99 (3 Cards) PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaContract + " #99 /100 PSA 10", "", 0, "", 0,
		"ambiguous|variant|0|||PSA|10||number_name_set|1|[547679]"},
	{"fanatics", "2023 Disney Lorcana De 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, "", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", "2023 Disney Lorcana De 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, "43", 0,
		"rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", "2023 Disney Lorcana De 1-The First Chapter Elsa Spirit Of Winter #42 Booster Box", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2023 Disney Lorcana En 1-The First Chapter Elsa Spirit Of Winter #42 PSA 10", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", "2023 Disney Lorcana En 1-The First Chapter Elsa Spirit Of Winter #42 Signed PSA 10",
		"", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", "2023 Disney Lorcana Fr P3-Promo League Mickey Mouse Leader Of The Band #34 PSA 10",
		"", 0, "", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", "2026 Disney Lorcana Japanese Ja P3-Promo Toy Friends Stamp Rally Buzz Lightyear #63 PSA 10",
		"", 0, "63", 0, "matched||714954|Holofoil|m-714954_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", "2026 Disney Lorcana Ja P3-Promo Toy Friends Stamp Rally Buzz Lightyear #63 PSA 10",
		"", 0, "64", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", lorcanaTrueFriend + " #25 PSA 10 Japanese", "", 0, "", 0,
		"matched||588124|Cold Foil|m-588124_coldfoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", lorcanaTrueFriend + " #25 Japanese", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", lorcanaTrueFriend + " #25 Japanese PSA 10", "CGC", 10, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", lorcanaTrueFriend + " #25 Japanese PSA 10", "", 0, "26", 0, "rejected|language|0|||PSA|10|||0|[]"},
	{"fanatics", lorcanaTrueFriend + " #25 Altered Japanese PSA 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", lorcanaTrueFriend + " #25 Japanese PSA 9 (OC)", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", "2025 Disney Lorcana Japanese Booster Box", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 Signed (3 Cards) PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 Error #43 PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 Signed Japanese PSA 10", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 Altered PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 PSA 9 (OC)", "", 0, "", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42", "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42", "PSA", 10, "", 0, "ambiguous|printing|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10", "CGC", 10, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 CGC 9.5", "CGC", 10, "", 0,
		"ambiguous|printing|0|||CGC|9.5||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " Non Foil #42 CGC 9.5", "CGC", 10, "", 0,
		"matched|grade_mismatch|507512|Normal|42|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", lorcanaElsa + " Non Foil PSA 10", "", 0, "42", 0,
		"matched||507512|Normal|42|PSA|10||number_name_set|1|[]"},
	{"fanatics", lorcanaElsa + " #42 PSA AUTH", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", lorcanaElsa + " PSA 10 #42", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10", "", 0, "", 2019, "ambiguous|year|0|||PSA|10||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 BGS 9.5", "", 0, "", 0,
		"ambiguous|printing|0|||BGS|9.5||number_name_set|1|[507512]"},
	{"fanatics", lorcanaElsa + " #42 PSA 10 Cold Foil", "", 0, "", 0,
		"matched||507512|Cold Foil|42_coldfoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", "2025 Disney Lorcana Store Championship Rainbow Foil Maleficent Monstrous Dragon #5/P3 CGC 10",
		"", 0, "5", 0, "matched||650187|Holofoil|2183_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", "2025 Disney Lorcana Store Championship Rainbow Foil Maleficent Monstrous Dragon #5/P3 CGC 10",
		"", 0, "6", 0, "ambiguous|number_mismatch|0|||CGC|10|||0|[650187]"},
	{"fanatics", "2022 Disney Lorcana Promo D23 Expo Cruella De Vil Miserable As Usual #4 PSA 9(OC) MINT",
		"", 0, "4", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", "", "PSA", 10, "42", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
}

const pokemonSlowpoke = "2002 Pokemon Legendary Collection Reverse Holo Slowpoke"

const pokemonLC = "2002 Pokemon Legendary Collection Charizard"

const pokemonStarmie = "2022 Pokemon Sword & Shield Astral Radiance Starmie V"

const pokemonPikachu = "2016 Pokemon XY Black Star Promo Battle Heart Tins Pikachu EX"

const pokemonMewtwo = "2022 Pokemon Sword & Shield Promo GO Battle Deck Mewtwo V"

const pokemonStaff = "2020 Pokemon Sword & Shield Vivid Voltage League Staff"

const pokemonUPC = "2022 Pokemon Sword & Shield Ultra Premium Collection Charizard V"

const pokemonLatias = "2019 Pokemon Sun and Moon Team Up Latias/Latios Gx"

const pokemonTagTeam = "2019 Pokemon Sun and Moon Hidden Fates Tag Team Articuno/Moltres/Zapdos Gx"

// pokemonRunCases exercise each of Pokemon's gates in turn, and two at once.
var pokemonRunCases = []runCase{
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5 GEM MINT", "", 0, "", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5|gemMint|number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "", 0, "093", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "", 0, "093/110", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "", 0, "#93", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "", 0, "999", 0,
		"ambiguous|number_mismatch|0|||CGC|9.5|||0|[89324]"},
	{"fanatics", pokemonSlowpoke + " #39 CGC 9.5", "", 0, "093", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " CGC 9.5", "", 0, "093", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " CGC 9.5", "", 0, "", 0, "unmatched|no_card|0|||CGC|9.5|||0|[]"},
	{"fanatics", pokemonSlowpoke + " Winner PSA 9", "", 0, "93", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[89324]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "", 0, "", 2020,
		"ambiguous|year|0|||CGC|9.5||number_name_set|1|[89324]"},
	{"fanatics", "2020 Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5", "", 0, "", 2002,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", "Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5", "", 0, "", 2001,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", "Pokemon Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5", "", 0, "", 2020,
		"ambiguous|year|0|||CGC|9.5||number_name_set|1|[89324]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "", 0, "", 20,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", "2002 Pokemon Japanese Legendary Collection Reverse Holo Slowpoke #93 CGC 9.5",
		"", 0, "93", 2002, "rejected|language|0||||0|||0|[]"},
	{"fanatics", "2002 Pokemon Japanese Legendary Collection Reverse Holo Slowpoke #93", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", "2002 Pokemon Japanese Legendary Collection Booster Box", "", 0, "", 0,
		"rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 #94 Japanese CGC 9.5", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 Signed Japanese CGC 9.5", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 Japanese CGC 9.5", "PSA", 10, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " Altered #93 Japanese CGC 9.5", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 Japanese PSA 9 (OC)", "", 0, "", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 French CGC 9.5", "", 0, "93", 0, "rejected|language|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 W Stamp PSA 9", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", pokemonStarmie + " #30 PSA 9", "", 0, "166", 0,
		"ambiguous|number_mismatch|0|||PSA|9|||0|[272230 272418]"},
	{"fanatics", pokemonStarmie + " #30 PSA 9", "", 0, "30", 0,
		"matched||272230|Holofoil|030-189_272230_holofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", pokemonStarmie + " 30 PSA 9", "", 0, "166", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[272230 272418]"},
	{"fanatics", pokemonStarmie + " 30 PSA 9", "", 0, "30", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[272230]"},
	{"fanatics", pokemonStarmie + " 166 PSA 9", "", 0, "30", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[272230 272418]"},
	{"fanatics", pokemonStarmie + " Winner #30 PSA 9", "", 0, "166", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[272230 272418]"},
	{"fanatics", pokemonPikachu + " #XY174 PSA 10", "", 0, "174", 0,
		"matched||123454|Holofoil|xy174_123454_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonPikachu + " #XY174 PSA 10", "", 0, "XY84", 0,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[108614 123454]"},
	{"fanatics", pokemonPikachu + " #174 PSA 10", "", 0, "XY174", 0,
		"matched||123454|Holofoil|xy174_123454_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonPikachu + " XY174 PSA 10", "", 0, "XY84", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[108614 123454]"},
	{"fanatics", pokemonPikachu + " XY174 PSA 10", "", 0, "XY174", 0,
		"ambiguous|unexplained_words|0|||PSA|10||number_name_set|1|[123454]"},
	{"fanatics", pokemonPikachu + " #XY174 PSA 10", "", 0, "XY174", 2016,
		"matched||123454|Holofoil|xy174_123454_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonMewtwo + " #SWSH223 CGC 10 PRISTINE", "", 0, "SWSH223", 0,
		"matched||270718|Holofoil|swsh223_270718_holofoil|CGC|10|pristine|number_name_set|1|[]"},
	{"fanatics", pokemonMewtwo + " #223 CGC 10", "", 0, "SWSH223", 0,
		"matched||270718|Holofoil|swsh223_270718_holofoil|CGC|10||number_name_set|1|[]"},
	{"fanatics", "2020 Pokemon SWSH Black Star Promo Charizard V SWSH 050 PSA 10 GEM MINT", "", 0, "SWSH050", 0,
		"ambiguous|unexplained_words|0|||PSA|10|gemMint|number_name_set|1|[223754]"},
	{"fanatics", "2016 Pokemon XY Black Star Promo Pikachu EX 2019 PSA 10 GEM MINT", "", 0, "XY174", 0,
		"ambiguous|number_mismatch|0|||PSA|10|gemMint||0|[123454]"},
	{"fanatics", "2016 Pokemon XY Black Star Promo Pikachu EX 2016 PSA 10 GEM MINT", "", 0, "XY174", 2016,
		"ambiguous|unexplained_words|0|||PSA|10|gemMint|number_name_set|1|[123454]"},
	{"fanatics", "Pokemon 151 Charizard ex PSA 10 GEM MINT", "", 0, "199", 0,
		"ambiguous|number_mismatch|0|||PSA|10|gemMint||0|[]"},
	{"fanatics", "2016 Pokemon XY Black Star Promo 2-Pack Blister Pikachu EX PSA 10 GEM MINT", "", 0, "XY174", 0,
		"matched||123454|Holofoil|xy174_123454_holofoil|PSA|10|gemMint|number_name_set|1|[]"},
	{"fanatics", "2023 Pokemon Scarlet & Violet 151 Gold Rare Mew EX PSA 10 GEM MINT", "", 0, "205", 0,
		"matched||517051|Holofoil|205-165_517051_holofoil|PSA|10|gemMint|number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 #093 CGC 9.5", "", 0, "", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 #94 CGC 9.5", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 #0 CGC 9.5", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #0 #00 CGC 9.5", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93/110 #93 CGC 9.5", "", 0, "", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", "2013 Pokemon Black and White Legendary Treasures Radiant Collection Pikachu #RC7/RC25 PSA 10",
		"", 0, "RC7/RC25", 0, "matched||88105|Holofoil|rc7-rc25_88105_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 PSA 9 Pop #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[89324]"},
	{"fanatics", pokemonSlowpoke + " #93 PSA 9 Pop 2 #3", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[89324]"},
	{"fanatics", pokemonSlowpoke + " #93 Serial #4 PSA 9", "", 0, "", 0, "unmatched|no_card|0|||PSA|9|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 Grade 9 #4 PSA 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", "2002 Pokemon Legendary Collection Booster Box Lot of 2", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 Signed (3 Cards) PSA 9", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " Error #93 #94 PSA 9", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " Sealed Signed #93 PSA 9", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonStaff + " #153 PSA 10 GEM MINT", "", 0, "", 0,
		"ambiguous|printing|0|||PSA|10|gemMint|number_name_set|1|[226507]"},
	{"fanatics", pokemonStaff + " #153 PSA 10", "", 0, "154", 0, "ambiguous|number_mismatch|0|||PSA|10|||0|[226507]"},
	{"fanatics", pokemonStaff + " PSA 10", "", 0, "153", 0,
		"ambiguous|printing|0|||PSA|10||number_name_set|1|[226507]"},
	{"fanatics", pokemonStaff + " #153 Signed PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", pokemonStaff + " #153 #154 PSA 10", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", "2019 Pokemon Sun & Moon Promo League Staff Holo Pikachu #SM162 PSA 10", "", 0, "", 0,
		"rejected|variant|0||||0|||0|[]"},
	{"fanatics", "2023 Pokemon SV Promo Obsidian Flames Pokemon Center Elite Trainer Box Charmander #44 PSA 10",
		"", 0, "", 0, "matched||512036|Holofoil|044_512036_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonUPC + " #SWSH260 PSA 10", "", 0, "", 0,
		"matched||285384|Holofoil|swsh260_285384_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonUPC + " PSA 10", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonUPC + " PSA 10", "", 0, "SWSH260", 0,
		"matched||285384|Holofoil|swsh260_285384_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonUPC + " #SWSH260", "", 0, "", 0, "rejected|non_set_product|0||||0|||0|[]"},
	{"fanatics", pokemonUPC + " #SWSH260, Charizard VMAX #SWSH261 PSA 10", "", 0, "", 0,
		"rejected|non_set_product|0||||0|||0|[]"},
	{"alt", "1999 Pokemon Game 1st Edition Holo Charizard #4", "PSA", 8, "4", 1999,
		"matched||106999|1st Edition Holofoil|004-102_106999_1steditionholofoil|PSA|8||number_name_set|1|[]"},
	{"alt", "1999 Pokemon Game Holo Charizard #4", "PSA", 8, "4", 1999,
		"ambiguous|several_cards|0|||PSA|8||number_name_set|1|[42382 657516]"},
	{"alt", "1999 Pokemon Game Japanese Holo Charizard #4", "PSA", 8, "4", 1999, "rejected|language|0||||0|||0|[]"},
	{"alt", "1999 Pokemon Game 1st Edition Holo Charizard #4", "PSA", 8, "5", 1999,
		"ambiguous|number_mismatch|0|||PSA|8|||0|[106999]"},
	{"alt", pokemonLatias + " #170 PSA 10", "PSA", 10, "170", 2019,
		"matched||183899|Holofoil|170-181_183899_holofoil|PSA|10||number_name_set|1|[]"},
	{"alt", pokemonLatias + " #170 PSA 10", "PSA", 10, "171", 2019,
		"ambiguous|number_mismatch|0|||PSA|10|||0|[183899]"},
	{"alt", pokemonLatias + " #170 Signed PSA 10", "PSA", 10, "170", 2019, "rejected|variant|0||||0|||0|[]"},
	{"alt", "2023 Pokemon Mew Special Illustration Rare Blastoise Ex #200", "PSA", 9, "200", 0,
		"matched||517046|Holofoil|200-165_517046_holofoil|PSA|9||number_name_set|1|[]"},
	{"alt", "2023 Pokemon Mew Special Illustration Rare Blastoise Ex #200", "PSA", 9, "201", 0,
		"ambiguous|number_mismatch|0|||PSA|9|||0|[517046]"},
	{"fanatics", "2023 Pokemon Mew ex Scarlet & Violet 151 #151 PSA 10", "", 0, "", 0,
		"matched||516566|Holofoil|151-165_516566_holofoil|PSA|10||number_name_set|1|[]"},
	{"alt", "2016 Pokemon XY Trainer Kit Half Deck Pikachu Libre #14", "PSA", 10, "14", 0,
		"matched||118819|Normal|14-30_118819|PSA|10||number_name_set|1|[]"},
	{"fanatics", "1999 Pokemon Base Set 1st Edition/Shadowless Holo Chansey #3 PSA 8", "", 0, "", 0,
		"matched||106998|1st Edition Holofoil|003-102_106998_1steditionholofoil|PSA|8||number_name_set|1|[]"},
	{"fanatics", "2019 Pokemon Detective Pikachu #10 PSA 10", "", 0, "", 0,
		"matched||186015|Holofoil|10-18_186015_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonLC + " Holo #3 Reverse PSA 9", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[84196]"},
	{"fanatics", pokemonLC + " #3 Holo PSA 9 Reverse", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[84196]"},
	{"fanatics", pokemonLC + " Rev #3 Holo PSA 9", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[84196]"},
	{"fanatics", pokemonLC + " Reverse-Holo #3 PSA 9", "", 0, "", 0,
		"matched||84196|Reverse Holofoil|003-110_84196_reverseholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", pokemonLC + " Holo Reverse #3 PSA 9", "", 0, "", 0,
		"matched||84196|Reverse Holofoil|003-110_84196_reverseholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", pokemonLC + " Holo + Reverse #3 PSA 9", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[84196]"},
	{"fanatics", pokemonLC + " Reverse/Holo #3 PSA 9", "", 0, "3", 0,
		"matched||84196|Reverse Holofoil|003-110_84196_reverseholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", pokemonLC + " Holo #3 Reverse PSA 9", "", 0, "4", 0,
		"ambiguous|number_mismatch|0|||PSA|9|||0|[84196]"},
	{"fanatics", pokemonLC + " Holo Reverse PSA 9", "", 0, "3", 0,
		"matched||84196|Reverse Holofoil|003-110_84196_reverseholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", "1999 Pokemon Fossil Holo Dragonite 1st #4 Edition PSA 9", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||PSA|9||number_name_set|1|[106520]"},
	{"fanatics", "1999 Pokemon Fossil Holo Dragonite 1st/Edition #4 PSA 9", "", 0, "", 0,
		"matched||106520|1st Edition Holofoil|04-62_106520_1steditionholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", "2000 Pokemon Rocket 1st-Edition Holo Dark Charizard #4 PSA 9", "", 0, "", 0,
		"matched||84572|1st Edition Holofoil|04-82_84572_1steditionholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", "2002 Pokemon Legendary #3 Collection Charizard Holo PSA 9", "", 0, "", 0,
		"matched||84196|Holofoil|003-110_84196_holofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " CGC 9.5 #93", "", 0, "", 0, "unmatched|no_card|0|||CGC|9.5|||0|[]"},
	{"fanatics", "2019 Pokemon Sun & Moon Tag Team Pikachu & Zekrom GX #33 TAG 10 PRISTINE", "", 0, "", 0,
		"rejected|no_set_overlap|0|||TAG|10|pristine||0|[]"},
	{"alt", pokemonTagTeam + " #66", "PSA", 10, "66", 0,
		"matched||197726|Holofoil|66-68_197726_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonTagTeam + " #66 PSA 10", "", 0, "", 0,
		"matched||197726|Holofoil|66-68_197726_holofoil|PSA|10||number_name_set|1|[]"},
	{"fanatics", pokemonTagTeam + " #66 PSA 10", "CGC", 10, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93", "", 0, "", 0, "rejected|not_graded|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93", "PSA", 9, "", 0,
		"matched||89324|Reverse Holofoil|093-110_89324_reverseholofoil|PSA|9||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 PSA 9", "CGC", 9, "", 0, "rejected|grade_mismatch|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 CGC 9.5", "CGC", 10, "", 0,
		"matched|grade_mismatch|89324|Reverse Holofoil|093-110_89324_reverseholofoil|CGC|9.5||number_name_set|1|[]"},
	{"fanatics", pokemonSlowpoke + " #93 PSA 9 (OC)", "", 0, "", 0, "rejected|qualified_grade|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " #93 PSA AUTH", "", 0, "", 0, "rejected|no_grade|0||||0|||0|[]"},
	{"fanatics", pokemonSlowpoke + " Altered #93 PSA 9", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", "1999 Pokemon Base Set Holo Charizard #4 PSA 8 NM-MT", "", 0, "004", 1999,
		"ambiguous|several_cards|0|||PSA|8||number_name_set|1|[42382 657516]"},
	{"fanatics", "2002 Pokemon Some Other Thing Slowpoke PSA 9 MINT", "", 0, "93", 0,
		"rejected|no_set_overlap|0|||PSA|9|||0|[]"},
	{"fanatics", "2003 Pokemon Best Of Game Promo Winner Reverse Holo Rocket's Mewtwo #8 PSA 9 MINT",
		"", 0, "", 0, "matched||167080|Reverse Holofoil|008-009_167080_reverseholofoil|PSA|9||number_name_set|1|[]"},
	{"alt", "2004 Pokemon Kids Wb Promo Poke Card Creator Pikachu #5 /5250 PSA 10", "PSA", 10, "5", 2004,
		"matched||162272|Normal|005-005_162272|PSA|10||number_name_set|1|[]"},
	{"fanatics", "", "PSA", 10, "93", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
	{"fanatics", "PSA 10", "", 0, "", 0, "unmatched|no_card|0|||PSA|10|||0|[]"},
}

func TestGundamRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, gundam(t), gundamRunCases)
}

func TestRiftboundRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, riftbound(t), riftboundRunCases)
}

func TestMagicRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, magic(t), magicRunCases)
}

func TestOnePieceRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, onePiece(t), onePieceRunCases)
}

func TestYuGiOhRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, yuGiOh(t), yugiohRunCases)
}

// A titleDefaults with no cardKey counts each "#" number with a digit as
// written.
func TestListsCardsWithNoCardKey(t *testing.T) {
	var d titleDefaults
	for title, want := range map[string]bool{
		"Card #12 Other #13": true,
		"Card #12 Again #12": false,
		"Card #A Other #12":  false,
		"Card #12":           false,
	} {
		got := d.listsCards(title)
		if got != want {
			t.Errorf("listsCards(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestLorcanaRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, lorcana(t), lorcanaRunCases)
}

func TestPokemonRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, pokemon(t), pokemonRunCases)
}

// languageAmong answers the language of the first phrase in the order given
// that the title holds, English skipped; longestKeys orders the longest first.
func TestLanguageAmongTriesTheOrderGiven(t *testing.T) {
	languages := map[string]string{"chinese": "Chinese", "japanese": "Japanese", "jp": "Japanese", "english": "English"}
	for _, test := range []struct {
		whole string
		order []string
		want  string
	}{
		{"english japanese chinese", []string{"english", "chinese", "japanese"}, "Chinese"},
		{"english japanese chinese", []string{"japanese", "chinese"}, "Japanese"},
		{"english card", []string{"english", "chinese"}, ""},
		{"jp card", []string{"chinese", "japanese"}, ""},
	} {
		got := languageAmong(test.whole, test.order, languages)
		if got != test.want {
			t.Errorf("languageAmong(%q, %v) = %q, want %q", test.whole, test.order, got, test.want)
		}
	}
	got := languageAmong("chinese japanese", longestKeys(languages), languages)
	if got != "Japanese" {
		t.Errorf("languageAmong in longestKeys order = %q, want the longest phrase's Japanese", got)
	}
}

// withoutWordsOf takes out only the value's phrases, the longest first, every
// time each is written.
func TestWithoutWordsOfTakesTheLongestFirst(t *testing.T) {
	wordsOf := map[string]string{"holo": "Holo", "reverse holo": "Holo", "rare": "Rare"}
	got := withoutWordsOf("reverse holo rare holo", longestKeys(wordsOf), wordsOf, "Holo")
	if got != "| rare |" {
		t.Errorf("withoutWordsOf = %q, want %q", got, "| rare |")
	}
}

// setWords files a set's phrases longest first, a repeat once, and names the
// set by the longest phrase a text spells.
func TestSetWordsNamesTheLongestPhrase(t *testing.T) {
	sets := setWords{}
	named := []string{"base", "base set 2", "base", "set two"}
	sets.add("B2", named)
	if fmt.Sprint(sets["B2"]) != "[base set 2 set two base]" {
		t.Errorf("add filed %q", sets["B2"])
	}
	for text, want := range map[string]string{"base set 2 card": "base set 2", "base card": "base", "jungle": ""} {
		got := sets.named(text, "B2")
		if got != want {
			t.Errorf("named(%q) = %q, want %q", text, got, want)
		}
	}
}

// outnamed keeps the candidates in their order, less those whose name is
// inside another's longer name; a name given twice stays.
func TestOutnamedDropsANameInsideALongerOne(t *testing.T) {
	named := []string{"charizard", "dark charizard", "pikachu", "charizard", "dark charizard"}
	got := outnamed(named, func(name string) string { return name })
	if fmt.Sprint(got) != "[dark charizard pikachu dark charizard]" {
		t.Errorf("outnamed = %q", got)
	}
}

// insideOther finds a set's phrase inside a longer phrase of another set; a
// phrase of the same set, a label ("") and a phrase standing alone do not.
func TestInsideOtherReadsOnlyAnotherSetsLongerPhrase(t *testing.T) {
	origins, proving, sameSet, label := &riftboundCard{set: "OGN"}, &riftboundCard{set: "OGS"},
		&riftboundCard{set: "OGS"}, &riftboundCard{set: "PR"}
	spelled := map[*riftboundCard]string{origins: "origins", proving: "origins proving grounds", sameSet: "origins",
		label: ""}
	for candidate, want := range map[*riftboundCard]bool{origins: true, proving: false, sameSet: false, label: false} {
		got := insideOther(spelled, candidate)
		if got != want {
			t.Errorf("insideOther(%s %q) = %v, want %v", candidate.set, spelled[candidate], got, want)
		}
	}
}

// A data file holds one value: what stands after it is refused, not dropped.
func TestReadDataRefusesDataAfterTheValue(t *testing.T) {
	files := dataFiles
	t.Cleanup(func() { dataFiles = files })
	dataFiles = trailingData
	var held struct {
		Phrases []string `json:"phrases"`
	}
	err := readData("testdata/trailing_data.json", &held)
	if err == nil {
		t.Errorf("readData took a file with data after its value, reading %q", held.Phrases)
	}
}

// aliased applies the aliases in order, one that writes more than it reads
// only where the text does not already spell what it writes.
func TestAliasedLeavesWhatIsAlreadyWritten(t *testing.T) {
	aliases := []alias{{"rocket", "team rocket"}, {"expedition base set", "expedition"}, {"team rocket", "rockets"}}
	for text, want := range map[string]string{
		"rocket card":                   "rockets card",
		"team rocket card":              "rockets card",
		"rocket team rocket":            "rocket rockets",
		"expedition base set charizard": "expedition charizard",
	} {
		got := aliased(text, aliases)
		if got != want {
			t.Errorf("aliased(%q) = %q, want %q", text, got, want)
		}
	}
}

// keyedBy folds a "#" number with a digit, its marks after it dropped, and
// counts none without a digit.
func TestKeyedByFoldsANumberWithADigit(t *testing.T) {
	key := keyedBy(func(number string) string { return "key " + number })
	for _, test := range []struct {
		found, want string
		counted     bool
	}{
		{"12.", "key 12", true},
		{"OP01-001/", "key OP01-001", true},
		{"PROMO", "", false},
	} {
		got, counted := key(test.found)
		if got != test.want || counted != test.counted {
			t.Errorf("keyedBy(%q) = %q, %v, want %q, %v", test.found, got, counted, test.want, test.counted)
		}
	}
}

// spellsLanguage finds the language by any of its phrases, and not by
// another language's.
func TestSpellsLanguageReadsOnlyThatLanguagesPhrases(t *testing.T) {
	languages := map[string]string{"japanese": "Japanese", "jp": "Japanese", "chinese": "Chinese"}
	for _, test := range []struct {
		text, language string
		want           bool
	}{
		{"jp card", "Japanese", true},
		{"chinese card", "Japanese", false},
		{"japanese card", "Chinese", false},
	} {
		got := spellsLanguage(test.text, languages, test.language)
		if got != test.want {
			t.Errorf("spellsLanguage(%q, %q) = %v, want %v", test.text, test.language, got, test.want)
		}
	}
}

// Every game leaves a title naming a serial copy, by a serial number or by
// words, ambiguous for its variant, listing the product the rest names.
func TestEveryGameLeavesASerialCopyAmbiguous(t *testing.T) {
	cases := []struct {
		match   func(Row) Verdict
		titles  []string
		product int64
	}{
		{pokemon(t).Match, []string{
			"2002 Pokemon Legendary Collection Reverse Holo Slowpoke #93 /900 CGC 9.5",
			"2002 Pokemon Legendary Collection Reverse Holo Serialized Slowpoke #93 CGC 9.5",
		}, 89324},
		{lorcana(t).Match, []string{
			"2023 Disney Lorcana The First Chapter Elsa Spirit Of Winter #42 12/50 PSA 10",
			"2023 Disney Lorcana The First Chapter Serialized Elsa Spirit Of Winter #42 PSA 10",
		}, 507512},
		{magic(t).Match, []string{
			"1993 Magic The Gathering MTG Alpha Ancestral Recall 12/50 BGS 7.5",
			"1993 Magic The Gathering MTG Alpha Serialized Ancestral Recall BGS 7.5",
		}, 1026},
		{riftbound(t).Match, []string{
			"2025 Riftbound League Of Legends LoL Arcane Box Set Caitlyn #068a 12/50 CGC 10",
			"2025 Riftbound League Of Legends LoL Arcane Box Set Serialized Caitlyn #068a CGC 10",
		}, 678050},
		{yuGiOh(t).Match, []string{
			"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Blue-Eyes White Dragon #LOB-001 12/50 PSA 10",
			"2002 Yu-Gi-Oh! Legend of Blue Eyes White Dragon 1st Edition Serial Numbered Blue-Eyes White Dragon " +
				"#LOB-001 PSA 10",
		}, 21792},
	}
	for _, tt := range cases {
		for _, title := range tt.titles {
			got := tt.match(Row{Kind: "sale", Source: "fanatics", ID: "x", Title: title})
			want := fmt.Sprint([]int64{tt.product})
			if got.Status != Ambiguous || got.Reason != ReasonVariant || fmt.Sprint(got.Candidates) != want {
				t.Errorf("%q: got %s %s %v, want ambiguous variant %s", title,
					got.Status, got.Reason, got.Candidates, want)
			}
		}
	}
}
