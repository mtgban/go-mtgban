package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The words every game's marketplace reading takes out of a seller's title or
// refuses it for: the sales words and marks, a lot's words, a raw card's, and
// the words sellers spell their own way (data/market.json, with a game's own
// file added).

// marketData is the marketplace readings' own word list (marketFile).
const marketData = "data/market.json"

// marketFile is data/market.json: what sellers of every game write in a title
// that the houses do not. A game's own file adds its words to it (with).
type marketFile struct {
	// SalesWords carry no card information ("new cert", "grail") and are taken
	// out of a title, as whole words, before anything is read. A grade word
	// beside the grade ("PSA 10 GEM MINT") is the slab's, and a word inside a
	// phrase the reading knows ("Rare Candy", "WoTC Promo") the card's: both
	// stay.
	SalesWords []string `json:"sales_words"`
	// GradeLabels are the grade words that are a grade's label wherever a
	// seller writes them ("Mint" is a 9's), so that one naming a grade well
	// off the title's contradicts it ("PSA 7 Mint"). The grade words sellers
	// write for the card itself are none: "NM" and "Near Mint" stand beside
	// every grade, and "Good", "Excellent", "Perfect", "Pristine" describe
	// ("Good Subgrades", "Pristine Condition"); "EX" is an era's too. Each must
	// be a grade word.
	GradeLabels []string `json:"grade_labels"`
	// GraderLabels are, by grade label key, the graders whose slabs print
	// that label, as the houses list them (a Black Label is BGS's, a Pristine
	// BGS's, CGC's, SGC's or TAG's, a Perfect CGC's). A label word counts for no other
	// grader ("Black Label PSA 10" gives PSA no label): beside its grade it
	// is an ordinary word. A key with no entry ("gemMint") is every grader's;
	// a key the grade data does not know, or a grader no title names, is an
	// error.
	GraderLabels map[string][]string `json:"grader_labels"`
	// SubgradeWords begin the words naming a subgrade after its grade ("10
	// Surface", "10 Subgrade").
	SubgradeWords []string `json:"subgrade_words"`
	// NoGraderWords are words a seller writes in capitals right before a
	// grade that name no grader ("POP 3", "AUTO 10"), lower case; any other
	// such word, where the title names no grader the readings know, is read
	// as a grader's (otherGrader).
	NoGraderWords []string `json:"no_grader_words"`
	// SalesPatterns are regular expressions, read without regard to case, for
	// the sales marks taken out as the words are: a population count, emoji,
	// runs of "*", "!" or "~".
	SalesPatterns []string `json:"sales_patterns"`
	// NotNumbers are regular expressions, read without regard to case, for
	// what a title writes with digits that is no collector number: a cert or
	// serial number, a population count, a run of seven or more digits.
	NotNumbers []string `json:"not_numbers"`
	// Lots are regular expressions, read without regard to case, for a listing
	// of several cards (ReasonSeveralCards), read outside the phrases the
	// reading knows ("Iron Bundle" is a card).
	Lots []string `json:"lots"`
	// NotLots are phrases holding a lot's words that list no several cards
	// ("Both Sides" of a photo), kept whole as the known phrases are.
	NotLots []string `json:"not_lots"`
	// Raw are regular expressions, read without regard to case, for a listing
	// of a card no grader has slabbed, whatever grade it hopes for ("Raw",
	// "PSA 10 Candidate"), read outside the phrases the reading knows.
	Raw []string `json:"raw"`
	// GraderWordsInNames are phrases holding a grader's name that name no
	// grader ("ACE SPEC"); the catalog's names holding one are read so too.
	GraderWordsInNames []string `json:"grader_words_in_names"`
	// Symbols maps a symbol a seller writes in a card's name to the catalog's
	// words for it ("♀" is the "F" of "Nidoran F"), written in before the
	// sales marks are taken out.
	Symbols map[string]string `json:"symbols"`
	// Spellings map a word as sellers write it to the word the readings know,
	// written in first: a grader's name spelled out ("Beckett" is BGS), an
	// abbreviation ("Illus." is "Illustration").
	Spellings map[string]string `json:"spellings"`
	// EnglishFlags are the flags of English-speaking countries; any other
	// flag a title carries names its card's language (marked).
	EnglishFlags []string `json:"english_flags"`
	// Scripts are regular expressions for the letters of a script other than
	// the Latin alphabet (kana, kanji, hangul, Thai), read as written: a title
	// holding one names its card's language (marked), unless it holds an
	// EnglishInScripts phrase.
	Scripts []string `json:"scripts"`
	// EnglishInScripts are words in those scripts saying a card is the
	// English printing ("英語", as in "英語版"), read as written anywhere in
	// the title.
	EnglishInScripts []string `json:"english_in_scripts"`
	// KeptWords, in a game's own file, are shared sales words its reading
	// reads as the card's ("ultra rare" names a Yu-Gi-Oh! product): they are
	// not cut.
	KeptWords []string `json:"kept_words"`
	// from names the files the words were read from, for their errors.
	from string
}

