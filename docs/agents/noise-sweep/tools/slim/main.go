// slim <AllPrintings.json> <magic-tcgplayer-catalog.json> <outdir>: stream
// the two huge Magic files into small TSVs, one set or product at a time.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type card struct {
	Name, FaceName, Number, Language, Layout, Side, UUID, BorderColor, Rarity string
	Finishes, PromoTypes, FrameEffects                                        []string
	IsOnlineOnly                                                              bool
	Identifiers                                                               map[string]string
}

type set struct {
	Name, ReleaseDate, Type string
	Cards, Tokens           []card
	SealedProduct           []struct {
		Name, Category, Subtype, UUID string
		Identifiers                   map[string]string
	}
}

var clean = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

func row(w *bufio.Writer, cols ...string) {
	for i, c := range cols {
		cols[i] = clean.Replace(c)
	}
	_, err := fmt.Fprintln(w, strings.Join(cols, "\t"))
	check(err)
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func create(dir, name string, header ...string) (*bufio.Writer, func()) {
	f, err := os.Create(filepath.Join(dir, name))
	check(err)
	w := bufio.NewWriterSize(f, 1<<20)
	row(w, header...)
	return w, func() { check(w.Flush()); check(f.Close()) }
}

func token(d *json.Decoder) json.Token {
	t, err := d.Token()
	check(err)
	return t
}

func key(d *json.Decoder) string {
	s, ok := token(d).(string)
	if !ok {
		log.Fatal("not an object key")
	}
	return s
}

func open(path string) *json.Decoder {
	f, err := os.Open(path)
	check(err)
	d := json.NewDecoder(bufio.NewReaderSize(f, 1<<20))
	token(d)
	return d
}

func printings(path, dir string) {
	cards, c1 := create(dir, "magic-cards.tsv", "kind", "set", "number", "name", "faceName", "side", "language", "finishes", "promoTypes", "frameEffects", "border", "layout", "rarity", "onlineOnly", "uuid", "scryfallId", "tcgplayerProductId", "tcgplayerEtchedProductId", "tcgplayerAlternativeFoilProductId", "mcmId", "cardKingdomId", "cardKingdomFoilId")
	sets, c2 := create(dir, "magic-sets.tsv", "set", "name", "releaseDate", "type", "cards", "tokens", "sealed")
	sealed, c3 := create(dir, "magic-sealed.tsv", "set", "name", "category", "subtype", "uuid", "identifiers")
	var nc, nt, ns, np int
	d := open(path)
	for d.More() {
		if key(d) != "data" {
			var skip json.RawMessage
			check(d.Decode(&skip))
			continue
		}
		token(d)
		for d.More() {
			code := key(d)
			var s set
			check(d.Decode(&s))
			write := func(kind string, list []card) {
				for _, c := range list {
					id := c.Identifiers
					row(cards, kind, code, c.Number, c.Name, c.FaceName, c.Side, c.Language, strings.Join(c.Finishes, ","), strings.Join(c.PromoTypes, ","), strings.Join(c.FrameEffects, ","), c.BorderColor, c.Layout, c.Rarity, fmt.Sprint(c.IsOnlineOnly), c.UUID, id["scryfallId"], id["tcgplayerProductId"], id["tcgplayerEtchedProductId"], id["tcgplayerAlternativeFoilProductId"], id["mcmId"], id["cardKingdomId"], id["cardKingdomFoilId"])
				}
			}
			write("card", s.Cards)
			write("token", s.Tokens)
			for _, p := range s.SealedProduct {
				ids, err := json.Marshal(p.Identifiers)
				check(err)
				row(sealed, code, p.Name, p.Category, p.Subtype, p.UUID, string(ids))
			}
			row(sets, code, s.Name, s.ReleaseDate, s.Type, fmt.Sprint(len(s.Cards)), fmt.Sprint(len(s.Tokens)), fmt.Sprint(len(s.SealedProduct)))
			ns, nc, nt, np = ns+1, nc+len(s.Cards), nt+len(s.Tokens), np+len(s.SealedProduct)
		}
		token(d)
	}
	token(d)
	c1()
	c2()
	c3()
	log.Printf("printings: %d sets, %d cards, %d tokens, %d sealed", ns, nc, nt, np)
}

func catalog(path, dir string) {
	type product struct {
		ProductID, GroupID             int
		Name, CleanName, ImageURL, URL string
		ExtendedData                   []struct{ Name, Value string }
	}
	var products []product
	groups := map[int]string{}
	d := open(path)
	for d.More() {
		name := key(d)
		switch name {
		case "products":
			token(d)
			for d.More() {
				var p product
				check(d.Decode(&p))
				keep := p.ExtendedData[:0]
				for _, e := range p.ExtendedData {
					if e.Name == "Number" || e.Name == "Rarity" {
						keep = append(keep, e)
					}
				}
				p.ExtendedData = append(keep[:0:0], keep...)
				products = append(products, p)
			}
			token(d)
		case "groups":
			var list []struct {
				GroupID int
				Name    string
			}
			check(d.Decode(&list))
			for _, g := range list {
				groups[g.GroupID] = g.Name
			}
		default:
			var skip json.RawMessage
			check(d.Decode(&skip))
			log.Printf("catalog key %q not kept (%d bytes)", name, len(skip))
		}
	}
	token(d)
	w, done := create(dir, "magic-tcg-products.tsv", "productId", "name", "groupId", "group", "number", "rarity", "imageUrl", "url")
	for _, p := range products {
		ext := map[string]string{}
		for _, e := range p.ExtendedData {
			ext[e.Name] = e.Value
		}
		row(w, fmt.Sprint(p.ProductID), p.Name, fmt.Sprint(p.GroupID), groups[p.GroupID], ext["Number"], ext["Rarity"], p.ImageURL, p.URL)
	}
	done()
	log.Printf("catalog: %d products, %d groups", len(products), len(groups))
}

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: slim <AllPrintings.json> <magic-tcgplayer-catalog.json> <outdir>")
	}
	var wg sync.WaitGroup
	wg.Go(func() { printings(os.Args[1], os.Args[3]) })
	wg.Go(func() { catalog(os.Args[2], os.Args[3]) })
	wg.Wait()
}
