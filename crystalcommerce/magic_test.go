package crystalcommerce

import (
	"errors"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

func TestMagic(t *testing.T) {
	testListings(t, matcher.GameMagic, []listed{
		{"Abigale, Eloquent First-Year - Extended Art", "Lorwyn Eclipsed", "Abigale, Eloquent First-Year|ECL|368|nonfoil"},
		{"Forest (246A)", "Zendikar", "Forest|ZEN|246a|nonfoil"},
		{"Abzan Ascendancy (2014) - Foil - Prerelease Promo", "Promo: Prerelease", "Abzan Ascendancy|PKTK|160s|foil"},
		{"Butcher of the Horde Foil - Prerelease Promo", "Khans Of Tarkir", "Butcher of the Horde|PKTK|168s|foil"},
		{"Ajani, Caller of the Pride - SDCC 2013 Exclusive Promo", "Promo: Media Promos", "Ajani, Caller of the Pride|PSDC|1★|foil"},
		{"Anaba Shaman (Looking Left)", "Homelands", "Anaba Shaman|HML|67a|nonfoil"},
		{"Abrupt Decay - White Border", "Mystery Booster", "Abrupt Decay|MB2|78|nonfoil"},
		// A shelf of the schemes of two sets, some printed again in a third
		{".Choose Your Champion - Oversized", "Archenemy Schemes Oversized", "Choose Your Champion|OARC|5★|nonfoil"},
		{".Choose Your Demise - Oversized", "Archenemy Schemes Oversized", "Choose Your Demise|OE01|4★|nonfoil"},
		// Shelves named otherwise than their set
		{"Abundant Growth", "Commander: AFR", "Abundant Growth|AFC|150|nonfoil"},
		{"Battle-Rattle Shaman", "Foundations - Jumpstart", "Battle-Rattle Shaman|J25|128|nonfoil"},
		{"Bitter Downfall - Foil", "Universes Beyond: LOTR: Tales of Middle-earth", "Bitter Downfall|LTR|77|foil"},
		{"Goblin Guide - 2012 Grand Prix Promo", "Promo: Grand Prix/Magicfest", "Goblin Guide|PGPX|2012a|foil"},
		{"Explosive Vegetation", "Conspiracy 2: Take the Crown", "Explosive Vegetation|CN2|180|nonfoil"},
		{"Gideon Jura", "Promo - Signature Spellbook: Gideon", "Gideon Jura|SS2|1|nonfoil"},
		{"Expressive Iteration - Dark Frame Promo", "Promo Pack Strixhaven", "Expressive Iteration|STX|379|nonfoil"},
		// Told by their finish, artist and source
		{"Aang, Air Nomad - Foil", "Avatar: The Last Airbender: Eternal-Legal", "Aang, Air Nomad|TLE|210|foil"},
		{"Clue Token (John Avon)", "Shadows Over Innistrad", "Clue|TSOI|11|nonfoil"},
		{"Abrade (2XM) - The List", "The List Reprints", "Abrade|PLST|2XM-114|nonfoil"},
		{"Kraul Whipcracker (a) - (red whip)", "Murders at Karlov Manor", "Kraul Whipcracker|MKM|213|nonfoil"},
		{"Kraul Whipcracker (b) - (black whip) - Foil", "Murders at Karlov Manor", "Kraul Whipcracker|MKM|213†|foil"},
		{"Liliana, the Necromancer - Foil - Planeswalker Deck Exclusive", "Planeswalker Deck Exclusives", "Liliana, the Necromancer|M19|291|foil"},
		// Shelves and wordings of the shops' own
		{"Dockside Extortionist - Foil Etched", "Double Masters 2022: Alternate Frame", "Dockside Extortionist|2X2|452|etched"},
		{"Balin's Tomb - Ancient Tomb - Foil - Borderless", "The Lord of the Rings: Tales of Middle-earth", "Ancient Tomb|LTC|357|foil"},
		{"Cabal Ritual - Future Frame", "Mystery Booster / The List", "Cabal Ritual|MB2|177|nonfoil"},
		{"(090) Demonic Tutor - Japanese Alternate Art", "Strixhaven: Mystical Archives", "Demonic Tutor|STA|90|nonfoil"},
		// The two prints of an old card, as TCGplayer counts them
		{"Abbey Matron [Version 2]", "Homelands", "Abbey Matron|HML|2b|nonfoil"},
		{"Cloud Pirates (2)", "Portal 1", "Cloud Pirates|POR|46d|nonfoil"},
		{"Abbey Matron", "Homelands", ""},
		{"Emblem - Tamiyo, the Moon Sage", "Avacyn Restored", "Tamiyo, the Moon Sage Emblem|TAVR|8|nonfoil"},
		// Lands numbered in the shops' own ways
		{"Island - APAC Set 2 (Blue Pack)", "Promo: APAC Lands", "Island|PALP|7|nonfoil"},
		{"Forest - Broceliande ES2", "Promo: Euro Land", "Forest|PELP|6|nonfoil"},
		{"Swamp (314) - (Tall Grass)", "Mirage", "Swamp|MIR|342|nonfoil"},
		{"Plains (334)", "Tempest", "Plains|TMP|334|nonfoil"},
		{"Mountain (211)", "Portal", ""},
		{"Forest - Foil (Judge Promo)", "Promos - Judge", "Forest|P23|10|foil"},
		{"Forest - Full Art - Foil DCI Judge Promo", "Promos - Judge", "Forest|J14|5★|foil"},
		{"Thought Vessel - Future Frame", "Mystery Booster Commander Edition", "Thought Vessel|MBC|78|nonfoil"},
		{"Brainstorm - Borderless", "Teenage Mutant Ninja Turtles Eternal-Legal", "Brainstorm|PZA|4|nonfoil"},
		// Told by the year, and by what a pack could hold
		{"Blast Zone (2019) - Foil - Prerelease Promo", "Promo: Prerelease", "Blast Zone|PWAR|244s|foil"},
		{"Blast Zone (2022) - Foil - Prerelease Promo", "Promo: Prerelease", "Blast Zone|PBRO|258s|foil"},
		{"Temple of Malady (2020) - Foil - Prerelease Promo", "Promo: Prerelease", "Temple of Malady|PM21|253s|foil"},
		{"Treasure Map // Treasure Cove (2023) - Foil - Prerelease Promo", "Promo: Prerelease", ""},
		{"Trap Essence Foil (2014) - Foil - Prerelease Promo", "Promo: Prerelease", "Trap Essence|PKTK|209s|foil"},
		{"Deathcap Glade - Promo Pack", "Promo Pack: Secrets of Strixhaven", "Deathcap Glade|PSOS|253p|nonfoil"},
		{"Steam Vents - Promo Pack", "Promo Pack: Throne of Eldraine", "Steam Vents|PGRN|257p|nonfoil"},
		{"Emblem - Jace", "Shadows Over Innistrad", "Jace, Unraveler of Secrets Emblem|TSOI|17|nonfoil"},
		{"Spider // Emblem - Lolth, Spider Queen Double-sided Token - Foil", "Adventures in the Forgotten Realms", ""},
		{"Oakenform - Welcome Deck Exclusive", "Promo: Unique & Misc.", "Oakenform|M20|341|nonfoil"},
		// Promos filed under the ordinary card's set
		{"Chandra, Pyromaster - SDCC 2013 Exclusive Promo", "Magic 2014", "Chandra, Pyromaster|PSDC|132★|foil"},
		{"Enlightened Tutor - Arena 2000 - Foil", "Classic Sixth Edition", "Enlightened Tutor|PAL00|6|foil"},
		{"Render Silent - Foil - Buy-a-Box Promo", "Dragon's Maze", "Render Silent|PDGM|96★|foil"},
		{"Liliana, the Last Hope - SDCC 2016 Exclusive Promo", "Eldritch Moon", "Liliana, the Last Hope|PS16|93|foil"},
		{"Garruk the Slayer - Oversized - Prerelease Promo", "M15 Prerelease Challenge", "Garruk the Slayer|PPC1|1|nonfoil"},
		{"Cast Down - Foil FNM 2018", "Dominaria", "Cast Down|PDOM|81|foil"},
		{"Nexus of Fate - Foil - Buy-a-Box Promo", "Core Set 2019", "Nexus of Fate|M19|306|foil"},
		{"Karn, Silver Golem - Arena 1999", "Urza's Saga", "Karn, Silver Golem|PAL99|8|foil"},
		// A foil of what the datastore has in nonfoil alone
		{"Fireball - Foil - Arena 1996", "Darksteel", ""},
		// Of a sister set, which the shelf's own does not have
		{"Abrade", "Secrets of Strixhaven", ""},
		// Two arts of one number, and a promo of three sets
		{"Agent of Stromgald", "Alliances", ""},
		{"Giant Growth - Foil JSS Promo", "Promo: Junior Series", ""},
		{"Sokka, Bold Boomeranger - Extended Art - Media Promo", "Promo: Media Promos", ""},
		{"Island - Tempest B - Randy Buehler - 1998", "World Championship - Gold Border", ""},
	})
}

func TestMagicFrames(t *testing.T) {
	testListings(t, matcher.GameMagic, []listed{
		{"Coram, the Undertaker", "Commander: Modern Horizons 3", "Coram, the Undertaker|M3C|7|nonfoil"},
		{"Coram, the Undertaker - Foil", "Commander: Modern Horizons 3", "Coram, the Undertaker|M3C|7|foil"},
		{"Coram, the Undertaker - Foil Etched", "Commander: Modern Horizons 3", "Coram, the Undertaker|M3C|19|etched"},
		{"Nashi, Searcher in the Dark", "Duskmourn: House of Horror", "Nashi, Searcher in the Dark|DSK|223|nonfoil"},
		{"Nashi, Searcher in the Dark - Showcase", "Duskmourn: House of Horror", "Nashi, Searcher in the Dark|DSK|361|nonfoil"},
		{"Bloomvine Regent // Claim Territory - Borderless", "Tarkir: Dragonstorm", "Bloomvine Regent|TDM|381|nonfoil"},
		{"Scavenging Ooze", "Core Set 2021", "Scavenging Ooze|M21|204|nonfoil"},
		{"Lair of the Hydra - Dungeon Module", "Adventures in the Forgotten Realms", "Lair of the Hydra|AFR|356|nonfoil"},
		{"Samwise the Stouthearted - Foil - Bundle Promo", "Promo: Bundle", "Samwise the Stouthearted|LTR|449|foil"},
		{"Chandra's Regulator - Core Set 2020 Bundle Promo", "Promo: Bundle", "Chandra's Regulator|PM20|131|foil"},
		// Not the bonus card, a foil of its own
		{"Wilhelt, the Rotcleaver - Rainbow Foil", "Secret Lair Drop Series", "Wilhelt, the Rotcleaver|SLD|2285★|foil"},
		{"Kiora, Behemoth Beckoner - Rainbow Foil", "Secret Lair Drop Series", "Kiora, Behemoth Beckoner|SLD|1700★|foil"},
		{"Lava Dart - Rainbow Foil", "Secret Lair Drop Series", "Lava Dart|SLD|2037★|foil"},
		{"Lava Dart - Raised Foil", "Secret Lair Drop Series", "Lava Dart|SLD|2042|foil"},
		{"Wilhelt, the Rotcleaver - Retro Frame Foil", "Secret Lair Drop Series", "Wilhelt, the Rotcleaver|SLD|862|foil"},
		// Several rainbow foils, told apart by number alone
		{"Mulldrifter (1887) - Rainbow Foil", "Secret Lair Drop Series", "Mulldrifter|SLD|1887|foil"},
		{"Mulldrifter (168) - Rainbow Foil", "Secret Lair Drop Series", "Mulldrifter|SLD|168★|foil"},
		{"Mulldrifter - Rainbow Foil", "Secret Lair Drop Series", ""},
		{"Resculpt - Rainbow Foil", "Secret Lair Drop Series", ""},
		{"Mirage Mirror - Rainbow Foil", "Secret Lair Drop Series", ""},
		{"Scion of Draco - Rainbow Foil", "Secret Lair Drop Series", ""},
		{"Consecrated Sphinx (7023) - Rainbow Foil", "Secret Lair Drop Series", "Consecrated Sphinx|SLD|7023|foil"},
		{"Consecrated Sphinx (2028) - Rainbow Foil", "Secret Lair Drop Series", "Consecrated Sphinx|SLD|2028★|foil"},
		{"Consecrated Sphinx - Rainbow Foil", "Secret Lair Drop Series", ""},
		// One rainbow foil, beside foils that cannot be
		{"Pack Rat - Rainbow Foil", "Secret Lair Drop Series", "Pack Rat|SLD|1307|foil"},
		{"Fact or Fiction - Rainbow Foil", "Secret Lair Drop Series", "Fact or Fiction|SLD|1995★|foil"},
		{"Go-Shintai of Life's Origin - Rainbow Foil", "Secret Lair Drop Series", "Go-Shintai of Life's Origin|SLD|1825|foil"},
		// One rainbow foil, beside a foil MTGJSON does not name
		{"Reconnaissance - Rainbow Foil", "Secret Lair Drop Series", "Reconnaissance|SLD|1575★|foil"},
		{"Winds of Abandon - Rainbow Foil", "Secret Lair Drop Series", "Winds of Abandon|SLD|1817★|foil"},
		// Not the textured foil
		{"Tyvar, the Pummeler - Showcase", "Duskmourn: House of Horror", "Tyvar, the Pummeler|DSK|353|nonfoil"},
		{"Tyvar, the Pummeler - Foil - Showcase", "Duskmourn: House of Horror", "Tyvar, the Pummeler|DSK|353|foil"},
		{"Valgavoth, Terror Eater - Textured Foil - Showcase", "Duskmourn: House of Horror", "Valgavoth, Terror Eater|DSK|407|foil"},
		// A set of nothing but showcase cards goes without saying
		{"Archive Trap", "Outlaws of Thunder Junction: Breaking News", "Archive Trap|OTP|7|nonfoil"},
		{"Coram, the Undertaker (19) - Foil Etched", "Commander: Modern Horizons 3", "Coram, the Undertaker|M3C|19|etched"},
		// A frame or finish the datastore does not have there
		{"Coram, the Undertaker (7) - Foil Etched", "Commander: Modern Horizons 3", ""},
		{"Abundant Growth - Foil Etched", "Commander: AFR", ""},
		{"Canyon Jerboa - Showcase - The List", "The List Reprints", "Canyon Jerboa|PLST|ZNR-290|nonfoil"},
		{"Bartizan Bats - Showcase - The List", "The List Reprints", ""},
		// Neither the borderless showcase nor the surge foil, listed as such
		{"Betor, Kin to All - Showcase", "Tarkir: Dragonstorm", "Betor, Kin to All|TDM|308|nonfoil"},
		{"Betor, Kin to All - Borderless", "Tarkir: Dragonstorm", "Betor, Kin to All|TDM|353|nonfoil"},
		{"Smaug, Wicked Worm - Foil - Borderless", "The Hobbit", "Smaug, Wicked Worm|HOB|245|foil"},
		{"Smaug, Wicked Worm - Surge Foil - Borderless", "The Hobbit", "Smaug, Wicked Worm|HOB|281|foil"},
		// Two showcase frames
		{"Pantlaza, Sun-Favored - Showcase", "Commander: The Lost Caverns of Ixalan", ""},
	})
}

// TestSettleEtched keeps the etched printing of those the matcher returns.
func TestSettleEtched(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	const edition = "Commander: Modern Horizons 3"
	var cardIDs []string
	for _, name := range []string{"Coram, the Undertaker", "Coram, the Undertaker - Foil", "Coram, the Undertaker - Foil Etched"} {
		cardID, err := match(b, readListing(b.Game, product{name: name, category: edition}))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		cardIDs = append(cardIDs, cardID)
	}
	l := readListing(b.Game, product{name: "Coram, the Undertaker - Foil Etched", category: edition})
	held := settle(b, l, "Modern Horizons 3 Commander", cardIDs)
	if len(held) != 1 || !held[0].Etched {
		t.Errorf("got %v, want the etched printing", held)
	}
}

func TestUnsupported(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, p := range []product{
		{name: "AGS 10 Lightning Bolt", category: "Beta"},
		{name: "Black Lotus - Unlimited - BGS 9 - #9895", category: "Unlimited"},
		{name: "Lightning Bolt - (Crimped) - #9735", category: "Beta"},
		{name: "Lightning Bolt - Foil - Misprint", category: "Magic 2011"},
		{name: "FlashFires - Beta - Signed Artist Proof - #9845", category: "Artist Proof"},
	} {
		_, err := match(b, readListing(b.Game, p))
		if !errors.Is(err, matcher.ErrUnsupported) {
			t.Errorf("%s: got %v, want it unsupported", p.name, err)
		}
	}
}

func TestStores(t *testing.T) {
	keys, shorthands := map[string]bool{}, map[string]bool{}
	for _, s := range stores {
		if keys[s.key] || shorthands[s.shorthand] {
			t.Errorf("%s: its key or shorthand is taken", s.name)
		}
		keys[s.key], shorthands[s.shorthand] = true, true
		if s.name == "" || s.url == "" || s.currency == "" || len(s.games)+len(s.sealed) == 0 {
			t.Errorf("%s: incomplete row", s.key)
		}
		for game, category := range s.games {
			if category == 0 || !slices.Contains(mtgban.Registered(game), s.key) {
				t.Errorf("%s: %s has no category or no scraper", s.key, game)
			}
		}
		for _, game := range s.buys {
			if s.games[game] == 0 {
				t.Errorf("%s: buys %s without a category", s.key, game)
			}
		}
		for game, categories := range s.sealed {
			if len(categories) == 0 || !slices.Contains(mtgban.Registered(game), s.key+"_sealed") {
				t.Errorf("%s: %s has no sealed category or no scraper", s.key, game)
			}
		}
	}
}
