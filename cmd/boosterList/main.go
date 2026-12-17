// Command boosterList opens each sealed product of a set once, drawing its
// packs at random, and prints as JSON the cards it held, or with -r the
// products each card came from. A product sold in several configurations
// lists them all.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"sort"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/matcher/sealed"
)

func getListForDeck(ds *matcher.Backend, setCode, deckName string) ([]string, error) {
	var list []string

	set, err := ds.GetSet(setCode)
	if err != nil {
		return nil, err
	}

	for _, deck := range set.Decks {
		if deck.Name != deckName {
			continue
		}

		for _, board := range [][]matcher.DeckCard{deck.Commander, deck.MainBoard, deck.SideBoard} {
			for _, card := range board {
				uuid, err := ds.MatchID(card.UUID, card.IsFoil)
				if err != nil {
					continue
				}

				list = append(list, uuid)
			}
		}
	}

	return list, nil
}

func getListForSealed(ds *matcher.Backend, setCode, sealedUUID string) ([]string, error) {
	var list []string

	set, err := ds.GetSet(setCode)
	if err != nil {
		return nil, err
	}

	for _, product := range set.SealedProduct {
		if sealedUUID != product.UUID {
			continue
		}

		for key, contents := range product.Contents {
			for _, content := range contents {
				switch key {
				case "card":
					uuid, err := ds.MatchID(content.UUID, content.Foil)
					if err != nil {
						return nil, err
					}
					list = append(list, uuid)

				case "pack":
					boosterList, err := sealed.BoosterPicks(ds, content.Set, content.Code)
					if err != nil {
						return nil, err
					}
					list = append(list, boosterList...)

				case "sealed":
					sealedList, err := getListForSealed(ds, content.Set, content.UUID)
					if err != nil {
						return nil, err
					}
					list = append(list, sealedList...)

				case "deck":
					deckList, err := getListForDeck(ds, content.Set, content.Name)
					if err != nil {
						return nil, err
					}
					list = append(list, deckList...)

				case "variable":
					for _, config := range content.Configs {
						for _, card := range config["card"] {
							uuid, err := ds.MatchID(card.UUID, card.Foil)
							if err != nil {
								return nil, err
							}
							list = append(list, uuid)
						}
						for _, pack := range config["pack"] {
							boosterList, err := sealed.BoosterPicks(ds, pack.Set, pack.Code)
							if err != nil {
								return nil, err
							}
							list = append(list, boosterList...)
						}
						for _, sealed := range config["sealed"] {
							sealedList, err := getListForSealed(ds, sealed.Set, sealed.UUID)
							if err != nil {
								return nil, err
							}
							list = append(list, sealedList...)
						}
						for _, deck := range config["deck"] {
							deckList, err := getListForDeck(ds, deck.Set, deck.Name)
							if err != nil {
								return nil, err
							}
							list = append(list, deckList...)
						}
					}
				}
			}
		}
	}

	if len(list) == 0 {
		return nil, errors.New("nothing was picked")
	}

	return list, nil
}

func main() {
	SetCodeOpt = flag.String("s", "", "Set code to choose")
	Reverse = flag.Bool("r", false, "Reverse results tree")
	allprintingsPath := flag.String("a", "allprintings5.json", "Load AllPrintings file path")

	flag.Parse()

	if *SetCodeOpt == "" {
		flag.PrintDefaults()
		os.Exit(1)
	}

	envAllprintings := os.Getenv("ALLPRINTINGS5_PATH")
	if envAllprintings != "" {
		allprintingsPath = &envAllprintings
	}

	allPrintingsReader, err := os.Open(*allprintingsPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer allPrintingsReader.Close()
	ds, err := magic.Load(allPrintingsReader)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	os.Exit(run(ds))
}

func run(ds *matcher.Backend) int {
	set, err := ds.GetSet(*SetCodeOpt)
	if err != nil {
		fmt.Fprintln(os.Stderr, *SetCodeOpt, "not found")
		return 1
	}
	if set.Booster == nil {
		fmt.Fprintln(os.Stderr, *SetCodeOpt, "does not have booster information")
		return 1
	}

	result := map[string][]string{}

	for _, product := range set.SealedProduct {
		var list []string
		var err error
		list, err = getListForSealed(ds, set.Code, product.UUID)
		if err != nil {
			fmt.Fprintln(os.Stderr, product.Name, err)
			continue
		}
		dedup := map[string]int{}
		for _, item := range list {
			dedup[item]++
		}

		for uuid := range dedup {
			co, err := ds.GetUUID(uuid)
			if err != nil {
				continue
			}
			name := co.String()
			if co.Sealed {
				name = co.Name
			}
			result[product.Name] = append(result[product.Name], name)
		}
		sort.Strings(result[product.Name])
	}

	if *Reverse {
		tmp := map[string][]string{}

		for _, list := range result {
			for _, item := range list {
				if tmp[item] != nil {
					continue
				}
				for key, sublist := range result {
					if slices.Contains(sublist, item) {
						tmp[item] = append(tmp[item], key)
					}
				}
			}
		}

		result = tmp
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	err = enc.Encode(result)
	if err != nil {
		return 1
	}
	return 0
}

// The command's flags.
var (
	SetCodeOpt *string
	Reverse    *bool
)
