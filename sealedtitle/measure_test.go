package sealedtitle

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	_ "github.com/mtgban/go-mtgban/matcher/games"
)

// TestMeasure runs the matcher over saved marketplace search pages against
// the real catalogues and prints, per game and segment, how many titles ended
// in each status and reason. It reads two folders named by the environment
// and is skipped when either is unset:
//
//   - SEALEDTITLE_CATALOGUES holds each game's datastore as <game>.json;
//   - SEALEDTITLE_TITLES holds the saved pages as x-<part>-en-<game>-page.json,
//     each a search reply whose itemSummaries carry the titles.
//
// SEALEDTITLE_DUMP, when set, names a file the test writes every title to with
// its verdict and the product it reached, for reading by eye. The titles are
// the marketplace's and stay out of the repository.
func TestMeasure(t *testing.T) {
	catalogues, titles := os.Getenv("SEALEDTITLE_CATALOGUES"), os.Getenv("SEALEDTITLE_TITLES")
	if catalogues == "" || titles == "" {
		t.Skip("SEALEDTITLE_CATALOGUES and SEALEDTITLE_TITLES name the folders to measure against")
	}
	var dump *bufio.Writer
	if path := os.Getenv("SEALEDTITLE_DUMP"); path != "" {
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		dump = bufio.NewWriter(file)
		defer dump.Flush()
	}

	segments := map[matcher.Game]string{
		matcher.GameMagic:    "Magic",
		matcher.GamePokemon:  "Pokemon",
		matcher.GameOnePiece: "OnePiece",
		matcher.GameYuGiOh:   "YuGiOh",
	}
	for _, game := range Games() {
		m, b := measureMatcher(t, game, catalogues)
		for _, part := range []string{PartBoxes, PartPacks} {
			page := filepath.Join(titles, fmt.Sprintf("x-%s-en-%s-page.json", part, game))
			counts := map[string]int{}
			var total int
			for _, title := range measureTitles(t, page) {
				segment := segments[game] + "/" + part
				v := m.Match(Row{Title: title, Segment: segment})
				counts[string(v.Status)+" "+v.Reason]++
				total++
				if dump != nil {
					var product, extra string
					full := strings.Join(m.clean(title).names, " | ")
					if v.CardID != "" {
						product = b.UUIDs[v.CardID].Name
						extra = strings.Join(measureUnexplained(full, product, b.UUIDs[v.CardID].Edition), " ")
					}
					fmt.Fprintf(dump, "%s\t%s\t%s\t%s\t%s\t%v\t%s\t%s\n", segment, v.Status, v.Reason, title, product, v.Candidates, full, extra)
				}
			}
			keys := slices.Sorted(func(yield func(string) bool) {
				for key := range counts {
					if !yield(key) {
						return
					}
				}
			})
			var lines []string
			for _, key := range keys {
				lines = append(lines, fmt.Sprintf("%s=%d", strings.TrimSpace(key), counts[key]))
			}
			t.Logf("%s %s (%d): %s", game, part, total, strings.Join(lines, ", "))
		}
	}
}

// measureMatcher opens a game's datastore from the folder and builds its
// matcher.
func measureMatcher(t *testing.T, game matcher.Game, folder string) (*Matcher, *matcher.Backend) {
	t.Helper()
	file, err := os.Open(filepath.Join(folder, string(game)+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	b, err := matcher.Open(game, bufio.NewReaderSize(file, 1<<20))
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(game, b)
	if err != nil {
		t.Fatal(err)
	}
	return m, b
}

// measureTitles reads the titles off a saved search page.
func measureTitles(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var page struct {
		ItemSummaries []struct {
			Title string `json:"title"`
		} `json:"itemSummaries"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	out := make([]string, 0, len(page.ItemSummaries))
	for _, item := range page.ItemSummaries {
		out = append(out, item.Title)
	}
	return out
}

// measureUnexplained returns the words of a cleaned title that neither the
// product's name nor its set's name says, for reading the dump.
func measureUnexplained(cleaned, product, set string) []string {
	said := map[string]bool{}
	for _, w := range append(words(product), words(set)...) {
		said[w] = true
	}
	var out []string
	for _, w := range words(cleaned) {
		if !said[w] && !reNumber.MatchString(w) {
			out = append(out, w)
		}
	}
	return out
}
