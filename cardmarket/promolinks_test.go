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
		{705108, "Flareon V", "SWSH 149", "Play! Pokémon Prize Pack Series Two", "G22880", "SWSH149", ""},
		{705110, "Galarian Rapidash V", "SWSH 111", "Play! Pokémon Prize Pack Series Two", "G22880", "SWSH111", ""},
		{705123, "Jolteon V", "SWSH 151", "Play! Pokémon Prize Pack Series Two", "G22880", "SWSH151", ""},
		{705138, "Vaporeon V", "SWSH 150", "Play! Pokémon Prize Pack Series Two", "G22880", "SWSH150", ""},
		{709526, "Dragapult", "91", "Rebel Clash", "MCAP", "091", ""},
		// TCGplayer numbers the card 177/182; it is Paradox Rift 171.
		{764550, "Professor Turo's Scenario", "PAR 171", "Professor Program", "PPP", "177", ""},
		{800144, "Pikachu", "051", "Temporal Forces", "MCAP", "051", ""},
		{800837, "Skeledirge", "038", "Scarlet & Violet", "MCAP", "038", ""},
		{804338, "Miraidon", "121", "Temporal Forces", "MCAP", "121", ""},
		{819347, "Hop's Dubwool", "136", "Journey Together: Additionals", "MCAP", "136", ""},
		{819261, "Iris's Fighting Spirit", "JTG 149", "Southeast Asia Promos", "SEA", "149", ""},
		{833291, "Super Rod", "PAL 188", "WCD 2023", "WCD2023", "149", ""},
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
		{835642, "Night Stretcher", "SFA 061", "Play! Pokémon Prize Pack Series Six", "G22880", "061", ""},
		{835649, "Boss's Orders", "PAL 172", "Play! Pokémon Prize Pack Series Five", "G22880", "172", ""},
		{835650, "Buddy-Buddy Poffin", "TEF 144", "Play! Pokémon Prize Pack Series Five", "G22880", "144", ""},
		{835671, "Boss's Orders", "PAL 172", "Play! Pokémon Prize Pack Series Four", "G22880", "172", ""},
		{835681, "Nest Ball", "SVI 181", "Play! Pokémon Prize Pack Series Four", "G22880", "181", ""},
		{835688, "Arven", "SVI 166", "Play! Pokémon Prize Pack Series Three", "G22880", "166", ""},
		{368674, "Cynthia", "119", "Ultra Prism", "WCD2018", "119", ""},
		{398104, "Zebstrika", "82", "Lost Thunder", "PR-1539", "082", ""},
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
		{275568, "Pikachu", "58", "Base Set", "MCAP", "058", ""},
		{275579, "Fighting Energy", "", "Promos", "PR-1539", "", ""},
		{275580, "Fire Energy", "", "Promos", "PR-1539", "", ""},
		{275581, "Grass Energy", "", "Promos", "PR-1539", "", ""},
		{275582, "Lightning Energy", "", "Promos", "PR-1539", "", ""},
		{275583, "Psychic Energy", "", "Promos", "PR-1539", "", ""},
		{275584, "Water Energy", "", "Promos", "PR-1539", "", ""},
		{275586, "Pikachu", "58", "Base Set", "MCAP", "058", ""},
		{280570, "Rocket's Scizor", "4", "Best of Game Cards Promos", "PR-1455", "004", ""},
		{280571, "Rocket's Sneasel", "5", "Best of Game Cards Promos", "PR-1455", "005", ""},
		{280581, "Multi Energy", "93", "EX Sandstorm", "PR-1539", "093", ""},
		{280583, "Flygon", "15", "EX Dragon", "PR-1539", "015", ""},
		{280584, "Salamence", "19", "EX Dragon", "PR-1423", "19", ""},
		{280586, "Chimecho", "24", "Nintendo Black Star Promos", "PR-1423", "024", ""},
		{280587, "Flygon", "25", "Nintendo Black Star Promos", "PR-1423", "025", ""},
		{281812, "Talonflame", "10", "Phantom Forces", "PR-1840", "010", ""},
		{281814, "Pyroar", "12P", "Phantom Forces", "PR-1840", "012", ""},
		{281821, "Feraligatr", "17P", "Phantom Forces", "PR-1840", "017", ""},
		{281832, "Galvantula", "27P", "Phantom Forces", "PR-1840", "027", ""},
		{281836, "Heliolisk", "30P", "Phantom Forces", "PR-1840", "030", ""},
		{283081, "Electabuzz", "1", "Best of Game Cards Promos", "PR-1455", "001", ""},
		{283082, "Hitmonchan", "2", "Best of Game Cards Promos", "PR-1455", "002", ""},
		{283084, "Dark Ivysaur", "6", "Best of Game Cards Promos", "PR-1455", "006", ""},
		{283085, "Dark Venusaur", "7", "Best of Game Cards Promos", "PR-1455", "007", ""},
		{295315, "Rowlet", "9", "Sun & Moon", "MCAP", "009", ""},
		{295332, "Litten", "24", "Sun & Moon", "MCAP", "024", ""},
		{295349, "Popplio", "39", "Sun & Moon", "MCAP", "039", ""},
		{311404, "M Sharpedo EX", "200a", "XY Black Star Promos", "PR-1938", "XY200a", ""},
		{359270, "Water Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359271, "Water Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359272, "Water Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359273, "Water Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359274, "Water Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359275, "Water Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359276, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359277, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359278, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359279, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359280, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359281, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359282, "Metal Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359299, "Grass Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359300, "Grass Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359301, "Grass Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359302, "Grass Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359303, "Grass Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359304, "Grass Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359305, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359306, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359307, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359308, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359309, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359310, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{359311, "Fairy Energy", "", "SM Trainer Kit: Alolan Sandslash & Alolan Ninetales", "SMK2", "", ""},
		{362859, "Pikachu", "58", "Base Set", "PR-1528", "058", ""},
		{363930, "Volcanion", "26", "Steam Siege", "PR-1528", "026", ""},
		{371545, "Arcanine G", "15", "Supreme Victors", "PR-1539", "015", ""},
		{371546, "Dialga G", "7", "Platinum", "PR-1539", "007", ""},
		{371556, "Butterfree FB", "17", "Supreme Victors", "PR-1539", "017", ""},
		{371569, "Snivy", "1", "Black & White", "PR-1539", "001", ""},
		{371571, "Tepig", "15", "Black & White", "PR-1539", "015", ""},
		{371573, "Oshawott", "27", "Black & White", "PR-1539", "027", ""},
		{371576, "Grass Energy", "105", "Black & White", "PR-1539", "", ""},
		{371577, "Fire Energy", "106", "Black & White", "PR-1539", "", ""},
		{371578, "Psychic Energy", "109", "Black & White", "PR-1539", "", ""},
		{371579, "Lightning Energy", "108", "Black & White", "PR-1539", "", ""},
		{371580, "Fighting Energy", "110", "Black & White", "PR-1539", "", ""},
		{371581, "Metal Energy", "112", "Black & White", "PR-1539", "", ""},
		{371582, "Water Energy", "107", "Black & White", "PR-1539", "", ""},
		{371583, "Darkness Energy", "111", "Black & White", "PR-1539", "", ""},
		{371602, "Fiery Torch", "89", "Flashfire", "PR-1539", "089", ""},
		{371624, "Regice", "28", "Crimson Invasion", "PR-1539", "028", ""},
		{371625, "Regirock", "53", "Crimson Invasion", "PR-1539", "053", ""},
		{371626, "Registeel", "68", "Crimson Invasion", "PR-1539", "068", ""},
		{371634, "Metagross", "95", "Celestial Storm", "PR-1539", "095", ""},
		{371652, "Aqua Patch", "119", "Guardians Rising", "PR-1539", "119", ""},
		{371654, "Bodybuilding Dumbbells", "113", "Burning Shadows", "PR-1539", "113", ""},
		{371659, "Electropower", "172", "Lost Thunder", "PR-1539", "172", ""},
		{449138, "Choice Band", "121a", "Guardians Rising", "PR-1539", "121a", ""},
		{449198, "Professor Kukui", "128", "Sun & Moon", "PR-1539", "128", ""},
		{449358, "Cosmoem", "101", "Cosmic Eclipse", "PR-1539", "101", ""},
		{449583, "Grass Energy", "", "Promos", "PR-1539", "", ""},
		{449868, "Lunala", "102", "Cosmic Eclipse", "PR-1539", "102", ""},
		{450428, "Tsareena", "20", "Sun & Moon", "PR-1539", "020", ""},
		{450433, "Tsareena", "20", "Sun & Moon", "PR-1539", "020", ""},
		{450443, "Tsareena", "20", "Sun & Moon", "PR-1539", "020", ""},
		{450608, "Frosmoth", "64", "Sword & Shield", "PR-1539", "064", ""},
		{547876, "Leon", "154", "Vivid Voltage", "PR-1840", "154", ""},
		{549371, "Litten", "24", "Sun & Moon", "MCAP", "024", ""},
		{562451, "Houndoom", "96", "Battle Styles", "PR-1840", "096", ""},
		{562453, "Crobat", "91", "Battle Styles", "PR-1840", "091", ""},
		{562454, "Tapu Bulu", "16", "Battle Styles", "PR-1840", "016", ""},
		{573478, "Pikachu", "9", "POP Series 6", "POP-1432", "009", ""},
		{573479, "Pikachu", "15", "POP Series 9", "POP-1446", "015", ""},
		{653294, "Boss's Orders", "154", "Rebel Clash", "PR-1539", "154", ""},
		{653295, "Boss's Orders", "154", "Rebel Clash", "PR-1539", "154", ""},
		{660946, "Boss's Orders", "132", "Brilliant Stars", "PR-1539", "132", ""},
		{671276, "Gyarados", "34", "Evolutions", "PR-1451", "34", ""},
		{684384, "Lucario", "53", "Platinum", "PR-1421", "53", ""},
		{700343, "Kingdra", "037", "Lost Origin", "PR-1840", "037", ""},
		{700345, "Hisuian Arcanine", "084", "Lost Origin", "PR-1840", "084", ""},
		{701490, "Dragapult", "130", "Fusion Strike", "PR-1840", "130", ""},
		{701491, "Eldegoss", "016", "Evolving Skies", "PR-1840", "016", ""},
		{701495, "Inteleon", "043", "Chilling Reign", "PR-1840", "043", ""},
		{701496, "Gardevoir", "061", "Chilling Reign", "PR-1840", "061", ""},
		{701498, "Luxray", "62", "Rebel Clash", "PR-1840", "062", ""},
		{701499, "Grimmsnarl", "125", "Rebel Clash", "PR-1840", "125", ""},
		{701500, "Rillaboom", "14", "Sword & Shield", "PR-1840", "014", ""},
		{701501, "Inteleon", "58", "Sword & Shield", "PR-1840", "058", ""},
		{708073, "Jangmo-o", "75", "Crimson Invasion", "MCAP", "075", ""},
		{712643, "Koraidon", "124", "Scarlet & Violet", "PR-1840", "124", ""},
		{712644, "Cyclizar", "164", "Scarlet & Violet", "PR-1840", "164", ""},
		{721846, "Lechonk", "154", "Scarlet & Violet", "PR-1840", "154", ""},
		{722695, "Pikachu", "26", "Generations", "MCAP", "026", ""},
		{722696, "Slowpoke", "32", "Generations", "MCAP", "32", ""},
		{734363, "Iono", "PAL 185", "Promos", "PR-1539", "185", ""},
		{743884, "Chi-Yu", "029", "Paradox Rift", "PR-1840", "029", ""},
		{743885, "Golisopod", "049", "Paradox Rift", "PR-1840", "049", ""},
		{743886, "Xatu", "072", "Paradox Rift", "PR-1840", "072", ""},
		{743888, "Aegislash", "134", "Paradox Rift", "PR-1840", "134", ""},
		{748482, "Professor Turo's Scenario", "PAR 171", "Promos", "PR-1539", "171", ""},
		{749045, "Arboliva", "023", "Scarlet & Violet", "PR-1840", "023", ""},
		{749046, "Tinkaton", "105", "Paldea Evolved", "MCAP", "105", ""},
		{750082, "Scolipede", "40", "Emerging Powers", "PR-1840", "040", ""},
		{752372, "Pikachu", "26", "Generations", "MCAP", "026", ""},
		{759873, "Charmander", "004", "151", "MCAP", "004", ""},
		{764517, "Nest Ball", "SVI 181", "Promos", "PR-1539", "181", ""},
		{769416, "Froslass", "117", "SV Black Star Promos", "SVP", "117", ""},
		{769418, "Tatsugiri", "118", "SV Black Star Promos", "SVP", "118", ""},
		{770505, "Explorer's Guidance", "TEF 147", "Promos", "PR-1539", "147", ""},
		{774319, "Nest Ball", "SVI 181", "Promos", "PR-1539", "181", ""},
		{780803, "Basic Grass Energy", "001", "Scarlet & Violet Energies", "SFA", "1", ""},
		{780804, "Basic Fire Energy", "002", "Scarlet & Violet Energies", "SFA", "2", ""},
		{780805, "Basic Water Energy", "003", "Scarlet & Violet Energies", "SFA", "3", ""},
		{780806, "Basic Psychic Energy", "005", "Scarlet & Violet Energies", "SFA", "5", ""},
		{780807, "Basic Fighting Energy", "006", "Scarlet & Violet Energies", "SFA", "6", ""},
		{780808, "Basic Lightning Energy", "004", "Scarlet & Violet Energies", "SFA", "4", ""},
		{780809, "Basic Darkness Energy", "007", "Scarlet & Violet Energies", "SFA", "7", ""},
		{780810, "Basic Metal Energy", "008", "Scarlet & Violet Energies", "SFA", "8", ""},
		{785700, "Tinkaton", "105", "Paldea Evolved", "BLE", "105", ""},
		{786105, "Teal Mask Ogerpon", "024", "Twilight Masquerade", "MCAP", "024", ""},
		{789015, "Archaludon", "107", "Stellar Crown", "MCAP", "107", ""},
		{800149, "Ogre's Mask", "159", "Twilight Masquerade", "MCAP", "159", ""},
		{809704, "Basic Grass Energy", "009", "Scarlet & Violet Energies", "SVE", "009", ""},
		{809705, "Basic Fire Energy", "010", "Scarlet & Violet Energies", "SVE", "010", ""},
		{809706, "Basic Water Energy", "011", "Scarlet & Violet Energies", "SVE", "011", ""},
		{809707, "Basic Lightning Energy", "012", "Scarlet & Violet Energies", "SVE", "012", ""},
		{809708, "Basic Psychic Energy", "013", "Scarlet & Violet Energies", "SVE", "013", ""},
		{809709, "Basic Fighting Energy", "014", "Scarlet & Violet Energies", "SVE", "014", ""},
		{809710, "Basic Darkness Energy", "015", "Scarlet & Violet Energies", "SVE", "015", ""},
		{809711, "Basic Metal Energy", "016", "Scarlet & Violet Energies", "SVE", "016", ""},
		{814544, "Archaludon", "107", "Stellar Crown", "MCAP", "107", ""},
		{833942, "Ethan's Typhlosion", "034", "Destined Rivals: Additionals", "MCAP", "034", ""},
		{833945, "Misty's Gyarados", "049", "Destined Rivals: Additionals", "MCAP", "049", ""},
		{833948, "Team Rocket's Tyranitar", "096", "Destined Rivals: Additionals", "MCAP", "096", ""},
		{850137, "Colress's Tenacity", "SFA 057", "Southeast Asia Promos", "MCAP", "057", ""},
		{855023, "Charizard", "3", "Legendary Collection", "PR-1840", "003", ""},
		{857388, "Lillie's Determination", "MEG 119", "Promos", "PR-1539", "119", ""},
		{858506, "Suicune", "026", "Phantasmal Flames: Additionals", "MCAP", "026", ""},
		{858712, "Pawmot", "076", "Paldea Evolved", "PR-1840", "076", ""},
		{858722, "Scizor", "141", "Obsidian Flames", "MCAP", "141", ""},
		{858723, "Roaring Moon", "109", "Temporal Forces", "MCAP", "109", ""},
		{858729, "Flareon", "013", "Prismatic Evolutions: Additionals", "MCAP", "013", ""},
		{858730, "Vaporeon", "022", "Prismatic Evolutions: Additionals", "MCAP", "022", ""},
		{862172, "Team Rocket's Tyranitar", "096", "Destined Rivals: Additionals", "MCAP", "096", ""},
		{867791, "Suicune", "026", "Phantasmal Flames: Additionals", "MCAP", "026", ""},
		{867902, "Lightning Energy", "XY", "WCD 2013", "WCD2013", "", ""},
		{868431, "Mega Signal", "MEG 121", "Southeast Asia Promos", "SEA", "121", ""},
		{868759, "Bebe's Search", "RR 89", "WCD 2010", "WCD2010", "89", ""},
		{868953, "Dialga G", "PL 7", "WCD 2009", "WCD2009", "7", ""},
		{868955, "Dialga G LV.X", "PL 122", "WCD 2009", "WCD2009", "122", ""},
		{870996, "Dawn", "PFL 087", "Promos", "PR-1539", "087", ""},
		{882857, "Metang", "49", "EX Delta Species", "PR-1423", "49", ""},
		{882863, "Exeggutor", "41", "EX Holon Phantoms", "PR-1423", "41", ""},
		{882888, "Dragonair", "28", "EX Dragon Frontiers", "PR-1423", "28", ""},
		{882905, "Porygon2", "49", "Great Encounters", "PR-1421", "49", ""},
		{882906, "Mothim", "42", "Majestic Dawn", "PR-1421", "42", ""},
		{882908, "Piloswine", "46", "Stormfront", "PR-1423", "46", ""},
		{882909, "Tropius", "52", "Rising Rivals", "PR-1423", "52", ""},
		{882911, "Raichu", "27", "Arceus", "PR-1423", "27", ""},
		{882912, "Pichu", "28", "HeartGold & SoulSilver", "PR-1423", "28", ""},
		{882913, "Blastoise", "13", "Unleashed", "PR-1453", "13", ""},
		{882914, "Leafeon", "17", "Undaunted", "PR-1453", "17", ""},
		{882915, "Electivire", "20", "Triumphant", "PR-1453", "20", ""},
		{883872, "Earthen Vessel", "", "WCD 2025", "WCD2025", "", ""},
		{885517, "Mega Greninja ex", "081", "MEP Black Star Promos", "PR-1528", "022", ""},
		{886516, "Duraludon", "028", "SWSH Black Star Promos", "MCAP", "SWSH028", ""},
		{886625, "Ho-Oh", "010", "Chaos Rising: Additionals", "MCAP", "010", ""},
		{886725, "Pikachu", "86", "SM Black Star Promos", "MCAP", "SM86", ""},
		{886903, "Piplup", "32", "Ultra Prism", "MCAP", "032", ""},
		{887470, "Detective Pikachu", "190", "SM Black Star Promos", "SMP", "SM190", ""},
		{888623, "Piplup", "32", "Ultra Prism", "MCAP", "032", ""},
		{895743, "Mewtwo", "056", "Brilliant Stars", "MCAP", "056", ""},
		{901915, "Metal Energy", "94", "EX Ruby & Sapphire", "PR-1528", "94", ""},
		{905263, "Paradise Resort", "092", "MEP Black Star Promos", "MEP", "092", ""},
		{905504, "Snorlax", "141", "Rebel Clash", "MCAP", "141", ""},
		{912747, "AZ's Tranquility", "CRI 076", "Promos", "PR-1539", "076", ""},
		{913948, "Misty's Vitality", "PBL 080", "Promos", "PR-1539", "080", ""},
		{916464, "Mega Signal", "MEG 121", "Southeast Asia Promos", "SEA", "121", ""},
		{926311, "Darkness Energy", "93", "EX Ruby & Sapphire", "PR-1539", "93", ""},
		{926319, "Metal Energy", "94", "EX Ruby & Sapphire", "PR-1539", "094", ""},
		{927184, "Pikachu", "28", "Shining Legends", "PR-1840", "028", ""},
		{882903, "Gabite", "48", "Mysterious Treasures", "PR-1421", "48", ""},
		{928739, "Greninja", "40", "BREAKpoint", "PR-1840", "040", ""},
		{929178, "Dark Marowak", "7", "EX Team Rocket Returns", "PR-1840", "007", ""},
		{450558, "Zebstrika", "82", "Lost Thunder", "PR-1539", "082", ""},
		{866035, "Great Tusk ex", "SVP 072", "Paldean Fates", "MCAP", "072", ""},
		{866037, "Iron Treads ex", "SVP 073", "Paldean Fates", "MCAP", "073", ""},
	})
}

