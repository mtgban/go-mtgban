package magic

var missingPELPtags = map[string]string{
	"1":  "Schwarzwald, Germany",
	"2":  "Danish Island, Scandinavia",
	"3":  "Vesuvio, Italy",
	"4":  "Scottish Highlands, United Kingdom, U.K.",
	"5":  "Ardennes Fagnes, Belgium",
	"6":  "Brocéliande, France",
	"7":  "Venezia, Italy",
	"8":  "Pyrenees, Spain",
	"9":  "Lowlands, Netherlands",
	"10": "Lake District National Park, United Kingdom, U.K.",
	"11": "Nottingham Forest, United Kingdom, U.K.",
	"12": "White Cliffs of Dover, United Kingdom, U.K.",
	"13": "Mont Blanc, France",
	"14": "Steppe Tundra, Russia",
	"15": "Camargue, France",
}

var missingPALPtags = map[string]string{
	"1":  "Japan",
	"2":  "Hong Kong",
	"3":  "Banaue Rice Terraces, Philippines",
	"4":  "Japan",
	"5":  "New Zealand",
	"6":  "China",
	"7":  "Meoto Iwa, Japan",
	"8":  "Taiwan",
	"9":  "Uluru, Australia",
	"10": "Japan",
	"11": "Korea",
	"12": "Singapore",
	"13": "Mount Fuji, Japan",
	"14": "Great Wall of China",
	"15": "Indonesia",
}

// The keywords of the commander sets whose longest word other sets share
var commanderKeywords = map[string]string{
	"M3C": "Horizons 3",
	"MSC": "Super Heroes",
	"TRC": "Star Trek",
}

// The language a foreign-only set is sold in, of the several it was printed in
var forcedLanguages = map[string]string{
	"FBB": "Italian",
	"4BB": "Japanese",
}

// The languages a set was printed in beside its own, each loaded as a set
// under code, in the order that has a set's base loaded first
var languageSets = []struct{ base, code, tag, name string }{
	{"FBB", "FBBFR", "FR", "Foreign Black Border (French)"},
	{"FBB", "FBBDE", "DE", "Foreign Black Border (German)"},
	{"4BB", "4BBES", "ES", "Fourth Edition Foreign Black Border (Spanish)"},
	{"4BB", "4BBPT", "PT", "Fourth Edition Foreign Black Border (Portuguese)"},
	{"4BB", "4BBKO", "KO", "Fourth Edition Foreign Black Border (Korean)"},
	{"4BB", "4BBZHT", "ZHT", "Fourth Edition Foreign Black Border (Chinese Traditional)"},
	{"REN", "RENDE", "DE", "Renaissance (German)"},
	{"3ED", "FWB", "ITA", "Foreign White Border"},
	{"FWB", "FWBFR", "FR", "Foreign White Border (French)"},
	{"FWB", "FWBDE", "DE", "Foreign White Border (German)"},
}

// packedLike are the sets sold in another set's packs, card for card, to which
// mtgjson gives no boosters: those printed in several languages, and those made
// here. The language tells the products of the latter from the other set's.
var packedLike = []struct{ code, like, language string }{
	{"FBB", "3ED", ""},
	{"FWB", "3ED", ""},
	{"4BB", "4ED", ""},
	{"FBBFR", "FBB", "French"},
	{"FBBDE", "FBB", "German"},
	{"FWBFR", "FWB", "French"},
	{"FWBDE", "FWB", "German"},
	{"4BBES", "4BB", "Spanish"},
	{"4BBPT", "4BB", "Portuguese (Brazil)"},
	{"4BBKO", "4BB", "Korean"},
	{"4BBZHT", "4BB", "Chinese Traditional"},
	{"LEGITA", "LEG", "Italian"},
	{"DRKITA", "DRK", "Italian"},
	{"RENDE", "REN", "German"},
}

// List of numbers in SLD that need to be decoupled, each with its starred
// sibling where it has one
var sldJPNLangDupes = []string{
	// Special Guests Yoji Shinkawa
	"1110", "1111", "1112", "1113",
	// Special Guests Junji Ito
	"1114", "1115", "1116", "1117",
	// Miku Sakura Superstar
	"1587", "1594", "1596", "1597", "805", "808",
	// Miku Digital Sensation
	"1592", "1595", "1599", "1603", "1604", "1607", "806",
	// Miku Electric Entourage
	"1585", "1590", "1593", "1598", "1600", "807",
	// Miku Winter Diva
	"1586", "1588", "1589", "1591", "1601", "1606", "804",
	// Feather, the Redeemed and Inspiring Vantage
	"1602", "1605",
	// Final Fantasy Game Over
	"1858", "1859", "1860", "1861", "1862",
	// Final Fantasy Weapons
	"1863", "1864", "1865", "1866", "1867",
	// Final Fantasy Grimoire
	"1868", "1869", "1870", "1871", "1872",
	// Secret Lair bonus cards
	"7001", "7002", "7003",
	// Summer Superdrop 2025 promo
	"909",
}

