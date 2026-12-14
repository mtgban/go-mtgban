package cardmarket

import (
	"strconv"
	"testing"

	cm "github.com/mtgban/go-cardmarket"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
)

// promoLink is one product a promo link table names, as Cardmarket
// catalogs it, and the printing it must land on.
type promoLink struct {
	mkmID                   int
	name, number, expansion string
	setCode, cardNumber     string
	rarity                  string
}

// checkPromoLinks resolves every product of a link table and checks it
// lands on its card, set, number and, where given, rarity; a table entry
// with no row here fails too.
func checkPromoLinks(t *testing.T, b *matcher.Backend, table map[int]int, links []promoLink) {
	t.Helper()
	mkm, err := NewScraperIndex(b)
	if err != nil {
		t.Fatalf("NewScraperIndex(b) = %v", err)
	}
	mkm.tcgBridge = map[int]int{}

	seen := map[int]bool{}
	for _, link := range links {
		seen[link.mkmID] = true
		_, found := table[link.mkmID]
		if !found {
			t.Errorf("product %d is not in the table", link.mkmID)
			continue
		}
		product := cm.Product{
			IDProduct:     link.mkmID,
			Name:          link.name,
			Number:        link.number,
			ExpansionName: link.expansion,
		}
		cardID, _, _, err := mkm.resolveProduct(&product)
		if err != nil {
			t.Errorf("resolveProduct(%d %q) = %v", link.mkmID, link.name, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Errorf("resolveProduct(%d %q) = %q, %v", link.mkmID, link.name, cardID, err)
			continue
		}
		name := versionTail.ReplaceAllString(link.name, "")
		if co.Name != name || co.SetCode != link.setCode || co.Number != link.cardNumber ||
			(link.rarity != "" && b.RarityLabel(co.Rarity) != link.rarity) {
			t.Errorf("product %d %q landed on %s %s %s %s, want %s %s %s",
				link.mkmID, link.name, co.Name, co.SetCode, co.Number, b.RarityLabel(co.Rarity),
				link.setCode, link.cardNumber, link.rarity)
		}
	}
	for mkmID := range table {
		if !seen[mkmID] {
			t.Errorf("table entry %d has no expected landing", mkmID)
		}
	}
}

// TestPokemonHoloLinks checks every pokemonHoloLinks entry lands on the
// Holofoil printing of the TCGplayer product it names.
func TestPokemonHoloLinks(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	mkm, err := NewScraperIndex(b)
	if err != nil {
		t.Fatalf("NewScraperIndex(b) = %v", err)
	}
	holofoil := matcher.FinishSlug("Holofoil")
	for mkmID, tcgID := range pokemonHoloLinks {
		cardID, err := mkm.pokemonByID(&cm.Product{IDProduct: mkmID})
		if err != nil {
			t.Errorf("pokemonByID(%d) = %v", mkmID, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Errorf("pokemonByID(%d) = %q, %v", mkmID, cardID, err)
			continue
		}
		if co.Finish != holofoil || co.Identifiers["tcgplayerProductId"] != strconv.Itoa(tcgID) {
			t.Errorf("product %d landed on %s (%s, tcgplayer %s), want the %s of %d",
				mkmID, co.Name, co.Finish, co.Identifiers["tcgplayerProductId"], holofoil, tcgID)
		}
	}
}

// TestPokemonStampLinks pins every pokemonStampLinks entry to the stamped
// printing its Cardmarket product sells.
func TestPokemonStampLinks(t *testing.T) {
	b := gametest.Backend(t, matcher.GamePokemon)
	checkPromoLinks(t, b, pokemonStampLinks, []promoLink{
		{280585, "Beldum", "29", "EX Hidden Legends", "MCAP", "029", ""},
		{295325, "Shiinotic", "17", "Sun & Moon", "PR-1840", "017", ""},
		{295411, "Kangaskhan", "99", "Sun & Moon", "PR-1840", "099", ""},
		{295426, "Oranguru", "113", "Sun & Moon", "PR-1840", "113", ""},
		{275578, "Rainbow Energy", "", "Promos", "PR-1539", "", ""},
		{319255, "Alolan Vulpix", "21", "Guardians Rising", "MCAP", "021", ""},
		{359292, "Great Ball", "SUM 119", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "21", ""},
		{359295, "Great Ball", "SUM 119", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "119", ""},
		{359322, "Great Ball", "SUM 119", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "21", ""},
		{359325, "Great Ball", "SUM 119", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "119", ""},
		{371657, "Counter Catcher", "91", "Crimson Invasion", "PR-1539", "091", ""},
		{550116, "Flareon", "C27", "Battle Academy 2020", "BTA", "SM186", ""},
		{550326, "Potion", "MWT", "Battle Academy 2020", "BTA", "127", ""},
		{567076, "Ghetsis", "101", "Plasma Freeze", "PR-1840", "101", ""},
		{722693, "Ponyta", "14", "Generations", "MCAP", "014", ""},
		{722697, "Geodude", "43", "Generations", "GEN", "043", ""},
		{722699, "Meowth", "53", "Generations", "MCAP", "053", ""},
		{749041, "Forest Seal Stone", "156", "Silver Tempest", "PR-1840", "156", ""},
		{749909, "Iron Moth", "028", "Paradox Rift", "MCAP", "028", ""},
		{762531, "Koraidon", "119", "Temporal Forces", "MCAP", "119", ""},
		// TCGplayer numbers the card 177/182; it is Paradox Rift 171.
		{764550, "Professor Turo's Scenario", "PAR 171", "Professor Program", "PPP", "177", ""},
		{800144, "Pikachu", "051", "Temporal Forces", "MCAP", "051", ""},
		{800837, "Skeledirge", "038", "Scarlet & Violet", "MCAP", "038", ""},
		{804338, "Miraidon", "121", "Temporal Forces", "MCAP", "121", ""},
		{819347, "Hop's Dubwool", "136", "Journey Together: Additionals", "MCAP", "136", ""},
		{833946, "Team Rocket's Mimikyu", "087", "Destined Rivals: Additionals", "MCAP", "087", ""},
		{833950, "Flareon", "C44", "Battle Academy 2020", "BTA", "SM186", ""},
		{833952, "Eevee", "C36", "Battle Academy 2020", "BTA", "049", ""},
		{833969, "Switch", "C58", "Battle Academy 2020", "BTA", "132", ""},
		{834011, "Switch", "P52", "Battle Academy 2020", "BTA", "132", ""},
		{841258, "Zekrom", "066", "Paradox Rift", "MCAP", "066", ""},
		{841273, "Latias ex", "076", "Surging Sparks", "MCAP", "076", ""},
		{855028, "Air Balloon", "BLK 079", "Southeast Asia Promos", "SEA", "079", ""},
		{855691, "Wally's Compassion", "MEG 132", "Southeast Asia Promos", "SEA", "132", ""},
		{858716, "Tyranitar", "135", "Paldea Evolved", "MCAP", "135", ""},
		{858724, "Sinistcha", "022", "Twilight Masquerade", "BLE", "022", ""},
		{858734, "Sylveon", "040", "Prismatic Evolutions: Additionals", "MCAP", "040", ""},
		{862171, "Team Rocket's Zapdos", "070", "Destined Rivals: Additionals", "MCAP", "070", ""},
		{868033, "Dual Ball", "UL 72", "WCD 2012", "WCD2012", "78", ""},
		{868432, "Lillie's Determination", "MEG 119", "Southeast Asia Promos", "SEA", "119", ""},
		{882196, "Riolu", "61", "Diamond & Pearl", "CCP", "061", ""},
		{882197, "Glameow", "83", "Diamond & Pearl", "CCP", "083", ""},
		{882198, "Skorupi", "99", "Diamond & Pearl", "CCP", "099", ""},
		{882199, "Stunky", "102", "Diamond & Pearl", "CCP", "102", ""},
		{882200, "Abomasnow", "19", "Mysterious Treasures", "CCP", "019", ""},
		{882201, "Chingling", "42", "Mysterious Treasures", "CCP", "042", ""},
		{882202, "Gabite", "48", "Mysterious Treasures", "CCP", "048", ""},
		{882203, "Happiny", "52", "Mysterious Treasures", "CCP", "052", ""},
		{882205, "Bidoof", "73", "Mysterious Treasures", "CCP", "073", ""},
		{882207, "Bronzor", "74", "Mysterious Treasures", "CCP", "074", ""},
		{882210, "Kricketot", "86", "Mysterious Treasures", "CCP", "086", ""},
		{882214, "Shinx", "98", "Mysterious Treasures", "CCP", "098", ""},
		{882215, "Snover", "101", "Mysterious Treasures", "CCP", "101", ""},
		{882216, "Weavile", "40", "Secret Wonders", "CCP", "040", ""},
		{882217, "Burmy", "78", "Secret Wonders", "CCP", "078", ""},
		{882218, "Floatzel", "37", "Great Encounters", "CCP", "037", ""},
		{882219, "Buizel", "61", "Great Encounters", "CCP", "061", ""},
		{882220, "Glaceon", "20", "Majestic Dawn", "CCP", "020", ""},
		{882221, "Chimchar", "57", "Majestic Dawn", "CCP", "057", ""},
		{882222, "Combee", "59", "Majestic Dawn", "CCP", "059", ""},
		{882223, "Munchlax", "68", "Majestic Dawn", "CCP", "068", ""},
		{882224, "Piplup", "72", "Majestic Dawn", "CCP", "072", ""},
		{882225, "Turtwig", "78", "Majestic Dawn", "CCP", "078", ""},
		{882856, "Bayleef", "35", "EX Unseen Forces", "PR-1423", "35", ""},
		{894193, "Zekrom ex", "BLK 034", "Play! Pokémon Prize Pack Series Nine", "G22880", "034", ""},
		{901195, "Ho-Oh", "27", "EX Unseen Forces", "PR-1840", "027", ""},
		{916454, "Air Balloon", "BLK 079", "Southeast Asia Promos", "SEA", "079", ""},
		{916463, "Lillie's Determination", "MEG 119", "Southeast Asia Promos", "SEA", "119", ""},
		{916469, "Wally's Compassion", "MEG 132", "Southeast Asia Promos", "SEA", "132", ""},
		{917602, "Pokemon Run Pikachu", "131", "MEP Black Star Promos", "SEA", "131", ""},
		{450323, "Salamence", "8", "Dragon Vault", "PR-1539", "008", ""},
		{450353, "Shelgon", "7", "Dragon Vault", "PR-1539", "007", ""},
		{671274, "Charizard", "11", "Evolutions", "PR-1451", "11", ""},
		{671277, "Mewtwo", "51", "Evolutions", "PR-1451", "51", ""},
		{901314, "Mewtwo", "51", "Evolutions", "PR-1840", "051", ""},
		{790698, "Briar", "SCR 132", "Promos", "PR-1539", "132", ""},
		{804345, "Surfer", "SSP 187", "Promos", "PR-1539", "187", ""},
		{888578, "Judge", "POR 076", "Promos", "PR-1539", "076", ""},
		{742042, "Lechonk", "154", "Scarlet & Violet", "MCAP", "154", ""},
		{726923, "Pikachu", "101", "SV Black Star Promos", "SVP", "101", ""},
		{838393, "Pikachu", "225", "SV Black Star Promos", "SVP", "225", ""},
		{791827, "Charmander", "004", "151", "MCAP", "004", ""},
		{865204, "Iris's Fighting Spirit", "JTG 149", "Promos", "PR-1539", "149", ""},
		{280579, "Darkness Energy", "93", "EX Ruby & Sapphire", "PR-1539", "93", ""},
		{547906, "Tapu Koko", "61", "Darkness Ablaze", "PR-1840", "061", ""},
		{576708, "Eevee", "11", "Wizards Black Star Promos", "PR-1418", "11", ""},
		{727118, "Palafin", "062", "Obsidian Flames", "PR-1840", "062", ""},
		{727120, "Togekiss", "085", "Obsidian Flames", "PR-1840", "085", ""},
		{766960, "Orthworm", "151", "Paldea Evolved", "PR-1840", "151", ""},
		{789025, "Bouffalant", "119", "Stellar Crown", "PR-1840", "119", ""},
		{794900, "Ditto", "132", "151", "PR-1840", "132", ""},
		{799715, "Rabsca", "014", "Surging Sparks", "PR-1840", "014", ""},
		{799716, "Gouging Fire", "038", "Surging Sparks", "PR-1840", "038", ""},
		{799718, "Tapu Koko", "065", "Surging Sparks", "PR-1840", "065", ""},
		{800148, "Teal Mask Ogerpon", "024", "Twilight Masquerade", "MCAP", "024", ""},
		{801568, "Vileplume", "045", "151", "PR-1840", "045", ""},
		{801569, "Moltres", "146", "151", "PR-1840", "146", ""},
		{828100, "Ethan's Typhlosion", "034", "Destined Rivals: Additionals", "PR-1840", "034", ""},
		{828101, "Misty's Gyarados", "049", "Destined Rivals: Additionals", "PR-1840", "049", ""},
		{841266, "Melmetal ex", "105", "Stellar Crown", "MCAP", "105", ""},
		{841269, "Greninja ex", "041", "Stellar Crown", "MCAP", "041", ""},
		{841271, "Black Kyurem ex", "048", "Surging Sparks", "MCAP", "048", ""},
		{841276, "Archaludon ex", "130", "Surging Sparks", "MCAP", "130", ""},
		{854291, "Yveltal", "088", "Mega Evolution: Additionals", "MCAP", "088", ""},
		{921294, "Kommo-o", "114", "MEP Black Star Promos", "MEP", "114", ""},
		{873099, "Ultra Ball", "MEG 131", "Promos", "PR-1539", "131", ""},
		{873102, "Ultra Ball", "MEG 131", "Promos", "PR-1539", "131", ""},
		{766656, "Grass Energy", "SVE 001", "Professor Program", "PPP", "001", ""},
		{766657, "Fire Energy", "SVE 002", "Professor Program", "PPP", "002", ""},
		{766658, "Water Energy", "SVE 003", "Professor Program", "PPP", "003", ""},
		{766659, "Lightning Energy", "SVE 004", "Professor Program", "PPP", "004", ""},
		{766660, "Psychic Energy", "SVE 005", "Professor Program", "PPP", "005", ""},
		{766661, "Fighting Energy", "SVE 006", "Professor Program", "PPP", "006", ""},
		{766662, "Darkness Energy", "SVE 007", "Professor Program", "PPP", "007", ""},
		{766663, "Metal Energy", "SVE 008", "Professor Program", "PPP", "008", ""},
		{805356, "Grass Energy", "SVE 009", "Professor Program", "PPP", "009", ""},
		{805357, "Fire Energy", "SVE 010", "Professor Program", "PPP", "010", ""},
		{805358, "Water Energy", "SVE 011", "Professor Program", "PPP", "011", ""},
		{805359, "Lightning Energy", "SVE 012", "Professor Program", "PPP", "012", ""},
		{805360, "Psychic Energy", "SVE 013", "Professor Program", "PPP", "013", ""},
		{805361, "Fighting Energy", "SVE 014", "Professor Program", "PPP", "014", ""},
		{805362, "Darkness Energy", "SVE 015", "Professor Program", "PPP", "015", ""},
		{805363, "Metal Energy", "SVE 016", "Professor Program", "PPP", "016", ""},
		{835679, "Lost Vacuum", "CRZ 135", "Play! Pokémon Prize Pack Series Four", "G22880", "135", ""},
		{835638, "Counter Catcher", "PAR 160", "Play! Pokémon Prize Pack Series Six", "G22880", "160", ""},
		{835647, "Archaludon", "SCR 107", "Play! Pokémon Prize Pack Series Six", "G22880", "107", ""},
		{835648, "Ancient Booster Energy Capsule", "PAR 159", "Play! Pokémon Prize Pack Series Five", "G22880", "159", ""},
		{835652, "Counter Catcher", "PAR 160", "Play! Pokémon Prize Pack Series Five", "G22880", "160", ""},
		{835655, "Iono", "PAL 185", "Play! Pokémon Prize Pack Series Five", "G22880", "185", ""},
		{835656, "Jet Energy", "PAL 190", "Play! Pokémon Prize Pack Series Five", "G22880", "190", ""},
		{835658, "Morpeko", "PAR 121", "Play! Pokémon Prize Pack Series Five", "G22880", "121", ""},
		{835663, "Reversal Energy", "PAL 192", "Play! Pokémon Prize Pack Series Five", "G22880", "192", ""},
		{835664, "Roaring Moon", "TEF 109", "Play! Pokémon Prize Pack Series Five", "G22880", "109", ""},
		{835665, "Super Rod", "PAL 188", "Play! Pokémon Prize Pack Series Five", "G22880", "188", ""},
		{835667, "Ultra Ball", "SVI 196", "Play! Pokémon Prize Pack Series Five", "G22880", "196", ""},
		{835668, "Artazon", "PAL 171", "Play! Pokémon Prize Pack Series Four", "G22880", "171", ""},
		{835670, "Beach Court", "SVI 167", "Play! Pokémon Prize Pack Series Four", "G22880", "167", ""},
		{835673, "Capturing Aroma", "SIT 153", "Play! Pokémon Prize Pack Series Four", "G22880", "153", ""},
		{835674, "Electric Generator", "SVI 170", "Play! Pokémon Prize Pack Series Four", "G22880", "170", ""},
		{835675, "Iono", "PAL 185", "Play! Pokémon Prize Pack Series Four", "G22880", "185", ""},
		{835676, "Jet Energy", "PAL 190", "Play! Pokémon Prize Pack Series Four", "G22880", "190", ""},
		{835678, "Klefki", "SVI 096", "Play! Pokémon Prize Pack Series Four", "G22880", "096", ""},
		{835682, "Reversal Energy", "PAL 192", "Play! Pokémon Prize Pack Series Four", "G22880", "192", ""},
		{835683, "Super Rod", "PAL 188", "Play! Pokémon Prize Pack Series Four", "G22880", "188", ""},
		{835684, "Superior Energy Retrieval", "PAL 189", "Play! Pokémon Prize Pack Series Four", "G22880", "189", ""},
		{835686, "Ultra Ball", "SVI 196", "Play! Pokémon Prize Pack Series Four", "G22880", "196", ""},
		{835687, "Ultra Ball", "SVI 196", "Play! Pokémon Prize Pack Series Three", "G22880", "196", ""},
		{835689, "Beach Court", "SVI 167", "Play! Pokémon Prize Pack Series Three", "G22880", "167", ""},
		{835696, "Electric Generator", "SVI 170", "Play! Pokémon Prize Pack Series Three", "G22880", "170", ""},
		{835702, "Lost Vacuum", "CRZ 135", "Play! Pokémon Prize Pack Series Three", "G22880", "135", ""},
		{835711, "Switch", "SVI 194", "Play! Pokémon Prize Pack Series Three", "G22880", "194", ""},
		{842736, "Basic Grass Energy", "SVE 009", "Play! Pokémon Prize Pack Series Seven", "G22880", "009", ""},
		{842738, "Basic Fire Energy", "SVE 010", "Play! Pokémon Prize Pack Series Seven", "G22880", "010", ""},
		{842740, "Basic Water Energy", "SVE 011", "Play! Pokémon Prize Pack Series Seven", "G22880", "011", ""},
		{842742, "Basic Lightning Energy", "SVE 012", "Play! Pokémon Prize Pack Series Seven", "G22880", "012", ""},
		{842744, "Basic Psychic Energy", "SVE 013", "Play! Pokémon Prize Pack Series Seven", "G22880", "013", ""},
		{842746, "Basic Fighting Energy", "SVE 014", "Play! Pokémon Prize Pack Series Seven", "G22880", "014", ""},
		{842748, "Basic Darkness Energy", "SVE 015", "Play! Pokémon Prize Pack Series Seven", "G22880", "015", ""},
		{842750, "Basic Metal Energy", "SVE 016", "Play! Pokémon Prize Pack Series Seven", "G22880", "016", ""},
		{864381, "Lunatone", "MEG 074", "Play! Pokémon Prize Pack Series Eight", "G22880", "074", ""},
		{371629, "Empoleon", "34", "Ultra Prism", "PR-1539", "034", ""},
		{576682, "Darmanitan", "25", "Black & White", "PR-1407", "25", ""},
		{671275, "Machamp", "59", "Evolutions", "PR-1451", "59", ""},
		{769412, "Thwackey", "115", "SV Black Star Promos", "SVP", "115", ""},
		{769414, "Infernape", "116", "SV Black Star Promos", "SVP", "116", ""},
		{889722, "Fennekin", "080", "MEP Black Star Promos", "MEP", "080", ""},
		{899735, "Psyduck", "199", "SM Black Star Promos", "SMP", "SM199", ""},
	})
}

// TestYugiohPromoLinks pins every yugiohPromoLinks entry to the Reshef of
// Destruction promo or Hidden Arsenal Duel Terminal copy its Cardmarket
// product sells. The id skips the number and other-card checks, so the rarity
// is held too.
func TestYugiohPromoLinks(t *testing.T) {
	b := gametest.Backend(t, matcher.GameYuGiOh)
	checkPromoLinks(t, b, yugiohPromoLinks, []promoLink{
		{244606, "Dark Magician Knight (V.1 - Secret Rare)", "EN1", "Reshef of Destruction Promos", "VDP", "ROD-EN001", "Secret Rare"},
		{244607, "Knight's Title (V.1 - Secret Rare)", "EN1", "Reshef of Destruction Promos", "VDP", "ROD-EN002", "Secret Rare"},
		{363275, "Knight's Title (V.2 - Super Rare)", "001", "Reshef of Destruction Promos", "VDP", "ROD-EN002", "Super Rare"},
		{363276, "Dark Magician Knight (V.2 - Super Rare)", "001", "Reshef of Destruction Promos", "VDP", "ROD-EN001", "Super Rare"},
		{611464, "Ally of Justice Searcher (V.2 - Parallel Rare)", "081", "Hidden Arsenal: Chapter 1", "HAC1", "HAC1-EN081", "Duel Terminal Technology Common"},
		{611467, "Ally of Justice Reverse Break (V.2 - Parallel Rare)", "085", "Hidden Arsenal: Chapter 1", "HAC1", "HAC1-EN085", "Duel Terminal Technology Common"},
		{611468, "Ally of Justice Unlimiter (V.2 - Parallel Rare)", "086", "Hidden Arsenal: Chapter 1", "HAC1", "HAC1-EN086", "Duel Terminal Technology Common"},
	})
}
