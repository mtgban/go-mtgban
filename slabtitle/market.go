package slabtitle

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// ProductRow is a marketplace's own record of a card: no copy, so no slab.
type ProductRow struct {
	ID                                         string // the marketplace's product id
	Title, Number, Set, Name, Finish, Language string
}

// ProductMatcher matches one game's marketplace product records.
type ProductMatcher interface {
	Match(ProductRow) Verdict
}

// marketMatcher is what a game with a marketplace reading supplies: its
// version (ebay-<game>-<n>, a family apart from the house reading's), how
// its listing matcher is built and how its product matcher is made from that
// listing matcher, whose index it reads through. product answers false when
// the Matcher given is not the game's listing matcher. productDecides lets
// its product verdicts supply a listing's match (MarketplaceProductDecides).
type marketMatcher struct {
	gameMatcher
	product        func(listing Matcher) (ProductMatcher, bool)
	productDecides bool
}

// marketMatchers are the games with a marketplace reading. A game joins with
// its version and both constructors; it must have a title matcher too. It
// joins here, in the literal: the -update-ebay-<game> test flags are made from
// this map when the package's variables are, before any init function runs.
var marketMatchers = map[matcher.Game]marketMatcher{
	matcher.GameMagic: {
		gameMatcher: gameMatcher{MagicMarketVersion, func(b *matcher.Backend) (Matcher, error) {
			m, err := NewMagic(b)
			if err != nil {
				return nil, err
			}
			return NewMagicMarket(m)
		}},
		product: func(listing Matcher) (ProductMatcher, bool) {
			market, ok := listing.(*MagicMarket)
			if !ok {
				return nil, false
			}
			return NewMagicMarketProduct(market), true
		},
		// A Magic card is printed in many sets alike, and sellers' choice
		// of an eBay product was not found to name the printing: a
		// listing's own title decides, so productDecides is left false.
	},
	matcher.GameYuGiOh: {
		gameMatcher: gameMatcher{YuGiOhMarketVersion, func(b *matcher.Backend) (Matcher, error) {
			y, err := NewYuGiOh(b)
			if err != nil {
				return nil, err
			}
			return NewYuGiOhMarket(y)
		}},
		product: func(listing Matcher) (ProductMatcher, bool) {
			market, ok := listing.(*YuGiOhMarket)
			if !ok {
				return nil, false
			}
			return NewYuGiOhMarketProduct(market), true
		},
		// No Yu-Gi-Oh! product record is stored, and an eBay product was
		// found to hold several rarities and editions of one code: a
		// listing's own title decides, so productDecides is left false.
	},
	matcher.GameOnePiece: {
		gameMatcher: gameMatcher{OnePieceMarketVersion, func(b *matcher.Backend) (Matcher, error) {
			o, err := NewOnePiece(b)
			if err != nil {
				return nil, err
			}
			return NewOnePieceMarket(o)
		}},
		product: func(listing Matcher) (ProductMatcher, bool) {
			market, ok := listing.(*OnePieceMarket)
			if !ok {
				return nil, false
			}
			return NewOnePieceMarketProduct(market), true
		},
		// No One Piece product record is stored, and one eBay product was
		// found to name two catalog products (a card and its parallel, a
		// reprint): a listing's own title decides, so productDecides is false.
	},
	matcher.GamePokemon: {
		gameMatcher: gameMatcher{PokemonMarketVersion, func(b *matcher.Backend) (Matcher, error) {
			p, err := NewPokemon(b)
			if err != nil {
				return nil, err
			}
			return NewPokemonMarket(p)
		}},
		product: func(listing Matcher) (ProductMatcher, bool) {
			market, ok := listing.(*PokemonMarket)
			if !ok {
				return nil, false
			}
			return NewPokemonMarketProduct(market), true
		},
		productDecides: true,
	},
}

// MarketplaceGames answers the games with a marketplace reading, sorted.
func MarketplaceGames() []matcher.Game {
	return slices.Sorted(maps.Keys(marketMatchers))
}

// MarketplaceVersion answers a game's marketplace matcher version, "" for a
// game with none.
func MarketplaceVersion(game matcher.Game) string {
	return marketMatchers[game].version
}

