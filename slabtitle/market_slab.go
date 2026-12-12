package slabtitle

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// How a marketplace reading finds the slab a seller's title states. A seller
// writes the grade on either side of the grader ("PSA 10", "PSA Gem Mint 10",
// "GEM MINT 10 PSA", "PSA10") and may name a grader twice or two graders; the
// reading takes a slab only when the title states one.

var (
	// reSlabWord reads a title's words for the slab, a grade's decimals and
	// "/10" ("9.5/10") and "PSA/DNA" kept whole.
	reSlabWord = regexp.MustCompile(`[A-Za-z0-9]+(?:[./][A-Za-z0-9]+)*`)
	// reGluedGrade is a grader and its grade written as one word ("PSA10").
	reGluedGrade = regexp.MustCompile(`(?i)^(` + graderNames + `)(10(?:\.0)?|[1-9](?:\.[05])?)$`)
	// reSlabScore is a grade beside a grader, out of ten or not, whole or
	// not ("9.5/10", "9.0").
	reSlabScore = regexp.MustCompile(`^(10(?:\.0)?|[1-9](?:\.[05])?)(?:/10)?$`)
	// reBareScore is a grade written before its grader ("10 PSA").
	reBareScore = regexp.MustCompile(`^(?:10(?:\.0)?|[1-9](?:\.[05])?)$`)
	// reOtherGrader is a word that may name a grader no title list names, as
	// written: two to five capitals ("KSA", "TCCG").
	reOtherGrader = regexp.MustCompile(`^[A-Z]{2,5}$`)
)

// slabMention is one grader a title names: as written, upper-cased, the
// score beside it (0 for none), whether a word beside it says it carries no
// grade ("Authentic"), whether a grade word beside its grade contradicts it
// ("PSA 6 Gem Mint", "PSA 10 Mint 9"), and the bytes from the first of its
// grade words to the last. A grade stated beside "Authentic" is none: the
// mention carries no grade (graded).
type slabMention struct {
	grader       string
	score        float64
	authentic    bool
	contradicted bool
	start, end   int
}

// family answers the grader a mention names, PSA/DNA being PSA's.
func (m slabMention) family() string {
	return strings.TrimSuffix(m.grader, "/DNA")
}

// sellerSlab is the slab a seller's title states: the mentions found, the one
// read (nil for none), whether they state more than one slab, and where the
// grade labels standing apart from every mention that contradict one stand
// (apart: "Gem Mint ... PSA 6").
type sellerSlab struct {
	mentions []slabMention
	read     *slabMention
	several  bool
	apart    [][]int
}

// slabWord is one of a title's words, lower case, and where it stands.
type slabWord struct {
	text       string
	start, end int
}

// slabReader finds the slab in a seller's title: its grade words, and the
// phrases holding a grader's name ("ACE SPEC", "Tag Team") or a digit ("Base
// Set 2") that are no grader and no grade.
type slabReader struct {
	grades gradeWords
	// phrases are the grade words spelled as words, longest first; anywhere
	// are those fitting every grade.
	phrases  [][]string
	anywhere map[string]bool
	// notGraders and numbered find the phrases holding a grader's name or a
	// digit; nil for none.
	notGraders, numbered *regexp.Regexp
	// cardWords are the grade words that are a card's words too
	// (withCardWords); a loose grade word that is one ends the slab.
	cardWords map[string]bool
	// labels are the grade words that are a grade's label (withLabels).
	labels map[string]bool
	// owners are, by grade label key, the graders printing that label
	// (withGraderLabels); a key with none is every grader's.
	owners map[string][]string
	// subgrades begin the words naming a subgrade after its grade
	// (marketFile.SubgradeWords).
	subgrades []string
	// knownWords are the words of the phrases the reading knows (withCardWords)
	// and noGraders the words that stand before a grade naming no grader
	// (marketFile.NoGraderWords): neither is another grader (otherGrader).
	knownWords map[string]bool
	noGraders  []string
}

// newSlabReader builds the reader from the grade words and the phrases, spelled
// by words, holding a grader's name or a digit.
func newSlabReader(grades gradeWords, notGraders, numbered []string) slabReader {
	out := slabReader{grades: grades, anywhere: map[string]bool{}}
	var spelled []string
	for _, beside := range grades.beside {
		spelled = append(spelled, beside.phrase)
	}
	for _, phrase := range grades.anywhere {
		spelled = append(spelled, phrase)
		out.anywhere[phrase] = true
	}
	for _, phrase := range longestFirst(slices.Compact(slices.Sorted(slices.Values(spelled)))) {
		out.phrases = append(out.phrases, strings.Fields(phrase))
	}
	out.notGraders, out.numbered = phrasesPattern(notGraders), phrasesPattern(numbered)
	return out
}

