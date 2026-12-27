package cardgamecorner

import (
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"

	_ "github.com/mtgban/go-mtgban/matcher/onepiece"
)

// A listing is placed by the Cardmarket product id its image is named after,
// through the id the datastore publishes or the bridge, and only where the
// printing carries the code the listing's own name or number field states.
func TestMatchByProductImage(t *testing.T) {
	b := gametest.Backend(t, matcher.GameOnePiece)
	cgc := &Cardgamecorner{backend: b, bridge: map[int]int{747537: 527020, 760553: 541619, 747879: 527027, 691016: 288249, 792749: 552131, 911351: 712746}}

	tests := []struct {
		desc   string
		name   string
		image  string
		number string
		want   string
	}{
		{"the bridge names the printing", "Eustass \"Captain\" Kid (OP05-074) (V.3)", "/prodotti/singles/onepiece/op05/kid-op05074-v3_747537.jpg", "", "op05-074_527020_foil"},
		{"a doubled extension", "Eustass \"Captain\" Kid (OP05-074) (V.3)", "/prodotti/11/747537.jpg.png", "", "op05-074_527020_foil"},
		{"the published id needs no bridge", "Card (OP05-060)", "/prodotti/one_piece/814902.png", "", "op05-060_594591_foil"},
		{"a code the printing does not carry", "Eustass \"Captain\" Kid (OP05-075) (V.3)", "/prodotti/one_piece/747537.png", "", ""},
		{"a code written without its dash", "Eustass \"Captain\" Kid (OP05074) (V.3)", "/prodotti/one_piece/747537.png", "", "op05-074_527020_foil"},
		{"the store's crossed Kid pictures", "Eustass\"Captain\"Kid (ST02-001) (V.1)", "/prodotti/singles/onepiece/st02/eustasscaptainkid-st02-001-v1_691015.jpg", "", "st02-001_288249_foil"},
		{"a foil-only product sharing the non-foil's id", "Monkey.D.Luffy (P-043) (V.2)", "/prodotti/singles/onepiece/p/monkeydluffy-p-043-v2_792749.jpg", "", "p-043_552131_foil"},
		{"a name stating no code", "Eustass \"Captain\" Kid", "/prodotti/one_piece/747537.png", "", ""},
		{"an id no source links", "Eustass \"Captain\" Kid (OP05-074)", "/prodotti/one_piece/999999.png", "", ""},
		{"an image naming no id", "Eustass \"Captain\" Kid (OP05-074)", "/noimage.png", "", ""},
		{"a name cut short, the number field names it", "But I Will Never Doubt a Woman's Tears!!!! (OP06-0", "/prodotti/singles/onepiece/op06/but-i-will-never-doubt-a-womans-tears-op06-0_760553.jpg", "057", "op06-057_541619"},
		{"a wrong code, the full number field names it", "Monkey.D.Luffy (ST01-001) (V.3) (OP05)", "/prodotti/one_piece/747879.png", "ST01-012", "st01-012_527027_foil"},
		{"a number field the printing does not carry", "But I Will Never Doubt a Woman's Tears!!!! (OP06-0", "/prodotti/singles/onepiece/op06/but-i-will-never-doubt-a-womans-tears-op06-0_760553.jpg", "058", ""},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			id, found := cgc.matchByProductImage(&storeCard{Name: tt.name, Extra: tt.image, Number: tt.number}, &matcher.InputCard{})
			if found != (tt.want != "") || id != tt.want {
				t.Errorf("matchByProductImage() = %q, %v, want %q", id, found, tt.want)
			}
		})
	}
}

// A listing stating no number takes its image's printing only where the names
// agree and its number field states nothing else.
func TestMatchImageUnnumbered(t *testing.T) {
	b := gametest.Backend(t, matcher.GameOnePiece)
	cgc := &Cardgamecorner{backend: b, bridge: map[int]int{911351: 712746}}
	image := "/prodotti/singles/onepiece/p/monkeydluffy-v7_911351.jpg"

	tests := []struct {
		desc, name, number string
		want               bool
	}{
		{"the names agree", "Monkey.D.Luffy (V.7)", "", true},
		{"the image is another card's", "Roronoa Zoro (V.7)", "", false},
		{"the number field states another number", "Monkey.D.Luffy (V.7)", "ST01-012", false},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			card := &storeCard{Name: tt.name, Extra: image, Number: tt.number}
			id, found := cgc.matchImage(card, &matcher.InputCard{Name: "Monkey.D.Luffy"}, true)
			if found != tt.want {
				t.Errorf("matchImage() = %q, %v, want %v", id, found, tt.want)
			}
			_, plain := cgc.matchByProductImage(card, &matcher.InputCard{Name: "Monkey.D.Luffy"})
			if plain {
				t.Error("matchByProductImage() accepted an unnumbered listing")
			}
		})
	}
}

