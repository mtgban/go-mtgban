package slabtitle

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// The helpers every game's matcher calls the same way: the verdicts a gate
// answers, the rejects file, the order phrases are tried in, the products a
// list of cards names, and the site's own resolution of a chosen printing.

// rejectsFile is a game's data/<game>_rejects.json: what marks a row as no
// single card of a set (ReasonNonSetProduct).
type rejectsFile struct {
	// Phrases are words for a product that is no single card of the game:
	// sealed product, a lot, another game.
	Phrases []string `json:"phrases"`
	// Patterns are regular expressions, read without regard to case, for a
	// lot of several cards ("(24 Packs)").
	Patterns []string `json:"patterns"`
	// NotCardNumbersAfter are words after which a "#" number is no card's
	// ("Deck #30", "Pop #3").
	NotCardNumbersAfter []string `json:"not_card_numbers_after"`
}

// answer sets a verdict's status and reason, its candidates untouched.
func answer(verdict Verdict, status Status, reason string) Verdict {
	verdict.Status, verdict.Reason = status, reason
	return verdict
}

// ambiguous answers a verdict Ambiguous for the reason, listing the
// candidates.
func ambiguous(verdict Verdict, reason string, candidates []int64) Verdict {
	verdict.Status, verdict.Reason, verdict.Candidates = Ambiguous, reason, candidates
	return verdict
}

// ambiguousAmong is ambiguous, or Unmatched no_card where there is no
// candidate to list: none of the cards left is a product TCGplayer sells.
func ambiguousAmong(verdict Verdict, reason string, candidates []int64) Verdict {
	if len(candidates) == 0 {
		verdict.Status, verdict.Reason, verdict.Candidates = Unmatched, ReasonNoCard, nil
		return verdict
	}
	return ambiguous(verdict, reason, candidates)
}

// refusal answers a fresh Rejected verdict for the reason, keeping only the
// slab read into the verdict given.
func refusal(slab Verdict, reason string) Verdict {
	return Verdict{Status: Rejected, Reason: reason, Grader: slab.Grader, Grade: slab.Grade, GradeLabel: slab.GradeLabel}
}

// inLanguage answers a verdict for a title that names a language other than
// English ("" for none): a match stands, as the catalog sells the product in
// that language, and anything else is the language's refusal.
func inLanguage(verdict Verdict, language string) Verdict {
	if language == "" || verdict.Status == Matched {
		return verdict
	}
	return refusal(verdict, ReasonLanguage)
}

// longestFirst sorts phrases longest first, phrases of one length in order,
// and answers the list it sorted in place.
func longestFirst(list []string) []string {
	slices.Sort(list)
	slices.SortStableFunc(list, func(a, b string) int { return len(b) - len(a) })
	return list
}

// longestKeys answers a word map's phrases, longest first (longestFirst).
func longestKeys[V any](list map[string]V) []string {
	return longestFirst(slices.Collect(maps.Keys(list)))
}

// sold is a catalog card of a game's index: the TCGplayer product it is
// sold under, 0 for a printing TCGplayer does not sell.
type sold interface {
	productID() int64
}

// productsOf answers the distinct TCGplayer products of the cards given,
// sorted; a printing TCGplayer does not sell has none to list.
func productsOf[C sold](cards []C) []int64 {
	var out []int64
	for _, candidate := range cards {
		product := candidate.productID()
		if product != 0 && !slices.Contains(out, product) {
			out = append(out, product)
		}
	}
	slices.Sort(out)
	return out
}

// joinGraderWords joins the words of the names and labels the patterns
// find, which hold a grader's name, so no grader is read out of them.
func joinGraderWords(title string, graderWords []*regexp.Regexp) string {
	for _, kind := range graderWords {
		title = kind.ReplaceAllStringFunc(title, func(found string) string {
			return strings.Join(strings.Fields(found), "-")
		})
	}
	return title
}

// languageIn answers the language other than English a title spelled by
// words names, trying the phrases longest first; "" for none.
func languageIn(whole string, languages map[string]string) string {
	for _, phrase := range longestKeys(languages) {
		if languages[phrase] != languageEnglish && hasPhrase(whole, phrase) {
			return languages[phrase]
		}
	}
	return ""
}

// printedAs answers the verdict for the product chosen: its one printing,
// or the one the title's printing word names ("" for none), resolved
// through the site's own call (settle).
func printedAs(b *matcher.Backend, verdict Verdict, product int64, card *matcher.Card, printing string) Verdict {
	var options []matcher.Finish
	for _, finish := range printingsOf(card) {
		if printing == "" || finish.TCGplayer == printing {
			options = append(options, finish)
		}
	}
	if len(options) != 1 {
		return ambiguous(verdict, ReasonPrinting, []int64{product})
	}
	finish := options[0]
	return settle(b, verdict, product, finish.TCGplayer, card.FoilUUIDs[finish.Slug])
}

// settle answers the verdict for a product and the printing chosen for it,
// TCGplayer's name for the printing and the uuid it must resolve to. The
// site resolves a stored match with this very call; a printing it cannot
// resolve, or resolves to another uuid, must not be stored and leaves the
// row Ambiguous for its printing.
func settle(b *matcher.Backend, verdict Verdict, product int64, printing, want string) Verdict {
	cardID, err := b.Match(&matcher.InputCard{
		ID:     strconv.FormatInt(product, 10),
		Finish: printing,
		Foil:   printing != finishNormal,
	})
	if err != nil || cardID == "" || cardID != want {
		return ambiguous(verdict, ReasonPrinting, []int64{product})
	}
	verdict.Status = Matched
	verdict.ProductID, verdict.Printing, verdict.CardID = product, printing, cardID
	return verdict
}
