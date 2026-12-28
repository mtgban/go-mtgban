// probe loads one game's backend and answers probe queries, one per line
// on stdin:
//
//	name:SUBSTR        every printing whose name/faceName/flavorName contains SUBSTR (case-insensitive)
//	exact:NAME         every printing of the canonical name
//	set:CODE           set metadata
//	setname:SUBSTR     sets whose name contains SUBSTR
//	inset:CODE:SUBSTR  printings in a set whose name contains SUBSTR
//	num:CODE:NUMBER    printings in a set with that number
//	id:VALUE           printings whose identifiers carry VALUE
//	uuid:UUID          GetUUID
package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/games"
)

func row(co *matcher.CardObject) string {
	c := co.Card
	var ids []string
	for k, v := range c.Identifiers {
		ids = append(ids, k+"="+v)
	}
	sort.Strings(ids)
	return fmt.Sprintf("%-6s %-8s %-40s fin=%v promo=%v frame=%v fv=%s border=%s lang=%s var=%v rel=%s %s uuid=%s ids=%s",
		c.SetCode, c.Number, c.Name, c.Finishes, c.PromoTypes, c.FrameEffects, c.FrameVersion, c.BorderColor,
		c.Language, c.Variations, c.OriginalReleaseDate, co.Edition, c.UUID, strings.Join(ids, ","))
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: probe <game> <datastore>")
	}
	game, path := os.Args[1], os.Args[2]
	out := log.New(os.Stdout, "", 0)
	b, err := datastore.Read(matcher.Game(game), path)
	if err != nil {
		log.Fatal(err)
	}
	// base uuids only (skip finish twins produced by the loader)
	var base []*matcher.CardObject
	seen := map[string]bool{}
	for _, co := range b.UUIDs {
		if co.Sealed || seen[co.Card.UUID] {
			continue
		}
		seen[co.Card.UUID] = true
		base = append(base, co)
	}
	sort.Slice(base, func(i, j int) bool {
		if base[i].SetCode != base[j].SetCode {
			return base[i].SetCode < base[j].SetCode
		}
		return base[i].Number < base[j].Number
	})
	log.Printf("loaded %d uuids, %d base printings", len(b.UUIDs), len(base))

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		q := strings.TrimSpace(sc.Text())
		if q == "" || strings.HasPrefix(q, "#") {
			continue
		}
		out.Println("==", q)
		kind, arg, _ := strings.Cut(q, ":")
		n := 0
		show := func(co *matcher.CardObject) {
			n++
			if n <= 80 {
				out.Println("  " + row(co))
			}
		}
		switch kind {
		case "name":
			l := strings.ToLower(arg)
			for _, co := range base {
				if strings.Contains(strings.ToLower(co.Name), l) || strings.Contains(strings.ToLower(co.FaceName), l) ||
					strings.Contains(strings.ToLower(co.FlavorName), l) || strings.Contains(strings.ToLower(co.FaceFlavorName), l) {
					show(co)
				}
			}
		case "exact":
			for _, co := range base {
				if co.Name == arg {
					show(co)
				}
			}
		case "set":
			s, err := b.GetSet(arg)
			if err != nil {
				out.Println("  ERR", err)
				continue
			}
			out.Printf("  %s %q rel=%s type=%s parent=%s base=%d cards=%d", s.Code, s.Name, s.ReleaseDate, s.Type, s.ParentCode, s.BaseSetSize, len(s.Cards))
		case "setname":
			l := strings.ToLower(arg)
			for _, code := range b.AllSets {
				s := b.Sets[code]
				if strings.Contains(strings.ToLower(s.Name), l) {
					out.Printf("  %s %q rel=%s type=%s parent=%s cards=%d", s.Code, s.Name, s.ReleaseDate, s.Type, s.ParentCode, len(s.Cards))
				}
			}
		case "inset":
			code, sub, _ := strings.Cut(arg, ":")
			l := strings.ToLower(sub)
			for _, co := range base {
				if co.SetCode == code && (l == "" || strings.Contains(strings.ToLower(co.Name), l) || strings.Contains(strings.ToLower(co.FlavorName), l)) {
					show(co)
				}
			}
		case "num":
			code, num, _ := strings.Cut(arg, ":")
			for _, co := range base {
				if co.SetCode == code && (co.Number == num || co.PlainNumber == num) {
					show(co)
				}
			}
		case "id":
			for _, co := range base {
				for _, v := range co.Identifiers {
					if v == arg {
						show(co)
						break
					}
				}
			}
		case "uuid":
			co, err := b.GetUUID(arg)
			if err != nil {
				out.Println("  ERR", err)
				continue
			}
			show(co)
		}
		if n > 80 {
			out.Printf("  ... %d total", n)
		} else if n == 0 && kind != "set" && kind != "setname" {
			out.Println("  (none)")
		}
	}
}
