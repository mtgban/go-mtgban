package slabtitle

import (
	"fmt"
	"testing"
)

// runCase is a row and the verdict the game's matcher answered for it before
// the game was moved onto run (verdictLine), so a gate run moved out of
// order shows here even where no golden row reaches it.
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
		"ambiguous|unexplained_words|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 CGC 10 23/24", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", "2023/24 Gundam Card Game Steel Requiem Red Gundam #GD03-039 CGC 10", "", 0, "", 0,
		"ambiguous|year|0|||CGC|10||number_name_set|1|[670508]"},
	{"fanatics", gundamBase + " #GD03-039 /100 CGC 10", "", 0, "", 0,
		"ambiguous|unexplained_words|0|||CGC|10||number_name_set|1|[670508]"},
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
	{"fanatics", riftboundBase + " Trial Deck #259 CGC 9", "", 0, "", 0, "rejected|variant|0||||0|||0|[]"},
	{"fanatics", riftboundBase + " #259 12/50 CGC 9", "", 0, "", 0, "rejected|variant|0|||CGC|9|||0|[]"},
	{"fanatics", riftboundBase + " #259/298 CGC 9", "", 0, "", 0,
		"matched||653057|Foil|ogn-259-298_foil|CGC|9||number_name_set|1|[]"},
	{"fanatics", riftboundBase + " #259/24 CGC 9", "", 0, "", 0, "rejected|variant|0|||CGC|9|||0|[]"},
	{"fanatics", riftboundBase + " #259 /100 CGC 9", "", 0, "", 0, "rejected|variant|0|||CGC|9|||0|[]"},
	{"fanatics", riftboundBase + " #259 CGC 9 23/24", "", 0, "", 0, "rejected|variant|0|||CGC|9|||0|[]"},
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
		"", 0, "R01b", 0, "matched||680274|Foil|sfd-680274_foil|CGC|10||number_name_set|1|[]"},
	{"alt", "2026 Riftbound League of Legends T1 Worlds Champion Player Bundle Ambessa the Wolf #001",
		"BGS", 10, "001", 0, "ambiguous|several_cards|0|||BGS|10||number_name_set|1|[716010 716012 716013]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Release Event Prize Pack Lee Sin Ascetic PSA 9",
		"PSA", 9, "078", 0, "matched||662884|Foil|opp-662884_foil|PSA|9||number_name_set|1|[]"},
	{"fanatics", "2025 Riftbound League Of Legends LoL Origins Alt Art Lee Sin #078a PSA 10 GEM MINT",
		"PSA", 10, "078a", 0, "matched||652857|Foil|ogn-078a-298_foil|PSA|10|gemMint|number_name_set|1|[]"},
	{"fanatics", "2024 Riftbound League Of Legends LoL Promo Trial Deck Sample Physical Rune #FND-135 CGC 10 GEM",
		"CGC", 10, "FND-135", 0, "rejected|variant|0||||0|||0|[]"},
}

func TestGundamRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, gundam(t), gundamRunCases)
}

func TestRiftboundRunKeepsEveryGatesVerdict(t *testing.T) {
	expectRun(t, riftbound(t), riftboundRunCases)
}
