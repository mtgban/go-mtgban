package gradermatch

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mtgban/go-mtgban/auctionmatch"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/slabtitle"
)

// Card is one card a grader lists, as gradercardmodel stores it: Grader is
// the grader as stored ("cgc", "psa"), Ref its own key for the card, Game the
// stored name of the game ("Magic"). For CGC, SetName is its set name as
// stored, which ends with the card's language ("Alpha - English"); for PSA it
// is the brand, the game's words first. Number is as
// the grader wrote it, Year 0 for none; Variant, Description and Language may
// be "".
type Card struct {
	Grader, Ref, Game, SetName, Name, Number string
	Year                                     int
	Variant, Description, Language           string
}

// composeRevision counts the changes to how Title writes a card, the alias
// file's included: each moves what a card is matched to, so it raises the
// version (Version) and every stored verdict is matched again. It stays
// between 1 and 99, so that it never reaches the title matcher's count in
// Version; TestComposeRevisionPinsTheAliasFile pins the alias file beside it.
const composeRevision = 1

// titleGrade is the grade every title carries. A grader's card has no grade,
// but the title readers place a title only when it names a slab: 10 is a
// grade CGC and PSA both issue, and alone, with no label word beside it, every
// game reads it as the grade and no label.
const titleGrade = "10"

// Version answers the matcher version the graders' verdicts of a game are
// stored under: "graders-<game>-<n>", n being the count of the game's title
// matcher version times 100 plus composeRevision, so either moving matches
// every card again. A game with no title matcher answers "".
func Version(game matcher.Game) string {
	_, count, err := slabtitle.SplitVersion(slabtitle.Version(game))
	if err != nil {
		return ""
	}
	return auctionmatch.GraderFamily(game) + "-" + strconv.FormatInt(count*100+composeRevision, 10)
}

// storedName is auctionmatch.StoredName: the graders' tables name the games
// as the auction tables do.
func storedName(game matcher.Game) (string, bool) { return auctionmatch.StoredName(game) }

// words are a game's words in a title: those the houses write after the year,
// and the prefixes PSA's brands open with, longest first.
type words struct {
	title  string
	brands []string
}

// gameWords are, by stored name, the words the houses write for the game after
// the year, as their titles in slabtitle's golden tables do, and the words
// PSA's brands open with for it.
var gameWords = map[string]words{
	"Magic":     {"Magic The Gathering MTG", []string{"MAGIC THE GATHERING", "MAGIC"}},
	"Pokemon":   {"Pokemon", []string{"POKEMON"}},
	"One-Piece": {"One Piece", []string{"ONE PIECE CARD GAME", "ONE PIECE"}},
	"Yugioh":    {"Yu-Gi-Oh!", []string{"YU-GI-OH!", "YU-GI-OH", "YUGIOH"}},
	"Lorcana":   {"Disney Lorcana", []string{"DISNEY LORCANA", "LORCANA"}},
	"Riftbound": {"Riftbound League Of Legends LoL", []string{"RIFTBOUND LEAGUE OF LEGENDS", "RIFTBOUND"}},
	"Gundam":    {"Gundam Card Game", []string{"GUNDAM CARD GAME", "GUNDAM"}},
}

// aliases are the set names data/set_names.json maps: by grader as stored, by
// game's stored name, the grader's name for a set to the one the game's title
// matcher reads.
type aliases map[string]map[string]map[string]string

//go:embed data/set_names.json
var setNamesFile []byte

// setNames is data/set_names.json, read when the package loads.
var setNames = mustSetNames()

func mustSetNames() aliases {
	read, err := readSetNames()
	if err != nil {
		panic(err)
	}
	return read
}

// readSetNames reads data/set_names.json, refusing a key it does not know.
func readSetNames() (aliases, error) {
	var read aliases
	decoder := json.NewDecoder(bytes.NewReader(setNamesFile))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(&read)
	if err != nil {
		return nil, fmt.Errorf("gradermatch: data/set_names.json: %w", err)
	}
	return read, nil
}

// Title writes a card as a house writes a slab's title: the year, the game's
// words, a language other than English, the set name, the variant, the name,
// "#" and the number, the grader in capitals and titleGrade, each part left
// out where the card has none. The set name is the alias file's where it
// names the grader's (setNames); otherwise PSA's brand loses the game's words
// it opens with. Description is left out on purpose: CGC writes a rarity
// there ("Uncommon", "Basic Land"), which no house writes in a slab's title
// and the title readers would count as words the card does not explain. A
// card with no set wording left is never matched (verdictOf).
func Title(c Card) string {
	game := gameWords[c.Game]
	var parts []string
	if c.Year > 0 {
		parts = append(parts, strconv.Itoa(c.Year))
	}
	parts = append(parts, game.title, language(c.Language), setName(c, game), c.Variant, c.Name)
	if number := strings.TrimSpace(c.Number); number != "" {
		parts = append(parts, "#"+strings.TrimPrefix(number, "#"))
	}
	parts = append(parts, strings.ToUpper(strings.TrimSpace(c.Grader)), titleGrade)
	var kept []string
	for _, part := range parts {
		if part = strings.Join(strings.Fields(part), " "); part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, " ")
}

// setName answers the card's set name as the title writes it.
func setName(c Card, game words) string {
	name := strings.TrimSpace(c.SetName)
	if alias, found := setNames[c.Grader][c.Game][name]; found {
		return alias
	}
	if c.Grader != "psa" {
		return name
	}
	for _, brand := range game.brands {
		if len(name) < len(brand) || !strings.EqualFold(name[:len(brand)], brand) {
			continue
		}
		if rest := name[len(brand):]; rest == "" || rest[0] == ' ' {
			return strings.TrimSpace(rest)
		}
	}
	return name
}

// language answers a language other than English as the houses write it
// ("Japanese"), "" for English or none.
func language(stated string) string {
	fields := strings.Fields(stated)
	for i, word := range fields {
		first, size := utf8.DecodeRuneInString(word)
		fields[i] = string(unicode.ToUpper(first)) + strings.ToLower(word[size:])
	}
	written := strings.Join(fields, " ")
	if written == "English" {
		return ""
	}
	return written
}
