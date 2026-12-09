package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// How the Pokemon marketplace reading finds a seller's collector numbers.
// Sellers write a number with its set's total ("4/102", "#4/102", "TG15/TG30"),
// after "#" or "No." ("No. 4"), or as a promo's code ("SWSH103", "SM 82", "SVP
// 045"); a bare number is none. A grade, a year, a cert or serial number, a
// population count, a run of seven or more digits and a set's code before a
// colon ("SV06:") are read out first, so none of them is taken for a card's
// number.

var (
	// reCertNumber is a cert or serial number with the words before it.
	reCertNumber = regexp.MustCompile(`(?i)\b(?:cert(?:ificate)?|serial|s/n)\s*(?:no\.?|number|#)?\s*[:#]?\s*` +
		`[A-Za-z]{0,2}[0-9]+\b`)
	// rePopCount is a population count, a fraction after "pop" included.
	rePopCount = regexp.MustCompile(`(?i)\bpop(?:ulation)?\s*[:#-]?\s*[0-9]+(?:/[0-9]+)?\b`)
	// reLongDigits is a run of seven or more digits, a cert's, with up to two
	// letters before it.
	reLongDigits = regexp.MustCompile(`\b[A-Za-z]{0,2}[0-9]{7,}\b`)
	// reSetCodeColon is a set's code before a colon ("SV06:", "SWSH05:").
	reSetCodeColon = regexp.MustCompile(`(?i)\b[a-z]{2,5}[0-9]{1,2}(?:pt[0-9])?[a-z]?\s*:`)
	// reTitleYear is a year, or a span of two ("1999-2000", "1999/2000").
	reTitleYear = regexp.MustCompile(`\b((?:19|20)[0-9]{2})(?:\s*[-/]\s*((?:19|20)?[0-9]{2}))?\b`)
	// reFraction is a number with its set's total, a subset's letters on both.
	reFraction = regexp.MustCompile(`(?i)#?\b([a-z]{0,4}[0-9]{1,3}[a-z]?)/([a-z]{0,4}[0-9]{1,3})\b`)
	// reHashNumber is a number after "#".
	reHashNumber = regexp.MustCompile(`#\s?([A-Za-z]{0,5}[0-9]{1,3}[A-Za-z]?)\b`)
	// reNoNumber is a number after "No", with its period or without.
	reNoNumber = regexp.MustCompile(`(?i)\bno\.?\s?([0-9]{1,3})\b`)
	// reGalleryCode is a gallery number written without its total ("TG15").
	reGalleryCode = regexp.MustCompile(`(?i)\b(tg|gg|rc)\s?([0-9]{1,2})\b`)
)

// titleNumber is one collector number a title writes: as looked up (numberKey),
// the total written with it ("" for none), whether it was written "N/M", and
// the set its promo code names, spelled by words ("" for none), and whether
// it was written after "#" or "No" alone (hashed).
type titleNumber struct {
	number, total    string
	fraction, hashed bool
	set              string
}

// qualified reports whether a number carried more than its digits: a total, a
// promo's or subset's letters, or a promo code naming its set.
func (n titleNumber) qualified() bool {
	return n.fraction || n.set != "" || reNumberPrefix.MatchString(n.number)
}

// titleNumbers finds a seller's collector numbers through the catalog's promo
// letters and the codes sellers write for the promo sets numbered without them.
type titleNumbers struct {
	// promo finds a promo's code with letters the catalog numbers it by
	// ("SWSH103"), coded one with letters it does not ("SVP 045").
	promo, coded *regexp.Regexp
	codes        map[string]string
	// lastYear is the latest year a title's year can be (Pokemon's
	// lastPrintYear).
	lastYear int
}

// newTitleNumbers builds the number reading from the Pokemon matcher and the
// promo codes (marketPokemonFile.PromoCodes); a code naming no promo set is an
// error.
func newTitleNumbers(p *Pokemon, codes map[string]string) (titleNumbers, error) {
	out := titleNumbers{codes: map[string]string{}, lastYear: p.lastPrintYear}
	promoSets := map[string]bool{}
	for _, cards := range p.byNumber {
		for _, candidate := range cards {
			if candidate.promoSet {
				promoSets[candidate.set] = true
			}
		}
	}
	for _, code := range slices.Sorted(maps.Keys(codes)) {
		set := words(codes[code])
		if !promoSets[set] {
			return out, fmt.Errorf("%s: promo code %q names %q, which is no promo set", marketPokemonData, code, set)
		}
		out.codes[strings.ToLower(code)] = set
	}
	prefixes := slices.Clone(p.promoPrefixes)
	slices.SortStableFunc(prefixes, func(a, b string) int { return len(b) - len(a) })
	if len(prefixes) > 0 {
		out.promo = regexp.MustCompile(`(?i)\b(` + strings.Join(prefixes, "|") + `)\s?-?\s?#?\s?([0-9]{1,3}[a-z]?)\b`)
	}
	if len(out.codes) > 0 {
		coded := longestFirst(slices.Collect(maps.Keys(out.codes)))
		out.coded = regexp.MustCompile(`(?i)\b(` + strings.Join(coded, "|") + `)\s?(?:en\s?)?-?\s?#?\s?([0-9]{1,3})\b`)
	}
	return out, nil
}

