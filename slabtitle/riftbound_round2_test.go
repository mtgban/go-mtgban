package slabtitle

import (
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	gallery "github.com/mtgban/go-mtgban/matcher/riftbound"
)

// checkRiftboundAt is checkRiftbound for rows of the house given.
func checkRiftboundAt(t *testing.T, r *Riftbound, source string, cases []riftboundCase) {
	t.Helper()
	for _, tt := range cases {
		input := row(tt.title)
		input.Source, input.Number = source, tt.number
		got := r.Match(input)
		if got.Status != tt.status || got.ProductID != tt.product || got.Printing != tt.printing || got.Reason != tt.reason {
			t.Errorf("%s %q (stated %q):\n got %s %d %q %q (candidates %v)\nwant %s %d %q %q", source, tt.title, tt.number,
				got.Status, got.ProductID, got.Printing, got.Reason, got.Candidates, tt.status, tt.product, tt.printing, tt.reason)
		}
	}
}

// Alt's stated number copies its title's, so it is no evidence of a star
// or its absence: on a number with a signed twin, an Alt title that does
// not call the copy signed is refused whatever it states. Alt's
// "Spiritforged Overnumber Yone #233", stated "233", was photographed as
// the signed #233* (sale 0f4b715a-a56e-4bd1-bda7-21a976d2f577).
func TestRiftboundReadsAltsStatedNumberAsTheTitles(t *testing.T) {
	r := riftbound(t)
	const yone = "2026 Riftbound League of Legends Spiritforged Overnumber Yone #233"
	input := row(yone)
	input.Source, input.Number, input.Grader, input.Grade = "alt", "233", "BGS", 10
	got := r.Match(input)
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{666468, 666469}) {
		t.Errorf("Alt Yone #233: got %s %s %v, want ambiguous variant [666468 666469]", got.Status, got.Reason, got.Candidates)
	}
	checkRiftboundAt(t, r, "alt", []riftboundCase{
		{yone + " PSA 10", "233", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Spiritforged Signature Overnumber Yone #233 PSA 10", "233", Matched, 666469, "Foil", ""},
		{yone + "* PSA 10", "233*", Matched, 666469, "Foil", ""},
		// A star only Alt's stated number carries is no evidence.
		{"2025 Riftbound League Of Legends Origins Overnumber Ahri #303 PSA 10", "303*", Ambiguous, 0, "", ReasonNumberMismatch},
	})
	checkRiftboundAt(t, r, "fanatics", []riftboundCase{
		{yone + " PSA 10", "233", Matched, 666468, "Foil", ""},
		{"2025 Riftbound League Of Legends Origins Overnumber Ahri #303 PSA 10", "303*", Matched, 653102, "Foil", ""},
	})
}

// A symbol beside a number that is no known star form refuses; ☆ and ⭐ are
// star forms.
func TestRiftboundRefusesAnUnknownSymbolBesideANumber(t *testing.T) {
	plain := func(number string) string {
		return "2026 Riftbound League of Legends Spiritforged Overnumber Ahri " + number + " PSA 10"
	}
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{plain("#227⭐"), "", Matched, 664913, "Foil", ""},
		{plain("#227☆"), "", Matched, 664913, "Foil", ""},
		{plain("#227⭐"), "227", Ambiguous, 0, "", ReasonNumberMismatch},
		{plain("#227✪"), "227", Ambiguous, 0, "", ReasonVariant},
		{plain("#227 ✪"), "", Ambiguous, 0, "", ReasonVariant},
		{plain("#227"), "227✪", Ambiguous, 0, "", ReasonVariant},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 CGC 9 MINT", "197✪", Ambiguous, 0, "", ReasonVariant},
	})
}