// phrasesPattern answers a pattern finding any of the phrases, spelled by
// words, in a title as written (phrasePattern); nil for none.
func phrasesPattern(list []string) *regexp.Regexp {
	list = slices.DeleteFunc(slices.Clone(list), func(phrase string) bool { return phrase == "" })
	if len(list) == 0 {
		return nil
	}
	alternatives := make([]string, 0, len(list))
	for _, phrase := range longestFirst(slices.Compact(slices.Sorted(slices.Values(list)))) {
		alternatives = append(alternatives, phrasePattern(phrase, `[^\p{L}\p{N}]+`))
	}
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(alternatives, "|") + `)\b`)
}

// spansOf answers where a pattern finds its phrases in a title; none for a nil
// pattern.
func spansOf(pattern *regexp.Regexp, title string) [][]int {
	if pattern == nil {
		return nil
	}
	return pattern.FindAllStringIndex(title, -1)
}

// read finds every grader a title names and the slab it states.
func (r slabReader) read(title string) sellerSlab {
	var all []slabWord
	for _, found := range reSlabWord.FindAllStringIndex(title, -1) {
		all = append(all, slabWord{strings.ToLower(title[found[0]:found[1]]), found[0], found[1]})
	}
	inNames, numbered := r.namesWithout(title, all), spansOf(r.numbered, title)
	for at := range all {
		if writtenAsNumber(title, all, at) {
			numbered = append(numbered, []int{all[at].start, all[at].end})
		}
	}
	var out sellerSlab
	var others []slabMention
	for at, word := range all {
		if overlaps([]int{word.start, word.end}, inNames) {
			continue
		}
		glued := reGluedGrade.FindStringSubmatch(word.text)
		if glued != nil {
			score, _ := strconv.ParseFloat(glued[2], 64)
			mention := slabMention{grader: strings.ToUpper(glued[1]), score: score, start: word.start, end: word.end}
			r.past(all, at+1, &mention, numbered)
			r.prior(all, at, &mention)
			out.mentions = append(out.mentions, mention.graded())
			continue
		}
		if reIsGrader.MatchString(word.text) {
			out.mentions = append(out.mentions, r.beside(all, at, numbered).graded())
			continue
		}
		if r.otherGrader(title, all, at, numbered) {
			others = append(others, r.beside(all, at, numbered).graded())
		}
	}
	if len(out.mentions) == 0 {
		out.mentions = others
	}
	r.labelsApart(all, inNames, &out)
	out.settle()
	return out
}

// otherGrader reports whether the word at names a grader no title list names:
// written in capitals right before a grade ("KSA 10", "TCCG 9.5"), and no
// grade word, word of a phrase the reading knows, or word naming no grader
// ("POP 3", "AUTO 10"). The reading takes one only where the title names no
// grader it knows.
func (r slabReader) otherGrader(title string, all []slabWord, at int, numbered [][]int) bool {
	word := all[at]
	if !reOtherGrader.MatchString(title[word.start:word.end]) || slices.Contains(r.noGraders, word.text) ||
		r.knownWords[word.text] || r.phraseAt(all, at) != nil || at+1 == len(all) {
		return false
	}
	next := all[at+1]
	return reSlabScore.MatchString(next.text) && !overlaps([]int{next.start, next.end}, numbered)
}

// labelsApart reads the Gem Mint labels of two words ("Gem Mint", "GEM MT")
// standing apart from every mention and from the names holding a grader's
// name: one naming a grade more than gradeLoose from a mention's grade
// contradicts it ("Gem Mint ... PSA 6"). "Gem" alone is no label there
// ("Gem Pack").
func (r slabReader) labelsApart(all []slabWord, inNames [][]int, out *sellerSlab) {
	for at := 0; at < len(all); at++ {
		phrase := r.phraseAt(all, at)
		if phrase == nil {
			continue
		}
		last := at + len(phrase) - 1
		span := []int{all[at].start, all[last].end}
		at = last
		if len(phrase) < 2 || r.grades.labels[strings.Join(phrase, " ")] != labelGemMint ||
			overlaps(span, inNames) || overlaps(span, out.spans()) {
			continue
		}
		for i, mention := range out.mentions {
			if mention.score != 0 && r.labelOff(phrase, mention.score) {
				out.mentions[i].contradicted = true
				out.apart = append(out.apart, span)
			}
		}
	}
}

