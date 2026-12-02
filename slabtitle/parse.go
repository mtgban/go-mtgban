package slabtitle

import (
	"regexp"
	"strconv"
	"strings"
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
	// Language is the language the title names, "" when it names none: the
	// houses write nothing for English.
	Language string
	// Finishes are the finish words found, lower-cased, in the order of
	// finishWords.
	Finishes []string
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
// the reverse holo, 1st edition and holo words; it reads shadowless through
// the set's name ("Base Set (Shadowless)") and takes a title with no 1st
// edition word as unlimited, so those two are reported for the reader only.
const (
	FinishReverseHolo  = "reverse holo"
	FinishFirstEdition = "1st edition"
	FinishShadowless   = "shadowless"
	FinishUnlimited    = "unlimited"
	FinishHolo         = "holo"
)

var (
	// A title opens with the print year, or a span of two ("1999-2000").
	reYear = regexp.MustCompile(`^((?:19|20)[0-9]{2})(?:-(?:19|20)?[0-9]{2})?\b`)
	reGame = regexp.MustCompile(`(?i)^pok[eé]mon\b`)
	// The graders the houses' titles name. It is wider than the graders a
	// slab may carry (mtgban.Graders): a title must be split at its grader
	// whoever that is.
	reGrader   = regexp.MustCompile(`(?i)(?:^|\s)(PSA/DNA|PSA|CGC|BGS|BVG|BCCG|SGC|TAG|ACE|AGS|HGA|GMA|GRAAD|MNT|ARS)(?:\s|$)`)
	reNumber   = regexp.MustCompile(`#([0-9A-Za-z][0-9A-Za-z/_.-]*)`)
	reScore    = regexp.MustCompile(`^(?:10|[1-9](?:\.5)?)$`)
	reLanguage = regexp.MustCompile(`(?i)\b(japanese|korean|chinese|german|french|italian|spanish|portuguese|dutch|polish|russian|thai|indonesian)\b`)
	reSpaces   = regexp.MustCompile(`\s+`)

	reReverseHolo  = regexp.MustCompile(`(?i)\breverse\s+(?:holo|foil)`)
	reFirstEdition = regexp.MustCompile(`(?i)\b(?:1st|first)\s+ed(?:ition)?\b`)
	reShadowless   = regexp.MustCompile(`(?i)\bshadowless\b`)
	reUnlimited    = regexp.MustCompile(`(?i)\bunlimited\b`)
	reHolo         = regexp.MustCompile(`(?i)\bholo(?:foil)?\b`)
)

// Parse reads a title into its pieces. It never fails: a piece the title
// does not carry is left at its zero value.
func Parse(title string) Parsed {
	var out Parsed
	rest := strings.NewReplacer("–", "-", "—", "-", " ", " ").Replace(title)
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
	out.Score, out.Label = parseGrade(tail)
	out.Tail = strings.TrimSpace(tail)

	body = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(body), "-"))
	out.Body = body

	numbers := reNumber.FindAllStringSubmatch(body, -1)
	if len(numbers) > 0 {
		out.Number = strings.TrimRight(numbers[len(numbers)-1][1], ".-_/")
	}
	language := reLanguage.FindString(body)
	if language != "" {
		out.Language = strings.ToUpper(language[:1]) + strings.ToLower(language[1:])
	}
	// A finish word after the grade is the slab's as much as one before it.
	out.Finishes = parseFinishes(body + " " + tail)
	return out
}

// parseGrade reads what follows the grader: a score and the words beside it,
// in either order ("9.5 GEM MINT", "GEM MT 10"), up to a dash ("- Pop 4"). The
// population wordings (populationPatterns) are taken out first, so the count
// in "PSA Pop 3" is not read as a grade of 3.
func parseGrade(tail string) (float64, string) {
	for _, pattern := range populationPatterns {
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

func parseFinishes(body string) []string {
	var out []string
	if reReverseHolo.MatchString(body) {
		out = append(out, FinishReverseHolo)
	}
	if reFirstEdition.MatchString(body) {
		out = append(out, FinishFirstEdition)
	}
	if reShadowless.MatchString(body) {
		out = append(out, FinishShadowless)
	}
	if reUnlimited.MatchString(body) {
		out = append(out, FinishUnlimited)
	}
	// A reverse holo is not also a holo: take the reverse wording out first.
	if reHolo.MatchString(reReverseHolo.ReplaceAllString(body, "")) {
		out = append(out, FinishHolo)
	}
	return out
}
