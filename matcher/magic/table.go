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
// and is put on the printing only while it still carries the wrong value. A
// row with an empty id takes the wrong one off.
var scryfallCorrections = map[string][]struct{ tag, was, is string }{
	// TCGplayer products MTGJSON carries none of
	"ec1503bc-b144-4a63-8144-afa3140685db": {{"tcgplayerProductId", "", "730221"}}, // SLD 2734
	"37f88e40-2856-41ed-ad38-bef2ce8c46b5": {{"tcgplayerProductId", "", "730222"}}, // SLD 2735
	"d98867cd-da4c-423f-bfc5-5b2902b0aeaf": {{"tcgplayerProductId", "", "730223"}}, // SLD 2736
	"4e5db87d-b0bf-49cf-a30e-3375ea6d4cda": {{"tcgplayerProductId", "", "730224"}}, // SLD 2737
	"e547e0fe-b274-4609-a596-d64c9dc46c1c": {{"tcgplayerProductId", "", "730225"}}, // SLD 2738
	"8d239a23-9575-4202-804a-cab7c08a546d": {{"tcgplayerProductId", "", "725279"}}, // LMAR 5
	"fb754457-7411-4e12-98a1-a3775a854bec": {{"tcgplayerProductId", "", "736111"}}, // PMEI 2026-30
	"841d539f-4578-489f-b41a-55c884a7a9fe": {{"tcgplayerProductId", "", "730407"}}, // PW26 17
	"1750e98f-344d-4fdd-bc9f-2ef239781a24": {{"tcgplayerProductId", "", "730406"}}, // PW26 18
	"dceabd88-d8e0-4e19-a625-e8c5b1a2a33a": {{"tcgplayerProductId", "", "730410"}}, // PW26 19
	"4a2552ae-a1ef-4558-860f-7b1c0e749f9c": {{"tcgplayerProductId", "", "730408"}}, // PW26 20
	"875585f8-059e-4fd4-8aa0-3eae59a83804": {{"tcgplayerProductId", "", "279246"}}, // PTSNC 1
	"91830125-81a8-4061-93f0-6be0956ea671": {{"tcgplayerProductId", "", "279247"}}, // PTSNC 2
	"c08ce7f7-7d88-46d7-883d-43253b889ee0": {{"tcgplayerProductId", "", "279248"}}, // PTSNC 3
	"9bf983b7-eadd-466e-b1d9-19315ab39f4f": {{"tcgplayerProductId", "", "279249"}}, // PTSNC 4
	"f6ae7895-ff1d-48b2-8f99-f919199e1223": {{"tcgplayerProductId", "", "279250"}}, // PTSNC 5
	"e4dc0938-3692-4cc2-9190-dc644f6c89a8": {{"tcgplayerProductId", "", "279251"}}, // PTSNC 6
	"2709c1bc-c5bd-42b8-9157-cb6e798d99be": {{"tcgplayerProductId", "", "477481"}}, // PTDMU 2
	"4568fc06-bd4f-40d3-9daf-c97ea2e33427": {{"tcgplayerProductId", "", "477484"}}, // PTDMU 3
	"6be0bdfb-27a7-4f94-ad04-66c4ed934d52": {{"tcgplayerProductId", "", "477489"}}, // PTBRO 2
	"2a76c642-d1b4-404a-82d6-47dfec8cacd3": {{"tcgplayerProductId", "", "477490"}}, // PTBRO 3
	"f4a5276a-cd4e-4e23-9490-5a3b7e086816": {{"tcgplayerProductId", "", "730409"}}, // PW26 24
	"3cd456d7-a4a1-46e4-bb3f-731debba260c": {{"tcgplayerProductId", "", "735423"}}, // PF26 12
	"2f13f65f-7322-4716-8394-c2ab65713557": {{"tcgplayerProductId", "", "735422"}}, // PF26 13
	"9b699da6-abcb-4658-88ed-1eb4304aeb16": {{"tcgplayerProductId", "", "548352"}}, // UNK 20230753
	"1739604c-9fa5-4fea-8add-1516630a46bb": {{"tcgplayerProductId", "", "640239"}}, // UNK 20250638
	"f445ae68-5540-4c43-b4c4-271df1e84234": {{"tcgplayerProductId", "", "735339"}}, // PLST MID-32
	"27e2cc54-a570-44d1-8463-9af58cd14b15": {{"tcgplayerProductId", "", "735783"}}, // PLST M19-312
	"b387ece0-8db7-482e-b41b-6c1af74aa136": {{"tcgplayerProductId", "", "735784"}}, // PLST DMR-24
	"43c8e72a-3305-41ee-b2e3-8099d4e91edb": {{"tcgplayerProductId", "", "738887"}}, // PLST MKM-282
	"357bde61-3a24-486f-ab35-8fa4d04515e8": {{"tcgplayerProductId", "", "738890"}}, // PLST LCI-398
	"5679b9cc-5fee-49bb-8378-09e4943c42c0": {{"tcgplayerProductId", "", "738891"}}, // PLST LCI-396
	"21f655c7-d473-40a6-8d22-7c2c5fc9d85a": {{"tcgplayerProductId", "", "738892"}}, // PLST WOE-269
	"4bbce1b2-19f3-43fd-aa08-6cce9c8878a5": {{"tcgplayerProductId", "", "738893"}}, // PLST MKM-278
	"2c88c670-db47-48de-a1f5-c1a06b1e6ce6": {{"tcgplayerProductId", "", "738894"}}, // PLST LCI-394
	"7c989529-2aec-4635-b4aa-667bd22ef1f1": {{"tcgplayerProductId", "", "730434"}}, // PF26 19
	"cfe1bf8d-3fa3-4f51-b937-ff1e2a8551af": {{"tcgplayerProductId", "", "737280"}}, // PW26 25
	"136b07f3-b902-41af-8732-92c6448b6ef9": {{"tcgplayerProductId", "", "730450"}}, // PSPL 14
	"d99ba62f-bb47-464b-81bb-7b262339bf7b": {{"tcgplayerProductId", "", "738962"}}, // PMEI 2026-24
	"f11f8ba8-d516-491a-9138-4b3638b0ad62": {{"tcgplayerProductId", "", "738014"}}, // PMEI 2026-31
	"91a7f124-79af-45c2-a43d-7004bbda3045": {{"tcgplayerProductId", "", "725290"}}, // PMEI 2026-26
	"2fd034aa-35b3-4122-bd7d-f7a466b5c3fd": {{"tcgplayerProductId", "", "739925"}}, // PMEI 2026-25
	"0ee28cd1-b50d-4de5-8d07-0e22cd9b011b": {{"tcgplayerProductId", "", "686470"}}, // OUNK 20240603
	"72d646af-0572-49fb-bb40-2390f40ed709": {{"tcgplayerProductId", "", "686471"}}, // OUNK 20250201
	"864746af-2a6c-49d8-953d-6e2dfa9e2c2a": {{"tcgplayerProductId", "", "686479"}}, // OUNK 20240610
	"61aa1c16-3491-4549-983d-448aecaebb8a": {{"tcgplayerProductId", "", "686482"}}, // OUNK 20250207
	"6a88e7e7-a6f9-4ef2-b817-710546d3e8be": {{"tcgplayerProductId", "", "686486"}}, // OUNK 20250210
	"9c9285e2-628a-40e6-a765-e1a609a27146": {{"tcgplayerProductId", "", "738992"}}, // HHO 26
	"9538bf7c-f6d9-4fb1-bc52-baac6983ab73": {{"tcgplayerProductId", "", "738994"}}, // HHO 26p
	// TCGplayer products given to the wrong printing
	"b167d4d1-e3ce-4bff-be4e-e184ffb99f7f": {{"tcgplayerProductId", "638134", "735782"}}, // PLST M21-303
	"110dd279-0aa1-43a7-a2de-42abde34220f": {{"tcgplayerProductId", "638135", "731806"}}, // PLST MID-301
	"91ae4a21-e22b-4c35-958a-722389e862d8": {{"tcgplayerProductId", "638176", "731812"}}, // PLST MAT-67
	"e126e30c-c770-4eea-a25d-758f120b6b1a": {{"tcgplayerProductId", "638178", "732639"}}, // PLST ONE-287
	"74f9c35d-1c6b-4cbe-a7e3-af7f56776496": {{"tcgplayerProductId", "638174", ""}},       // PLST NEO-341, the id of NEO-100
	"5e253dbc-10b3-4f0e-9bdf-9187b19a7132": {{"tcgplayerProductId", "726499", "729983"}}, // PLST 2XM-40
	"c1995b46-cd88-470d-89ec-37ffb6596348": {{"tcgplayerProductId", "77445", "259704"}},  // PHEL 208
	"b97e7318-f916-4556-9f89-dda7914359c1": {{"tcgplayerProductId", "2372", ""}},         // 5ED 267†, the id of 267
	"f398f676-f079-44b9-a6c4-5a9d5dd6bbdc": {{"tcgplayerProductId", "165008", "165007"}}, // WC01 ab335
	"1b82c807-dbda-42b3-a1a1-0c4ef72f1683": {{"tcgplayerProductId", "165012", "165008"}}, // WC01 ab335a
	"39180d5d-9e76-4ea3-a906-aeb28974e7a6": {{"tcgplayerProductId", "165007", "165012"}}, // WC01 ab335b
	"2472bfbc-ab29-455d-8ce4-7faa2cd33abc": {{"tcgplayerProductId", "165091", "165090"}}, // WC01 jt343
	"5d3b9039-ffd0-4265-9854-9c722c88a40f": {{"tcgplayerProductId", "165090", "165091"}}, // WC01 jt343a
	"913e6724-4860-4795-a079-f8141e25f225": {{"tcgplayerProductId", "165080", "165078"}}, // WC01 jt347
	"eeacc55d-d548-498a-8bc6-ac1ddcade841": {{"tcgplayerProductId", "165078", "165080"}}, // WC01 jt347a
	// Cardmarket sells these misprints apart from the card they carry the id of
	"0c59579a-326b-4f82-ac33-1f4912db367b": {{"mcmId", "5851", "254760"}}, // 4ED 107†
	"320906ee-791a-41c0-9b28-9a287cdb3340": {{"mcmId", "5852", "254761"}}, // 4ED 134†
	"72bf17a8-d30d-4ac4-b052-7226de1b9679": {{"mcmId", "8069", "878087"}}, // MIR 120†
	"d2bea2ea-04d3-4835-843a-ebbed0ef5831": {{"mcmId", "8138", "267759"}}, // MIR 87†
	// Cardmarket products: the intro pack cards from Khans to Eldritch Moon,
	// but for Origins and Battle for Zendikar, swap theirs with their
	// prerelease copies, PSTX 245s repeats 245p's, and four promo pack cards
	// repeat their prerelease's
	"6daabdc2-e8a8-41a6-a9f0-1973d9c31d39": {{"mcmId", "272058", "272208"}}, // PFRF 11
	"dc2d84b1-c6db-43af-ba8f-b9b90ceee1a3": {{"mcmId", "272208", "272058"}}, // PFRF 11s
	"6720bc67-1aa5-4b80-b497-a8cea0d0e268": {{"mcmId", "272067", "272210"}}, // PFRF 50
	"7229fb35-b3b6-4d26-987e-c4c915d53e30": {{"mcmId", "272210", "272067"}}, // PFRF 50s
	"b2597820-cbc5-4d68-9219-8cdd15d8e51e": {{"mcmId", "272055", "272207"}}, // PFRF 62
	"1cc7e0cc-e687-4f21-9963-47243c7792b1": {{"mcmId", "272207", "272055"}}, // PFRF 62s
	"dedcf285-67a4-48f6-8cb6-8ab8bf12f665": {{"mcmId", "272060", "272209"}}, // PFRF 99
	"23ad58c0-2c0c-4c3f-9346-3f577714039b": {{"mcmId", "272209", "272060"}}, // PFRF 99s
	"4705beb8-2c8b-4a15-aff1-580af3698fcf": {{"mcmId", "269697", "269591"}}, // PKTK 164
	"410e4550-edc1-418f-9b4a-95f6c71028f2": {{"mcmId", "269591", "269697"}}, // PKTK 164s
	"bd8d74ee-a0e6-4111-bb74-9059fbc4b354": {{"mcmId", "269705", "269590"}}, // PKTK 166
	"1a386d18-69f6-4c78-87b1-b9805b73b140": {{"mcmId", "269590", "269705"}}, // PKTK 166s
	"61bf8fd7-a0bd-43f2-85c0-9b4ea06edcfc": {{"mcmId", "269670", "269589"}}, // PKTK 179
	"c7e9d681-dfc5-4213-b384-79932eeabcc4": {{"mcmId", "269589", "269670"}}, // PKTK 179s
	"d219feb0-81d2-496a-8c70-0edbf75cbf27": {{"mcmId", "269687", "269588"}}, // PKTK 193
	"6ebba7a8-de3e-42ce-b8be-96281c2c175d": {{"mcmId", "269588", "269687"}}, // PKTK 193s
	"fb14f0bb-3ee7-4ff0-b9dc-1c2ab22283e0": {{"mcmId", "269679", "269587"}}, // PKTK 195
	"fca25454-6b18-4d37-a069-7d53f5ebdb14": {{"mcmId", "269587", "269679"}}, // PKTK 195s
	"ff954f7c-3778-4650-9d4f-48beb6e4fda0": {{"mcmId", "282034", "282107"}}, // PDTK 212
	"74e11c5b-198a-4ce9-84c2-c1cda4ad2f3a": {{"mcmId", "282107", "282034"}}, // PDTK 212s
	"4ed1c3c9-9471-423d-aff8-051cb2587b7b": {{"mcmId", "282015", "282108"}}, // PDTK 214
	"769c1e97-e9d9-4542-b09d-6cb8640604c4": {{"mcmId", "282108", "282015"}}, // PDTK 214s
	"07b311ec-fa6b-462c-a969-780726fb3d23": {{"mcmId", "282008", "282105"}}, // PDTK 223
	"66caece7-c04b-46c2-b49a-386e742ccb50": {{"mcmId", "282105", "282008"}}, // PDTK 223s
	"3292fa0f-04dd-4491-82c6-9ca8a5a5e144": {{"mcmId", "282024", "282106"}}, // PDTK 226
	"2435ef2c-7c3d-4d79-a1e1-bb120a6f1b7a": {{"mcmId", "282106", "282024"}}, // PDTK 226s
	"7e921c01-3cd7-4ff1-a676-043ec4c2bdfd": {{"mcmId", "282029", "282109"}}, // PDTK 228
	"890cc1ad-703d-461c-8ae3-b0c1a293f912": {{"mcmId", "282109", "282029"}}, // PDTK 228s
	"f2131bd2-bb39-4ecd-8a4a-630ea8e53ef5": {{"mcmId", "287592", "287191"}}, // POGW 29
	"e0d3c979-b069-4d1e-9d3a-30fba4d1859e": {{"mcmId", "287191", "287592"}}, // POGW 29s
	"a8872040-841b-4b68-b509-f7f5a7dc3909": {{"mcmId", "287595", "287186"}}, // POGW 43
	"4aa38f17-5f2e-4501-8ce1-b562ab6d8ff7": {{"mcmId", "287186", "287595"}}, // POGW 43s
	"1cfad05d-7c2e-477b-afc5-287bbc3057b4": {{"mcmId", "287601", "287187"}}, // POGW 68
	"37d3e2c2-c4bd-4c13-a9f8-be692815c7bb": {{"mcmId", "287187", "287601"}}, // POGW 68s
	"b98355ba-255d-4254-9c45-5e8db1edd332": {{"mcmId", "287609", "287192"}}, // POGW 119
	"7ad27352-fdce-437e-950e-ecff1bdf0141": {{"mcmId", "287192", "287609"}}, // POGW 119s
	"14545360-7b6c-4a61-9b23-1c6fc71b2b0f": {{"mcmId", "287611", "287193"}}, // POGW 132
	"bd97288d-31c3-43db-9e1d-70b59c42f2e4": {{"mcmId", "287193", "287611"}}, // POGW 132s
	"9be960b2-8151-4ca0-8d85-c1150044475a": {{"mcmId", "289360", "288887"}}, // PSOI 15
	"1a5c6454-67fa-4afb-885e-5cdd595c57ab": {{"mcmId", "288887", "289360"}}, // PSOI 15s
	"f058a7a6-9414-4bcd-b10c-bd4308885761": {{"mcmId", "289364", "288888"}}, // PSOI 75
	"d63deb19-33b5-4d45-b9a1-ba2e5b52d715": {{"mcmId", "288888", "289364"}}, // PSOI 75s
	"cf2a360c-f78d-4d98-8799-d8ce016a92a7": {{"mcmId", "289357", "288890"}}, // PSOI 122
	"7ff00ccd-481e-4bca-8860-6661c1882b1d": {{"mcmId", "288890", "289357"}}, // PSOI 122s
	"59e57d40-0af1-48bb-826c-b07103d3df6f": {{"mcmId", "289359", "288891"}}, // PSOI 157
	"21605e20-f002-4afa-b742-fe3664e09310": {{"mcmId", "288891", "289359"}}, // PSOI 157s
	"77efeaed-f598-43a0-979d-1b92b895b18f": {{"mcmId", "289338", "288889"}}, // PSOI 230
	"1ade9278-d932-40e7-8a83-a9982beb47b8": {{"mcmId", "288889", "289338"}}, // PSOI 230s
	"7515fb94-0e9b-4b0d-b3f2-6b48c023cdfc": {{"mcmId", "291257", "290940"}}, // PEMN 39
	"cbe2aaa5-1b87-4ede-a85d-ae85e88c61f5": {{"mcmId", "290940", "291257"}}, // PEMN 39s
	"9ca274dd-e8fa-4221-8d56-fe9b01eda132": {{"mcmId", "291242", "290942"}}, // PEMN 72
	"ed006552-8e6c-4fc2-ba83-ec91ca466fba": {{"mcmId", "290942", "291242"}}, // PEMN 72s
	"8f436bf2-13d0-4544-86f5-86b653058445": {{"mcmId", "291255", "290944"}}, // PEMN 98
	"8afda671-86bd-4cb0-b68a-987c0a0cd7b0": {{"mcmId", "290944", "291255"}}, // PEMN 98s
	"616b8429-dde5-4d66-8703-3389b03e387e": {{"mcmId", "291256", "290943"}}, // PEMN 117
	"bc7f2b5d-7dff-4d83-9c08-bd32f36cab03": {{"mcmId", "290943", "291256"}}, // PEMN 117s
	"a6b1c3de-bba4-4f73-830d-fa71cecf767f": {{"mcmId", "291259", "290941"}}, // PEMN 176
	"085e9225-1ae4-4113-8659-7eb22ddae47b": {{"mcmId", "290941", "291259"}}, // PEMN 176s
	"b1c8b04d-00d9-4d01-ae0c-e794d07aa28e": {{"mcmId", "560927", "560579"}}, // PSTX 245s
	"dfc5c8bf-3914-46f7-95cf-748d6b5ac2cf": {{"mcmId", "836996", "836997"}}, // PEOE 24p
	"fd41f497-5afd-4917-9b6b-d0b58b2c6673": {{"mcmId", "765412", "765413"}}, // POTJ 133p
	"75dc8fc4-a99e-40e3-a587-632c3b5a9b2c": {{"mcmId", "730699", "730700"}}, // PWOE 146p
	"085022c1-9b7f-4a4f-aeab-e65412a638e4": {{"mcmId", "730735", "730736"}}, // PWOE 206p
	"eac4bcea-7012-4e26-8aef-4b57a1c804f2": {{"mcmId", "792883", "792882"}}, // PLST M20-193
	"62a3fc08-6d95-43da-8479-4289018c2d58": {{"mcmId", "901974", "724726"}}, // PLST GPT-19
	"a00881c4-5bef-47b1-ad00-eb7422bd2225": {{"mcmId", "918180", "673905"}}, // PLST JUD-72
	"8bc13fc2-e254-4db5-ad4d-f92711a1a6ca": {{"mcmId", "866276", "865801"}}, // ECL 244
	"f7c518b6-0d0d-4f44-9fa0-4e82697de55a": {{"mcmId", "866275", "866276"}}, // PECL 244p
	"ebd30c7a-7a8c-4176-b1e7-91f4c4a55140": {{"mcmId", "567757", "566871"}}, // H1R 21
	"2afc63e4-10be-415b-9512-f6c1a477af8f": {{"mcmId", "567767", "566792"}}, // H1R 31
	"df5ed779-b400-489f-a419-4208de15efad": {{"mcmId", "760228", "708378"}}, // SLD 681
	"970dcf24-6f33-4264-974c-65f0123bc1bd": {{"mcmId", "678513", "678514"}}, // P30H 2
	"f76d1d4f-4911-46cd-8adb-af4b5eba48bb": {{"mcmId", "678517", "678518"}}, // P30H 4
	"a07f9f4b-fdac-42c7-b3e7-1852578a35c1": {{"mcmId", "678520", "678519"}}, // P30H 5
	"9f0221f8-dddb-492a-8bef-a5c1db8cf459": {{"mcmId", "572557", "574634"}}, // PAFR 88a
	"d1d4558e-099a-440c-8c2c-1c4fa6a522b8": {{"mcmId", "572471", "572557"}}, // PAFR 88p
	"025fb0e7-913d-441f-a9d9-77d569f5a16a": {{"mcmId", "574634", "572471"}}, // PAFR 88s
	// Given an Art Series card's product
	"94352ffb-d716-484d-b018-4e1c033ef2f3": {{"mcmId", "789421", "788429"}}, // DSK 230
	"f0c32b23-0586-4ac2-9304-d90b4636e7ae": {{"mcmId", "789419", "788128"}}, // DSK 337
	"4fda5116-4124-4103-a329-2b397c0d62e4": {{"mcmId", "798328", "789328"}}, // PDSK 3s
	// Given the product of a card in Cardmarket's Promos expansion
	"eb9a95ba-4c64-4547-b497-d06f3b9a397f": {{"mcmId", "691578", "685718"}}, // 30A 277
	"ea3fee06-e337-4301-86f1-ec9b1a25bffc": {{"mcmId", "691579", "682430"}}, // 30A 83
	// Rinascimento's Urza lands, each given the products of another art
	"f0b8934e-9ff0-4c3e-987e-9c4fb1445b77": {{"tcgplayerProductId", "182427", "182425"}, {"mcmId", "19399", "19401"}}, // RIN 175, clawed sphere
	"d2de2721-7f82-4cef-bca7-ac04dbb3779c": {{"tcgplayerProductId", "182425", "182426"}, {"mcmId", "19401", "19398"}}, // RIN 176, tower
	"5c07c384-8ce9-4be0-a739-699a294fcf47": {{"tcgplayerProductId", "182428", "182427"}, {"mcmId", "19400", "19399"}}, // RIN 177, mouth
	"e17d4495-efce-40e3-aa94-27d45b4ce636": {{"tcgplayerProductId", "182426", "182428"}, {"mcmId", "19398", "19400"}}, // RIN 178, pulley
	"00fe59e8-d1ab-4f74-a7f4-a8feca3705ee": {{"tcgplayerProductId", "182431", "182429"}, {"mcmId", "19404", "19403"}}, // RIN 179, columns
	"3c933622-1db9-48ce-9d76-fa1bca42d615": {{"tcgplayerProductId", "182429", "182430"}, {"mcmId", "19403", "19402"}}, // RIN 180, sphere
	"e3d0ec69-69ba-4185-b268-5f6890ada0d6": {{"tcgplayerProductId", "182430", "182431"}, {"mcmId", "19402", "19404"}}, // RIN 181, rock in pot
	"a0240c3c-7219-4d5d-ac85-c369e4b180eb": {{"tcgplayerProductId", "182436", "182433"}, {"mcmId", "19406", "19409"}}, // RIN 183, shore
	"f6ecf34e-7642-43d4-855b-36e125e4c69e": {{"tcgplayerProductId", "182435", "182434"}, {"mcmId", "19408", "19407"}}, // RIN 184, mountains
	"139f0169-80b1-4c9b-9e0f-370cedd0022c": {{"tcgplayerProductId", "182434", "182435"}, {"mcmId", "19407", "19408"}}, // RIN 185, plains
	"dc2c039e-fbf9-4e45-874d-b0ab0d923e52": {{"tcgplayerProductId", "182433", "182436"}, {"mcmId", "19409", "19406"}}, // RIN 186, forest
}
