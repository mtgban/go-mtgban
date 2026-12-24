package ideal808

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

var (
	errNoID      = errors.New("no TCGplayer id")
	errElsewhere = errors.New("landed on another printing")
)

// listing is what a product says of the card it sells.
type listing struct {
	product

	// condition is blank for the buylist, which buys NM alone.
	condition mtgban.Condition
	finish    string
}

// readListing reads a product's description, "English - Near Mint - 1st
// Edition", or "English - 1st Edition" on the buylist.
func readListing(p product) (listing, error) {
	l := listing{product: p}
	parts := strings.Split(p.description, " - ")
	if len(parts) < 2 {
		return l, fmt.Errorf("unreadable description %q", p.description)
	}
	if parts[0] != "English" {
		return l, matcher.ErrUnsupported
	}
	l.finish = parts[len(parts)-1]
	if len(parts) > 2 {
		if parts[1] == "Unopened" {
			return l, matcher.ErrUnsupported
		}
		cond, err := mtgban.ParseCondition(parts[1])
		if err != nil {
			return l, err
		}
		l.condition = cond
	}
	return l, nil
}

// match finds the printing of a listing by its TCGplayer id and finish.
func match(b *matcher.Backend, l listing) (string, error) {
	if !isCard(l) {
		return "", matcher.ErrUnsupported
	}
	if l.tcgID == "" {
		return "", errNoID
	}
	cardID, err := b.Match(&matcher.InputCard{ID: l.tcgID, Finish: l.finish, Foil: l.finish != "Normal"})
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if !agrees(l, co) {
		return "", fmt.Errorf("%w: %q %s on %s", errElsewhere, l.name, l.number, co)
	}
	// The matcher answers one print run for another
	if !sameRun(l.finish, co.Finish) {
		return "", fmt.Errorf("%w: %s on %s", errElsewhere, l.finish, co)
	}
	return cardID, nil
}

// otherWord is the word a listing may say for the other: the shop lists a
// product TCGplayer sells in one printing as Limited, as Unlimited, or twice.
var otherWord = map[string]string{
	"Limited":   "Unlimited",
	"Unlimited": "Limited",
}

// matchOther finds the printing of a listing under the other word, where its
// product is sold in that one printing alone.
func matchOther(b *matcher.Backend, l listing) (string, error) {
	l.finish = otherWord[l.finish]
	cardID, err := match(b, l)
	if err != nil {
		return "", err
	}
	co, err := b.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	for _, uuid := range co.FoilUUIDs {
		if uuid != co.UUID {
			return "", matcher.ErrCardWrongFinish
		}
	}
	return cardID, nil
}

// isCard tells the singles from the rest of what the shop files with them:
// an art card is also filed with a set's promos.
func isCard(l listing) bool {
	return !strings.HasPrefix(l.set, "Art Series: ") &&
		!strings.Contains(l.name, " Art Card") &&
		!strings.HasPrefix(l.name, "Code Card - ")
}

// agrees reports whether a listing's id is filed at the right card, which the
// shop names or numbers the same: a skin has a name of its own, and both have
// typos.
func agrees(l listing, co *matcher.CardObject) bool {
	number := digits(l.number)
	return names(l, co) || number != "" && number == digits(co.Number)
}

// names reports whether a listing's title has the name of a card in it, or of
// a face of it, or starts it: a playtest card says so in its name.
func names(l listing, co *matcher.CardObject) bool {
	title, _, _ := strings.Cut(l.name, " (")
	title = matcher.Normalize(title)
	if title != "" && strings.HasPrefix(matcher.Normalize(co.Name), title) {
		return true
	}
	for _, face := range strings.Split(co.Name, " // ") {
		if matcher.Contains(l.name, face) {
			return true
		}
	}
	return false
}

// digits is a number without its set, total, letters and leading zeros:
// "039a/298" and "39", "OP15-108" and "108".
func digits(number string) string {
	number, _, _ = strings.Cut(number, "/")
	number = number[strings.LastIndex(number, "-")+1:]
	return strings.TrimLeft(strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, number), "0")
}

// sameRun reports whether two finishes are of one print run, or one of them
// names none.
func sameRun(a, b string) bool {
	runA, runB := printRun(a), printRun(b)
	return runA == "" || runB == "" || runA == runB
}

func printRun(finish string) string {
	slug := matcher.FinishSlug(finish)
	for _, f := range matcher.Finishes {
		if f.Slug == slug {
			return f.Run
		}
	}
	return ""
}
