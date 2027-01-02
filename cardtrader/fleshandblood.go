package cardtrader

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/mtgban/go-mtgban/matcher"
)

// fabCCTag is the catalog's word for the Classic Constructed printing, which
// CardTrader spells "CC Label".
const fabCCTag = "CC Tag"

// fabVersions spells a Flesh and Blood version the way the catalog does.
var fabVersions = strings.NewReplacer("CC Label", fabCCTag)

// fabPlainNumber takes the Classic Constructed marker off a collector number
// and says whether it was there. The catalog files that printing at the plain
// number and tells it from its twin by the tag alone, so a number wearing the
// marker names nothing, and the listing settles for whichever other set
// prints the card.
func fabPlainNumber(number string) (string, bool) {
	trimmed, found := strings.CutSuffix(number, "cc")
	if !found || trimmed == "" {
		return number, false
	}
	// Only a number wears the marker; a name ending in those letters does not.
	last := trimmed[len(trimmed)-1]
	if last < '0' || last > '9' {
		return number, false
	}
	return trimmed, true
}

// fabTreatments are the values a Flesh and Blood listing states as its own
// finish. A version naming one of them adds nothing the finish has not
// already said.
var fabTreatments = map[string]bool{
	"rainbow foil": true,
	"cold foil":    true,
	"gold foil":    true,
	"regular":      true,
	"normal":       true,
}

// fabWording keeps the half of a blueprint's version that names a printing
// rather than a finish. A version restating the collector number - "DYN115"
// against the number DYN115 - names nothing either, and would only stutter.
func fabWording(version, number string) string {
	var kept []string
	for _, part := range strings.Split(version, "|") {
		part = strings.TrimSpace(part)
		if part == "" || fabTreatments[strings.ToLower(part)] || strings.EqualFold(part, number) {
			continue
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, " ")
}

// fabNames spells the Flesh and Blood names Card Trader misspells.
var fabNames = map[string]string{
	"Kassai of the Golden Sands": "Kassai of the Golden Sand",
	"In the Palm of Your Hands":  "In the Palm of Your Hand",
}

// fabCodes spells the set codes Card Trader misspells in its collector
// numbers: the Heavy Hitters tokens are "HBY240" through "HBY242".
var fabCodes = map[string]string{
	"HBY": "HVY",
}

// fabBlueprintNumbers are the collector numbers Card Trader got wrong on a
// blueprint, keyed by the blueprint since the number it wrote names another
// card of the set: the Alpha shelf's Nimble Strike is filed a hundred below
// WTR185-187 and its Wrecker Romp a hundred above WTR029-031 (Cardmarket
// files both under the numbers the cards wear), and the Chane blitz deck's
// Bounding Demigon is CHN009 where CHN010 is Piercing Shadow Vise.
var fabBlueprintNumbers = map[int]string{
	215356: "WTR185",
	215357: "WTR186",
	215358: "WTR187",
	215188: "WTR029",
	215189: "WTR030",
	215190: "WTR031",
	158167: "CHN009",
	// The Nuu blitz deck's Fang Strike and Slither carry the parent set's
	// numbers instead of the blitz deck's own.
	289007: "NUU028",
	289009: "NUU029",
	// Azalea, Ace in the Hole // Azalea: blank, and the listings' ARC038
	// names the back face of twelve other pairings.
	215671: "ARC039//ARC038",
}

// fabNumber spells a Flesh and Blood blueprint's collector number the way the
// card wears it.
func fabNumber(bp *Blueprint, number string) string {
	if spelled, found := fabBlueprintNumbers[bp.ID]; found {
		return spelled
	}
	for code, spelled := range fabCodes {
		if strings.HasPrefix(number, code) {
			return spelled + strings.TrimPrefix(number, code)
		}
	}
	return number
}

// fabDoubleSidedFace reports whether a Flesh and Blood collector number
// names no printing of its own, existing in the backend only as a face of
// at least two double-sided pairings and never standalone. A number that also
// carries a printing of its own (Spectral Shield's MST158-A/-B) is excluded,
// since the listing may be that printing. A standalone printing only counts when
// it is sold in the listing's own finish: a foil-only one is not what a
// regular listing can be, which leaves it a face of one of the pairings.
func fabDoubleSidedFace(b *matcher.Backend, number string, foil bool) bool {
	if number == "" || strings.Contains(number, "//") {
		return false
	}
	pairs := map[string]bool{}
	for _, uuid := range b.GetUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		front, back, split := strings.Cut(co.Number, "//")
		if !split {
			rest, found := strings.CutPrefix(co.Number, number)
			if found && (rest == "" || !unicode.IsDigit(rune(rest[0]))) && co.Foil == foil {
				return false
			}
			continue
		}
		if front == number || back == number {
			pairs[co.Number] = true
		}
	}
	return len(pairs) >= 2
}

