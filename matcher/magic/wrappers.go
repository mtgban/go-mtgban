package magic

import (
	"strings"

	"github.com/mtgban/go-mtgban/matcher"
)

// finishSuffixes are the endings an id names its finish by, in the order a
// plain id is tried in.
var finishSuffixes = []struct{ suffix, finish string }{
	{suffixNonfoil, matcher.FinishNonfoil},
	{suffixFoil, matcher.FinishFoil},
	{suffixEtched, matcher.FinishEtched},
}

// altSuffixes are the two spellings of an Alternate Fourth Edition copy's id.
// That set is nonfoil alone, so neither names a finish.
var altSuffixes = [][2]string{{"_alt", "_a"}, {"_a", "_alt"}}

// CurrentID returns a card id as this datastore spells it, for an id that
// comes from outside it: a store's dump, a saved list, another release's
// prices. A plain id may name its card in any finish, nonfoil first, while a
// suffixed one stands for that finish alone, so a finish this datastore does
// not list is never answered with the one it does. An id it cannot place,
// another game's included, is returned unchanged.
func CurrentID(b *matcher.Backend, id string) string {
	_, found := b.UUIDs[id]
	if found {
		return id
	}
	for _, alt := range altSuffixes {
		plain, cut := strings.CutSuffix(id, alt[0])
		if !cut {
			continue
		}
		_, found := b.UUIDs[plain+alt[1]]
		if found {
			return plain + alt[1]
		}
	}
	for _, f := range finishSuffixes {
		_, found := b.UUIDs[id+f.suffix]
		if found {
			return id + f.suffix
		}
	}
	for _, f := range finishSuffixes {
		plain, cut := strings.CutSuffix(id, f.suffix)
		if !cut {
			continue
		}
		co, found := b.UUIDs[plain]
		if found && co.Finish == f.finish {
			return plain
		}
	}
	return id
}

// The Has*Printing helpers answer whether any printing of a name carries a
// given Magic treatment, delegating to the core generic with the Magic
// vocabulary; they live here because the treatments do. The finish-based
// HasNonfoil/HasFoil/HasEtchedPrinting stay in core, since every game has
// finishes.

// HasExtendedArtPrinting reports whether the card was ever printed with
// extended art, narrowed to the first edition given.
func HasExtendedArtPrinting(b *matcher.Backend, name string, editions ...string) bool {
	return b.HasPrinting(name, "frame_effect", FrameEffectExtendedArt, editions...)
}

// HasBorderlessPrinting reports whether the card was ever printed borderless,
// narrowed to the first edition given.
func HasBorderlessPrinting(b *matcher.Backend, name string, editions ...string) bool {
	return b.HasPrinting(name, "border_color", BorderColorBorderless, editions...)
}

// HasShowcasePrinting reports whether the card was ever printed in a showcase
// frame, narrowed to the first edition given.
func HasShowcasePrinting(b *matcher.Backend, name string, editions ...string) bool {
	return b.HasPrinting(name, "frame_effect", FrameEffectShowcase, editions...)
}

// HasPromoPackPrinting reports whether the card ever had a promo pack
// printing, narrowed to the first edition given.
func HasPromoPackPrinting(b *matcher.Backend, name string, editions ...string) bool {
	return b.HasPrinting(name, "promo_type", PromoTypePromoPack, editions...)
}

// HasSerializedPrinting reports whether the card ever had a serialized
// printing, narrowed to the first edition given.
func HasSerializedPrinting(b *matcher.Backend, name string, editions ...string) bool {
	return b.HasPrinting(name, "promo_type", PromoTypeSerialized, editions...)
}

// HasRetroFramePrinting reports whether the card was ever printed in the retro
// frame, narrowed to the first edition given.
func HasRetroFramePrinting(b *matcher.Backend, name string, editions ...string) bool {
	return b.HasPrinting(name, "frame_version", "1997", editions...)
}