// notNumbers answers where a title writes what is no collector number though
// it holds digits, and the year it writes first (0 for none).
func (n titleNumbers) notNumbers(title string) ([][]int, int) {
	var spans [][]int
	for _, pattern := range []*regexp.Regexp{reCertNumber, rePopCount, reLongDigits, reSetCodeColon} {
		spans = append(spans, pattern.FindAllStringIndex(title, -1)...)
	}
	year := 0
	for _, found := range reTitleYear.FindAllStringSubmatchIndex(title, -1) {
		from, _ := strconv.Atoi(title[found[2]:found[3]])
		if from < firstPrintYear || from > n.lastYear {
			continue
		}
		if found[4] >= 0 {
			to := title[found[4]:found[5]]
			if len(to) == 2 {
				to = title[found[2]:found[2]+2] + to
			}
			end, _ := strconv.Atoi(to)
			if end < from || end > n.lastYear {
				// No span of years: the year alone is.
				found[1] = found[3]
			}
		}
		spans = append(spans, found[:2])
		if year == 0 {
			year = from
		}
	}
	return spans, year
}

// withoutNotNumbers answers a title with what is no collector number blanked
// out.
func (n titleNumbers) withoutNotNumbers(title string) string {
	spans, _ := n.notNumbers(title)
	return cutSpans(title, spans, " ")
}

// read answers the collector numbers a title writes outside its slab (slabs)
// and what is no number, the title's parts between all of those, and its year.
func (n titleNumbers) read(title string, slabs [][]int) ([]titleNumber, []string, int) {
	notNumbers, year := n.notNumbers(title)
	return n.readWith(title, slabs, notNumbers, year)
}

// readWith is read, given what notNumbers answers for the title.
func (n titleNumbers) readWith(title string, slabs, notNumbers [][]int, year int) ([]titleNumber, []string, int) {
	taken := slices.Concat(notNumbers, slabs)
	var numbers []titleNumber
	add := func(span []int, number titleNumber) {
		if overlaps(span, taken) {
			return
		}
		taken = append(taken, span)
		numbers = append(numbers, number)
	}
	for _, found := range reFraction.FindAllStringSubmatchIndex(title, -1) {
		if found[0] > 0 && title[found[0]-1] == '.' {
			// The "5/10" of a grade "9.5/10" is none.
			continue
		}
		add(found[:2], titleNumber{number: numberKey(title[found[2]:found[3]]), total: title[found[4]:found[5]],
			fraction: true})
	}
	if n.promo != nil {
		for _, found := range n.promo.FindAllStringSubmatchIndex(title, -1) {
			add(found[:2], titleNumber{number: numberKey(title[found[2]:found[3]] + title[found[4]:found[5]])})
		}
	}
	if n.coded != nil {
		for _, found := range n.coded.FindAllStringSubmatchIndex(title, -1) {
			add(found[:2], titleNumber{number: numberKey(title[found[4]:found[5]]),
				set: n.codes[strings.ToLower(title[found[2]:found[3]])]})
		}
	}
	for _, found := range reGalleryCode.FindAllStringSubmatchIndex(title, -1) {
		add(found[:2], titleNumber{number: numberKey(title[found[2]:found[3]] + title[found[4]:found[5]])})
	}
	for _, found := range reHashNumber.FindAllStringSubmatchIndex(title, -1) {
		add(found[:2], titleNumber{number: numberKey(title[found[2]:found[3]]), hashed: true})
	}
	for _, found := range reNoNumber.FindAllStringSubmatchIndex(title, -1) {
		add(found[:2], titleNumber{number: numberKey(title[found[2]:found[3]]), hashed: true})
	}
	return numbers, partsBetween(title, taken), year
}

// cutSpans answers a text with each of the spans given written as with.
func cutSpans(text string, spans [][]int, with string) string {
	var out strings.Builder
	for i, part := range partsBetween(text, spans) {
		if i > 0 {
			out.WriteString(with)
		}
		out.WriteString(part)
	}
	return strings.Join(strings.Fields(out.String()), " ")
}

// partsBetween answers the parts of a text outside the spans given, which may
// overlap, in order.
func partsBetween(text string, spans [][]int) []string {
	cut := make([]bool, len(text))
	for _, span := range spans {
		for at := span[0]; at < span[1]; at++ {
			cut[at] = true
		}
	}
	var parts []string
	start := -1
	for at := 0; at <= len(text); at++ {
		inside := at < len(text) && !cut[at]
		switch {
		case inside && start < 0:
			start = at
		case !inside && start >= 0:
			parts = append(parts, text[start:at])
			start = -1
		}
	}
	return parts
}