// namesWithout answers where the phrases holding a grader's name stand, but
// one ending in the grader with a grade after it, past its grade words
// ("Illustration Rare ACE 10", "Rare Ace NM-MT 8"): there the grader is the
// slab's.
func (r slabReader) namesWithout(title string, all []slabWord) [][]int {
	var kept [][]int
	for _, span := range spansOf(r.notGraders, title) {
		last := slices.IndexFunc(all, func(word slabWord) bool { return word.end == span[1] })
		if last >= 0 && reIsGrader.MatchString(all[last].text) && r.gradedAfter(all, last) {
			continue
		}
		kept = append(kept, span)
	}
	return kept
}

// gradedAfter reports whether a grade follows the grader at a word, past the
// grade words fitting it.
func (r slabReader) gradedAfter(all []slabWord, at int) bool {
	var between [][]string
	for next := at + 1; next < len(all); {
		score := reSlabScore.FindStringSubmatch(all[next].text)
		if score != nil {
			grade, _ := strconv.ParseFloat(score[1], 64)
			return !slices.ContainsFunc(between, func(phrase []string) bool { return !r.fits(phrase, grade) })
		}
		phrase := r.phraseAt(all, next)
		if phrase == nil {
			return false
		}
		between = append(between, phrase)
		next += len(phrase)
	}
	return false
}

// beside reads the grade beside the grader at a word: after it, past grade
// words fitting it ("PSA Gem Mint 10"), else right before it, with the grade
// words fitting it before that ("GEM MINT 10 PSA"); a grade inside a phrase
// holding a digit ("Base Set 2 PSA") or written as a collector number ("PSA
// #4"; numbered) is none. A label between the two is passed over, the
// grader's own or not ("PSA Pristine 10" is a PSA 10); the verdict keeps only
// a label the grader prints.
func (r slabReader) beside(all []slabWord, at int, numbered [][]int) slabMention {
	word := all[at]
	mention := slabMention{grader: strings.ToUpper(word.text), start: word.start, end: word.end}
	var between [][]string
	next := at + 1
	for next < len(all) {
		score := reSlabScore.FindStringSubmatch(all[next].text)
		if score != nil {
			grade, _ := strconv.ParseFloat(score[1], 64)
			asNumber := overlaps([]int{all[next].start, all[next].end}, numbered)
			if !asNumber && !slices.ContainsFunc(between, func(phrase []string) bool { return !r.fits(phrase, grade) }) {
				mention.score, mention.end = grade, all[next].end
				r.past(all, next+1, &mention, numbered)
				r.prior(all, at, &mention)
				return mention
			}
			break
		}
		phrase := r.phraseAt(all, next)
		if phrase == nil {
			break
		}
		between = append(between, phrase)
		next += len(phrase)
	}
	mention.authentic = slices.ContainsFunc(between, func(phrase []string) bool { return r.fits(phrase, 0) })
	if at > 0 && reBareScore.MatchString(all[at-1].text) && !overlaps([]int{all[at-1].start, all[at-1].end}, numbered) {
		mention.score, _ = strconv.ParseFloat(all[at-1].text, 64)
		first := r.before(all, at-1, mention.score)
		mention.start = all[first].start
		r.prior(all, first, &mention)
	}
	return mention
}