// A Pokemon listing the wording refused is placed by its image, where the
// printing's number is the listing's, or the SKU's where the listing has none.
func TestMatchByProductImagePokemon(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	cgc := &Cardgamecorner{backend: b, bridge: map[int]int{512480: 226508, 576743: 248731, 275577: 108589}}

	leon := "/products/pokemon/leo/leon-vix-154/vivid-voltage-leon-viv-154-512480.jpg"
	greninja := "/products/pokemon/gre/greninja/greninja-576743.jpg"
	tests := []struct {
		desc   string
		image  string
		number string
		sku    string
		want   string
	}{
		{"the listing has no number, the SKU ends in it", leon, "", "SWSH40154", "154-185_226508_holofoil"},
		{"the SKU names another card", leon, "", "SWSH40155", ""},
		{"the number names the printing", greninja, "144", "SWSH0144", "swsh144_248731_holofoil"},
		{"the number names another card", greninja, "145", "SWSH0144", ""},
		{"the number is the store's own", greninja, "SWSH144", "SWSH0144", "swsh144_248731_holofoil"},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			card := &storeCard{Extra: tt.image, Number: tt.number, SKU: tt.sku}
			id, found := cgc.matchByProductImage(card, &matcher.InputCard{Finish: "Holofoil"})
			if found != (tt.want != "") || id != tt.want {
				t.Errorf("matchByProductImage() = %q, %v, want %q", id, found, tt.want)
			}
		})
	}
}

// A Pokemon promo the store numbers by no code is placed by its image where
// the names agree.
func TestMatchImageUnnumberedPokemon(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	cgc := &Cardgamecorner{backend: b, bridge: map[int]int{275577: 108589}}
	image := "/products/pokemon/anc/ancient-mew-pokmon-the-movie/pokemon-promo-ancient-mew-pokmon-the-movie-275577.jpg"

	card := &storeCard{Name: "Ancient Mew (Pokémon The Movie)", Extra: image, SKU: "PR0011V1"}
	id, found := cgc.matchImage(card, &matcher.InputCard{Name: "Ancient Mew", Finish: "Holofoil"}, true)
	if !found || id != "1_108589_holofoil" {
		t.Errorf("matchImage() = %q, %v, want 1_108589_holofoil", id, found)
	}
}

// A Yu-Gi-Oh number field states a printing's code by its end or by its
// digits, and a numberless One Piece DON!! is stated by its name alone.
func TestStatesNumber(t *testing.T) {
	tests := []struct {
		desc   string
		game   matcher.Game
		name   string
		listed string
		number string
		want   bool
	}{
		{"the end of the code", matcher.GameYuGiOh, "", "b00", "YGLD-ENB00", true},
		{"the same digits", matcher.GameYuGiOh, "", "X003", "STAX-EN003", true},
		{"another card", matcher.GameYuGiOh, "", "X004", "STAX-EN003", false},
		{"no number listed", matcher.GameYuGiOh, "", "", "STAX-EN003", false},
		{"digits that only end the code", matcher.GameYuGiOh, "", "1", "LOB-EN011", false},
		{"zeros ending the code", matcher.GameYuGiOh, "", "000", "ABPF-EN000", true},
		{"a DON!! has no number", matcher.GameOnePiece, "Don!! (PRB Rebecca) (V.3)", "", "", true},
		{"a card without a number is not a DON!!", matcher.GameOnePiece, "Sabo (OP01-001)", "", "", false},
		{"a DON!! with a number is read as a card", matcher.GameOnePiece, "DON!! (OP09)", "", "OP09-001", false},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			cgc := &Cardgamecorner{backend: &matcher.Backend{Game: tt.game}}
			got := cgc.statesNumber(&storeCard{Name: tt.name, Number: tt.listed}, tt.number)
			if got != tt.want {
				t.Errorf("statesNumber() = %v, want %v", got, tt.want)
			}
		})
	}
}

