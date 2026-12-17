package slabtitle

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// YuGiOhMarketVersion is the version of the marketplace reading of Yu-Gi-Oh!
// titles: the slab read anywhere in the title, sellers' words taken out
// (data/market.json, data/market_yugioh.json) and the card read by its
// number, name and set as the house reading does.
const YuGiOhMarketVersion = "ebay-yugioh-10"

// marketYugiohData is the Yu-Gi-Oh! marketplace reading's own word list.
const marketYugiohData = "data/market_yugioh.json"

// yugiohFirstYear is the year the first Yu-Gi-Oh! cards were printed: a
// number of four digits from it to the catalog's last year is a year.
const yugiohFirstYear = 1999

// marketYugiohFile is data/market_yugioh.json.
type marketYugiohFile struct {
	// marketFile holds the words Yu-Gi-Oh! sellers write that the shared
	// file does not ("Konami"), which it adds to (marketFile.with).
	marketFile
	// Languages are the words sellers write for a language other than
	// English that the house does not ("Jap", "KOR"), spelled by words.
	Languages []string `json:"languages"`
	// NotLanguages are phrases holding a language word that name no
	// language, read before the language words; the catalog's names holding
	// one are read so too.
	NotLanguages []string `json:"not_languages"`
	// Editions map the words sellers write for an edition ("1st", "LE") to
	// the catalog's finish, after the house's; one naming no print run is an
	// error.
	Editions map[string]string `json:"editions"`
	// Rarities map the words sellers write for a rarity ("QCR") to the
	// catalog's rarities each may mean, after the house's; one naming a
	// rarity the catalog lacks is an error.
	Rarities map[string][]string `json:"rarities"`
	// Rejects name a listing that is no single card of the catalog: another
	// game, a sealed product, a proxy or a custom card (ReasonNonSetProduct).
	Rejects []string `json:"rejects"`
}

// YuGiOhMarket matches the titles sellers give graded Yu-Gi-Oh! cards on a
// marketplace, through the Yu-Gi-Oh! matcher's index, vocabulary and gates.
type YuGiOhMarket struct {
	marketBase
	yugioh *YuGiOh
	// lastYear is the catalog's last year.
	lastYear int
	// codes finds a code printed on a card: a set's letters the catalog's
	// numbers open with, its region's letters and its digits (printedCodes).
	codes *regexp.Regexp
	// bySet indexes the products by their set's code, setCodes in order, for
	// a title naming a set and no number.
	bySet    map[string][]*yugiohCard
	setCodes []string
	// rejects are marketYugiohFile.Rejects, spelled by words, and
	// rejectNames the known phrases holding one ("Proxy Dragon"), longest
	// first: the word is the name's there.
	rejects, rejectNames []string
}

// NewYuGiOhMarket builds the marketplace reading of Yu-Gi-Oh! titles around a
// Yu-Gi-Oh! matcher (NewYuGiOh), reading through a copy of it that holds
// nothing only the house reading reads (withoutHouseReading).
func NewYuGiOhMarket(y *YuGiOh) (*YuGiOhMarket, error) {
	y = y.withoutHouseReading()
	var own marketYugiohFile
	file, err := readMarketFiles(marketYugiohData, &own, &own.marketFile)
	if err != nil {
		return nil, err
	}
	err = y.withSellersWords(own.Editions, own.Rarities)
	if err != nil {
		return nil, err
	}
	known := yugiohKnownPhrases(y)
	base, err := newMarketBase(file, marketParts{grades: y.grades, defaults: y.titleDefaults, known: known,
		numbered: numberedPhrases(known), languages: own.Languages, notLanguages: own.NotLanguages})
	if err != nil {
		return nil, err
	}
	out := &YuGiOhMarket{marketBase: base, yugioh: y, lastYear: yugiohFirstYear, rejects: phrases(own.Rejects)}
	out.codes = printedCodes(y)
	out.bySet = map[string][]*yugiohCard{}
	for _, key := range slices.Sorted(maps.Keys(y.byNumber)) {
		for _, product := range y.byNumber[key] {
			out.bySet[product.set] = append(out.bySet[product.set], product)
		}
	}
	out.setCodes = slices.Sorted(maps.Keys(out.bySet))
	for _, phrase := range known {
		if slices.ContainsFunc(out.rejects, func(reject string) bool { return hasPhrase(phrase, reject) }) {
			out.rejectNames = append(out.rejectNames, phrase)
		}
	}
	out.rejectNames = longestFirst(out.rejectNames)
	for _, year := range y.setYears {
		out.lastYear = max(out.lastYear, year)
	}
	return out, nil
}