// TestYugiohPromoLinks pins every yugiohPromoLinks entry to the Reshef of
// Destruction promo, Hidden Arsenal Duel Terminal copy or other printing its
// Cardmarket product sells. The id skips the number and other-card checks, so
// the rarity is held too. A token is named as the datastore has it.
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
		{103836, "Harpie Lady (V.2 - Common)", "008", "Metal Raiders", "MRD", "MRD-008", "Common"},
		{104846, "Null and Void", "057", "Soul of the Duelist", "SOD", "SOD-EN057", "Super Rare"},
		{109435, "Synchronized Realm", "022", "Starter Deck: Yu-Gi-Oh! 5D's", "5DS1", "5DS1-EN022", "Common"},
		{245084, "Tyhone #2 (V.3 - Common)", "017", "Spell Ruler", "SRL-EN", "SRL-EN017", "Common"},
		{244148, "Synchro Blast Wave", "Y03", "Duelist Pack Collection Tin 2010", "DPCT", "DPCT-ENY03", "Super Rare"},
		{270421, "Synchro Blast Wave", "250", "Legendary Collection 5D's: Mega Pack", "LC05", "LC5D-EN250", "Common"},
		{367405, `Token: Mecha Phantom Beast - "Megaraptor"`, "026", "OTS Tournament Pack 9", "OP09", "OP09-EN026", "Super Rare"},
		{367777, `Token: Mecha Phantom Beast - "Dracossack"`, "026", "OTS Tournament Pack 9", "OP09", "OP09-EN026", "Super Rare"},
		{367778, `Token: Mecha Phantom Beast - "Harrliard"`, "026", "OTS Tournament Pack 9", "OP09", "OP09-EN026", "Super Rare"},
		{851659, "Token: NEYMAR JR", "EFC1-TKN", "Promos", "EFC1", "EFC1-ENTKN", "Parallel Rare"},
		{241907, "Sengenjin", "2004", "World Championship Series Promos", "G351", "WCS-EN403", "Super Rare"},
		{241911, "Testament of the Arcane Lords (V.1 - Special)", "2006", "World Championship Series Promos", "G351", "WCPS-EN601", "Ultra Rare"},
		{241914, "Get Your Game On!", "2007", "World Championship Series Promos", "G351", "WCPS-EN700", "Common"},
		{241915, "Chimaera, the Master of Beasts (V.1 - Special)", "2007", "World Championship Series Promos", "G351", "WCPS-EN701", "Ultra Rare"},
		{241916, "Emperor of Lightning", "2007", "World Championship Series Promos", "G351", "WCPS-EN702", "Ultra Rare"},
	})
}
