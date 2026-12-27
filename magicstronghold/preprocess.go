package magicstronghold

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

var errNoID = errors.New("neither a picture of the catalog nor a number")

var errElsewhere = errors.New("landed on another printing")

var conditions = map[string]mtgban.Condition{
	"NM/Mint":           mtgban.NM,
	"Near Mint":         mtgban.NM,
	"Lightly Played":    mtgban.SP,
	"Moderately Played": mtgban.MP,
	"Sleeve Playable":   mtgban.HP,
	"Damaged":           mtgban.PO,
}

var (
	// pictureRE finds TCGplayer's product id, or Scryfall's for Magic, in the
	// name of a picture of the catalog: "lorcana_singles/13581/561600.jpg".
	pictureRE = regexp.MustCompile(`^[a-z_]+_singles/[^/]+/(\d+|[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})(?:-etched)?[_.]`)

	// numberRE finds the number of a card in its title, "Mew (#8/100)", last
	// in one whose name has a number, "Blaine's Quiz #3 (#112/132)".
	numberRE = regexp.MustCompile(`#([A-Za-z]*)0*(\d+)`)

	// pairRE finds the numbers of both faces of a token: "(#10&6)".
	pairRE = regexp.MustCompile(`#(\d+)&(\d+)`)

	slabRE = regexp.MustCompile(`\b(?:PSA|BGS|CGC|Beckett) \d`)
)

// shelves are the sets of promos a listing with no wording of its own is of,
// under a name the matcher does not hold it to.
var shelves = map[string]string{
	"Disney Lorcana Promo Cards": "DLPC",
	"Secret Lair Promos":         "SLP",
}

// listing is what a product says of the card it sells.
type listing struct {
	// title is the name as the shop has it, "Ice (#7/9) - 1st Edition", of
	// name, words and tail.
	title string
	name  string
	words string
	tail  string

	set    string
	finish string
	// id is of the catalog the picture came from, blank for the shop's own.
	id string
}

func readListing(p *product) listing {
	l := listing{title: p.Name, name: p.Name, set: p.Category, finish: p.Fields.Finish}
	// A plain Lorcana card has a dash of its own, "Goofy - Musketeer"
	i := strings.LastIndex(p.Name, " - ")
	if i >= 0 {
		l.name, l.tail = p.Name[:i], p.Name[i+3:]
	}
	l.name, l.words, _ = strings.Cut(l.name, " (")
	l.words = strings.NewReplacer("(", "", ")", "", "#", "").Replace(l.words)
	m := pictureRE.FindStringSubmatch(p.Image)
	if m != nil {
		l.id = m[1]
	}
	return l
}

// finishName is the finish as the datastore names it. The tail of a title has
// the print run, which the shop's own finish leaves out.
func (l *listing) finishName(game matcher.Game) string {
	run := strings.HasPrefix(l.tail, "1st Edition") || strings.HasPrefix(l.tail, "Unlimited")
	switch {
	case run && game == matcher.GameFleshAndBlood && strings.HasSuffix(l.tail, "Edition"):
		return l.tail + " Normal"
	case run:
		return l.tail
	case l.finish == "Regular":
		return "Normal"
	}
	return l.finish
}