// A Yu-Gi-Oh image refines the wording's answer within its set and rarity, and
// places what the wording refuses, for the card and print run listed. An EN
// copy on an old shelf keeps its wording.
func TestMatchYuGiOh(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	cgc := &Cardgamecorner{backend: b, bridge: map[int]int{881339: 687251, 797782: 593867, 109543: 58482, 102098: 21771, 573505: 245779, 497230: 222320}}

	tests := []struct {
		desc  string
		card  storeCard
		print string
		want  string
	}{
		{
			"the image names the stamped version",
			storeCard{Name: "Raigeki (V.2 - Ultra Rare)V1", Edition: "Rarity Collection 5", Rarity: "Ultra Rare", Number: "110", SKU: "RA05V2110V1", Extra: "/prodotti/singles/ygo/ra05/raigeki-v2-ultra-rare-v2_881339.jpg"},
			"First Edition", "ra05-en110_687251_1stedition",
		},
		{
			"the image places what the wording refuses",
			storeCard{Name: "Polymerization (V.3 - Secret Rare)", Edition: "Quarter Century Bonanza", Rarity: "Secret Rare", Number: "051", SKU: "RA03V3051V1", Extra: "/prodotti/singles/ygo/ra03/polymerization-v3-secret-rare_797782.jpg"},
			"First Edition", "ra03-en051_593867_1stedition",
		},
		{
			"the SKU states the number the number field leaves out",
			storeCard{Name: "Toon Kingdom (V.2 - Ultra Rare)", Edition: "Dragons of Legend: The Complete Series", Rarity: "Ultra Rare", SKU: "DLCS0074V2", Extra: "/products/ygo/too/toon-kingdom/dragons-of-legend-the-complete-series-toon-kingdom-497230.jpg"},
			"First Edition", "dlcs-en074_222320_1stedition",
		},
		{
			"an image of another rarity",
			storeCard{Name: "Flamvell Commando (V.1 - Ultra Rare)", Edition: "Ancient Prophecy", Rarity: "Ultra Rare", Number: "086", SKU: "ANPR0086V1", Extra: "/products/ygo/fla/flamvell-commando-v1-ultra-rare/ancient-prophecy-flamvell-commando-v1-ultra-rare-109543.jpg"},
			"Unl.", "anpr-en086_33209_unlimited",
		},
		{
			"an EN copy on an old shelf",
			storeCard{Name: "Basic Insect", Edition: "Legend of Blue Eyes White Dragon ENG (LOB)", Rarity: "Common", Number: "008", SKU: "LOB0008", Extra: "/products/ygo/bas/basic-insect/legend-of-blue-eyes-white-dragon-basic-insect-102098.jpg"},
			"Unl.", "lob-e006_unlimited",
		},
		{
			"the image directory names the card the English name does not",
			storeCard{Name: "Destiny Hero - Blade Master", Edition: "Duelist Pack: Aster Phoenix", Rarity: "Ultra Rare", Number: "011", SKU: "DP050011", Extra: "/products/ygo/des/destiny-hero-malicious/duelist-pack-aster-phoenix-destiny-hero-malicious-102954.jpg"},
			"First Edition", "dp05-en011_25632_1stedition",
		},
		{
			"an image directory that is a set code is not a card",
			storeCard{Name: "Cosmo Queen the Qeen of Prayers", Edition: "The Infinite Forbidden", Rarity: "Common", Number: "024", SKU: "INFO0024", Extra: "/prodotti/singles/ygo/info/cosmo-queen-the-queen-of-prayers_778153.jpg"},
			"First Edition", "",
		},
		{
			"an image of another print run",
			storeCard{Name: "Protecting Spirit Loagaeth", Edition: "Dawn of Majesty", Rarity: "Super Rare", Number: "025", SKU: "DAMA0025", Extra: "/products/ygo/pro/protecting-spirit-loagaeth/dawn-of-majesty-protecting-spirit-loagaeth-573505.jpg"},
			"Unl.", "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			tt.card.Variants = []storeVariant{{Print: tt.print, Foil: "Non Foil", Language: "EN"}}
			input, err := preprocess(b, &tt.card, 0)
			if err != nil {
				t.Fatal(err)
			}
			id, err := matchYuGiOh(cgc, &tt.card, 0, input)
			if (err == nil) != (tt.want != "") || id != tt.want {
				t.Errorf("matchYuGiOh() = %q, %v, want %q", id, err, tt.want)
			}
		})
	}
}
