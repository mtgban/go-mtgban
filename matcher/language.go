package matcher

import (
	"slices"
	"strings"
)

// normalizeLanguage applies the language codes and listing hints used by Match.
func (c *InputCard) normalizeLanguage() {
	// English is the default, however a listing spells it
	if strings.EqualFold(c.Language, "English") {
		c.Language = ""
	}
	// Set up language
	if c.Language != "" {
		lang, found := LanguageCode2LanguageTag[strings.ToLower(c.Language)]
		if found {
			c.Language = lang
		} else {
			for field := range strings.FieldsSeq(c.Language) {
				field = Title(field)
				if slices.Contains(allLanguageTags, field) {
					c.Language = field
					break
				}
			}
		}
	}
	// Override if needed
	for _, tag := range allLanguageTags {
		if SaysWord(c.Edition, tag, "") || SaysWord(c.Variation, tag, "") {
			c.Language = tag
			break
		}
	}
}

func matchesLanguage(printed, requested string) bool {
	return strings.Contains(printed, requested)
}