// NewMarketplace builds a game's matcher for marketplace listing titles from
// its catalog.
func NewMarketplace(game matcher.Game, b *matcher.Backend) (Matcher, error) {
	known, found := marketMatchers[game]
	if !found {
		return nil, fmt.Errorf("%s has no marketplace reading", game)
	}
	return known.build(b)
}

// NewMarketplaceProduct makes a game's matcher for marketplace product
// records from its listing matcher, the one NewMarketplace built for the
// game: the two read through one index of the catalog. A listing matcher of
// another sort is an error.
func NewMarketplaceProduct(game matcher.Game, listing Matcher) (ProductMatcher, error) {
	known, found := marketMatchers[game]
	if !found {
		return nil, fmt.Errorf("%s has no marketplace reading", game)
	}
	products, ok := known.product(listing)
	if !ok {
		return nil, fmt.Errorf("%s: a %T is not its marketplace listing matcher", game, listing)
	}
	return products, nil
}

// MarketplaceProductDecides reports whether a product verdict of the version
// given may supply the match of a listing its title leaves open: only one of a
// game set productDecides (Pokemon); no other, "", garbage or a house's.
func MarketplaceProductDecides(version string) bool {
	family, _, err := SplitVersion(version)
	if err != nil {
		return false
	}
	for _, known := range marketMatchers {
		knownFamily, _, err := SplitVersion(known.version)
		if err == nil && knownFamily == family {
			return known.productDecides
		}
	}
	return false
}

// marketBase is what every game's marketplace reading builds the same way
// around its house matcher, and embeds: the house's defaults with keepsSlab
// and refusesLanguage set (a refusal after the slab keeps it, and a language
// is refused once the slab is read), the sales words and slab reader of
// data/market.json and the game's own file, what is no collector number
// (marketFile.NotNumbers), and the words sellers write for a language the
// house does not read (languages) with the phrases holding one that name
// none (notLanguages), nil for none.
type marketBase struct {
	settings                titleDefaults
	words                   marketWords
	notNumbers              []*regexp.Regexp
	languages, notLanguages *regexp.Regexp
}

// marketParts are what a game builds its marketBase from: its grades and
// defaults, the phrases its reading knows (known), those whose number is no
// year (numbered), the phrases the sales cut keeps whole besides the shared
// file's (keep), and its own file's language words, spelled by words.
type marketParts struct {
	grades                  gradeWords
	defaults                titleDefaults
	known, numbered, keep   []string
	languages, notLanguages []string
}

// readMarketFiles reads data/market.json and the game's own file at path
// into own, and answers the shared file with own's words (the marketFile own
// embeds) added (marketFile.with).
func readMarketFiles(path string, own any, words *marketFile) (marketFile, error) {
	var shared marketFile
	err := readStrictData(marketData, &shared)
	if err != nil {
		return marketFile{}, err
	}
	err = readStrictData(path, own)
	if err != nil {
		return marketFile{}, err
	}
	shared.from, words.from = marketData, path
	return shared.with(*words), nil
}

// newMarketBase builds a game's marketBase from file (readMarketFiles). A
// known phrase holding a grader's name is no grader, and a known phrase
// holding a language word names no language.
func newMarketBase(file marketFile, parts marketParts) (marketBase, error) {
	notGraders := phrases(file.GraderWordsInNames)
	for _, phrase := range parts.known {
		if holdsGrader(phrase) {
			notGraders = append(notGraders, phrase)
		}
	}
	slab, err := newSlabReader(parts.grades, notGraders, parts.numbered).withCardWords(parts.known).
		withLabels(phrases(file.GradeLabels))
	if err != nil {
		return marketBase{}, fmt.Errorf("%s: %w", file.from, err)
	}
	slab, err = slab.withGraderLabels(file.GraderLabels)
	if err != nil {
		return marketBase{}, fmt.Errorf("%s: %w", file.from, err)
	}
	slab.subgrades, slab.noGraders = file.SubgradeWords, file.NoGraderWords
	keep := slices.Concat(phrases(file.GraderWordsInNames), phrases(file.NotLots), parts.keep)
	sold, err := newMarketWords(file, slices.Concat(parts.known, keep), slab)
	if err != nil {
		return marketBase{}, err
	}
	notNumbers, err := compileAll(file.from, file.NotNumbers)
	if err != nil {
		return marketBase{}, err
	}
	out := marketBase{settings: parts.defaults, words: sold, notNumbers: notNumbers,
		languages: phrasesPattern(parts.languages)}
	out.settings.keepsSlab, out.settings.refusesLanguage = true, true
	notLanguages := phrases(parts.notLanguages)
	if out.languages != nil {
		notLanguages = append(notLanguages, slices.DeleteFunc(slices.Clone(parts.known), func(phrase string) bool {
			return !out.languages.MatchString(phrase)
		})...)
	}
	out.notLanguages = phrasesPattern(notLanguages)
	return out, nil
}