// The publisher's code names a set: a code whose set is not the product's
// is a number mismatch, in the title or the stated number.
func TestRiftboundReadsThePublishersSet(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League of Legends Spiritforged Overnumber Ahri #227 PSA 10", "OGN-227/298", Ambiguous, 0, "", ReasonNumberMismatch},
		{"2025 Riftbound League Of Legends Origins Overnumber Ahri #303 PSA 10", "SFD-303*/221", Ambiguous, 0, "", ReasonNumberMismatch},
		{"2026 Riftbound League of Legends Spiritforged Overnumber Ahri #SFD-227*/221 PSA 10", "", Matched, 664913, "Foil", ""},
		{"2026 Riftbound League of Legends Spiritforged Overnumber Ahri #OGN-227*/298 PSA 10", "", Ambiguous, 0, "", ReasonNumberMismatch},
		{"2026 Riftbound League of Legends Spiritforged Overnumber Ahri #SFD-227*/221 PSA 10", "OGN-227*/298", Ambiguous, 0, "", ReasonNumberMismatch},
		{"2026 Riftbound League of Legends Spiritforged Overnumber Ahri #227* PSA 10", "SFD-227*/221", Matched, 664913, "Foil", ""},
	})
}

// A fraction is the card number over its run only where the run is that of
// a set the title names; anything else is a serial.
func TestRiftboundReadsOnlyTheNamedSetsRun(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197/298 CGC 9 MINT", "", Matched, 652987, "Foil", ""},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197/221 CGC 9 MINT", "", Ambiguous, 0, "", ReasonVariant},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197/24 CGC 9 MINT", "", Ambiguous, 0, "", ReasonVariant},
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 12/24 CGC 9 MINT", "", Ambiguous, 0, "",
			ReasonVariant},
		{"2026 Riftbound League of Legends Spiritforged Signature Overnumber Ahri #227* 1/221 PSA 10", "", Ambiguous, 0,
			"", ReasonVariant},
	})
}

// A signed copy the gallery gives no subtitle takes its unsigned twin's.
func TestRiftboundGivesASignedCopyItsTwinsSubtitle(t *testing.T) {
	checkRiftbound(t, riftbound(t), []riftboundCase{
		{"2026 Riftbound League of Legends Radiance Heartsteel Signature Kayn Unleashed #182* PSA 10", "", Matched, 724659, "Foil", ""},
		{"2026 Riftbound League of Legends Radiance Heartsteel Overnumbered Kayn Unleashed #182 PSA 10", "182", Matched, 721356, "Foil", ""},
	})
}

// A catalog with no subtitles is read without them: a title naming a
// champion's epithet is left with words nothing explains, and one naming the
// champion alone still matches.
func TestRiftboundReadsACatalogWithoutSubtitles(t *testing.T) {
	fixture := func(subtitle string) string {
		return `{"data": {"pageProps": {"page": {"blades": [{
			"type": "riftboundCardGallery",
			"sets": {"items": [{"id": "OGN", "name": "Origins", "baseSetSize": 298, "releaseDate": "2025-10-31"}]},
			"cards": {"items": [{
				"id": "ogn-202", "name": "Jinx", ` + subtitle + `"number": "202", "setCode": "OGN",
				"cardType": {"type": [{"id": "unit"}]}, "tags": {"tags": ["Jinx"]},
				"rarity": {"value": {"id": "epic"}}, "externalLinks": {"tcgPlayerId": 652993},
				"printings": [{"finish": "Foil", "id": "ogn-202_foil"}]
			}]}
		}]}}}}`
	}
	const epithet = "2025 Riftbound League Of Legends LoL Origins Epic Jinx Rebel #202 CGC 10 GEM MINT"
	const plain = "2025 Riftbound League Of Legends LoL Origins Epic Jinx #202 CGC 10 GEM MINT"
	b, err := gallery.Load(strings.NewReader(fixture("")))
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRiftbound(b)
	if err != nil {
		t.Fatalf("NewRiftbound: %v", err)
	}
	checkRiftbound(t, r, []riftboundCase{
		{epithet, "", Ambiguous, 0, "", ReasonUnexplained},
		{plain, "", Matched, 652993, "Foil", ""},
	})
	b, err = gallery.Load(strings.NewReader(fixture(`"subtitle": "Rebel", `)))
	if err != nil {
		t.Fatal(err)
	}
	r, err = NewRiftbound(b)
	if err != nil {
		t.Fatalf("NewRiftbound: %v", err)
	}
	checkRiftbound(t, r, []riftboundCase{
		{epithet, "", Matched, 652993, "Foil", ""},
		{plain, "", Matched, 652993, "Foil", ""},
	})
	_, err = NewRiftbound(matcher.NewBackend(matcher.IDSpaceTCGplayer))
	if err != nil {
		t.Errorf("an empty catalog: %v", err)
	}
}