// with answers the file with a game's own words added: its lists after the
// file's, its entries over the file's, and its kept words out of the sales
// words.
func (f marketFile) with(own marketFile) marketFile {
	f.from = f.from + " + " + own.from
	f.SalesWords = slices.Concat(slices.DeleteFunc(slices.Clone(f.SalesWords), func(word string) bool {
		return slices.Contains(own.KeptWords, word)
	}), own.SalesWords)
	f.GradeLabels = slices.Concat(f.GradeLabels, own.GradeLabels)
	f.SubgradeWords = slices.Concat(f.SubgradeWords, own.SubgradeWords)
	f.NoGraderWords = slices.Concat(f.NoGraderWords, own.NoGraderWords)
	f.SalesPatterns = slices.Concat(f.SalesPatterns, own.SalesPatterns)
	f.NotNumbers = slices.Concat(f.NotNumbers, own.NotNumbers)
	f.Lots = slices.Concat(f.Lots, own.Lots)
	f.NotLots = slices.Concat(f.NotLots, own.NotLots)
	f.Raw = slices.Concat(f.Raw, own.Raw)
	f.EnglishFlags = slices.Concat(f.EnglishFlags, own.EnglishFlags)
	f.Scripts = slices.Concat(f.Scripts, own.Scripts)
	f.EnglishInScripts = slices.Concat(f.EnglishInScripts, own.EnglishInScripts)
	f.GraderWordsInNames = slices.Concat(f.GraderWordsInNames, own.GraderWordsInNames)
	f.GraderLabels = withEntries(f.GraderLabels, own.GraderLabels)
	f.Symbols = withEntries(f.Symbols, own.Symbols)
	f.Spellings = withEntries(f.Spellings, own.Spellings)
	return f
}

// withEntries answers base's entries with own's over them.
func withEntries[V any](base, own map[string]V) map[string]V {
	out := map[string]V{}
	maps.Copy(out, base)
	maps.Copy(out, own)
	return out
}

// marketWords is a game's market words (marketFile.with) compiled against its
// reading.
type marketWords struct {
	// cuts are the sales words, longest first, then the sales patterns.
	cuts []*regexp.Regexp
	// slab finds the graders, their grades and grade words (slabReader).
	slab slabReader
	// known finds the phrases the reading knows that hold a sales word, a
	// lot's words or a raw card's; nil for none.
	known *regexp.Regexp
	lots  []*regexp.Regexp
	raw   []*regexp.Regexp
	// spelled finds the words sellers write their own way (Spellings), by
	// their words in spellings; nil for none.
	spelled   *regexp.Regexp
	spellings map[string]string
	// englishFlags are marketFile.EnglishFlags.
	englishFlags []string
	// scripts and englishInScripts are marketFile.Scripts and
	// EnglishInScripts.
	scripts          []*regexp.Regexp
	englishInScripts []string
}

// newMarketWords compiles the file's words with the slab reader and, of the
// phrases the reading knows (spelled by words), those holding a sales word, a
// lot's words or a raw card's, which are kept whole.
func newMarketWords(file marketFile, known []string, slab slabReader) (marketWords, error) {
	out := marketWords{slab: slab, spellings: map[string]string{}}
	for written, known := range file.Spellings {
		out.spellings[words(written)] = known
	}
	out.spelled = phrasesPattern(slices.Collect(maps.Keys(out.spellings)))
	sales := slices.DeleteFunc(phrases(file.SalesWords), func(phrase string) bool { return phrase == "" })
	for _, phrase := range sales {
		out.cuts = append(out.cuts, regexp.MustCompile(`(?i)\b`+phrasePattern(phrase, `[\s-]+`)+`\b`))
	}
	patterns, err := compileAll(file.from, file.SalesPatterns)
	if err != nil {
		return out, err
	}
	out.cuts = append(out.cuts, patterns...)
	out.lots, err = compileAll(file.from, file.Lots)
	if err != nil {
		return out, err
	}
	out.raw, err = compileAll(file.from, file.Raw)
	if err != nil {
		return out, err
	}
	for _, flag := range file.EnglishFlags {
		if reFlag.FindString(flag) != flag {
			return out, fmt.Errorf("%s: english flag %q is no flag", file.from, flag)
		}
	}
	out.englishFlags = file.EnglishFlags
	out.scripts, err = compileAll(file.from, file.Scripts)
	if err != nil {
		return out, err
	}
	out.englishInScripts = file.EnglishInScripts

	// A known phrase that is itself a sales word ("ultra rare") sells.
	holds := func(phrase string) bool {
		if slices.Contains(sales, phrase) {
			return false
		}
		return slices.ContainsFunc(sales, func(word string) bool { return hasPhrase(phrase, word) }) ||
			slices.ContainsFunc(slices.Concat(patterns, out.lots, out.raw), func(pattern *regexp.Regexp) bool {
				return pattern.MatchString(phrase)
			})
	}
	out.known = phrasesPattern(slices.DeleteFunc(slices.Clone(known), func(phrase string) bool {
		return !holds(phrase)
	}))
	return out, nil
}