// numberedPhrases answers the phrases holding a digit ("Core Set 2021"),
// whose number is no year.
func numberedPhrases(known []string) []string {
	return slices.DeleteFunc(slices.Clone(known), func(phrase string) bool {
		return !strings.ContainsAny(phrase, "0123456789")
	})
}

func (b *marketBase) defaults() *titleDefaults {
	return &b.settings
}

// labelKept answers a verdict keeping its grade label only where its grader
// prints it (GraderLabels): the house reads a label word after any grade.
func (b *marketBase) labelKept(verdict Verdict) Verdict {
	if !b.words.slab.ownsLabel(verdict.GradeLabel, verdict.Grader) {
		verdict.GradeLabel = ""
	}
	return verdict
}

// listedRefusal refuses a title listing several cards (Lots), then a raw
// card (Raw): what every marketplace reading refuses first.
func (b *marketBase) listedRefusal(title string, ungraded bool) string {
	switch {
	case b.words.severalCards(title):
		return ReasonSeveralCards
	case ungraded:
		return ReasonNotGraded
	}
	return ""
}

// slabRefusal answers the house's reason, else grade_mismatch for a title
// stating two slabs: neither is taken, and no slab is kept.
func slabRefusal(reason string, slab sellerSlab) string {
	if reason == "" && slab.several {
		return ReasonGradeMismatch
	}
	return reason
}

// marketTitle is what a marketplace reading reads of a title before run:
// the title with its sales words cut, the slab read from it (read: where
// nothing was cut from it), and, as written, whether it lists a raw card
// (Raw) and the flag or script naming its language (marked).
type marketTitle struct {
	title    string
	slab     sellerSlab
	read     bool
	ungraded bool
	flag     string
}

// titleOf reads a title before run: whether unnamed (the title as written,
// or without the names a raw card's mark is no mark in) lists a raw card,
// the flag or script written marks, and the slab of prepared once its sales
// words are cut.
func (w marketWords) titleOf(written, unnamed, prepared string) marketTitle {
	out := marketTitle{ungraded: w.ungraded(unnamed), flag: w.marked(written)}
	out.title, out.slab, out.read = w.cutRead(prepared)
	return out
}

// slabIn answers the slab of a screened title: the one titleOf read where the
// screen left the title as titleOf answered it, else read again.
func (t marketTitle) slabIn(w marketWords, screened string) sellerSlab {
	if t.read && screened == t.title {
		return t.slab
	}
	return w.slab.read(screened)
}

// lastHashNumber answers the last "#number" the parts write, its trailing
// marks trimmed; "" for none.
func lastHashNumber(parts []string) string {
	number := ""
	for _, part := range parts {
		found := reNumber.FindAllStringSubmatch(part, -1)
		if len(found) > 0 {
			number = strings.TrimRight(found[len(found)-1][1], ".-_/")
		}
	}
	return number
}

// spelledBody answers the parts' bodies as read spells each, a gap between
// each, skipping a part that spells none.
func spelledBody(parts []string, read func(string) string) string {
	var spelled []string
	for _, part := range parts {
		body := read(part)
		if body != "" {
			spelled = append(spelled, body)
		}
	}
	return strings.Join(spelled, " "+gap+" ")
}