func match(b *matcher.Backend, l listing) (string, error) {
	if slabRE.MatchString(l.title) {
		return "", matcher.ErrUnsupported
	}
	// A card of the Japanese catalog, which the datastore leaves out
	if b.Game == matcher.GamePokemon && strings.HasPrefix(l.words, "JP ") {
		return "", matcher.ErrUnsupported
	}
	if l.id == "" && l.words == "" {
		// A Lorcana name can run on past the dash
		for _, name := range []string{l.title, l.name} {
			held := b.MatchInSet(name, shelves[l.set])
			if len(held) == 1 {
				l.id = held[0].UUID
				break
			}
		}
	}
	japanese := b.Game == matcher.GameMagic && strings.HasPrefix(l.words, "JA")
	card := &matcher.InputCard{ID: l.id, Foil: l.finish != "Regular"}
	etched := b.Game == matcher.GameMagic && strings.HasPrefix(l.tail, "Foil Etched")
	if etched {
		card.Finish = "Etched"
	} else if b.Game != matcher.GameMagic {
		card.Finish = l.finishName(b.Game)
	}
	if l.id == "" {
		// Magic's names recur, in one set too
		if b.Game == matcher.GameMagic && !numberRE.MatchString(l.title) {
			if japanese {
				return "", matcher.ErrUnsupported
			}
			return "", errNoID
		}
		card.Name, card.Variation, card.Edition = l.name, l.words, l.set
		if b.Game == matcher.GameLorcana && !card.Foil {
			card.Name, _, _ = strings.Cut(l.title, " (")
		}
		if b.Game == matcher.GameRiftbound {
			card.Name = legendName(b, l.name, l.set)
		}
	}
	cardID, err := b.Match(card)
	if etched && errors.Is(err, matcher.ErrCardWrongFinish) {
		card.Finish = ""
		cardID, err = b.Match(card)
	}
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	// The picture of a two-sided token is of its front
	if b.Game == matcher.GameMagic && strings.HasSuffix(l.tail, "Token") &&
		magic.NamesTwoFaces(l.name) && !strings.Contains(co.Name, " // ") {
		cardID, err = tokenPair(b, l, co)
		if err != nil {
			return "", err
		}
		co, err = b.GetUUID(cardID)
		if err != nil {
			return "", err
		}
	} else if !l.names(co) || !l.numbers(co) {
		return "", fmt.Errorf("%w: %q on %s", errElsewhere, l.title, co)
	}
	// Some Japanese copies are under the picture of the English card
	if japanese && co.Language != "Japanese" {
		return "", matcher.ErrUnsupported
	}
	// The matcher answers a finish it does not have with another. A card of one
	// finish is no other, whatever the shop calls it
	if card.Foil != (co.Foil || co.Etched) || etched && !co.Etched && len(co.FoilUUIDs) > 1 {
		return "", fmt.Errorf("%w: %s %q on %s", errElsewhere, l.finish, l.title, co)
	}
	return cardID, nil
}

// legendName is the name of a legend as the datastore has it, by its epithet
// alone, where a title leads it with the champion: "Ekko, Boy Who Shattered
// Time". The epithet has to name a card of the set the listing is in.
func legendName(b *matcher.Backend, name, edition string) string {
	_, epithet, found := strings.Cut(name, ", ")
	set, err := b.GetSetByName(edition)
	if !found || err != nil {
		return name
	}
	cardIDs, _ := b.SearchEquals(epithet)
	for _, cardID := range cardIDs {
		co, err := b.GetUUID(cardID)
		if err == nil && co.SetCode == set.Code {
			return epithet
		}
	}
	return name
}

// tokenPair finds the token with one face on its front and the other the title
// names on its back, told by its number from others of that name,
// "Robot // Lander (#10&6)".
func tokenPair(b *matcher.Backend, l listing, front *matcher.CardObject) (string, error) {
	foil := l.finish != "Regular"
	id := magic.MatchTokenPairingBySetNumber(b, front.SetCode, front.Number, l.name, foil)
	m := pairRE.FindStringSubmatch(l.title)
	if id == "" && m != nil {
		for _, number := range []string{m[1] + "//" + m[2], m[2] + "//" + m[1]} {
			cards := b.MatchWithNumber("", front.SetCode, number)
			if len(cards) == 1 && magic.TokenPairAgrees(b, cards[0].UUID, l.name) {
				id = cards[0].UUID
			}
		}
	}
	if id == "" {
		return "", fmt.Errorf("%w: no pair of %q", errElsewhere, l.title)
	}
	return b.MatchID(id, foil)
}

// names reports whether a title has the name of a card in it, or of a face of
// it, or starts it.
func (l *listing) names(co *matcher.CardObject) bool {
	name := matcher.Normalize(l.name)
	if name != "" && strings.HasPrefix(matcher.Normalize(co.Name), name) {
		return true
	}
	// A card from another franchise can be named after it alone
	for _, face := range append(strings.Split(co.Name, " // "), co.FlavorName, co.FaceFlavorName, co.PrintedName, co.FacePrintedName) {
		if face != "" && matcher.Contains(l.title, face) {
			return true
		}
	}
	return false
}

// numbers reports whether a title has the number of a card, or none.
func (l *listing) numbers(co *matcher.CardObject) bool {
	all := numberRE.FindAllStringSubmatch(l.title, -1)
	if len(all) == 0 {
		return true
	}
	have := numberRE.FindStringSubmatch("#" + co.Number)
	return have != nil && have[2] == all[len(all)-1][2]
}
