package abugames

import "strings"

var singlesLanguages = []string{"English", "Italian", "Japanese", "Phyrexian"}

// borderLanguages are read only from the editions ABU lists the foreign
// black borders and Renaissance under, where each language has its own set.
var borderLanguages = []string{"French", "German", "Spanish", "Portuguese", "Korean", "Chinese Traditional"}

var borderEditions = []string{"Revised", "4th Edition", "Renaissance"}

// oneOffLabels mark a single copy listed on its own, by serial. Its price is
// not the printing's, so none of them is read.
var oneOffLabels = []string{"Artist Signed", "Artist Signed Case", "Altered", "Miscut", "Printing Error"}

// anyOf is a Solr group matching any of words, each quoted once.
func anyOf(words []string) string {
	quoted := make([]string, 0, len(words))
	for _, word := range words {
		quoted = append(quoted, `"`+word+`"`)
	}
	return "(" + strings.Join(quoted, " OR ") + ")"
}

// singlesFilter selects every singles listing read, slabs included, for one
// walk, inside the singles catalog abuBaseURL already holds it to. A sold
// slab or picture card stays in the index, so only those in stock are asked
// for. A picture card's stock is not in its plain listing's quantity.
func singlesFilter() string {
	return `+(language:` + anyOf(singlesLanguages) +
		` OR (+language:` + anyOf(borderLanguages) + ` +magic_edition:` + anyOf(borderEditions) + `))` +
		` -offline_item:true` +
		` -magic_features:` + anyOf(oneOffLabels) +
		` -location_section:"Signed"` +
		` +((*:* -magic_features:("Actual Picture Card" OR "Graded"))` +
		` OR quantity:[1 TO *])`
}
