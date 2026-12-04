package slabtitle

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Parsed is what a title says, before any catalog lookup.
type Parsed struct {
	// Year the title opens with, 0 when it opens with none.
	Year int
	// Number is the collector number after '#', as written; "" when absent.
	Number string
	// Grader as written, upper-cased: PSA, CGC, BGS, SGC...; "" when the
	// title names none.
	Grader string
	// Score is the numeric grade, 0 for a slab graded without one (AUTH).
	Score float64
	// Label is the words beside the score, upper-cased: "GEM MINT", "AUTH".
	Label string
	// Body is the title between the year and the grader: set, finish, name
	// and number.
	Body string
	// Tail is the title after the grader, as written: the grade, its words
	// and whatever a house writes after them ("10 GEM MINT - Pop 4", "10
	// Japanese"). A matcher reads its words (gradeWords.tailWords) through
	// the same gates as the body's.
	Tail string
}

// Finish words a title can carry. The Pokemon matcher chooses a printing by
// the reverse holo, 1st edition, non-holo and holo words; it reads shadowless
// through the set's name ("Base Set (Shadowless)") and takes a title with no
// 1st edition word as unlimited.
const (
	FinishReverseHolo  = "reverse holo"
	FinishFirstEdition = "1st edition"
	FinishShadowless   = "shadowless"
	FinishUnlimited    = "unlimited"
	FinishNonHolo      = "non holo"
	FinishHolo         = "holo"
)

var (
	// A title opens with the print year, or a span of two ("1999-2000").
	reYear = regexp.MustCompile(`^((?:19|20)[0-9]{2})(?:-(?:19|20)?[0-9]{2})?\b`)
	reGame = regexp.MustCompile(`(?i)^pok[eé]mon\b`)
	// A grader the title names, set apart by spaces (graderNames).
	reGrader   = regexp.MustCompile(`(?i)(?:^|\s)(` + graderNames + `)(?:\s|$)`)
	reNumber   = regexp.MustCompile(`#([0-9A-Za-z][0-9A-Za-z/_.-]*)`)
	reScore    = regexp.MustCompile(`^(?:10|[1-9](?:\.5)?)$`)
	reLanguage = regexp.MustCompile(`(?i)\b(japanese|korean|chinese|german|french|italian|spanish|portuguese|dutch|polish|russian|thai|indonesian)\b`)
	reSpaces   = regexp.MustCompile(`\s+`)

	// The finish wordings, with a space, a hyphen or nothing between their
	// words: "Reverse-Holo", "Rev. Foil", "Holo Reverse", "Holo Reverse Foil",
	// "1st Ed.", "First-Edition", "Unlimited Edition", "Non-Holo", "Holo Foil".
	reReverseHolo = regexp.MustCompile(`(?i)\brev(?:erse|\.)?[\s-]*(?:holo(?:[\s-]*foil)?|foil)\b|` +
		`\b(?:holo(?:[\s-]*foil)?|foil)[\s-]*reverse(?:[\s-]*(?:holo(?:[\s-]*foil)?|foil))?\b`)
	reFirstEdition = regexp.MustCompile(`(?i)\b(?:1st|first)[\s-]*ed(?:ition)?\b`)
	reShadowless   = regexp.MustCompile(`(?i)\bshadowless\b`)
	reUnlimited    = regexp.MustCompile(`(?i)\bunlimited(?:[\s-]*ed(?:ition)?)?\b`)
	reNonHolo      = regexp.MustCompile(`(?i)\bnon[\s-]*holo(?:[\s-]*foil)?\b`)
	reHolo         = regexp.MustCompile(`(?i)\bholo(?:[\s-]*foil)?\b`)
)

// graderNames are the graders the houses' titles name, wider than the
// graders a slab may carry (mtgban.Graders): a title must be split at its
// grader whoever that is. reGrader and reIsGrader both read them.
const graderNames = `PSA/DNA|PSA|CGC|BGS|BVG|BCCG|SGC|TAG|ACE|AGS|HGA|GMA|GRAAD|MNT|ARS`

// dashesAndSpaces writes a title's long dashes and no-break spaces plainly.
var dashesAndSpaces = strings.NewReplacer("–", "-", "—", "-", " ", " ")

// parseGrades is data/grade_words.json read once for Parse, which has no
// matcher to carry it; a matcher reads the file when it is built.
var parseGrades = sync.OnceValues(readGradeWords)