// past reads the grade words after a mention's grade, from a word on: those
// fitting it extend the mention, as do those a grade off it that are no
// card's words, which sellers write loosely ("CGC 6.5 Near Mint"); "EX" is an
// era's too ("PSA 6 EX Dragon Frontiers"). "Authentic" marks it authentic. A
// grade's label naming a grade well off it ("PSA 6 Gem Mint", "PSA 7 Mint";
// labelOff), or another grade the grade words before it fit ("PSA 10 Mint
// 9"), contradicts it, and the mention takes that in too, so that no sales
// word is cut from it; the grade itself written again after them ("PSA 10
// Gem Mint 10") is taken in too. Any other word ends it: a seller's condition
// or count ("PSA 9 Mint 4 Available", "PSA 5 Near Mint"), a subgrade ("Gem
// Mint 10 Subgrade"), the card's own words, another grader's label ("TAG 10
// Pristine"; owns). A number written as a collector number (numbered) is
// none. A list of subgrades (subgradeRun) is taken in and ends it.
func (r slabReader) past(all []slabWord, from int, mention *slabMention, numbered [][]int) {
	var last []string
	for from < len(all) {
		phrase := r.phraseAt(all, from)
		if phrase == nil {
			run := subgradeRun(all, from, numbered)
			if run > 0 {
				mention.end = all[from+run-1].end
				return
			}
			if last == nil {
				return
			}
			other, ok := r.gradeAfter(all, from, last, numbered)
			if ok {
				mention.contradicted, mention.end = other != mention.score, all[from].end
			}
			return
		}
		if !r.owns(phrase, mention) {
			return
		}
		if r.fits(phrase, 0) && !r.fits(phrase, mention.score) {
			mention.authentic = true
			return
		}
		next := from + len(phrase)
		switch {
		case r.fits(phrase, mention.score) || (r.near(phrase, mention.score) && !r.cardWords[strings.Join(phrase, " ")]):
			from, mention.end, last = next, all[next-1].end, phrase
			continue
		case r.labelOff(phrase, mention.score):
			mention.contradicted, mention.end = true, all[next-1].end
		case r.anotherGrade(all, next, phrase, mention.score, numbered):
			mention.contradicted, mention.end = true, all[next].end
		}
		return
	}
}

// subgradeRun answers how many words from at on list a slab's subgrades: two
// scores or more in a row ("10 9.5 9.5 10", "(10, 9.5, 9.5, 10)"), or one word
// of three or more joined by "/" ("10/9.5/9.5/10"); 0 for none. A number
// written as a collector number (numbered) is none.
func subgradeRun(all []slabWord, at int, numbered [][]int) int {
	joined := strings.Split(all[at].text, "/")
	if len(joined) >= 3 && !slices.ContainsFunc(joined, func(part string) bool { return !reBareScore.MatchString(part) }) {
		return 1
	}
	run := 0
	for at+run < len(all) && reBareScore.MatchString(all[at+run].text) &&
		!overlaps([]int{all[at+run].start, all[at+run].end}, numbered) {
		run++
	}
	if run < 2 {
		return 0
	}
	return run
}

// gradeLoose is how far off its grade a seller's grade word may be.
const gradeLoose = 1

// labelGemMint is the grade label key of the Gem Mint words.
const labelGemMint = "gemMint"

// withLabels answers the reader knowing which grade words, spelled by words,
// are a grade's label (marketFile.GradeLabels); one that is no grade word is
// an error.
func (r slabReader) withLabels(labels []string) (slabReader, error) {
	r.labels = map[string]bool{}
	for _, phrase := range labels {
		if len(r.fitsOf(strings.Fields(phrase))) == 0 {
			return r, fmt.Errorf("grade label %q is no grade word", phrase)
		}
		r.labels[phrase] = true
	}
	return r, nil
}

// withGraderLabels answers the reader knowing, by grade label key, the
// graders that print the label (marketFile.GraderLabels); a key the grade
// data does not know, or a grader no title names, is an error.
func (r slabReader) withGraderLabels(owners map[string][]string) (slabReader, error) {
	r.owners = map[string][]string{}
	for key, graders := range owners {
		if !slices.Contains(labelOrder, key) {
			return r, fmt.Errorf("grader label %q is no grade label", key)
		}
		for _, grader := range graders {
			if !reIsGrader.MatchString(strings.ToLower(grader)) {
				return r, fmt.Errorf("grader label %q names %q, no grader", key, grader)
			}
		}
		r.owners[key] = graders
	}
	return r, nil
}

// ownsLabel reports whether a grader prints the label of a grade label key
// (owners); "" and a key with no owners listed are every grader's.
func (r slabReader) ownsLabel(key, grader string) bool {
	owners, limited := r.owners[key]
	return !limited || slices.Contains(owners, strings.TrimSuffix(grader, "/DNA"))
}

// owns reports whether a grade word is a mention's grader's: a label word
// (ownsLabel) counts only for a grader that prints the label.
func (r slabReader) owns(phrase []string, mention *slabMention) bool {
	return r.ownsLabel(r.grades.labels[strings.Join(phrase, " ")], mention.family())
}