// fabPuzzleRe matches the name Card Trader gives a piece of a puzzle art
// card, quoting the face the piece is cut from.
var fabPuzzleRe = regexp.MustCompile(`^"(.+)" Macro Puzzle Card$`)

// fabPuzzleFaces spells the faces Card Trader names its own way: the map on
// the back of the Treasure Island puzzle is "Chart the High Seas" to it and
// "High Seas Map" to the datastore.
var fabPuzzleFaces = map[string]string{
	"Chart the High Seas":           "High Seas Map",
	"Kano, Dracai of Aether":        "Kano, Draci of Aether",
	"Taipanis, Dracai of Judgement": "Taipanis Draca of Judgement",
}

// fabArtCardSuffixes are the tails the datastore hangs on a double-sided art
// card's pair of faces.
var fabArtCardSuffixes = []string{" Double Sided Art Card", " Doubled Sided Art Card"}

// fabPuzzleName answers the datastore's name for a puzzle piece blueprint,
// empty for any other blueprint or a face no art card carries. Card Trader
// sells each face of a double-sided puzzle card as a product of its own,
// "\"Uzuri, Switchblade\" Macro Puzzle Card" and "\"Emperor, Dracai of Aesir\"
// Macro Puzzle Card", where the datastore keeps one printing per piece named
// by both faces; the face finds the printing, and the piece is the version's
// to say.
func fabPuzzleName(b *matcher.Backend, bp *Blueprint) string {
	face := fabPuzzleFace(bp.Name)
	if face == "" {
		return ""
	}
	uuids, err := b.SearchContains(face)
	if err != nil {
		return ""
	}
	var names []string
	for _, uuid := range uuids {
		co, err := b.GetUUID(uuid)
		if err != nil || !strings.Contains(co.Name, "//") {
			continue
		}
		if !strings.Contains(co.Name, "Art Card") && !strings.Contains(co.Number, "PZL") {
			continue
		}
		name := co.Name
		for _, suffix := range fabArtCardSuffixes {
			name = strings.TrimSuffix(name, suffix)
		}
		for part := range strings.SplitSeq(name, "//") {
			if matcher.Normalize(part) == matcher.Normalize(face) && !slices.Contains(names, co.Name) {
				names = append(names, co.Name)
			}
		}
	}
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

// fabPuzzleFace answers the face a puzzle piece blueprint quotes, spelled
// the way the datastore spells it, empty for any other blueprint.
func fabPuzzleFace(name string) string {
	m := fabPuzzleRe.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	if spelled, found := fabPuzzleFaces[m[1]]; found {
		return spelled
	}
	return m[1]
}

// fabPuzzlePiece spells the piece a puzzle blueprint's version names the way
// the datastore labels it: the middle piece is "Center" to Card Trader and
// "Middle Center" or "Center" to the datastore, and the longer spelling
// describes both.
func fabPuzzlePiece(version string) string {
	if strings.EqualFold(version, "Center") {
		return "Middle Center"
	}
	return version
}

// fabTreatment names a Flesh and Blood listing's treatment as the datastore
// spells it: the plain values Card Trader writes for no treatment are its
// Normal, and the stringly-false is what old listings carry.
func fabTreatment(product Product) string {
	switch product.Properties.FabFoilNew {
	case "", "Regular", "false":
		return "Normal"
	}
	return product.Properties.FabFoilNew
}

// fabListingID names the printing a Flesh and Blood listing lands on, or ""
// where it lands nowhere. The listing keeps the printing it resolved to when
// its treatment, whatever its print run, is the one that printing is sold in.
// A golden printing is sold as Cold Foil, which Card Trader flags Gold Foil.
// A treatment no printing at that number is sold in names nothing, so the
// blueprint's product stands: the printing named by tcgID, or one carrying no
// promo type. A promo printing reached by name alone keeps the strict rule.
// Where a sibling at the number is sold in the treatment, the listing belongs
// to it and is skipped, unless exactly one such sibling has a product id no
// blueprint carries, and the listing lands there. A sibling with no product id
// may be the one meant, so it counts as unlisted and never answers. Picked out
// of several, the sibling may add no promo type to the listing's printing: a
// special version can have a blueprint of its own that carries no product id.
// A lone sibling that is a double-sided pairing is the listing's own: it is
// one printing whichever face a blueprint names.
// siblings is the fabNumbers index of the same backend and listed the
// fabListedIDs of its blueprints.
func fabListingID(b *matcher.Backend, siblings map[string][]*matcher.CardObject, listed map[string]bool, cardID string, tcgID int, product Product) string {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return ""
	}
	landed, found := matcher.FinishOf(matcher.FinishSlug(co.Finish))
	if !found {
		return ""
	}
	want := matcher.FinishSlug(fabTreatment(product))
	if landed.Treatment == want {
		return cardID
	}
	if want == "goldfoil" && landed.Treatment == "coldfoil" && slices.Contains(co.PromoTypes, "golden") {
		return cardID
	}
	ownProduct := tcgID != 0 && co.Identifiers["tcgplayerProductId"] == fmt.Sprint(tcgID)
	if len(co.PromoTypes) > 0 && !ownProduct {
		return ""
	}
	others := fabTreatmentAtNumber(siblings, co, want)
	if len(others) == 0 {
		return cardID
	}
	if len(others) == 1 && strings.Contains(others[0].Number, "//") {
		return others[0].UUID
	}
	var unlisted []*matcher.CardObject
	for _, other := range others {
		if !listed[other.Identifiers["tcgplayerProductId"]] {
			unlisted = append(unlisted, other)
		}
	}
	if len(unlisted) != 1 || unlisted[0].Identifiers["tcgplayerProductId"] == "" {
		return ""
	}
	if len(others) > 1 && !carriesPromoTypes(co, unlisted[0].PromoTypes) {
		return ""
	}
	return unlisted[0].UUID
}

