package matcher

// LanguageCode2LanguageTag maps a set's language code to the tag the matcher
// uses in a printing's properties.
var LanguageCode2LanguageTag = map[string]string{
	"en":    "",
	"fr":    "French",
	"de":    "German",
	"it":    "Italian",
	"ja":    "Japanese",
	"jp":    "Japanese",
	"ko":    "Korean",
	"ru":    "Russian",
	"es":    "Spanish",
	"pt":    "Portuguese",
	"pt-br": "Portuguese (Brazil)",
	"cs":    "Chinese Simplified",
	"ct":    "Chinese Traditional",
	"zs":    "Chinese Simplified",
	"zt":    "Chinese Traditional",
	"zhs":   "Chinese Simplified",
	"zht":   "Chinese Traditional",
	"phi":   "Phyrexian",
	"ph":    "Phyrexian",
	"qya":   "Quenya",
	"dw":    "Dwarvish",
	"tlh":   "Klingon",
	"he":    "Hebrew",
	"la":    "Latin",
	"sa":    "Sanskrit",
	"el":    "Ancient Greek",
	"ar":    "Arabic",
}

// LanguageTag2LanguageCode is the reverse of LanguageCode2LanguageTag, less
// Klingon: stores read these names out of a title, and "Klingon Showcase"
// names an English card.
var LanguageTag2LanguageCode = map[string]string{
	"":                    "en",
	"English":             "en",
	"French":              "fr",
	"German":              "de",
	"Italian":             "it",
	"Japanese":            "ja",
	"Korean":              "ko",
	"Russian":             "ru",
	"Spanish":             "es",
	"Portuguese":          "pt",
	"Portuguese (Brazil)": "pt-br",
	"Chinese Simplified":  "zhs",
	"Chinese Traditional": "zht",
	"Phyrexian":           "phi",
	"Quenya":              "qya",
	"Dwarvish":            "dw",
	"Hebrew":              "he",
	"Latin":               "la",
	"Sanskrit":            "sa",
	"Ancient Greek":       "el",
	"Arabic":              "ar",
}

// This set skips any fictional language
var allLanguageTags = []string{
	"French",
	"German",
	"Italian",
	"Japanese",
	"Korean",
	"Russian",
	"Spanish",

	// Not languages but unique tags found in the language field
	"Brazil",
	"Simplified",
	"Traditional",

	// Languages affected by the tags above
	"Chinese",
	"Portuguese",
}