var mtgColorNameMap = map[string]string{
	"W": "white",
	"U": "blue",
	"B": "black",
	"R": "red",
	"G": "green",
}

// Cards whose names are long enough or odd enough to break naive parsing, kept
// here so tests and callers can reach for them by name.
const (
	LongestCardEver = "Our Market Research Shows That Players Like Really Long Card Names So We Made this Card to Have the Absolute Longest Card Name Ever Elemental"
	NightmareCard   = "The Ultimate Nightmare of Wizards of the Coast® Customer Service"
)

// grnGuilds are the guilds printed in Guilds of Ravnica.
var grnGuilds = []string{"Boros", "Dimir", "Golgari", "Izzet", "Selesnya"}

// arnGuilds are the guilds printed in Ravnica Allegiance.
var arnGuilds = []string{"Azorius", "Gruul", "Orzhov", "Rakdos", "Simic"}

// scryfallCorrections are store ids Scryfall gives a printing wrongly or not
// at all, which MTGJSON copies as they are. Each is reported to Scryfall,
// and is put on the printing only while it still carries the wrong value.
var scryfallCorrections = map[string]struct{ tag, was, is string }{
	// TCGplayer products MTGJSON carries none of
	"ec1503bc-b144-4a63-8144-afa3140685db": {"tcgplayerProductId", "", "730221"}, // SLD 2734
	"37f88e40-2856-41ed-ad38-bef2ce8c46b5": {"tcgplayerProductId", "", "730222"}, // SLD 2735
	"d98867cd-da4c-423f-bfc5-5b2902b0aeaf": {"tcgplayerProductId", "", "730223"}, // SLD 2736
	"4e5db87d-b0bf-49cf-a30e-3375ea6d4cda": {"tcgplayerProductId", "", "730224"}, // SLD 2737
	"e547e0fe-b274-4609-a596-d64c9dc46c1c": {"tcgplayerProductId", "", "730225"}, // SLD 2738
	"8d239a23-9575-4202-804a-cab7c08a546d": {"tcgplayerProductId", "", "725279"}, // LMAR 5
	"fb754457-7411-4e12-98a1-a3775a854bec": {"tcgplayerProductId", "", "736111"}, // PMEI 2026-30
	"841d539f-4578-489f-b41a-55c884a7a9fe": {"tcgplayerProductId", "", "730407"}, // PW26 17
	"1750e98f-344d-4fdd-bc9f-2ef239781a24": {"tcgplayerProductId", "", "730406"}, // PW26 18
	"dceabd88-d8e0-4e19-a625-e8c5b1a2a33a": {"tcgplayerProductId", "", "730410"}, // PW26 19
	"4a2552ae-a1ef-4558-860f-7b1c0e749f9c": {"tcgplayerProductId", "", "730408"}, // PW26 20
	"f4a5276a-cd4e-4e23-9490-5a3b7e086816": {"tcgplayerProductId", "", "730409"}, // PW26 24
	"3cd456d7-a4a1-46e4-bb3f-731debba260c": {"tcgplayerProductId", "", "735423"}, // PF26 12
	"2f13f65f-7322-4716-8394-c2ab65713557": {"tcgplayerProductId", "", "735422"}, // PF26 13
	"9b699da6-abcb-4658-88ed-1eb4304aeb16": {"tcgplayerProductId", "", "548352"}, // UNK 20230753
	"1739604c-9fa5-4fea-8add-1516630a46bb": {"tcgplayerProductId", "", "640239"}, // UNK 20250638
	"f445ae68-5540-4c43-b4c4-271df1e84234": {"tcgplayerProductId", "", "735339"}, // PLST MID-32
	"27e2cc54-a570-44d1-8463-9af58cd14b15": {"tcgplayerProductId", "", "735783"}, // PLST M19-312
	"b387ece0-8db7-482e-b41b-6c1af74aa136": {"tcgplayerProductId", "", "735784"}, // PLST DMR-24
	"43c8e72a-3305-41ee-b2e3-8099d4e91edb": {"tcgplayerProductId", "", "738887"}, // PLST MKM-282
	"357bde61-3a24-486f-ab35-8fa4d04515e8": {"tcgplayerProductId", "", "738890"}, // PLST LCI-398
	"5679b9cc-5fee-49bb-8378-09e4943c42c0": {"tcgplayerProductId", "", "738891"}, // PLST LCI-396
	"21f655c7-d473-40a6-8d22-7c2c5fc9d85a": {"tcgplayerProductId", "", "738892"}, // PLST WOE-269
	"4bbce1b2-19f3-43fd-aa08-6cce9c8878a5": {"tcgplayerProductId", "", "738893"}, // PLST MKM-278
	"2c88c670-db47-48de-a1f5-c1a06b1e6ce6": {"tcgplayerProductId", "", "738894"}, // PLST LCI-394
	"7c989529-2aec-4635-b4aa-667bd22ef1f1": {"tcgplayerProductId", "", "730434"}, // PF26 19
	"cfe1bf8d-3fa3-4f51-b937-ff1e2a8551af": {"tcgplayerProductId", "", "737280"}, // PW26 25
	"136b07f3-b902-41af-8732-92c6448b6ef9": {"tcgplayerProductId", "", "730450"}, // PSPL 14
	"d99ba62f-bb47-464b-81bb-7b262339bf7b": {"tcgplayerProductId", "", "738962"}, // PMEI 2026-24
	"f11f8ba8-d516-491a-9138-4b3638b0ad62": {"tcgplayerProductId", "", "738014"}, // PMEI 2026-31
	"91a7f124-79af-45c2-a43d-7004bbda3045": {"tcgplayerProductId", "", "725290"}, // PMEI 2026-26
	"9c9285e2-628a-40e6-a765-e1a609a27146": {"tcgplayerProductId", "", "738992"}, // HHO 26
	"9538bf7c-f6d9-4fb1-bc52-baac6983ab73": {"tcgplayerProductId", "", "738994"}, // HHO 26p
	// TCGplayer products given to the wrong printing
	"b167d4d1-e3ce-4bff-be4e-e184ffb99f7f": {"tcgplayerProductId", "638134", "735782"}, // PLST M21-303
	"110dd279-0aa1-43a7-a2de-42abde34220f": {"tcgplayerProductId", "638135", "731806"}, // PLST MID-301
	"91ae4a21-e22b-4c35-958a-722389e862d8": {"tcgplayerProductId", "638176", "731812"}, // PLST MAT-67
	"e126e30c-c770-4eea-a25d-758f120b6b1a": {"tcgplayerProductId", "638178", "732639"}, // PLST ONE-287
	"5e253dbc-10b3-4f0e-9bdf-9187b19a7132": {"tcgplayerProductId", "726499", "729983"}, // PLST 2XM-40
	"c1995b46-cd88-470d-89ec-37ffb6596348": {"tcgplayerProductId", "77445", "259704"},  // PHEL 208
	"f7113ddc-cb3c-46da-a6c7-2567bd0affa9": {"tcgplayerProductId", "739114", "126471"}, // AER 14
	"7ccd6864-1404-43c2-aa59-ccc8b3529a62": {"tcgplayerProductId", "126471", "739114"}, // AER 14†
	// Cardmarket products: the Khans and Fate Reforged intro pack cards swap
	// theirs with their prerelease copies, and PSTX 245s repeats 245p's
	"6daabdc2-e8a8-41a6-a9f0-1973d9c31d39": {"mcmId", "272058", "272208"}, // PFRF 11
	"dc2d84b1-c6db-43af-ba8f-b9b90ceee1a3": {"mcmId", "272208", "272058"}, // PFRF 11s
	"6720bc67-1aa5-4b80-b497-a8cea0d0e268": {"mcmId", "272067", "272210"}, // PFRF 50
	"7229fb35-b3b6-4d26-987e-c4c915d53e30": {"mcmId", "272210", "272067"}, // PFRF 50s
	"b2597820-cbc5-4d68-9219-8cdd15d8e51e": {"mcmId", "272055", "272207"}, // PFRF 62
	"1cc7e0cc-e687-4f21-9963-47243c7792b1": {"mcmId", "272207", "272055"}, // PFRF 62s
	"dedcf285-67a4-48f6-8cb6-8ab8bf12f665": {"mcmId", "272060", "272209"}, // PFRF 99
	"23ad58c0-2c0c-4c3f-9346-3f577714039b": {"mcmId", "272209", "272060"}, // PFRF 99s
	"4705beb8-2c8b-4a15-aff1-580af3698fcf": {"mcmId", "269697", "269591"}, // PKTK 164
	"410e4550-edc1-418f-9b4a-95f6c71028f2": {"mcmId", "269591", "269697"}, // PKTK 164s
	"bd8d74ee-a0e6-4111-bb74-9059fbc4b354": {"mcmId", "269705", "269590"}, // PKTK 166
	"1a386d18-69f6-4c78-87b1-b9805b73b140": {"mcmId", "269590", "269705"}, // PKTK 166s
	"61bf8fd7-a0bd-43f2-85c0-9b4ea06edcfc": {"mcmId", "269670", "269589"}, // PKTK 179
	"c7e9d681-dfc5-4213-b384-79932eeabcc4": {"mcmId", "269589", "269670"}, // PKTK 179s
	"d219feb0-81d2-496a-8c70-0edbf75cbf27": {"mcmId", "269687", "269588"}, // PKTK 193
	"6ebba7a8-de3e-42ce-b8be-96281c2c175d": {"mcmId", "269588", "269687"}, // PKTK 193s
	"fb14f0bb-3ee7-4ff0-b9dc-1c2ab22283e0": {"mcmId", "269679", "269587"}, // PKTK 195
	"fca25454-6b18-4d37-a069-7d53f5ebdb14": {"mcmId", "269587", "269679"}, // PKTK 195s
	"b1c8b04d-00d9-4d01-ae0c-e794d07aa28e": {"mcmId", "560927", "560579"}, // PSTX 245s
}