// withCardWords answers the reader knowing which grade words are a card's
// words too, of the phrases given spelled by words ("ex", an era's), and the
// words of those phrases.
func (r slabReader) withCardWords(known []string) slabReader {
	r.cardWords, r.knownWords = map[string]bool{}, map[string]bool{}
	for _, phrase := range known {
		for _, word := range strings.Fields(phrase) {
			r.knownWords[word] = true
		}
	}
	for _, phrase := range r.phrases {
		spelled := strings.Join(phrase, " ")
		if slices.Contains(known, spelled) {
			r.cardWords[spelled] = true
		}
	}
	return r
}

// fitsOf answers the grades a grade word fits but none (0).
func (r slabReader) fitsOf(phrase []string) []float64 {
	spelled := strings.Join(phrase, " ")
	for _, beside := range r.grades.beside {
		if beside.phrase == spelled {
			return slices.DeleteFunc(slices.Clone(beside.grades), func(fit float64) bool { return fit == 0 })
		}
	}
	return nil
}

// near reports whether a grade word fits a grade within gradeLoose of a grade.
func (r slabReader) near(phrase []string, grade float64) bool {
	return slices.ContainsFunc(r.fitsOf(phrase), func(fit float64) bool { return math.Abs(fit-grade) <= gradeLoose })
}

// labelOff reports whether a grade word is a grade's label (labels) naming
// no grade within gradeLoose of a grade: "Mint" beside a 7, "Gem Mint" beside
// an 8, "NM-MT" beside a 10.
func (r slabReader) labelOff(phrase []string, grade float64) bool {
	return r.labels[strings.Join(phrase, " ")] && !r.near(phrase, grade)
}

// prior reads the grade words right before a mention's first word (first):
// those fitting its grade, or a grade off it, extend it ("NM-MT PSA 8"); a
// grade's label naming another grade contradicts it ("Mint PSA 7") and is
// taken in too. A card's word ("EX") is none, and so is a label the grader
// does not print ("Black Label PSA 10", "Pristine PSA 10"; owns): there it
// is an ordinary word of the title.
func (r slabReader) prior(all []slabWord, first int, mention *slabMention) {
	for {
		phrase := r.phraseBefore(all, first)
		if phrase == nil || r.cardWords[strings.Join(phrase, " ")] || !r.owns(phrase, mention) {
			return
		}
		start := first - len(phrase)
		switch {
		case r.fits(phrase, mention.score) || r.near(phrase, mention.score):
			first, mention.start = start, all[start].start
			continue
		case r.labelOff(phrase, mention.score):
			mention.contradicted, mention.start = true, all[start].start
		}
		return
	}
}

// phraseBefore answers the longest grade word ending right before the word
// at, nil for none.
func (r slabReader) phraseBefore(all []slabWord, at int) []string {
	for _, phrase := range r.phrases {
		start := at - len(phrase)
		if start >= 0 && r.spells(all[start:at], phrase) {
			return phrase
		}
	}
	return nil
}

// anotherGrade reports whether the word at is a grade other than the one
// given that the grade word before it fits (gradeAfter).
func (r slabReader) anotherGrade(all []slabWord, at int, phrase []string, grade float64, numbered [][]int) bool {
	other, ok := r.gradeAfter(all, at, phrase, numbered)
	return ok && other != grade
}

// gradeAfter answers the grade the word at writes where the grade word before
// it fits it and it is no subgrade ("Mint 9", not "Mint 4 Available" nor "Gem
// Mint 10 Subgrade"); ok is false for none.
func (r slabReader) gradeAfter(all []slabWord, at int, phrase []string, numbered [][]int) (float64, bool) {
	if at >= len(all) || overlaps([]int{all[at].start, all[at].end}, numbered) {
		return 0, false
	}
	score := reSlabScore.FindStringSubmatch(all[at].text)
	if score == nil {
		return 0, false
	}
	other, _ := strconv.ParseFloat(score[1], 64)
	subgrade := at+1 < len(all) && slices.ContainsFunc(r.subgrades, func(word string) bool {
		return strings.HasPrefix(all[at+1].text, word)
	})
	return other, r.fits(phrase, other) && !subgrade
}

// graded answers the mention with a grade stated beside "Authentic" taken
// away: a slab saying both carries no grade one can trust.
func (m slabMention) graded() slabMention {
	if m.authentic {
		m.score = 0
	}
	return m
}