// fabListedIDs collects the TCGplayer product ids the blueprints carry.
func fabListedIDs(blueprints map[int]*Blueprint) map[string]bool {
	listed := map[string]bool{}
	for _, bp := range blueprints {
		id := bp.TCGplayerProductID()
		if id != 0 {
			listed[fmt.Sprint(id)] = true
		}
	}
	return listed
}

// fabNumbers indexes every printing of b by each part of its lowercased
// collector number, a Normal "ROS009//ROS021" under both. It is built once
// and only read.
func fabNumbers(b *matcher.Backend) map[string][]*matcher.CardObject {
	index := map[string][]*matcher.CardObject{}
	for _, uuid := range b.GetUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		for _, part := range fabNumberKeys(co) {
			index[part] = append(index[part], co)
		}
	}
	return index
}

// fabTreatmentAtNumber lists the printings at the collector number of co, in
// any set, sold in the treatment want and carrying every promo type co
// carries. Without one the seller's treatment names no printing, and the
// blueprint's own product is the only candidate.
func fabTreatmentAtNumber(siblings map[string][]*matcher.CardObject, co *matcher.CardObject, want string) []*matcher.CardObject {
	var found []*matcher.CardObject
	for _, part := range fabNumberKeys(co) {
		for _, other := range siblings[part] {
			f, ok := matcher.FinishOf(matcher.FinishSlug(other.Finish))
			if ok && f.Treatment == want && carriesPromoTypes(other, co.PromoTypes) && !slices.Contains(found, other) {
				found = append(found, other)
			}
		}
	}
	return found
}

// fabNumberKeys are the keys fabNumbers files co under: each part of its
// lowercased collector number, or its name where it carries no number.
func fabNumberKeys(co *matcher.CardObject) []string {
	if co.Number == "" {
		return []string{"name:" + strings.ToLower(co.Name)}
	}
	return strings.Split(strings.ToLower(co.Number), "//")
}
