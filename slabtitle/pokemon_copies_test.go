package slabtitle

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/internal/vocabulary"
	"github.com/mtgban/go-mtgban/matcher"
	pokemondata "github.com/mtgban/go-mtgban/matcher/pokemon"
)

// copyWordsAllowed are the word runs of a copy's set name, variant text or
// watermark that the promo data may explain in the title of one card it
// copies, keyed by the run and then by the card (copyAllowedKey), each with
// why no title is matched to the wrong product through it. A run is allowed
// only for the cards listed: a new copy elsewhere fails the test.
var copyWordsAllowed = map[string]map[string]string{
	// Nintendo's #16-19 are each sold as an EX Deck Tin holo and a Target non-holo, and as no plain card. "tin" is
	// packaging, and the Target copy's title may carry it; but both products are variants the data has words for, a
	// title saying only "Tin" names neither, and finishChoseCopy refuses whichever the printing would choose.
	"tin": {
		"nintendo promos #16": "Treecko: EX Deck Tin and Target, no plain card",
		"nintendo promos #17": "Torchic: EX Deck Tin and Target, no plain card",
		"nintendo promos #18": "Mudkip: EX Deck Tin and Target, no plain card",
		"nintendo promos #19": "Whismur: EX Deck Tin and Target, no plain card",
	},
}

// copyAllowedKey names a card in copyWordsAllowed: its set and number as
// the title is read for them.
func copyAllowedKey(card *pokemonCard) string {
	return card.set + " #" + card.number
}

// TestPokemonPromoWordsNameNoCopySoldApart checks the promo data against the
// catalog: for every card of a promo set and every copy of it sold apart
// (copyOf), no word run of the copy's set name, variant text or watermark is
// explained in that card's title by PromoPackaging, PromoBoxNames,
// PromoSetWordings or PromoDescriptions (promoWordsOut). Such a run would
// let a title naming the copy match the promo. A data edit that names a copy
// fails here; a run that cannot mislead goes in copyWordsAllowed, with why.
func TestPokemonPromoWordsNameNoCopySoldApart(t *testing.T) {
	p := pokemon(t)
	texts := catalogCopyTexts(t)
	found := map[string]string{}
	checked := 0
	seen := map[*pokemonCard]bool{}
	for _, cards := range p.byNumber {
		for _, card := range cards {
			if !card.promoSet || seen[card] {
				continue
			}
			seen[card] = true
			for _, other := range p.byNumber[card.number] {
				if !copyOf(other, card) {
					continue
				}
				checked++
				told := slices.Clone(texts[other.product])
				if other.set != card.set {
					told = append(told, other.set)
				}
				for _, text := range told {
					if slices.Contains(texts[card.product], text) {
						continue
					}
					for _, run := range wordRuns(words(text)) {
						// A run the card's own variant text or watermark
						// holds tells nothing between the two.
						own := slices.ContainsFunc(texts[card.product], func(text string) bool { return hasPhrase(words(text), run) })
						_, allowed := copyWordsAllowed[run][copyAllowedKey(card)]
						if !own && !allowed && p.promoDataExplains(card, run) {
							found[run] = card.set + " " + card.number + " " + card.name + " / " + text
						}
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no promo card has a copy sold apart: the catalog was not read")
	}
	for _, run := range slices.Sorted(maps.Keys(found)) {
		t.Errorf("the promo data explains %q, which names a copy sold apart (%s)", run, found[run])
	}
}

// promoDataExplains reports whether the promo data, and not the card's name,
// its own variant or trait words, a promo word, the era or a harmless
// description, explains every word of a run in the card's title.
func (p *Pokemon) promoDataExplains(card *pokemonCard, run string) bool {
	var own []string
	for _, promoType := range card.card.PromoTypes {
		own = append(own, slices.Concat(p.variants[promoType], p.traits[promoType])...)
	}
	plain := func(rest string) string {
		for _, list := range [][]string{own, p.harmless, p.eras, promoWords} {
			for _, phrase := range list {
				for hasPhrase(rest, phrase) {
					rest = without(rest, phrase)
				}
			}
		}
		return strings.Join(slices.DeleteFunc(strings.Fields(rest), func(word string) bool { return word == gap }), " ")
	}
	if plain(without(run, card.name)) == "" {
		return false
	}
	return plain(p.promoWordsOut(run, run, card)) == ""
}

// wordRuns answers every run of consecutive words of a text.
func wordRuns(text string) []string {
	fields := strings.Fields(text)
	var runs []string
	for i := range fields {
		for j := i + 1; j <= len(fields); j++ {
			runs = append(runs, strings.Join(fields[i:j], " "))
		}
	}
	return runs
}

// catalogCopyTexts reads the datastore's variant text and watermark of each
// product, what tells a copy from its siblings. The file is read again for
// DatastoreCard.Variant: the Pokemon loader leaves matcher.Card.Variant unset.
func catalogCopyTexts(t *testing.T) map[int64][]string {
	t.Helper()
	file, err := datastore.Open(vocabulary.PathOf(matcher.GamePokemon))
	if err != nil {
		t.Fatalf("open the datastore: %v", err)
	}
	defer file.Close()
	var envelope struct {
		Data pokemondata.Datastore `json:"data"`
	}
	err = json.NewDecoder(file).Decode(&envelope)
	if err != nil {
		t.Fatalf("read the datastore: %v", err)
	}
	texts := map[int64][]string{}
	for _, card := range envelope.Data.Cards {
		product := int64(card.ExternalLinks.TcgPlayerID)
		for _, text := range []string{card.Variant, card.Watermark} {
			if text != "" && !slices.Contains(texts[product], text) {
				texts[product] = append(texts[product], text)
			}
		}
	}
	return texts
}