// Every overnumbered copy is read as Yone #233 is, whether or not
// the catalog lists a signed twin under it: an overnumbered title that does
// not call the copy signed matches the unsigned product only beside
// Fanatics' own stated number without the star. The catalog files the
// signed Jarvan IV of Radiance as "Jarvan IV, Exemplar of Demacia" #179*,
// not #176*, and lists no signed Ekko at all; neither is evidence that the
// slab is unsigned. A title in the run's overnumbered range that leaves out
// the word is read the same.
func TestRiftboundNeedsTheStatedNumberOnEveryOvernumberedCard(t *testing.T) {
	r := riftbound(t)
	const (
		jarvan = "2026 Riftbound League of Legends Radiance Overnumber Jarvan IV #176"
		ekko   = "2026 Riftbound League of Legends Radiance Overnumber Ekko #177"
	)
	checkRiftboundAt(t, r, "alt", []riftboundCase{
		{jarvan + " PSA 10", "176", Ambiguous, 0, "", ReasonVariant},
		{ekko + " PSA 10", "177", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Radiance Ekko #177 PSA 10", "177", Ambiguous, 0, "", ReasonVariant},
		// A number within the run is not overnumbered.
		{"2025 Riftbound League Of Legends LoL Origins Teemo #197 PSA 10", "197", Matched, 652987, "Foil", ""},
	})
	checkRiftboundAt(t, r, "goldin", []riftboundCase{
		{jarvan + " PSA 10", "", Ambiguous, 0, "", ReasonVariant},
	})
	checkRiftbound(t, r, []riftboundCase{
		{"2026 Riftbound League of Legends Radiance Overnumbered Jarvan IV #176 PSA 10 GEM MINT", "", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Radiance Overnumbered Jarvan IV #176 PSA 10 GEM MINT", "176", Matched, 722306, "Foil", ""},
		{"2026 Riftbound League of Legends Radiance Overnumbered Ekko #177 PSA 10 GEM MINT", "", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Radiance Overnumbered Ekko #177 PSA 10 GEM MINT", "177", Matched, 723382, "Foil", ""},
		{"2026 Riftbound League of Legends Radiance Ekko #177 PSA 10 GEM MINT", "", Ambiguous, 0, "", ReasonVariant},
		{"2026 Riftbound League of Legends Radiance Ekko #177 PSA 10 GEM MINT", "177", Matched, 723382, "Foil", ""},
		// Fanatics' stated number with the star is the signed copy's.
		{"2026 Riftbound League of Legends Radiance Overnumbered Jarvan IV #176 PSA 10 GEM MINT", "176*", Unmatched, 0, "", ReasonNoCard},
	})
	got := r.Match(row("2026 Riftbound League of Legends Radiance Overnumbered Ekko #177 PSA 10 GEM MINT"))
	if !slices.Equal(got.Candidates, []int64{723382}) {
		t.Errorf("Ekko #177 candidates %v, want [723382]", got.Candidates)
	}
	// A title naming the signed copy still matches it.
	checkRiftboundAt(t, r, "alt", []riftboundCase{
		{"2026 Riftbound League of Legends Radiance Signature Overnumber Jarvan IV Exemplar of Demacia #179* PSA 10", "179*", Matched, 724641, "Foil", ""},
	})
}
