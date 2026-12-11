package slabtitle

import (
	"regexp"
	"strconv"
)

// reMarketYear is a number of four digits a year can be.
var reMarketYear = regexp.MustCompile(`\b(?:19|20)[0-9]{2}\b`)

// marketYears answers, outside a title's slabs, what is no collector number
// (notNumbers), where the title writes a year (four digits from firstYear to
// lastYear, not after "#" nor inside a phrase numbered finds), and the first
// such year. Every game's marketplace reading that reads a year so shares it.
func marketYears(title string, slabs [][]int, notNumbers []*regexp.Regexp, numbered *regexp.Regexp,
	firstYear, lastYear int) ([][]int, [][]int, int) {
	var outside [][]int
	for _, pattern := range notNumbers {
		outside = append(outside, pattern.FindAllStringIndex(title, -1)...)
	}
	var years [][]int
	first := 0
	named := spansOf(numbered, title)
	for _, found := range reMarketYear.FindAllStringIndex(title, -1) {
		if found[0] > 0 && title[found[0]-1] == '#' || overlaps(found, slabs) || overlaps(found, outside) ||
			overlaps(found, named) {
			continue
		}
		year, _ := strconv.Atoi(title[found[0]:found[1]])
		if year < firstYear || year > lastYear {
			continue
		}
		years = append(years, found)
		if first == 0 {
			first = year
		}
	}
	return outside, years, first
}