// withSellersWords adds sellers' edition and rarity words to the copy's own
// lists, the house's first; a word naming no print run, or a rarity the
// catalog lacks, is an error.
func (y *YuGiOh) withSellersWords(editions map[string]string, rarities map[string][]string) error {
	y.rarities = maps.Clone(y.rarities)
	for phrase, meant := range rarities {
		for _, rarity := range meant {
			name := matcher.RarityName(rarity)
			if !slices.Contains(y.backend.Rarities, name) {
				return fmt.Errorf("%s: %q names the rarity %q, which the catalog does not have",
					marketYugiohData, phrase, rarity)
			}
			y.rarities[words(phrase)] = append(slices.Clip(y.rarities[words(phrase)]), name)
		}
	}
	y.rarityPhrases = longestKeys(y.rarities)
	y.editions = maps.Clone(y.editions)
	for phrase, edition := range editions {
		finish, known := matcher.FinishOf(matcher.FinishSlug(edition))
		if !known || finish.Run == "" {
			return fmt.Errorf("%s: %q names the edition %q, which is no print run", marketYugiohData, phrase, edition)
		}
		y.editions[words(phrase)] = finish.TCGplayer
	}
	y.editionPhrases = longestKeys(y.editions)
	return nil
}

// printedCodes answers a pattern finding a card's printed code as sellers
// write it ("LOB-EN001", "lob001", "LOB EN 001", "#SDK-001"): a catalog
// number's set letters (not digits alone), a known region and the digits.
func printedCodes(y *YuGiOh) *regexp.Regexp {
	var codes, regions []string
	for code := range y.codes {
		if !digitsOnly(code) {
			codes = append(codes, regexp.QuoteMeta(code))
		}
	}
	for region := range y.knownRegions {
		if region != "" {
			regions = append(regions, regexp.QuoteMeta(region))
		}
	}
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}#])(#?(` + strings.Join(longestFirst(codes), "|") +
		`)(\s*[-–]\s*|\s*#|\s)?(` + strings.Join(longestFirst(regions), "|") + `)?(\s*-\s*|\s)?([0-9]{1,4}))\b`)
}

// yugiohKnownPhrases answers the phrases the Yu-Gi-Oh! reading knows,
// spelled by words: every spelling of the card names, the set namings, and
// the rarity, edition, language, tag and explaining words.
func yugiohKnownPhrases(y *YuGiOh) []string {
	known := map[string]bool{}
	add := func(list ...string) {
		for _, phrase := range list {
			if phrase != "" {
				known[phrase] = true
			}
		}
	}
	for _, products := range y.byNumber {
		for _, product := range products {
			add(product.names...)
			add(product.variant)
		}
	}
	for _, named := range y.setPhrases {
		add(named...)
	}
	for _, named := range y.codePhrases {
		add(named...)
	}
	for _, named := range y.tagPhrases {
		add(named...)
	}
	add(y.rarityPhrases...)
	add(y.editionPhrases...)
	add(y.languagePhrases...)
	add(y.explaining[len(y.explaining)-1]...)
	// A name or variant of digits alone ("7", "2020") is read as the grade or
	// year it spells: the slab and the years come before the card.
	return slices.DeleteFunc(slices.Sorted(maps.Keys(known)), func(phrase string) bool {
		return digitsOnly(strings.ReplaceAll(phrase, " ", ""))
	})
}

// CatalogProblems answers the entries of the Yu-Gi-Oh! data the catalog does
// not bear out (YuGiOh.CatalogProblems); none when all is well.
func (m *YuGiOhMarket) CatalogProblems() []string {
	return m.yugioh.CatalogProblems()
}

// Match finds the product and printing a seller's title names. The sales
// words go first; then the house gates, the slab and the language, as run
// reads them.
func (m *YuGiOhMarket) Match(row Row) Verdict {
	title, printed := m.coded(m.words.respelled(row.Title))
	call := yugiohMarketCall{YuGiOhMarket: m, printed: printed, marketTitle: m.words.titleOf(row.Title, row.Title, title)}
	row.Title = call.title
	return m.labelKept(run(&call, row))
}