// Parse reads a title into its pieces; a piece the title does not carry is
// left at its zero value. It fails only where data/grade_words.json does.
func Parse(title string) (Parsed, error) {
	grades, err := parseGrades()
	if err != nil {
		return Parsed{}, err
	}
	return grades.parse(title), nil
}

// parse reads a title into its pieces, the grade's population wordings
// taken out (parseGrade).
func (g gradeWords) parse(title string) Parsed {
	var out Parsed
	rest := dashesAndSpaces.Replace(title)
	rest = strings.TrimSpace(reSpaces.ReplaceAllString(rest, " "))

	year := reYear.FindStringSubmatch(rest)
	if year != nil {
		out.Year, _ = strconv.Atoi(year[1])
		rest = strings.TrimSpace(rest[len(year[0]):])
	}
	game := reGame.FindString(rest)
	if game != "" {
		rest = strings.TrimSpace(rest[len(game):])
	}

	body, tail := rest, ""
	graders := reGrader.FindAllStringSubmatchIndex(rest, -1)
	if len(graders) > 0 {
		last := graders[len(graders)-1]
		out.Grader = strings.ToUpper(rest[last[2]:last[3]])
		body, tail = rest[:last[0]], rest[last[3]:]
	}
	out.Score, out.Label = g.parseGrade(tail)
	out.Tail = strings.TrimSpace(tail)

	body = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(body), "-"))
	out.Body = body

	numbers := reNumber.FindAllStringSubmatch(body, -1)
	if len(numbers) > 0 {
		out.Number = strings.TrimRight(numbers[len(numbers)-1][1], ".-_/")
	}
	return out
}

// parseGrade reads what follows the grader: a score and the words beside it,
// in either order ("9.5 GEM MINT", "GEM MT 10"), up to a dash ("- Pop 4"). The
// population wordings (gradeWords.population) are taken out first, so the
// count in "PSA Pop 3" is not read as a grade of 3.
func (g gradeWords) parseGrade(tail string) (float64, string) {
	for _, pattern := range g.population {
		tail = pattern.ReplaceAllString(tail, " ")
	}
	// A dash left at the end was the one before the population.
	tail = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(tail), "-"))
	tail, _, _ = strings.Cut(tail, " - ")
	var score float64
	var label []string
	for _, field := range strings.Fields(tail) {
		if score == 0 && reScore.MatchString(field) {
			score, _ = strconv.ParseFloat(field, 64)
			continue
		}
		label = append(label, strings.ToUpper(field))
	}
	return score, strings.Join(label, " ")
}

// parseFinishes reads the finish wordings of a text. A reverse holo or a
// non-holo is not also a holo: those wordings are taken out before holo is
// read.
func parseFinishes(text string) []string {
	var out []string
	if reReverseHolo.MatchString(text) {
		out = append(out, FinishReverseHolo)
	}
	if reFirstEdition.MatchString(text) {
		out = append(out, FinishFirstEdition)
	}
	if reShadowless.MatchString(text) {
		out = append(out, FinishShadowless)
	}
	if reUnlimited.MatchString(text) {
		out = append(out, FinishUnlimited)
	}
	text = reReverseHolo.ReplaceAllString(text, " ")
	if reNonHolo.MatchString(text) {
		out = append(out, FinishNonHolo)
	}
	if reHolo.MatchString(reNonHolo.ReplaceAllString(text, " ")) {
		out = append(out, FinishHolo)
	}
	return out
}

// withoutFinishes takes out of a text spelled by words the wordings of the
// finishes given (read by parseFinishes from the text it is part of), each
// leaving a gap: reverse holo, 1st edition, non-holo and holo, unlimited
// where no 1st edition is given, and shadowless where the card's set is the
// shadowless one (shadowless). A wording of a finish not given stays.
func withoutFinishes(text string, finishes []string, shadowless bool) string {
	given := func(finish string) bool { return slices.Contains(finishes, finish) }
	gapped := " " + gap + " "
	for _, wording := range []struct {
		pattern *regexp.Regexp
		read    bool
	}{
		{reReverseHolo, given(FinishReverseHolo)},
		{reFirstEdition, given(FinishFirstEdition)},
		{reUnlimited, given(FinishUnlimited) && !given(FinishFirstEdition)},
		{reShadowless, given(FinishShadowless) && shadowless},
		{reNonHolo, given(FinishNonHolo)},
		{reHolo, given(FinishHolo)},
	} {
		if wording.read {
			text = wording.pattern.ReplaceAllString(text, gapped)
		}
	}
	return strings.Join(strings.Fields(text), " ")
}
