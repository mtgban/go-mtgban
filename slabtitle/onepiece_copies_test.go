package slabtitle

import (
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
)

// A promotion label with a plain copy and an alternate art of the number
// names neither: a house's "Alt Art" on a promo is no evidence between them,
// and by the same premise its absence is none either.
func TestOnePieceAPromosPlainCopyIsNotChosenBySilence(t *testing.T) {
	o := onePiece(t)
	for _, title := range []string{
		"2025 One Piece Seven Warlords Binder Set Boa Hancock #OP07-051 CGC 10 GEM MINT",
		"2025 One Piece Seven Warlords Binder Set Alt Art Boa Hancock #OP07-051 CGC 10 GEM MINT",
	} {
		got := o.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{648100, 648101}) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant [648100 648101]", title, got.Status, got.Reason, got.ProductID, got.Candidates)
		}
	}
	// A Binder Set number with one copy keeps it.
	checkOnePiece(t, o, []onePieceCase{
		{"2025 One Piece Seven Warlords Of The Sea Promo Binder Trafalgar Law #OP07-047 BGS 10 PRISTINE", Matched, 648094, "Foil", ""},
	})
}

// "Alt Art" names no alternate art of a number where another alternate art
// of the set carries a tag more the title did not name: Kingdoms of Intrigue
// holds Sabo's OP04-083 as an alternate art and as its manga copy.
func TestOnePieceAltArtIsNoCopyBesideAnAltArtWithATagMore(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2023 One Piece Kingdoms of Intrigue Alt Art Sabo #OP04-083 PSA 10", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Kingdoms of Intrigue Manga Alt Art Sabo #OP04-083 PSA 10", Matched, 516558, "Foil", ""},
	})
}

// A label named in part matches a copy only where no other copy of the
// number carries every tag the title named: the excusable data says a CS
// Top Player Pack is the one of its number, and the code holds it to that
// should the catalog add another season's. Every Top Player Pack the
// catalog lists sits beside a card set or a placing copy, so the number here
// is made up (ST99-001).
func TestOnePieceAnExcusedTagNamesTheOnlyCopyThatFits(t *testing.T) {
	const title = "2025 One Piece Promo Top Player Pack Buggy #ST99-001 PSA 10"
	add := func(o *OnePiece, product string, tags ...string) {
		o.addCard(&matcher.Card{
			Name:        "Buggy",
			Language:    languageEnglish,
			Number:      "ST99-001",
			PromoTypes:  tags,
			Identifiers: map[string]string{idTCGplayerProduct: product},
		}, "OP-PR", 2025, true)
	}
	o := ownMatcher(t, matcher.GameOnePiece, NewOnePiece)
	add(o, "999999901", "cs", "topplayerpack", "2526")
	// Alone it is settled on, and refused only where the site resolves its
	// printing, which knows no made-up product.
	checkOnePiece(t, o, []onePieceCase{{title, Ambiguous, 0, "", ReasonPrinting}})
	// Another season's Top Player Pack fits the title as well: "cs" and the
	// season are excused, and so tell the two apart no more than the title.
	add(o, "999999902", "cs", "topplayerpack", "2627")
	got := o.Match(row(title))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{999999901, 999999902}) {
		t.Errorf("with a second Top Player Pack: got %s %s %d %v, want ambiguous variant [999999901 999999902]", got.Status, got.Reason, got.ProductID, got.Candidates)
	}
	// So does a card set beside it, whatever its season (SpecialCopies).
	o = onePiece(t)
	add(o, "999999901", "cs", "topplayerpack", "2526")
	add(o, "999999903", "cs", "finalistcardset", "25261")
	got = o.Match(row(title))
	if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, []int64{999999901, 999999903}) {
		t.Errorf("with a card set: got %s %s %d %v, want ambiguous variant [999999901 999999903]", got.Status, got.Reason, got.ProductID, got.Candidates)
	}
}

