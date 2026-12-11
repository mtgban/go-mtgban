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
	"github.com/mtgban/go-mtgban/mtgban"
)

// What every game's matcher shares: the data files, the way titles and
// catalog names are spelled for comparison, the slab a row describes, the
// stated number and year, and the printings a catalog card is sold in.

// The data a house's wording is read through, one set of files per game
// (data/<game>_*.json). A line changed is a matcher version bumped and the
// match re-run over the stored rows.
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
	// houses are the auction houses whose rows are matched, as the rows name
	// them (Row.Source).
	houses    = []string{"alt", "fanatics", "goldin"}
	reNotWord = regexp.MustCompile(`[^a-z0-9]+`)
	// wordSpelling folds what words spells apart from letters and digits.
	wordSpelling = strings.NewReplacer("é", "e", "&", " and ", "'", "", "’", "")
	reIsGrader   = regexp.MustCompile(`(?i)^(?:` + graderNames + `)$`)
	// A qualifier a grader adds to a grade: off-centre, miscut, marked,
	// stained, print defect, out of focus. The slab is priced below its grade.
	// A tail carries it in brackets anywhere, in any case, or bare right after
	// the grade in capitals, where "of" and "St" are words.
	reQualifier = regexp.MustCompile(`(?i:[(\[]\s*(?:OC|MC|MK|ST|PD|OF)\s*[)\]])|` +
		`^(?:10|[1-9](?:\.5)?)\s+(?:OC|MC|MK|ST|PD|OF)\b`)
	// A stated collector number the matcher reads: the shape reNumber reads
	// after a title's "#".
	reStatedNumber = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z/_.-]*$`)
	// The grade labels in the order one is taken over another a title also
	// reads: "PRISTINE 10 Black Label" is a black label.
	labelOrder = []string{
		mtgban.GradeLabelBlackLabel,
		mtgban.GradeLabelPerfect,
		mtgban.GradeLabelPristine,
		mtgban.GradeLabelGemMint,
	}
	// The years a title opens with, one or a span: "2022", "2022-23".
	reYearSpan = regexp.MustCompile(`^\s*((?:19|20)[0-9]{2})(?:-((?:19|20)?[0-9]{2}))?\b`)
)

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

// readStrictData is readData refusing a key the value does not hold, so that a
// misspelled one is an error rather than a list left empty.
func readStrictData(name string, into any) error {
	file, err := dataFiles.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(into)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// compileAll compiles a data file's patterns, read without regard to case.
func compileAll(file string, patterns []string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for _, pattern := range patterns {
		compiled, err := regexp.Compile("(?i)" + pattern)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		out = append(out, compiled)
	}
	return out, nil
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
	s = wordSpelling.Replace(s)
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
// map gives the value, in the order given (the map's longestKeys).
func withoutWordsOf[V comparable](text string, order []string, wordsOf map[string]V, value V) string {
	for _, phrase := range order {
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

// resolvedDisagreements are the only grade disagreements readSlab settles:
// old-scale CGC "9.5 GEM MINT" slabs Fanatics lists as 10, where the label's
// 9.5 is the grade; CGC's rescale, so no house key.
var resolvedDisagreements = []gradeDisagreement{
	{grader: "CGC", house: 10, title: 9.5},
}

// readSlab reads the slab, the house's fields over the title's, and answers
// why the row cannot be filed as a graded card ("" when it can): a grade or
// grader that differs is ReasonGradeMismatch unless resolvedDisagreements has
// it, so is a grade its grader never issued (notIssued), and so is a house
// label that differs from the title's, is no label key, or is one the slab's
// grader and grade cannot carry (carries).
func (g gradeWords) readSlab(row Row, parsed Parsed) (Verdict, string) {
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
		// The title's score belongs to the title's grader, not the house's:
		// the refusal hands back the house's grader and nothing else, as the
		// stored verdicts of a game that keeps the slab (Gundam) carry it.
		return out, ReasonGradeMismatch
	}
	if reQualifier.MatchString(parsed.Tail) {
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
	if slices.Contains(g.notIssued[strings.TrimSuffix(out.Grader, "/DNA")], out.Grade) {
		// The grader never issued this grade (PSA has no 9.5), so the house or
		// the title names the wrong grader or grade; no slab is handed back.
		return Verdict{}, ReasonGradeMismatch
	}
	out.GradeLabel = g.label(parsed.Tail, parsed.Score, out.Grade)
	if row.GradeLabel != "" {
		// The house's label is read as its grade is: it fills in the title's
		// silence, and one no verdict stores, or another than the title's, leaves
		// the slab in doubt, as does one its grader does not print or its grade
		// cannot carry; no slab is handed back.
		if !slices.Contains(labelOrder, row.GradeLabel) || !g.carries(row.GradeLabel, out.Grader, out.Grade) ||
			(out.GradeLabel != "" && out.GradeLabel != row.GradeLabel) {
			return Verdict{}, ReasonGradeMismatch
		}
		out.GradeLabel = row.GradeLabel
	}
	if disagree {
		// The house's field disagrees in a case the data resolves; the title's
		// grade was taken above.
		out.Reason = ReasonGradeMismatch
	}
	return out, ""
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

// disagreement answers a stated number that disagrees with the title's (other,
// titled when it was its "#number"): number_mismatch, unless both end the same
// unmatched way for another reason, which is kept with both candidate lists.
func disagreement(base, other Verdict, titled *Verdict, stated Verdict) Verdict {
	if stated.Status != Matched && other.Status == stated.Status && other.Reason == stated.Reason {
		out := stated
		out.Candidates = candidatesOf(&other, &stated)
		return out
	}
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

// readNumber reads a stated collector number as a title's is read, without
// its "#" and trailing mark; one without a title number's shape and a digit
// ("N/A", "No. 93") is "", ignored rather than refused.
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
	// population are the population wordings with their numbers ("Pop 4",
	// "None Higher"), which tailWords and parseGrade both take out, so a
	// count is read as neither the grade nor a leftover word.
	population []*regexp.Regexp
	// labels are the grade label keys of the beside and anywhere phrases
	// that name one, by phrase ("pri" is "pristine").
	labels map[string]string
	// labelGrades are, by grade label key, the grades its beside phrases fit
	// ("bl" a 10, "gem mint" a 9.5 or a 10).
	labelGrades map[string][]float64
	// owners are, by grade label key, the graders whose slabs print it, as
	// data/market.json's grader_labels lists them; a key with none is every
	// grader's.
	owners map[string][]string
	// notIssued are, by grader, the grades it never issued (PSA's 9.5), whoever
	// states them.
	notIssued map[string][]float64
}

// gradePhrase is a grade word, spelled by words, and the grades it fits.
type gradePhrase struct {
	phrase string
	grades []float64
}

// reTailToken reads a tail's words, a grade's decimals kept whole ("9.5").
var reTailToken = regexp.MustCompile(`[a-z0-9]+(?:\.[0-9]+)?`)

// tailSpelling drops a tail's apostrophes and its accent before its words
// are read (tailWords).
var tailSpelling = strings.NewReplacer("'", "", "’", "", "é", "e")

// readGradeWords loads data/grade_words.json.
func readGradeWords() (gradeWords, error) {
	var data struct {
		Beside     map[string][]float64 `json:"beside_grade"`
		Anywhere   []string             `json:"anywhere"`
		NotTheCard []string             `json:"not_the_card"`
		Patterns   []string             `json:"patterns"`
		Labels     map[string][]string  `json:"labels"`
		NotIssued  map[string][]float64 `json:"not_issued"`
	}
	err := readData("data/grade_words.json", &data)
	if err != nil {
		return gradeWords{}, err
	}
	var out gradeWords
	out.population, err = compileAll("data/grade_words.json", data.Patterns)
	if err != nil {
		return gradeWords{}, err
	}
	for _, phrase := range slices.Sorted(maps.Keys(data.Beside)) {
		out.beside = append(out.beside, gradePhrase{words(phrase), data.Beside[phrase]})
	}
	slices.SortStableFunc(out.beside, func(a, b gradePhrase) int { return len(b.phrase) - len(a.phrase) })
	out.anywhere = phrases(data.Anywhere)
	out.notTheCard = phrases(data.NotTheCard)
	out.labels, out.labelGrades = map[string]string{}, map[string][]float64{}
	for key, named := range data.Labels {
		if !slices.Contains(labelOrder, key) {
			return gradeWords{}, fmt.Errorf("data/grade_words.json: unknown grade label %q", key)
		}
		for _, phrase := range named {
			phrase = words(phrase)
			at := slices.IndexFunc(out.beside, func(known gradePhrase) bool { return known.phrase == phrase })
			if at < 0 && !slices.Contains(out.anywhere, phrase) {
				return gradeWords{}, fmt.Errorf("data/grade_words.json: label phrase %q is no grade word", phrase)
			}
			out.labels[phrase] = key
			if at >= 0 {
				out.labelGrades[key] = append(out.labelGrades[key], out.beside[at].grades...)
			}
		}
	}
	for grader := range data.NotIssued {
		if !reIsGrader.MatchString(grader) {
			return gradeWords{}, fmt.Errorf("data/grade_words.json: not_issued names %q, no grader", grader)
		}
	}
	out.notIssued = data.NotIssued
	out.owners, err = readLabelOwners()
	if err != nil {
		return gradeWords{}, err
	}
	return out, nil
}

// readLabelOwners reads the graders that print each grade label from
// data/market.json's grader_labels, the table the marketplace reading holds
// a seller's label to; a key no label, or a grader no grader, is an error.
func readLabelOwners() (map[string][]string, error) {
	var data struct {
		GraderLabels map[string][]string `json:"grader_labels"`
	}
	err := readData(marketData, &data)
	if err != nil {
		return nil, err
	}
	for key, graders := range data.GraderLabels {
		if !slices.Contains(labelOrder, key) {
			return nil, fmt.Errorf("%s: grader label %q is no grade label", marketData, key)
		}
		for _, grader := range graders {
			if !reIsGrader.MatchString(grader) {
				return nil, fmt.Errorf("%s: grader label %q names %q, no grader", marketData, key, grader)
			}
		}
	}
	return data.GraderLabels, nil
}

// carries reports whether a slab of the grader and grade can carry the grade
// label key: the grader prints it (owners) and a grade word naming it fits the
// grade (labelGrades).
func (g gradeWords) carries(key, grader string, grade float64) bool {
	owners, limited := g.owners[key]
	if limited && !slices.Contains(owners, strings.TrimSuffix(grader, "/DNA")) {
		return false
	}
	return slices.Contains(g.labelGrades[key], grade)
}

// tailWords spells a title's tail without the population wordings, the
// grader's phrases and, from its start, the grades given with the words that
// fit them ("10 GEM MINT", "1 PR"); a grade word elsewhere and a number stay.
func (g gradeWords) tailWords(tail string, grades ...float64) string {
	rest, _ := g.readTail(tail, grades...)
	return rest
}

// label answers the grade label key of the grade words tailWords takes out
// of a tail, by labelOrder, "" for a tail that names none.
func (g gradeWords) label(tail string, grades ...float64) string {
	_, read := g.readTail(tail, grades...)
	for _, key := range labelOrder {
		if slices.ContainsFunc(read, func(phrase string) bool { return g.labels[phrase] == key }) {
			return key
		}
	}
	return ""
}

// readTail answers what tailWords keeps of a tail, and the grader's and
// grade phrases it took out.
func (g gradeWords) readTail(tail string, grades ...float64) (string, []string) {
	for _, pattern := range g.population {
		tail = pattern.ReplaceAllString(tail, " ")
	}
	tail = tailSpelling.Replace(strings.ToLower(tail))
	text := strings.Join(reTailToken.FindAllString(tail, -1), " ")
	var read []string
	for _, phrase := range g.anywhere {
		if hasPhrase(text, phrase) {
			read = append(read, phrase)
			text = withoutAll(text, phrase)
		}
	}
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
		read = append(read, strings.Join(fields[at:at+length], " "))
		at += length
	}
	return strings.Join(slices.DeleteFunc(fields[at:], func(word string) bool { return word == gap }), " "), read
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

// yearSpan is the years a row is dated to, from and to; zero when it is
// dated to none.
type yearSpan struct{ from, to int }

// yearsOf answers the years a row is dated to: the year the house states
// where it is one a title could open with, else the year or span the title
// opens with ("2022-23" is 2022 to 2023).
func yearsOf(stated int, title string) yearSpan {
	if stated >= minYear && stated <= maxYear {
		return yearSpan{stated, stated}
	}
	found := reYearSpan.FindStringSubmatch(title)
	if found == nil {
		return yearSpan{}
	}
	from, _ := strconv.Atoi(found[1])
	to := from
	if found[2] != "" {
		end := found[2]
		if len(end) == 2 {
			end = found[1][:2] + end
		}
		to, _ = strconv.Atoi(end)
	}
	if to < from {
		to = from
	}
	return yearSpan{from, to}
}

// near reports whether a year is within some years of the span; a span of
// no years is near every year.
func (span yearSpan) near(year, apart int) bool {
	return span.from == 0 || (year >= span.from-apart && year <= span.to+apart)
}

// sameCardNumber reports whether two numbers are one: equal by letters and
// digits, the same digits padded ("5", "005"), or one the other's own digits
// ("016" of "OP01-016").
func sameCardNumber(a, b string) bool {
	a, b = numberWords(a), numberWords(b)
	if a == b {
		return true
	}
	if digitsOnly(a) && digitsOnly(b) {
		return strings.TrimLeft(a, "0") == strings.TrimLeft(b, "0")
	}
	if digitsOnly(a) == digitsOnly(b) {
		return false
	}
	if digitsOnly(b) {
		a, b = b, a
	}
	return strings.TrimLeft(a, "0") == strings.TrimLeft(trailingDigits(b), "0")
}

// trailingDigits answers the digits a number spelled by letters and digits
// ends with, after its set's: the "016" of "op01016".
func trailingDigits(number string) string {
	at := strings.LastIndexFunc(number, func(r rune) bool { return r < '0' || r > '9' })
	run := number[at+1:]
	if len(run) > 3 {
		return run[len(run)-3:]
	}
	return run
}

// isSerial reports whether a fraction is a serial: a run alone ("/2700") or a
// number no larger than its run ("23/50"), but not a season before the grader
// (two two-digit years one apart, "23/24").
func isSerial(number, run string, afterGrader bool) bool {
	if number == "" {
		return true
	}
	n, err := strconv.Atoi(number)
	r, runErr := strconv.Atoi(run)
	if err != nil || runErr != nil || n > r {
		return false
	}
	season := len(number) == 2 && len(run) == 2 && r == n+1
	return !season || afterGrader
}
