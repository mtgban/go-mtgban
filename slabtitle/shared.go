package slabtitle

import (
	"embed"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// What every game's matcher shares: the data files, the way titles and
// catalog names are spelled for comparison, the slab a row describes, the
// stated number and year, and the printings a catalog card is sold in.

// The data a house's wording is read through, one set of files per game
// (data/<game>_*.json). They come from the titles that failed to match or
// matched wrongly: add a line, bump the game's matcher version, and run the
// match again over the stored rows.
//
//go:embed data/*.json
var dataFiles embed.FS

const (
	// Identifier a card carries its TCGplayer product under.
	idTCGplayerProduct = "tcgplayerProductId"
	// The type of a set that hands its cards out rather than sells them.
	setTypePromo        = "promo"
	methodNumberNameSet = "number_name_set"
	languageEnglish     = "English"
	finishNormal        = "Normal"
	// The years a title can open with (reYear); a stated year outside them
	// is not read.
	minYear = 1900
	maxYear = 2099
	// A phrase taken out of a title leaves this behind, so the words either
	// side of it never read as one phrase.
	gap = "|"
	// A seam stands between words a title keeps apart (Pokemon's "#number",
	// its grade, a "+"): a phrase reads across it, a finish wording does not.
	seam = "~"
)

var (
	reNotWord  = regexp.MustCompile(`[^a-z0-9]+`)
	reIsGrader = regexp.MustCompile(`(?i)^(?:PSA/DNA|PSA|CGC|BGS|BVG|BCCG|SGC|TAG|ACE|AGS|HGA|GMA|GRAAD|MNT|ARS)$`)
	// A qualifier a grader adds to a grade: off-centre, miscut, marked,
	// stained, print defect, out of focus. The slab is priced below its grade.
	reQualifier = regexp.MustCompile(`\((?:OC|MC|MK|ST|PD|OF)\)`)
	// A stated collector number the matcher reads: the shape reNumber reads
	// after a title's "#".
	reStatedNumber = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z/_.-]*$`)
	labelPhrase    = []struct{ phrase, label string }{
		{"BLACK LABEL", LabelBlackLabel},
		{"PERFECT", LabelPerfect},
		{"PRISTINE", LabelPristine},
		{"GEM", LabelGemMint},
	}
)

// populationPatterns are the population wordings with their numbers ("Pop 4",
// "Pop 1 of 1", "None Higher"), read without regard to case
// (data/grade_words.json "patterns"). The tail gate takes them out of a
// title's tail (gradeWords.tailWords) and the parser takes them out before it
// looks for the score (parseGrade), so a count is read as neither the grade
// nor a leftover word, and the two cannot drift apart.
var populationPatterns = func() []*regexp.Regexp {
	var data struct {
		Patterns []string `json:"patterns"`
	}
	err := readData("data/grade_words.json", &data)
	if err != nil {
		panic(err)
	}
	out := make([]*regexp.Regexp, 0, len(data.Patterns))
	for _, pattern := range data.Patterns {
		out = append(out, regexp.MustCompile("(?i)"+pattern))
	}
	return out
}()

// finishesBySlug finds the catalog's printings by slug.
var finishesBySlug = func() map[string]matcher.Finish {
	out := map[string]matcher.Finish{}
	for _, finish := range matcher.Finishes {
		out[finish.Slug] = finish
	}
	return out
}()

// alias rewrites a house's wording into the catalog's.
type alias struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// setWords are the ways a title names each set, by code, longest first.
type setWords map[string][]string

// add files the ways a title names a set, sorted longest first in place,
// a phrase listed twice kept once.
func (s setWords) add(code string, named []string) {
	slices.SortStableFunc(named, func(a, b string) int { return len(b) - len(a) })
	s[code] = slices.Compact(named)
}

// named answers the phrase by which a text names a set, the longest it
// spells, "" when it names it by none.
func (s setWords) named(text, code string) string {
	for _, phrase := range s[code] {
		if hasPhrase(text, phrase) {
			return phrase
		}
	}
	return ""
}

// aliased applies the aliases to a text spelled by words, in their order,
// but not one that writes more than it reads to a text already spelling
// what it writes: "Rocket" is Team Rocket, and "Team Rocket" stays.
func aliased(text string, aliases []alias) string {
	for _, rewrite := range aliases {
		written := hasPhrase(text, rewrite.To) && !hasPhrase(rewrite.From, rewrite.To)
		if hasPhrase(text, rewrite.From) && !written {
			text = replacePhrase(text, rewrite.From, rewrite.To)
		}
	}
	return text
}

// readData reads one of the data files into the value given.
func readData(name string, into any) error {
	raw, err := dataFiles.ReadFile(name)
	if err != nil {
		return err
	}
	err = json.Unmarshal(raw, into)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// phrases spells a data list by words, longest first, so a phrase is taken
// before a shorter one inside it.
func phrases(list []string) []string {
	out := make([]string, 0, len(list))
	for _, phrase := range list {
		out = append(out, words(phrase))
	}
	slices.SortStableFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

// words spells s the way titles and catalog names are compared: lower case,
// "&" as "and", every other mark a space.
func words(s string) string {
	s = strings.ToLower(s)
	s = strings.NewReplacer("é", "e", "&", " and ", "'", "", "’", "").Replace(s)
	return strings.TrimSpace(reNotWord.ReplaceAllString(s, " "))
}

// hasPhrase reports whether the words of phrase appear in text in order and
// side by side, a seam between them or not. Both are spelled by words.
func hasPhrase(text, phrase string) bool {
	return phrase != "" && strings.Contains(" "+unseamed(text)+" ", " "+phrase+" ")
}

// without takes the first phrase out of text, leaving a gap in its place.
func without(text, phrase string) string {
	return replacePhrase(text, phrase, gap)
}

// withoutAll takes every occurrence of a phrase out of a text.
func withoutAll(text, phrase string) string {
	for hasPhrase(text, phrase) {
		text = without(text, phrase)
	}
	return text
}

// withoutEach takes every occurrence of each phrase out of a text, in order.
func withoutEach(text string, phrases []string) string {
	for _, phrase := range phrases {
		text = withoutAll(text, phrase)
	}
	return text
}

// withoutWordsOf takes out of a text every occurrence of each phrase a word
// map gives the value, longest first.
func withoutWordsOf[V comparable](text string, wordsOf map[string]V, value V) string {
	for _, phrase := range longestKeys(wordsOf) {
		if wordsOf[phrase] == value {
			text = withoutAll(text, phrase)
		}
	}
	return text
}

// replacePhrase writes with in place of the first phrase of text, read as
// hasPhrase reads it; a seam inside the phrase goes with it.
func replacePhrase(text, phrase, with string) string {
	if !hasPhrase(text, phrase) {
		return text
	}
	if !strings.Contains(text, seam) {
		return strings.TrimSpace(strings.Replace(" "+text+" ", " "+phrase+" ", " "+with+" ", 1))
	}
	fields, want := strings.Fields(text), strings.Fields(phrase)
	for start := range fields {
		end, matched := start, 0
		for end < len(fields) && matched < len(want) && fields[start] != seam {
			if fields[end] != seam && fields[end] != want[matched] {
				break
			}
			if fields[end] != seam {
				matched++
			}
			end++
		}
		if matched == len(want) {
			return strings.Join(slices.Concat(fields[:start], []string{with}, fields[end:]), " ")
		}
	}
	return text
}

// unseamed answers text without its seams.
func unseamed(text string) string {
	if !strings.Contains(text, seam) {
		return text
	}
	return strings.Join(slices.DeleteFunc(strings.Fields(text), func(word string) bool { return word == seam }), " ")
}

// singleCard reports whether a row carries what a single graded card's
// does: a collector number, the title's or the house's, and a grader.
func singleCard(row Row, parsed Parsed) bool {
	numbered := parsed.Number != "" || readNumber(row.Number) != ""
	graded := parsed.Grader != "" || reIsGrader.MatchString(strings.TrimSpace(row.Grader))
	return numbered && graded
}

// gradeDisagreement is a house grade and a title grade that differ for a
// reason the stored data has shown, which readSlab resolves for the title's.
type gradeDisagreement struct {
	grader       string
	house, title float64
}

// resolvedDisagreements are the only disagreements between a house's grade
// field and its title that readSlab settles. The evidence (owner, 2026-12-01):
// Fanatics lists old-scale CGC "9.5 GEM MINT" slabs as 10 in its grade field,
// three slab photos showed 9.5 on the label, and all 25 disagreements in the
// stored rows are this one. The rescale is CGC's, not the house's, so the
// house is not part of the key. Any other disagreement is not evidenced: the
// row is refused with ReasonGradeMismatch, as a title of another grader is.
var resolvedDisagreements = []gradeDisagreement{
	{grader: "CGC", house: 10, title: 9.5},
}

// readSlab reads the grader, grade and label: the house's own grader and
// grade where it states them, the title's otherwise. Where both state a grade
// and the two differ, the title's is taken only for a resolvedDisagreements
// case (the verdict then carries ReasonGradeMismatch beside its matched
// status); any other is refused with ReasonGradeMismatch and an empty
// verdict (no grader, grade or label). A grader that differs is refused with
// the same reason and hands back the house's grader alone. It answers the reason a row cannot be filed as
// a graded card, "" when it can.
func readSlab(row Row, parsed Parsed) (Verdict, string) {
	var out Verdict
	house := strings.ToUpper(strings.TrimSpace(row.Grader))
	if !reIsGrader.MatchString(house) {
		// "Other Approved" and the like say a grader exists, not which.
		house = ""
	}
	out.Grader = house
	if out.Grader == "" {
		out.Grader = parsed.Grader
	}
	if out.Grader == "" {
		return out, ReasonNotGraded
	}
	if house != "" && parsed.Grader != "" && house != parsed.Grader {
		// The title's score belongs to the title's grader, not the house's.
		// This refusal hands back the grader (the house's) and nothing else;
		// it has always done so, and stored verdicts of a game that keeps it
		// (Gundam) carry it, so it stays.
		return out, ReasonGradeMismatch
	}
	if reQualifier.MatchString(row.Title) {
		return out, ReasonQualifiedGrade
	}
	out.Grade = parsed.Score
	if out.Grade == 0 {
		out.Grade = row.Grade
	}
	disagree := row.Grade != 0 && parsed.Score != 0 && row.Grade != parsed.Score
	if disagree && !slices.Contains(resolvedDisagreements, gradeDisagreement{out.Grader, row.Grade, parsed.Score}) {
		// No slab is handed back: not the grader, grade or label, so no game
		// can store one for a row whose grade is in doubt.
		return Verdict{}, ReasonGradeMismatch
	}
	if out.Grade == 0 {
		// AUTH, ALTERED: a slab that says the card is real and no more.
		return out, ReasonNoGrade
	}
	out.GradeLabel = gradeLabel(parsed.Label)
	if disagree {
		// The house's field disagrees in a case the data resolves; the title's
		// grade was taken above.
		out.Reason = ReasonGradeMismatch
	}
	return out, ""
}

// gradeLabel turns a title's grade words into the label the site reads, ""
// for a grade that carries none.
func gradeLabel(label string) string {
	for _, known := range labelPhrase {
		if strings.Contains(label, known.phrase) {
			return known.label
		}
	}
	return ""
}

// printingsOf lists the printings a card is sold in. The catalog keys each
// by its own name and again by a bare "foil" or "nonfoil"; the card's own
// name for a printing is kept over the bare one.
func printingsOf(card *matcher.Card) []matcher.Finish {
	bare := func(slug string) bool { return slug == matcher.FinishFoil || slug == matcher.FinishNonfoil }
	byID := map[string]string{}
	for slug, id := range card.FoilUUIDs {
		current, seen := byID[id]
		if !seen || (bare(current) && !bare(slug)) {
			byID[id] = slug
		}
	}
	var out []matcher.Finish
	for _, slug := range byID {
		finish, known := finishesBySlug[slug]
		if known {
			out = append(out, finish)
		}
	}
	slices.SortFunc(out, func(a, b matcher.Finish) int { return strings.Compare(a.Slug, b.Slug) })
	return out
}

// disagreement is the verdict for a row whose stated number disagrees with a
// number its title carries (other is what that number reads to, titled the
// same when it was the title's "#number"): number_mismatch, unless both
// numbers end the same unmatched way for another reason. Then the numbers
// are not what stands between the row and a match, and that reason is kept,
// with both numbers' candidates.
func disagreement(base, other Verdict, titled *Verdict, stated Verdict) Verdict {
	if stated.Status != Matched && other.Status == stated.Status && other.Reason == stated.Reason {
		out := stated
		out.Candidates = candidatesOf(&other, &stated)
		return out
	}
	return numberMismatch(base, titled, stated)
}

// numberMismatch is the verdict for a stated number that disagrees with the
// title's: Ambiguous, listing what the title's number matched (when it
// was read) and what the stated one would have.
func numberMismatch(base Verdict, titled *Verdict, stated Verdict) Verdict {
	return ambiguous(base, ReasonNumberMismatch, candidatesOf(titled, &stated))
}

// candidatesOf lists, once each and sorted, the products the verdicts given
// matched or left as candidates; a nil verdict is skipped.
func candidatesOf(verdicts ...*Verdict) []int64 {
	var candidates []int64
	for _, decided := range verdicts {
		if decided == nil {
			continue
		}
		if decided.Status == Matched {
			candidates = append(candidates, decided.ProductID)
		}
		candidates = append(candidates, decided.Candidates...)
	}
	slices.Sort(candidates)
	return slices.Compact(candidates)
}

// readNumber reads a collector number a house states as the parser reads a
// title's: a "#" before it and a trailing mark are dropped, and what is left
// must have the shape of a title's number and a digit. It answers "" for one
// that cannot be read ("N/A", "No. 93"), which is then ignored, never a
// reason to refuse the row.
func readNumber(stated string) string {
	number := strings.TrimRight(strings.TrimPrefix(strings.TrimSpace(stated), "#"), ".-_/")
	if !reStatedNumber.MatchString(number) || !strings.ContainsAny(number, "0123456789") {
		return ""
	}
	return number
}

// statedYear answers the year the near-year rule reads: the one the house
// states where it is a year a title could open with, the title's otherwise.
func statedYear(stated, titled int) int {
	if stated < minYear || stated > maxYear {
		return titled
	}
	return stated
}

// gradeWords are how a title's tail spells the grade (data/grade_words.json).
type gradeWords struct {
	// beside are the grade words a grader writes directly beside the grader
	// or the grade, with the grades each fits ("gem mint" a 9.5 or a 10,
	// "pr" a 1), longest first.
	beside []gradePhrase
	// anywhere are the grader's phrases that may stand anywhere in the tail
	// ("black label", "true gem", an MBA certification), spelled by words.
	anywhere []string
	// notTheCard are slab words for a card that is no longer the printed
	// card ("Altered"), spelled by words.
	notTheCard []string
}

// gradePhrase is a grade word, spelled by words, and the grades it fits.
type gradePhrase struct {
	phrase string
	grades []float64
}

// reTailToken reads a tail's words, a grade's decimals kept whole ("9.5").
var reTailToken = regexp.MustCompile(`[a-z0-9]+(?:\.[0-9]+)?`)

// readGradeWords loads data/grade_words.json.
func readGradeWords() (gradeWords, error) {
	var data struct {
		Beside     map[string][]float64 `json:"beside_grade"`
		Anywhere   []string             `json:"anywhere"`
		NotTheCard []string             `json:"not_the_card"`
	}
	err := readData("data/grade_words.json", &data)
	if err != nil {
		return gradeWords{}, err
	}
	var out gradeWords
	for _, phrase := range slices.Sorted(maps.Keys(data.Beside)) {
		out.beside = append(out.beside, gradePhrase{words(phrase), data.Beside[phrase]})
	}
	slices.SortStableFunc(out.beside, func(a, b gradePhrase) int { return len(b.phrase) - len(a.phrase) })
	out.anywhere = phrases(data.Anywhere)
	out.notTheCard = phrases(data.NotTheCard)
	return out, nil
}

// tailWords spells the words of a title's tail (Parsed.Tail) that are not
// the grade's (the title's own and the house's, which may differ), so a matcher reads them as it reads the body's: "PSA 10
// Japanese" or "PSA 10 - Manga Alternate Art" says what the same words
// before the grader would. Taken out are the population wordings and the
// grader's phrases that may stand anywhere, then, from the tail's start,
// the grade itself and the grade words that fit it ("PSA GEM MT 10", "PSA
// 10 GEM MINT", "PSA 1 PR"). A grade word out of that place or beside
// another grade ("PSA 10 PR"), a parenthesised count and any other number
// stay.
func (g gradeWords) tailWords(tail string, grades ...float64) string {
	for _, pattern := range populationPatterns {
		tail = pattern.ReplaceAllString(tail, " ")
	}
	tail = strings.NewReplacer("'", "", "’", "", "é", "e").Replace(strings.ToLower(tail))
	text := strings.Join(reTailToken.FindAllString(tail, -1), " ")
	text = withoutEach(text, g.anywhere)
	fields := strings.Fields(text)
	at, graded := 0, false
	for at < len(fields) {
		if fields[at] == gap {
			at++
			continue
		}
		score, err := strconv.ParseFloat(fields[at], 64)
		if err == nil && !graded && score != 0 && slices.Contains(grades, score) {
			at, graded = at+1, true
			continue
		}
		length := g.besideAt(fields[at:], grades)
		if length == 0 {
			break
		}
		at += length
	}
	return strings.Join(slices.DeleteFunc(fields[at:], func(word string) bool { return word == gap }), " ")
}

// besideAt answers how many words of the fields given, from the first, are
// a grade word that fits one of the grades, 0 for none.
func (g gradeWords) besideAt(fields []string, grades []float64) int {
	for _, known := range g.beside {
		spelled := strings.Fields(known.phrase)
		if len(spelled) <= len(fields) && slices.Equal(spelled, fields[:len(spelled)]) &&
			slices.ContainsFunc(grades, func(grade float64) bool { return slices.Contains(known.grades, grade) }) {
			return len(spelled)
		}
	}
	return 0
}

// alters reports whether a title, spelled by words, calls its card altered
// (notTheCard): the slab holds no longer the printed card.
func (g gradeWords) alters(whole string) bool {
	return slices.ContainsFunc(g.notTheCard, func(phrase string) bool { return hasPhrase(whole, phrase) })
}