// phrasePattern answers a pattern finding a phrase spelled by words in a title
// as written: its words with the marks between given, an apostrophe anywhere
// in a word, "&" for "and", "é" for "e".
func phrasePattern(phrase, between string) string {
	var spelled []string
	for _, word := range strings.Fields(phrase) {
		if word == "and" {
			spelled = append(spelled, `(?:and|&)`)
			continue
		}
		letters := make([]string, 0, len(word))
		for _, letter := range word {
			// An "e" is written with its accent too ("Pokémon").
			if letter == 'e' {
				letters = append(letters, `[eé]`)
				continue
			}
			letters = append(letters, regexp.QuoteMeta(string(letter)))
		}
		spelled = append(spelled, strings.Join(letters, `['’]?`))
	}
	return strings.Join(spelled, between)
}

// keptSpans answers where in a title the slab read from it and the known
// phrases stand.
func (w marketWords) keptSpans(title string, slab sellerSlab) [][]int {
	kept := slab.spans()
	if w.known != nil {
		kept = append(kept, w.known.FindAllStringIndex(title, -1)...)
	}
	return kept
}

// overlaps reports whether a span overlaps any of the spans given.
func overlaps(span []int, spans [][]int) bool {
	return slices.ContainsFunc(spans, func(other []int) bool { return span[0] < other[1] && other[0] < span[1] })
}

// respelled answers a title with the words sellers write their own way
// written as the readings know them ("Beckett 9.5" is "BGS 9.5").
func (w marketWords) respelled(title string) string {
	if w.spelled == nil {
		return title
	}
	return w.spelled.ReplaceAllStringFunc(title, func(written string) string { return w.spellings[words(written)] })
}

// cutRead answers a title without its sales words and marks, its spaces made
// single (a title with none is answered as written), with the slab read from
// the title as written and whether that is the title answered (nothing was
// cut), so that the slab is not read from it again.
func (w marketWords) cutRead(title string) (string, sellerSlab, bool) {
	slab := w.slab.read(title)
	kept := w.keptSpans(title, slab)
	removed := make([]bool, len(title))
	cutAny := false
	for _, pattern := range w.cuts {
		for _, found := range pattern.FindAllStringIndex(title, -1) {
			if overlaps(found, kept) {
				continue
			}
			cutAny = true
			for at := found[0]; at < found[1]; at++ {
				removed[at] = true
			}
		}
	}
	if !cutAny {
		return title, slab, true
	}
	var out strings.Builder
	for at := range len(title) {
		switch {
		case !removed[at]:
			out.WriteByte(title[at])
		case at == 0 || !removed[at-1]:
			out.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(out.String()), " "), slab, false
}

// severalCards reports whether a title, outside the phrases the reading
// knows, lists several cards (Lots).
func (w marketWords) severalCards(title string) bool {
	if w.known != nil {
		title = w.known.ReplaceAllString(title, " "+gap+" ")
	}
	return slices.ContainsFunc(w.lots, func(lot *regexp.Regexp) bool { return lot.MatchString(title) })
}

// ungraded reports whether a title, outside the phrases the reading knows,
// lists a card no grader has slabbed (Raw).
func (w marketWords) ungraded(title string) bool {
	if w.known != nil {
		title = w.known.ReplaceAllString(title, " "+gap+" ")
	}
	return slices.ContainsFunc(w.raw, func(raw *regexp.Regexp) bool { return raw.MatchString(title) })
}

// spokenIn answers the language word a title writes that languages finds
// outside the phrases notLanguages finds, "" for none.
func spokenIn(languages, notLanguages *regexp.Regexp, title string) string {
	if languages == nil {
		return ""
	}
	if notLanguages != nil {
		title = notLanguages.ReplaceAllString(title, " "+gap+" ")
	}
	return languages.FindString(title)
}

// reFlag is a flag emoji: two regional indicator letters.
var reFlag = regexp.MustCompile(`[\x{1F1E6}-\x{1F1FF}]{2}`)

// marked answers the first flag a title as written carries that is no
// English-speaking country's (EnglishFlags), else the first letter of another
// script (Scripts) in a title saying nothing of English in it, "" for none:
// it names the card's language, as a seller's language word does.
func (w marketWords) marked(title string) string {
	for _, flag := range reFlag.FindAllString(title, -1) {
		if !slices.Contains(w.englishFlags, flag) {
			return flag
		}
	}
	if slices.ContainsFunc(w.englishInScripts, func(phrase string) bool { return strings.Contains(title, phrase) }) {
		return ""
	}
	for _, script := range w.scripts {
		found := script.FindString(title)
		if found != "" {
			return found
		}
	}
	return ""
}