// writtenAsNumber reports whether the word at is written as a collector
// number, not a grade: after "#" or "No", with its period or without ("#10
// PSA", "No. 9 PSA", "No 4 PSA").
func writtenAsNumber(title string, all []slabWord, at int) bool {
	before := strings.TrimRight(title[:all[at].start], " ")
	if strings.HasSuffix(before, "#") {
		return true
	}
	if at == 0 || all[at-1].text != "no" {
		return false
	}
	word := title[:all[at-1].end]
	return before == word || before == word+"."
}

// before answers the first of the grade words fitting a grade right before
// the word at, at itself where none stands there.
func (r slabReader) before(all []slabWord, at int, grade float64) int {
	for {
		moved := false
		for _, phrase := range r.phrases {
			start := at - len(phrase)
			if start >= 0 && r.spells(all[start:at], phrase) && r.fits(phrase, grade) {
				at, moved = start, true
				break
			}
		}
		if !moved {
			return at
		}
	}
}

// phraseAt answers the longest grade word starting at a word, nil for none.
func (r slabReader) phraseAt(all []slabWord, at int) []string {
	for _, phrase := range r.phrases {
		if at+len(phrase) <= len(all) && r.spells(all[at:at+len(phrase)], phrase) {
			return phrase
		}
	}
	return nil
}

// spells reports whether the words are the phrase's.
func (r slabReader) spells(words []slabWord, phrase []string) bool {
	for i, word := range words {
		if word.text != phrase[i] {
			return false
		}
	}
	return true
}

// fits reports whether a grade word fits a grade: one written anywhere fits
// every grade.
func (r slabReader) fits(phrase []string, grade float64) bool {
	spelled := strings.Join(phrase, " ")
	if r.anywhere[spelled] {
		return true
	}
	for _, beside := range r.grades.beside {
		if beside.phrase == spelled {
			return slices.Contains(beside.grades, grade)
		}
	}
	return false
}

// settle reads the slab the mentions state: two graders, one grader with two
// grades (a grade and "Authentic" among them), or a grade a grade word beside
// it contradicts, are several slabs; the same slab twice is one, read where it
// is written longest.
func (s *sellerSlab) settle() {
	if len(s.mentions) == 0 {
		return
	}
	stated := map[string]bool{}
	graders := map[string]bool{}
	for _, mention := range s.mentions {
		graders[mention.family()] = true
		if mention.contradicted {
			s.several = true
			return
		}
		switch {
		case mention.score != 0:
			stated[strconv.FormatFloat(mention.score, 'f', -1, 64)] = true
		case mention.authentic:
			stated["authentic"] = true
		}
	}
	if len(graders) > 1 || len(stated) > 1 {
		s.several = true
		return
	}
	read := 0
	for i, mention := range s.mentions {
		chosen := s.mentions[read]
		if mention.score != 0 && (chosen.score == 0 || mention.end-mention.start > chosen.end-chosen.start) {
			read = i
		}
	}
	s.read = &s.mentions[read]
}

// parsed answers a title's parse with its slab as this reading reads it: the
// grader, the score and, for the grade words, the slab's words but the
// grader's, then the title after it.
func (s sellerSlab) parsed(title string, parsed Parsed) Parsed {
	parsed.Grader, parsed.Score, parsed.Label, parsed.Tail = "", 0, "", ""
	if s.read == nil {
		return parsed
	}
	read := s.read
	parsed.Grader, parsed.Score = read.grader, read.score
	span := title[read.start:read.end]
	at := strings.Index(strings.ToUpper(span), read.grader)
	if at >= 0 {
		span = span[:at] + " " + strings.TrimLeft(span[at+len(read.grader):], "0123456789.")
		if read.score == 0 || strings.Contains(span, strconv.FormatFloat(read.score, 'f', -1, 64)) {
			span = strings.TrimSpace(span)
		} else {
			// A grade glued to its grader ("PSA10") is written apart again.
			span = strconv.FormatFloat(read.score, 'f', -1, 64) + " " + strings.TrimSpace(span)
		}
	}
	parsed.Tail = strings.TrimSpace(span + " " + title[read.end:])
	return parsed
}

// spans answers where in its title the slab's mentions stand, and the labels
// apart from them that contradict one.
func (s sellerSlab) spans() [][]int {
	var kept [][]int
	for _, mention := range s.mentions {
		kept = append(kept, []int{mention.start, mention.end})
	}
	return append(kept, s.apart...)
}