// The Tournament Pack and its Winner Pack are one promotion the catalog
// slices otherwise ("tournamentpack" and "winnerpack"): a title silent on
// "Winner" names neither, as the Heroines Battle Pack does not.
func TestOnePieceATournamentPackIsNoCopyBesideItsWinnerPack(t *testing.T) {
	checkOnePiece(t, onePiece(t), []onePieceCase{
		{"2023 One Piece Promo Tournament Pack Volume 5 SR Kaido #ST04-003 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant},
		{"2026 One Piece Promo Tournament Pack Vol. 2 Shanks #P-104 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonVariant},
		{"2026 One Piece English Tournament Pack Vol.2 Promo Sabo #P-105 CGC 10 GEM MINT", Ambiguous, 0, "", ReasonVariant},
		{"2026 One Piece English Tournament Pack Vol.2 Promo Monkey D. Luffy #P-106 CGC 10 PRISTINE", Ambiguous, 0, "", ReasonVariant},
		{"2023 One Piece Tournament Pack Volume 6 #044 Kaya - PSA GEM MT 10", Ambiguous, 0, "", ReasonVariant},
		// "Winner" names the winner's copy.
		{"2026 One Piece Promo Winner Pack '26 Vol. 2 Alt Art Shanks #P-104 BGS 9.5 GEM MINT", Matched, 684305, "Foil", ""},
		{"2026 One Piece Tournament Promo Winner Pack Volume 2 Nami #P-102 CGC 10 GEM MINT", Matched, 684303, "Foil", ""},
	})
}

// The CS Top Player Pack is one promotion with its Finalist and Winner Card
// Sets, each a copy under its own label and season spelling: a title naming
// the Top Player Pack and neither card set names no copy beside them.
func TestOnePieceATopPlayerPackIsNoCopyBesideItsCardSets(t *testing.T) {
	o := onePiece(t)
	for title, want := range map[string][]int64{
		"2025 One Piece Promo CS 25-26 Top Player Pack Monkey D. Luffy #OP07-109 PSA 10":     {649657, 649673},
		"2025 One Piece Promo CS 25-26 Vol 2 Top Player Pack Koala #P-069 PSA 10":            {668433, 668434, 668435},
		"2025 One Piece Promo CS 2526 Vol. 2 Top Player Pack Vinsmoke Sora #OP06-063 PSA 10": {668421, 668422, 668423},
		"2026 One Piece Promo CS 2627 Vol 1 Top Player Pack Scopper Gaban #OP13-067 PSA 10":  {710252, 710272, 710273},
	} {
		got := o.Match(row(title))
		if got.Status != Ambiguous || got.Reason != ReasonVariant || !slices.Equal(got.Candidates, want) {
			t.Errorf("%q: got %s %s %d %v, want ambiguous variant %v", title, got.Status, got.Reason, got.ProductID, got.Candidates, want)
		}
	}
	checkOnePiece(t, o, []onePieceCase{
		// The card set named keeps its copy (read only by the catalog's season
		// spelling, as before).
		{"2025 One Piece Promo CS 25261 Finalist Card Set Monkey D. Luffy #OP07-109 PSA 10", Matched, 649657, "Foil", ""},
		{"2025 One Piece Promo CS 25262 Winner Card Set Koala #P-069 PSA 10", Matched, 668435, "Foil", ""},
		// ST17-003 holds a CS 25-26 Finalist Card Set beside its Top Player Pack.
		{"2025 One Piece Card Game Promos Top Player Pack Buggy #ST17-003 PSA 10", Ambiguous, 0, "", ReasonVariant},
	})
}

// A tag is special by its whole words, as the patterns read them: "top" of a
// placing, never of "Top Player Pack" or "Box Topper".
func TestOnePieceSpecialTags(t *testing.T) {
	o := onePiece(t)
	for _, tag := range []string{
		"winner", "winnerpack", "winnercardset", "finalist", "finalistcardset", "participant", "participationpack",
		"champion", "championcardset", "championship", "storechampionship", "trophycard", "judge", "judgepack",
		"place", "1stplace", "2ndplace", "3rdplace", "top8", "top16", "top64", "signature", "odastampedsignature",
		"goldstampedsignature", "goldstamped", "anniversarystampedpromo", "stamp", "gold", "silver", "preerrata",
		"alphapreerrata", "betapreerrata", "serialnumbered", "prize",
	} {
		if !o.special(tag) {
			t.Errorf("special(%q) = false, want true", tag)
		}
	}
	for _, tag := range []string{
		"topplayerpack", "boxtopper", "tournamentpack", "eventpack", "illustrationbox", "cs", "2526", "vol1", "alternateart",
	} {
		if o.special(tag) {
			t.Errorf("special(%q) = true, want false", tag)
		}
	}
}

// A label is a special copy of another the catalog slices otherwise
// (SpecialCopies), its tags compared in any order. A label with tags more
// ("cs topplayerpack finalist 2023") is unsettled's superset, not this.
func TestOnePieceMoreBySpecial(t *testing.T) {
	o := onePiece(t)
	for _, tt := range []struct {
		label, more []string
		want        bool
	}{
		{[]string{"heroinesbattlepack"}, []string{"heroinesbattle", "winnerpack"}, true},
		{[]string{"tournamentpack", "vol5"}, []string{"winnerpack", "vol5"}, true},
		{[]string{"vol5", "tournamentpack"}, []string{"vol5", "winnerpack"}, true},
		{[]string{"releaseevent", "eventpack"}, []string{"releaseevent", "winnerpack"}, true},
		// The Top Player Pack's card sets, whatever their season's spelling.
		{[]string{"cs", "topplayerpack", "2526"}, []string{"cs", "finalistcardset", "25261"}, true},
		{[]string{"cs", "topplayerpack", "2627vol1"}, []string{"winnercardset", "vol1"}, true},
		// A Top Player Pack copy that is already special is no plain one.
		{[]string{"cs", "topplayerpack", "winner", "2023"}, []string{"cs", "finalistcardset", "2023"}, false},
		// Tags more are the superset's.
		{[]string{"sp"}, []string{"sp", "gold"}, false},
		// Not the same promotion.
		{[]string{"tournamentpack", "vol5"}, []string{"winnerpack", "vol6"}, false},
		{[]string{"tournamentpack", "vol5"}, []string{"tournamentpack", "vol5"}, false},
		{[]string{"cs", "eventpack"}, []string{"cs", "topplayerpack"}, false},
		{[]string{"releaseevent"}, []string{"releaseevent", "alternateart"}, false},
	} {
		if got := o.moreBySpecial(tt.label, tt.more); got != tt.want {
			t.Errorf("moreBySpecial(%v, %v) = %v, want %v", tt.label, tt.more, got, tt.want)
		}
	}
}