// coded rewrites each printed code the catalog holds (holds) as its set's
// letters and its number after "#" ("LOB #LOB-EN001"), before the sales
// words cut its "EN", and answers the title and the codes.
func (m *YuGiOhMarket) coded(title string) (string, []string) {
	var printed []string
	out := m.codes.ReplaceAllStringFunc(title, func(found string) string {
		parts := m.codes.FindStringSubmatch(found)
		lead := found[:len(found)-len(parts[1])]
		letters, apart, region, between, digits := parts[2], parts[3], parts[4], parts[5], parts[6]
		if region == "" && strings.TrimSpace(apart+between) == "" && apart+between != "" && len(digits) != 3 {
			// Letters and digits apart by a space alone are a code only with the
			// digits printed padded to three ("SDK 001"), not "SDK 10".
			return found
		}
		number := letters + "-" + region + digits
		if !m.holds(number) {
			return found
		}
		printed = append(printed, number)
		return lead + letters + " #" + number + " "
	})
	return out, printed
}

// holds reports whether a code names a card the catalog holds, as written or
// without the region's letters it may drop (DroppedRegions), or names a
// language by its region.
func (m *YuGiOhMarket) holds(number string) bool {
	key := yugiohNumberWords(number)
	if len(m.yugioh.byNumber[key]) > 0 || len(m.yugioh.byNoRegion[key]) > 0 {
		return true
	}
	region, known := m.yugioh.regionOf(number)
	return known && m.yugioh.regions[region] != ""
}

// yugiohMarketCall reads one Yu-Gi-Oh! title, and its printed codes.
type yugiohMarketCall struct {
	*YuGiOhMarket
	marketTitle
	printed []string
}

// yugiohMarketScreen is what the reading carries from its screening: the
// slab the title states, and in the screened title what is no collector
// number, its years and its first year (0 for none).
type yugiohMarketScreen struct {
	slab       sellerSlab
	notNumbers [][]int
	years      [][]int
	year       int
	ungraded   bool
}

// yugiohMarketScreenOf answers what screen carried.
func yugiohMarketScreenOf(s screening) yugiohMarketScreen {
	carried, ok := s.extra.(yugiohMarketScreen)
	if !ok {
		return yugiohMarketScreen{}
	}
	return carried
}

// screen is the Yu-Gi-Oh! matcher's screen with the slab a seller's title
// states in place of the house's reading of its last grader, and the
// language words and flags sellers write besides the house's.
func (c *yugiohMarketCall) screen(row Row) screening {
	s := c.yugioh.screen(row)
	slab := c.slabIn(c.words, s.title)
	parsed := slab.parsed(s.title, c.yugioh.grades.parse(joinGraderWords(s.title, c.yugioh.graderWords)))
	s.parsed = &parsed
	for _, number := range c.printed {
		s.language = cmp.Or(s.language, c.yugioh.regionLanguage(number))
	}
	if s.language == "" {
		s.language = cmp.Or(spokenIn(c.languages, c.notLanguages, row.Title), c.flag)
	}
	notNumbers, years, year := c.readOut(s.title, slab.spans())
	s.extra = yugiohMarketScreen{slab: slab, notNumbers: notNumbers, years: years, year: year, ungraded: c.ungraded}
	return s
}

// readOut answers, outside a title's slabs, what is no collector number,
// where it writes a year (from yugiohFirstYear to the catalog's last year),
// and the first year (marketYears).
func (m *YuGiOhMarket) readOut(title string, slabs [][]int) ([][]int, [][]int, int) {
	return marketYears(title, slabs, m.notNumbers, m.words.slab.numbered, yugiohFirstYear, m.lastYear)
}

// refused refuses a lot, a raw card, a listing of no single card of the
// catalog (Rejects), what the Yu-Gi-Oh! matcher refuses but a language,
// which waits for the slab, then two slabs stated (grade_mismatch).
// Two different printed codes list several cards (several_cards).
func (c *yugiohMarketCall) refused(row Row, s screening) string {
	carried := yugiohMarketScreenOf(s)
	reason := c.listedRefusal(cutSpans(row.Title, carried.notNumbers, " "), carried.ungraded)
	if reason != "" {
		return reason
	}
	plain := withoutEach(s.whole, c.rejectNames)
	if slices.ContainsFunc(c.rejects, func(phrase string) bool { return hasPhrase(plain, phrase) }) {
		return ReasonNonSetProduct
	}
	s.language = ""
	s.title = cutSpans(s.title, carried.notNumbers, " ")
	reason = c.yugioh.refused(row, s)
	if reason == ReasonNonSetProduct && len(slices.Compact(slices.Sorted(slices.Values(c.printed)))) > 1 {
		return ReasonSeveralCards
	}
	return slabRefusal(reason, carried.slab)
}

