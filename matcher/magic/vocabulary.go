package magic

import (
	"maps"
	"slices"
)

// PromoTypes answers the promo types the package knows, sorted: those it
// spells a label for (promoTypeLabels), every PromoType constant among them.
func PromoTypes() []string {
	return slices.Sorted(maps.Keys(promoTypeLabels))
}

// FrameEffects answers the frame effects MTGJSON prints, sorted, every
// FrameEffect constant among them. The source is the frameEffects enum of
// MTGJSON's card (set) model.
func FrameEffects() []string {
	return []string{
		"colorshifted", "companion", "compasslanddfc", "convertdfc", "devoid", "draft", "enchantment", "etched",
		FrameEffectExtendedArt, "fandfc", "fullart", FrameEffectInverted, "legendary", "lesson", "miracle",
		"mooneldrazidfc", "nyxtouched", "originpwdfc", FrameEffectShattered, FrameEffectShowcase, "snow", "spree",
		"sunmoondfc", "tombstone", "translucent", "upsidedowndfc", "waxingandwaningmoondfc",
	}
}
