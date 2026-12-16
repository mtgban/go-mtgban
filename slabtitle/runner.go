package slabtitle

import (
	"fmt"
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
	return Verdict{Status: Rejected, Reason: reason,
		Grader: slab.Grader, Grade: slab.Grade, GradeLabel: slab.GradeLabel}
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

// serialCopy answers a serial title Ambiguous variant: one that matched lists its
// one product, and one that left only its printing open keeps the products it was
// left between; a grade, language, year, words or no-card answer stands.
func serialCopy(verdict Verdict, serial bool) Verdict {
	if serial && verdict.Status == Ambiguous && verdict.Reason == ReasonPrinting {
		verdict.Reason = ReasonVariant
		return verdict
	}
	if !serial || verdict.Status != Matched {
		return verdict
	}
	product := verdict.ProductID
	verdict.ProductID, verdict.Printing, verdict.CardID = 0, "", ""
	return ambiguous(verdict, ReasonVariant, []int64{product})
}

// unserialled answers a body without the words naming a serial copy
// (serialPhrases), and whether it held one.
func (d *titleDefaults) unserialled(body string) (string, bool) {
	plain := body
	for _, phrase := range d.serialPhrases {
		for hasPhrase(plain, phrase) {
			plain = strings.Join(strings.Fields(replacePhrase(plain, phrase, "")), " ")
		}
	}
	return plain, plain != body
}

// cutSerialNames answers a title without the words naming a serial copy
// (serialNames), and whether it held one.
func (d *titleDefaults) cutSerialNames(title string) (string, bool) {
	if d.serialNames == nil || !d.serialNames.MatchString(title) {
		return title, false
	}
	return d.serialNames.ReplaceAllString(title, " "), true
}

// serialNamesPattern answers a pattern finding any of the words given as
// whole words, in any case and with a space or hyphen between them; nil for
// no words.
func serialNamesPattern(names []string) *regexp.Regexp {
	if len(names) == 0 {
		return nil
	}
	quoted := make([]string, 0, len(names))
	for _, name := range names {
		quoted = append(quoted, strings.Join(strings.Fields(regexp.QuoteMeta(name)), `[\s-]+`))
	}
	return regexp.MustCompile(`(?i)\b(?:` + strings.Join(quoted, "|") + `)\b`)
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

// ofSet is a catalog card of a game's index filed under its set's code.
type ofSet interface {
	comparable
	setCode() string
}

// insideOther reports whether the phrase naming a candidate's set (spelled)
// is inside a longer phrase naming another candidate's other set: "Origins"
// beside "Origins Proving Grounds". A candidate named by a label ("") is not.
func insideOther[C ofSet](spelled map[C]string, candidate C) bool {
	phrase := spelled[candidate]
	for other, longer := range spelled {
		if other.setCode() != candidate.setCode() && phrase != "" && longer != phrase && hasPhrase(longer, phrase) {
			return true
		}
	}
	return false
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

// outnamed drops the candidates whose name, as nameOf reads it, is inside
// another candidate's longer name ("Charizard" beside "Dark Charizard").
func outnamed[C any](named []C, nameOf func(C) string) []C {
	return slices.DeleteFunc(slices.Clone(named), func(candidate C) bool {
		return slices.ContainsFunc(named, func(other C) bool {
			longer, shorter := nameOf(other), nameOf(candidate)
			return longer != shorter && hasPhrase(longer, shorter)
		})
	})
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

// spellsLanguage reports whether a text spelled by words names the language
// by one of its phrases.
func spellsLanguage(text string, languages map[string]string, language string) bool {
	for phrase, named := range languages {
		if named == language && hasPhrase(text, phrase) {
			return true
		}
	}
	return false
}

// languageAmong answers the language other than English a title spelled by
// words names, trying the phrases in the order given; "" for none.
func languageAmong(whole string, order []string, languages map[string]string) string {
	for _, phrase := range order {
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

// settle matches a product in TCGplayer's printing where the site's own
// resolution of it (this very call) gives the uuid wanted; any other answer
// leaves the row Ambiguous for its printing.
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

// titleRules are the stages run reads a game's title through. A game embeds
// titleDefaults and writes the rest; run calls every stage through the
// rules, as an embedded default cannot reach an override.
type titleRules interface {
	// defaults answers the vocabulary and settings run reads.
	defaults() *titleDefaults
	// screen reads the title before its slab.
	screen(row Row) screening
	// refused answers the reason a title is refused before its slab, "" for none.
	refused(row Row, s screening) string
	// readTitle sets the reading's body and its two numbers.
	readTitle(reading *titleReading)
	// pickNumber chooses the number to look up, or answers without one.
	pickNumber(reading *titleReading) numberPick
	// resolveNumber finds the card and printing a number names.
	resolveNumber(number string, fromHouse bool, reading *titleReading) Verdict
	// final answers the verdict a row ends with.
	final(verdict Verdict, reading *titleReading) Verdict
}

// titleDefaults holds what every game's gates read, and answers the stages
// a game has no reading of its own for.
type titleDefaults struct {
	// rejects name no single card and oddities a copy the catalog never sells.
	rejects, oddities []string
	// lots are the reject patterns, read on the title as written.
	lots []*regexp.Regexp
	// notNumbered are the words after which a "#" number is no card's.
	notNumbered []string
	// numberPattern finds a title's "#" numbers (reNumber where nil), and
	// cardKey answers the key listsCards counts a number under, and whether
	// it is a card's number at all (plainKey where nil).
	numberPattern *regexp.Regexp
	cardKey       func(found string) (key string, counted bool)
	// serials are the serial number patterns, serialWord the body's word for
	// a serial number, and serialPhrases the words naming a serial copy,
	// spelled and longest first (unserialled).
	serials       []*regexp.Regexp
	serialWord    string
	serialPhrases []string
	// serialNames finds the words naming a serial copy in a game whose catalog
	// sells none (cutSerialNames), nil for none.
	serialNames *regexp.Regexp
	// graderWords find names holding a grader's name (joinGraderWords).
	graderWords []*regexp.Regexp
	grades      gradeWords
	// keepsSlab: a refusal keeps the slab read. refusesLanguage: a title
	// naming a language other than English is refused once its slab is read.
	keepsSlab, refusesLanguage bool
}

// loadGates reads what every game's gates are read from: its
// data/<game>_rejects.json, the reject phrases spelled by spellAll, the serial
// patterns of its data/<game>_words.json, and data/grade_words.json.
func (d *titleDefaults) loadGates(game matcher.Game, serials []string, spellAll func([]string) []string) error {
	path := fmt.Sprintf("data/%s_rejects.json", game)
	var rejects rejectsFile
	err := readData(path, &rejects)
	if err != nil {
		return err
	}
	d.rejects, d.notNumbered = spellAll(rejects.Phrases), phrases(rejects.NotCardNumbersAfter)
	d.lots, err = compileAll(path, rejects.Patterns)
	if err != nil {
		return err
	}
	d.serials, err = compileAll(fmt.Sprintf("data/%s_words.json", game), serials)
	if err != nil {
		return err
	}
	d.grades, err = readGradeWords()
	return err
}

// screening is what a game reads of a row's title before its slab.
type screening struct {
	// title is the title the gates read, its serial numbers cut out.
	title  string
	serial bool
	// whole is the title spelled the game's way, the words an alteration is
	// looked for in, and screened the words the refusals read.
	whole, screened string
	// language is the language other than English named, "" for none.
	language string
	// parsed is the title parsed with its grader words joined, where the
	// game's screen has parsed it already; run parses it where nil.
	parsed *Parsed
	// extra is what a game carries from its screening and reading to its
	// lookups, read through the game's own accessor.
	extra any
}

// titleReading is what run has read of a row when it hands it to the stages.
type titleReading struct {
	screening
	row            Row
	slab           Verdict
	parsed         Parsed
	body           string
	years          yearSpan
	titled, stated string
}

// pickKind is what a game's choice between two numbers comes to.
type pickKind int

const (
	// lookUp: the number is looked up.
	lookUp pickKind = iota
	// settled: the verdict settles the row with no lookup.
	settled
	// disagree: the number disagrees with the house's stated one.
	disagree
)

// numberPick is a game's choice between the title's number and the house's.
type numberPick struct {
	kind pickKind
	// number is the number looked up, or the one that disagrees with the
	// stated one. fromHouse: it is the house's stated number. titled: the
	// disagreeing number is the title's "#number", not one read elsewhere.
	number            string
	fromHouse, titled bool
	verdict           Verdict
}

// pickTitled looks the title's number up.
func pickTitled(reading *titleReading) numberPick {
	return numberPick{kind: lookUp, number: reading.titled}
}

// pickStated looks the house's stated number up.
func pickStated(reading *titleReading) numberPick {
	return numberPick{kind: lookUp, number: reading.stated, fromHouse: reading.stated != ""}
}

// settledAs settles the row with the verdict.
func settledAs(verdict Verdict) numberPick {
	return numberPick{kind: settled, verdict: verdict}
}

// disagreeing reads both a number and the stated one, and answers the
// disagreement.
func disagreeing(number string, titled bool) numberPick {
	return numberPick{kind: disagree, number: number, titled: titled}
}

func (d *titleDefaults) defaults() *titleDefaults {
	return d
}

// refused refuses a reject phrase in the screened words, a lot, several
// cards listed by number, and then an oddity in the screened words.
func (d *titleDefaults) refused(_ Row, s screening) string {
	if d.rejected(s.screened) || d.inLot(s.title) || d.listsCards(s.title) {
		return ReasonNonSetProduct
	}
	if d.odd(s.screened) {
		return ReasonVariant
	}
	return ""
}

func (d *titleDefaults) final(verdict Verdict, reading *titleReading) Verdict {
	return inLanguage(verdict, reading.language)
}

// run reads a row through a game's stages: refusals, slab, alteration and a
// refused language, then the number the game picks; a language's refusal is
// the language's, and serialCopy answers before the game's final.
func run(rules titleRules, row Row) Verdict {
	d := rules.defaults()
	s := rules.screen(row)
	refuse := func(reason string, slab Verdict) Verdict {
		if s.language != "" {
			reason = ReasonLanguage
		}
		if d.keepsSlab {
			return refusal(slab, reason)
		}
		return Verdict{Status: Rejected, Reason: reason}
	}
	reason := rules.refused(row, s)
	if reason != "" {
		return refuse(reason, Verdict{})
	}
	parsed := s.parsed
	if parsed == nil {
		own := d.grades.parse(joinGraderWords(s.title, d.graderWords))
		parsed = &own
	}
	slab, reason := d.grades.readSlab(row, *parsed)
	if reason != "" {
		return refuse(reason, slab)
	}
	if d.grades.alters(s.whole) {
		// An altered card is not the card, whatever its grade.
		return refuse(ReasonVariant, slab)
	}
	if d.refusesLanguage && s.language != "" {
		return refuse(ReasonLanguage, slab)
	}

	reading := &titleReading{screening: s, row: row, slab: slab, parsed: *parsed, years: yearsOf(row.Year, s.title)}
	final := func(verdict Verdict) Verdict {
		return rules.final(serialCopy(verdict, reading.serial), reading)
	}
	rules.readTitle(reading)
	pick := rules.pickNumber(reading)
	switch pick.kind {
	case settled:
		return final(pick.verdict)
	case disagree:
		// Two of the house's own fields disagree: neither is taken.
		other := rules.resolveNumber(pick.number, false, reading)
		byHouse := rules.resolveNumber(reading.stated, true, reading)
		var titled *Verdict
		if pick.titled {
			titled = &other
		}
		return final(disagreement(slab, other, titled, byHouse))
	}
	return final(rules.resolveNumber(pick.number, pick.fromHouse, reading))
}

// rejected reports whether a text holds a reject phrase.
func (d *titleDefaults) rejected(text string) bool {
	return slices.ContainsFunc(d.rejects, func(phrase string) bool { return hasPhrase(text, phrase) })
}

// odd reports whether a text holds an oddity phrase.
func (d *titleDefaults) odd(text string) bool {
	return slices.ContainsFunc(d.oddities, func(phrase string) bool { return hasPhrase(text, phrase) })
}

// inLot reports whether a title as written matches a lot pattern.
func (d *titleDefaults) inLot(title string) bool {
	spaced := reSpaces.ReplaceAllString(title, " ")
	return slices.ContainsFunc(d.lots, func(lot *regexp.Regexp) bool { return lot.MatchString(spaced) })
}

// listsCards reports whether a title carries two or more different numbers
// marked with "#", counted by cardKey: a lot of several cards. A number
// after a word in NotCardNumbersAfter is no card's.
func (d *titleDefaults) listsCards(title string) bool {
	pattern := d.numberPattern
	if pattern == nil {
		pattern = reNumber
	}
	cardKey := d.cardKey
	if cardKey == nil {
		cardKey = plainKey
	}
	numbers := map[string]bool{}
	for _, found := range pattern.FindAllStringSubmatchIndex(title, -1) {
		key, counted := cardKey(title[found[2]:found[3]])
		if !counted {
			continue
		}
		if d.notCardNumber(title, found[0]) {
			continue
		}
		numbers[key] = true
	}
	return len(numbers) > 1
}

// notCardNumber reports whether the "#" number at a title's byte offset
// follows the words of an entry of NotCardNumbersAfter: a place ("Luffy Deck
// #16", "Pop #3"), no card's.
func (d *titleDefaults) notCardNumber(title string, at int) bool {
	before := " " + words(title[:at])
	return slices.ContainsFunc(d.notNumbered, func(phrase string) bool { return strings.HasSuffix(before, " "+phrase) })
}

// plainKey is the cardKey fallback for a titleDefaults built without one.
func plainKey(found string) (string, bool) {
	number := cardNumber(found)
	return number, number != ""
}

// keyedBy answers the cardKey of a game that counts a "#" number with a
// digit (cardNumber) by the key fold answers for it.
func keyedBy(fold func(number string) string) func(found string) (string, bool) {
	return func(found string) (string, bool) {
		number := cardNumber(found)
		if number == "" {
			return "", false
		}
		return fold(number), true
	}
}

// cardNumber answers a "#" number as reNumber finds it without the marks
// after it, "" where it carries no digit.
func cardNumber(found string) string {
	number := strings.TrimRight(found, ".-_/")
	if !strings.ContainsAny(number, "0123456789") {
		return ""
	}
	return number
}

// serialRead is what a fraction a serial pattern finds is read as.
type serialRead int

const (
	// fractionStays: no serial number; the fraction stays as written.
	fractionStays serialRead = iota
	// serialCut: a serial number, cut out of the title.
	serialCut
	// serialAfterNumber: a serial number written after the title's own
	// "#number", which stays as "#number".
	serialAfterNumber
	// numberStays: no serial number; the fraction's number stays as
	// "#number", its total dropped.
	numberStays
	// fractionCut: no serial number, cut out of the title all the same.
	fractionCut
)

// serialVeto reads a fraction a serial pattern found, given as written, its
// number and run, and whether isSerial reads it as a serial number.
type serialVeto func(fraction, number, run string, serial bool) serialRead

// cutSerials takes the serial numbers out of a title ("23/50", "/100", as
// isSerial reads them about the grader) and reports whether it carried one.
// A game that reads more into a fraction says so through veto (nil: none).
func (d *titleDefaults) cutSerials(title string, veto serialVeto) (string, bool) {
	graded := len(title)
	graders := reGrader.FindAllStringIndex(joinGraderWords(title, d.graderWords), -1)
	if len(graders) > 0 {
		graded = graders[len(graders)-1][0]
	}
	serial := false
	for _, pattern := range d.serials {
		for _, found := range slices.Backward(pattern.FindAllStringSubmatchIndex(title, -1)) {
			number, run := "", title[found[4]:found[5]]
			if found[2] >= 0 {
				number = title[found[2]:found[3]]
			}
			read := fractionStays
			if isSerial(number, run, found[0] >= graded) {
				read = serialCut
			}
			if veto != nil {
				read = veto(title[found[0]:found[1]], number, run, read == serialCut)
			}
			switch read {
			case serialCut, fractionCut:
				serial = serial || read == serialCut
				title = title[:found[0]] + " " + title[found[1]:]
			case serialAfterNumber, numberStays:
				serial = serial || read == serialAfterNumber
				title = title[:found[0]] + " #" + number + " " + title[found[1]:]
			}
		}
	}
	return title, serial
}