// readTitle spells the body from the parts outside the slab, years and what
// is no collector number, a gap between each, and reads the last "#number"
// among them, else the one bare number (BareNumber); a year dates it.
func (c *yugiohMarketCall) readTitle(reading *titleReading) {
	carried := yugiohMarketScreenOf(reading.screening)
	taken := slices.Concat(carried.slab.spans(), carried.notNumbers, carried.years)
	parts := partsBetween(reading.title, taken)
	number := lastHashNumber(parts)
	body := spelledBody(parts, c.yugioh.readBody)
	if number == "" {
		number, body = c.yugioh.bareNumberOf(body)
	}
	reading.body, reading.titled, reading.stated = body, number, ""
	reading.years = yearSpan{}
	if carried.year != 0 {
		reading.years = yearSpan{carried.year, carried.year}
	}
}

// pickNumber looks the title's number up.
func (c *yugiohMarketCall) pickNumber(reading *titleReading) numberPick {
	return pickTitled(reading)
}

// resolveNumber reads the card as the Yu-Gi-Oh! matcher does; a title with
// no number is read among the products of the sets it names, through the
// same gates.
func (c *yugiohMarketCall) resolveNumber(number string, _ bool, reading *titleReading) Verdict {
	if number == "" {
		pool, wider := c.inNamedSets(reading.body)
		spelled := c.yugioh.named(wider, reading.body)
		if len(numbersOfYugioh(spelled)) > 1 {
			// The sets the title may mean hold the card at two numbers: a
			// North American and a European or worldwide print, which only a
			// code tells apart.
			return ambiguous(reading.slab, ReasonSeveralCards, productsOf(spelled))
		}
		return c.yugioh.resolveIn(reading.slab, pool, reading.body, reading.language, reading.years)
	}
	return c.yugioh.resolve(reading.slab, number, reading.body, reading.language, reading.years)
}

// inNamedSets answers the products of every set one of whose phrases the
// body holds, and wider, those of every set one of whose phrases holds the
// longest phrases named ("Invasion of Chaos" of its worldwide print).
func (c *yugiohMarketCall) inNamedSets(body string) (pool, wider []*yugiohCard) {
	var named []string
	for _, code := range c.setCodes {
		for _, phrase := range c.yugioh.setPhrases[code] {
			if hasPhrase(body, phrase) {
				pool = append(pool, c.bySet[code]...)
				named = append(named, phrase)
				break
			}
		}
	}
	named = slices.DeleteFunc(named, func(phrase string) bool {
		return slices.ContainsFunc(named, func(longer string) bool { return longer != phrase && hasPhrase(longer, phrase) })
	})
	for _, code := range c.setCodes {
		if slices.ContainsFunc(c.yugioh.setPhrases[code], func(phrase string) bool {
			return slices.ContainsFunc(named, func(spelled string) bool { return hasPhrase(phrase, spelled) })
		}) {
			wider = append(wider, c.bySet[code]...)
		}
	}
	return pool, wider
}

func (c *yugiohMarketCall) final(verdict Verdict, reading *titleReading) Verdict {
	return c.yugioh.final(verdict, reading)
}

// YuGiOhMarketProduct is the reading of a marketplace's own records of
// Yu-Gi-Oh! cards. None is stored, so none is read: every record is
// Unmatched no_card, and a listing stands on its own title.
type YuGiOhMarketProduct struct{}

// NewYuGiOhMarketProduct makes the reading of Yu-Gi-Oh! product records from
// the marketplace reading of titles.
func NewYuGiOhMarketProduct(*YuGiOhMarket) *YuGiOhMarketProduct {
	return &YuGiOhMarketProduct{}
}

// Match answers every record Unmatched no_card, by methodProductRecord, with
// no slab.
func (*YuGiOhMarketProduct) Match(ProductRow) Verdict {
	return Verdict{Status: Unmatched, Reason: ReasonNoCard, Method: methodProductRecord}
}
