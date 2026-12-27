package enndal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/mtgban/go-mtgban/internal/gametest"
	"github.com/mtgban/go-mtgban/internal/storefront"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

func buylistVariant(sku string, price float64) storefront.Variant {
	v := storefront.Variant{SKU: sku, AvailableForSale: true}
	v.Price.Amount = price
	return v
}

// TestAddBuylist runs the buylist's products through the path Load takes:
// an English copy lands on the number its code names, and a Japanese copy of a
// set printed in English alone is not bought.
func TestAddBuylist(t *testing.T) {
	en := NewScraper(gametest.Backend(t, matcher.GameMagic))
	body, err := os.ReadFile("testdata/products.json")
	if err != nil {
		t.Fatal(err)
	}
	var products []storefront.Product
	err = json.Unmarshal(body, &products)
	if err != nil {
		t.Fatal(err)
	}
	for _, product := range products {
		for _, variant := range product.Variants.Nodes {
			en.addBuylist(product, variant, 1)
		}
	}

	want := map[string]struct {
		number string
		price  float64
	}{
		"50837349794077": {"4", 250},
		"50837350187293": {"52", 20},
	}
	var got int
	for cardID, entries := range en.buylist {
		co, err := en.backend.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			got++
			w, found := want[entry.OriginalID]
			if !found {
				t.Errorf("%s bought as %s %s", entry.OriginalID, co.SetCode, co.Number)
				continue
			}
			if co.SetCode != "ECL" || co.Number != w.number || entry.Conditions != mtgban.NM || entry.BuyPrice != w.price {
				t.Errorf("%s bought as %s %s %s at %v, want ECL %s NM at %v", entry.OriginalID, co.SetCode, co.Number, entry.Conditions, entry.BuyPrice, w.number, w.price)
			}
		}
	}
	if got != len(want) {
		t.Errorf("bought %d copies, want %d", got, len(want))
	}

	// A nonfoil the store lists under its foil's SKU is read by its plain title.
	en = NewScraper(gametest.Backend(t, matcher.GameMagic))
	const sku = "Promo-PEWK-2024a-EN-NM-foil"
	const plain = "(Promo-PEWK)Tendrils of Agony/苦悶の触手【英語】"
	en.foilTitles = map[string]bool{sku + plain: true}
	en.foilSKUs = map[string]bool{"Promo-PEWK-2024a-EN-NM": true}
	en.addBuylist(storefront.Product{Handle: "foil", Title: "【Foil】" + plain}, buylistVariant(sku, 600000), 1)
	en.addBuylist(storefront.Product{Handle: "plain", Title: plain}, buylistVariant(sku, 120000), 1)
	finishes := map[string]float64{}
	for cardID, entries := range en.buylist {
		co, err := en.backend.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			finishes[fmt.Sprintf("%s %s foil=%v", co.SetCode, co.Number, co.Foil)] = entry.BuyPrice
		}
	}
	wantFinishes := map[string]float64{"PEWK 2025a foil=true": 600000, "PEWK 2025a foil=false": 120000}
	if !maps.Equal(finishes, wantFinishes) {
		t.Errorf("bought %v, want %v", finishes, wantFinishes)
	}

	// A draft or set booster's foil is bought only where the plain SKU is not.
	en = NewScraper(gametest.Backend(t, matcher.GameMagic))
	tutor := storefront.Product{Handle: "booster", Title: "【Foil】【日本画】(STA-MB)Demonic Tutor/悪魔の教示者 ※ドラフト・セットブースター版【日本語】"}
	booster := buylistVariant("STA-MB-090-draft_set_booster-JP-NM-foil", 100000)
	en.boughtSKUs = map[string]bool{"STA-MB-090-JP-NM-foil": true}
	en.addBuylist(tutor, booster, 1)
	if len(en.buylist) != 0 {
		t.Error("a booster's foil was bought beside the plain SKU")
	}
	en.boughtSKUs = nil
	en.addBuylist(tutor, booster, 1)
	if len(en.buylist) != 1 {
		t.Error("a booster's foil was not bought where the plain SKU is not")
	}
}

// TestBuylistCard pins how a buylist SKU's finish and set qualifiers pick a
// printing, or refuse one.
func TestBuylistCard(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tc := range []struct {
		sku, name   string
		set, number string
		finish      string
	}{
		{"MSC-UW-0130-EN-NM-normal", "(MSC-UW)Dispatch/急送【英語】", "MSC", "130", matcher.FinishNonfoil},
		{"MSC-UW-0130-EN-NM-surgefoil", "(MSC-UW)Dispatch/急送【英語】", "MSC", "130★", matcher.FinishFoil},
		{"TMC-UA-0059-EN-NM-surgefoil", "(TMC-UA)Sol Ring/太陽の指輪【英語】", "TMC", "59★", matcher.FinishFoil},
		{"SOS-MU-0306-EN-NM-double_rainbow_foil", "(SOS-MU)Emeritus of Ideation/観念の名誉教授 + Ancestral Recall/Ancestral Recall【英語】", "SOS", "306", matcher.FinishFoil},
		{"FRA-MB-0402-EN-NM-doublerainbowfoil", "(FRA-MB)Bloodline Recollector/血統の回顧者 + Ancestral Craving/祖先の渇望【英語】", "FRA", "402", matcher.FinishFoil},
		{"PZA-MA-0017-EN-NM-normal", "【ソース・マテリアル】(PZA-MA)『ドナテロの六尺棒』Shadowspear/影槍【No.0017】【英語】", "PZA", "17", matcher.FinishNonfoil},
		// One uuid sold nonfoil and etched.
		{"STA-UB-0035-EN-NM-etched", "(STA-UB)Village Rites/村の儀式【英語】", "STA", "35", matcher.FinishEtched},
		{"STA-UB-0035-EN-NM-normal", "(STA-UB)Village Rites/村の儀式【英語】", "STA", "35", matcher.FinishNonfoil},
		// The code's set, where the title names its parent.
		{"BRR-RA-064-EN-NM-normal", "【レトロフレーム・設計図】(BRO-RA)Adaptive Automaton/順応する自動機械【英語】", "BRR", "64", matcher.FinishNonfoil},
		// A copy in a child set of the code's own, and the black-bordered one by its code.
		{"LEG-RW-008-IT-NM-normal", "(LEG-RW)Divine Intervention【イタリア語】", "LEGITA", "8", matcher.FinishNonfoil},
		{"4ED-RW-034-JP-NM-fbb", "(4ED-RW-FBB)Land Tax/土地税【日本語】", "4BB", "34", matcher.FinishNonfoil},
		{"FIC-UW-0253-EN-NM-surgefoil", "【Surge Foil】(FIC-UW)Secret Rendezvous/秘密のランデブー【ティファ、No.0253】【英語】", "FIC", "253★", matcher.FinishFoil},
		{"Promo-PF25-0001-EN-NM-foil", "【Foil】(Promo-Command_Fest)Swords to Plowshares/剣を鍬に【英語】", "PF25", "12", matcher.FinishFoil},
		{"Promo-PAFR-MG-197-EN-NM-foil", "(Promo-PAFR-MG)Old Gnawbone/年老いた骨齧り【Ampersand Foil】【英語】", "PAFR", "197a", matcher.FinishFoil},
		{"MB1-MW-0016-EN-NM-normal", "(MB1-MW)Angelic Destiny/天使の運命【英語】", "PLST", "M12-3", matcher.FinishNonfoil},
		// A title group headed by a table key is read whole, so its set is UGIN.
		{"FRF_UGIN-MC-001-EN-NM-normal", "(FRF_UGIN-MC)Ugin, the Spirit Dragon/精霊龍、ウギン【英語】", "UGIN", "1", matcher.FinishNonfoil},
		// A promo whose year, series, code or art names its set.
		{"02145-2-Promo-Judge-1-0050-EN-NM-foil", "(Promo-Judge)Demonic Tutor/悪魔の教示者 (2008年度版)【英語】", "G08", "3", matcher.FinishFoil},
		{"Promo-FNM-1-193-EN-NM-foil", "【Foil】(Promo-FNM)Goblin Warchief/ゴブリンの戦長 (2016)【英語】", "F16", "5", matcher.FinishFoil},
		{"Promo-APACLand-1-8-EN-NM-normal", "(Promo-APAC2)Swamp/沼 (Illus. Ron Spears)【お墓】【英語】", "PALP", "10", matcher.FinishNonfoil},
		{"Promo-P02-003-EN-NM-normal", "(Promo-PLAYER_REWARDS)Elephant Token/象トークン (Illus. Arnie Swekel)【英語】", "PR2", "5", matcher.FinishNonfoil},
		{"Promo-Prerelease-WAR-002-alternate_art-JP-NM-foil", "【絵違い】(Promo-Prerelease)Liliana, Dreadhorde General/戦慄衆の将軍、リリアナ【日本語】", "PWAR", "97s★", matcher.FinishFoil},
		// A number the store made its own, in either border.
		{"CHR-CL-115-EN-NM-normal", "(CHR-CL)Urza's Mine/ウルザの鉱山 (口)【英語】", "CHR", "114a", matcher.FinishNonfoil},
		{"CHR-CL-115-JP-NM-fbb", "(CHR-CL-FBB)Urza's Mine/ウルザの鉱山 (口)【日本語】", "BCHR", "114a", matcher.FinishNonfoil},
		{"PFIN-RU-0001-1-JP-NM-normal", "(Promo-FIN-RU)『魔女の予見』Force of Negation/否定の力【日本語】", "RFIN", "J1", matcher.FinishNonfoil},
		{"BRO-RA-238a-EN-NM-foil", "【Foil】(BRO-RA)The Mightstone and Weakstone/マイトストーンとウィークストーン【英語】", "BRO", "238", matcher.FinishFoil},
		// The title's number, where the code is another card's.
		{"SLD-RM-1510-EN-NM-foil", "【Foil】(SLD-RU)Counterspell/対抗呪文【No.7010】【英語】", "SLD", "7010", matcher.FinishFoil},
		{"SLD-RU-478-EN-NM-normal", "(SLD-RU)Unstable Harmonics【No.478】【英語】Rhystic Study/リスティックの研究", "SLD", "478", matcher.FinishNonfoil},
		{"SLD-RL-208-EN-NM-normal", "(SLD-RL)Dracula's Tomb Phyrexian Tower/ファイレクシアの塔【No.208】【英語】", "SLD", "208", matcher.FinishNonfoil},
		{"BLC-MM-0102-EN-NM-foil", "【Foil】【レイズド・フォイル仕様】(BLC-MM)(BLC-MM)Hazel of the Rootbloom/根花のヘイゼル【No.0102】【英語】", "BLC", "102", matcher.FinishFoil},
		// A title naming another card than the one at its number.
		{"SLD-RR-1615-EN-NM-normal", "(SLD-RR)Goblin Warchief/ゴブリンの戦長【No.1615】【英語】", "SLD", "1615", matcher.FinishNonfoil},
		// A play promo under the set's code, a Japanese one under its event's,
		// and a copy without the date stamp.
		{"TRK-playpromo-RR-0005-EN-NM-normal", "(TRK-Promo-RR)Encounter the Unknown/未知との遭遇【No.0005】【英語】", "PF26", "18", matcher.FinishNonfoil},
		{"Promo-PWFM-2023Autumn-001-JP-NM-foil", "【Foil】(Promo-PWFM)Liliana of the Veil/ヴェールのリリアナ【日本語】", "PWCS", "2023-3", matcher.FinishFoil},
		{"Promo-HHO-RA-013n-EN-NM-foil", "【Foil】(Promo-HHO)Stocking Tiger (2013年)【スタンプ無し】【英語】", "HHO", "13†", matcher.FinishFoil},
		// A code copied from another promo lands by the title's card.
		{"Promo-Nationals-2018-1-EN-NM-foil", "【Foil】(Promo-event)The Eternal Wanderer/永遠の放浪者（日本語）", "PW26", "4", matcher.FinishFoil},
		{"Promo-Nationals-2018-1-EN-NM-foil", "【Foil】(Promo-Nationals)Flooded Strand/溢れかえる岸辺【英語】", "PNAT", "2018", matcher.FinishFoil},
		// Made in foil alone, and the store lists no foil beside it.
		{"C17-MM-036-EN-NM-normal", "(C17-MM)Edgar Markov/エドガー・マルコフ【英語】", "C17", "36", matcher.FinishFoil},
	} {
		theCard, err := buylistCard(b, tc.name, tc.sku, false)
		if err != nil {
			t.Errorf("%s: %v", tc.sku, err)
			continue
		}
		cardID, err := b.Match(theCard)
		if err != nil {
			t.Errorf("%s: %v", tc.sku, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		finish := matcher.FinishNonfoil
		if co.Etched {
			finish = matcher.FinishEtched
		} else if co.Foil {
			finish = matcher.FinishFoil
		}
		if co.SetCode != tc.set || co.Number != tc.number || finish != tc.finish {
			t.Errorf("%s landed on %s %s %s, want %s %s %s", tc.sku, co.SetCode, co.Number, finish, tc.set, tc.number, tc.finish)
		}
	}

	for _, tc := range []struct{ sku, name string }{
		// The catalog has no foil at MSC 430.
		{"MSC-RA-0430-EN-NM-foil", "(MSC-RA)Currency Converter/通貨変換機【英語】"},
		// A play promo number that recoded does not list is not the set's own card 148.
		{"TRK-playpromo-RR-0099-EN-NM-normal", "(TRK-Promo-RR)Encounter the Unknown/未知との遭遇【英語】"},
		// FIC 253 is made as a surge foil alone, so a plain foil was never made.
		{"FIC-UW-0253-EN-NM-foil", "【Foil】(FIC-UW)Secret Rendezvous/秘密のランデブー【ティファ、No.0253】【英語】"},
		// The white-bordered Japanese 4th Edition is not in the datastore.
		{"4ED-RW-034-JP-NM-normal", "(4ED-RW)Land Tax/土地税【日本語】"},
		// A number with a letter, or an etched copy, the set does not hold is
		// not its plain printing (LTR 158, STA 35).
		{"LTR-RG-158b-EN-NM-normal", "(LTR-RG)Delighted Halfling/陽気なハーフリング【英語】"},
		{"STA-RB-0999-EN-NM-etched", "(STA-RB)Village Rites/村の儀式【英語】"},
	} {
		theCard, err := buylistCard(b, tc.name, tc.sku, false)
		if err == nil {
			cardID, _ := b.Match(theCard)
			co, _ := b.GetUUID(cardID)
			t.Errorf("%s bought as %s", tc.sku, co)
		}
	}

	// SLD 1208 is made in nonfoil alone, a foil of it was never made.
	_, err := buylistCard(b, "【Foil】(SLD-MG)Esika, God of the Tree/樹の神、エシカ【No.1208】【英語】", "SLD-MG-1208-EN-NM-foil", true)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a foil SLD 1208 gave %v, want ErrUnsupported", err)
	}

	// SLD 1891 is made in foil alone, and the store lists that foil too.
	_, err = buylistCard(b, "(SLD-MM)Animar, Soul of Elements/精霊の魂、アニマー【No.1891】【英語】", "SLD-MM-1891-EN-NM-normal", true)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a nonfoil SLD 1891 gave %v, want ErrUnsupported", err)
	}

	// The same holds where the number is the store's own.
	_, err = buylistCard(b, "(Promo-Arena)Forest/森 (2002, Betaイラスト)【英語】", "Promo-ArenaLand-2002-5-EN-NM-normal", true)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a nonfoil Beta Forest beside its foil gave %v, want ErrUnsupported", err)
	}

	// A language tag after a flavor name is the card's: the English SLD 7004 is not it.
	theCard, err := buylistCard(b, "【FOIL】(SLD-MW)Solitude/孤独【7004】【日本語】ヨウジンボウ", "SLD-MU-808-EN-NM-foil", true)
	if err == nil {
		_, err = b.Match(theCard)
	}
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a Japanese SLD 7004 gave %v, want ErrUnsupported", err)
	}

	// A Japanese copy of a set printed in English alone is dropped quietly.
	_, err = buylistCard(b, "(ECL-MW)Ajani, Outland Chaperone/辺境地の御目付役、アジャニ【日本語】", "ECL-MW-0004-JP-NM-normal", true)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a Japanese ECL copy gave %v, want ErrUnsupported", err)
	}

	// A boxed set of steel tokens is no card.
	_, err = buylistCard(b, "(Promo-FIN)マジック大戦祭　ステンレストークン3種セット(箱付き)", "PFIN-RU-0001-1-JP-NM-normal", true)
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a set of steel tokens gave %v, want ErrUnsupported", err)
	}
}

// TestBuylistSkipsMT checks an MT price is not bought, since it is above what
// an NM copy fetches, nor a copy the buylist is not taking.
func TestBuylistSkipsMT(t *testing.T) {
	en := NewScraper(gametest.Backend(t, matcher.GameMagic))
	product := storefront.Product{Handle: "ecl-mw-0004-en-mt-normal", Title: "(ECL-MW)Ajani, Outland Chaperone/辺境地の御目付役、アジャニ【英語】"}
	variant := buylistVariant("ECL-MW-0004-EN-MT-normal", 300)
	en.addBuylist(product, variant, 1)
	if len(en.buylist) != 0 {
		t.Error("an MT copy was bought")
	}
	variant.SKU = "ECL-MW-0004-EN-NM-normal"
	variant.AvailableForSale = false
	en.addBuylist(product, variant, 1)
	if len(en.buylist) != 0 {
		t.Error("a copy the buylist is not taking was bought")
	}
	variant.AvailableForSale = true
	en.addBuylist(product, variant, 1)
	if len(en.buylist) != 1 {
		t.Error("the same copy at NM was not bought")
	}
}

// TestStoreCard pins store rows, taken from a crawl, to the printing each
// is sold as.
func TestStoreCard(t *testing.T) {
	b := gametest.Backend(t, matcher.GameMagic)
	for _, tc := range []struct {
		code, title, label string
		set, number        string
		finish             string
	}{
		// The store's regular-art "b" is the catalog's "a".
		{"BFZ-CL-260b-JP-NM-normal", "(BFZ-CL)Swamp/沼【No.260, Regular Art】", "English NM", "BFZ", "260a", matcher.FinishNonfoil},
		// The title says etched where the code says foil.
		{"CMR-MM-516-JP-NM-foil", "【エッチング仕様】(CMR-MM)Brago, King Eternal/永遠王、ブレイゴ", "English NM", "CMR", "516", matcher.FinishEtched},
		// One uuid sold nonfoil and etched.
		{"STA-UB-035-EN-NM-etched", "(STA-UB)Village Rites/村の儀式", "English NM", "STA", "35", matcher.FinishEtched},
		{"STA-UB-035-EN-NM-normal", "(STA-UB)Village Rites/村の儀式", "English NM", "STA", "35", matcher.FinishNonfoil},
		{"MH2-RG-410-EN-NM-etched", "(MH2-RG)Chatterfang, Squirrel General/リス将軍、チャターファング", "English NM", "MH2", "410", matcher.FinishEtched},
		{"UMA-Box_Topper-MC-002-EN-NM-foil", "(UMA-Box_Topper-MC)Karn Liberated/解放された者、カーン", "English NM", "PUMA", "U2", matcher.FinishFoil},
		// Sold under its flavor name.
		{"IKO-Godzilla_Series-370-JP-NM-normal", "(IKO-Godzilla)King Caesar, Ancient Guardian/古代の守護神、キングシーサー", "English NM", "IKO", "370", matcher.FinishNonfoil},
		{"ONE-MU-057-JP-NM-normal", "(ONE-MU)Jace, the Perfected Mind/完成化した精神、ジェイス", "プロモパック版(English) NM", "PONE", "57p", matcher.FinishNonfoil},
		{"KLD-RA-235-JP-NM-foil", "【Foil】(KLD-RA)Smuggler's Copter/密輸人の回転翼機", "プレリリース版(English) NM", "PKLD", "235s", matcher.FinishFoil},
		{"CMB1-C-001-EN-NM-normal", "(CMB1-C)Ral's Vanguard", "English NM (2021)", "CMB2", "1", matcher.FinishNonfoil},
		{"SLD-TG-1613-EN-NM-normal", "(SLD-TG)Wolf Token/狼トークン【No.1613】", "English NM", "SLD", "1613", matcher.FinishNonfoil},
		{"Promo-FNM-1-029-EN-NM-foil", "(Promo-FNM)Mogg Fanatic/モグの狂信者", "English NM", "F02", "11", matcher.FinishFoil},
		// A promo code naming a catalog set is that set's number.
		{"promo-SLP-0020-EN-NM-foil", "【Foil】(Promo-SLP)Swords to Plowshares/剣を鍬に【No.0020】", "English NM", "SLP", "20", matcher.FinishFoil},
		{"promo-SLP-0020-EN-NM-normal", "(Promo-SLP)Swords to Plowshares/剣を鍬に【No.0020】", "English NM", "SLP", "20", matcher.FinishNonfoil},
		{"Promo-PR23-002-EN-NM-foil", "【Foil】(Promo-PR23)Snapcaster Mage/瞬唱の魔道士【No.002】", "English NM", "PR23", "2", matcher.FinishFoil},
		// A set numbered by year counts its promos the store's own way.
		{"Promo-PPRO-0001-EN-NM-normal", "(Promo-Pro_Tour)Cloud, Midgar Mercenary/ミッドガルの傭兵、クラウド", "English NM", "PPRO", "2025-1", matcher.FinishNonfoil},
		{"Promo-PPRO-0001-EN-NM-foil", "【Foil】(Promo-Pro_Tour)Cloud, Midgar Mercenary/ミッドガルの傭兵、クラウド", "English NM", "PPRO", "2025-1", matcher.FinishFoil},
		{"Promo-PJSC-0001-JP-NM-foil", "【Foil】(Promo-PJSC)Tishana's Tidebinder/ティシャーナの潮縛り 【No.0001】", "Japanese NM", "PJSC", "2025-1", matcher.FinishFoil},
		{"Promo-PWCS-2019Autumn-2019-001-JP-NM-foil", "【Foil】(Promo-PWCS)Vraska, Golgari Queen/ゴルガリの女王、ヴラスカ", "Japanese NM", "PWCS", "2019-3", matcher.FinishFoil},
		// A black-bordered copy goes to the set for its language.
		{"4ED-RW-004-JP-NM-fbb", "(4ED-RW-FBB)Animate Wall/動く壁", "Japanese NM", "4BB", "4", matcher.FinishNonfoil},
		{"3ED-RL-283-DE-NM-fbb", "(3ED-RL)Bayou【黒枠欧州言語】", "German NM", "FBBDE", "283", matcher.FinishNonfoil},
		{"LTC-RW-0549-EN-NM-surgefoil", "【Surge Foil・ボーダーレス】(LTC-RW)Rammas Echor, Ancient Shield【No.0549】", "English NM", "LTC", "549", matcher.FinishFoil},
		// The title names the surge foil, and a store's nonfoil row of a foil-only printing is that foil.
		{"LTC-ML-395-JP-NM-normal", "【王国と遺物・サージFOIL】(LTC-ML)『緑竜館』Homeward Path/家路", "English NM", "LTC", "395", matcher.FinishFoil},
		{"V09-MA-007-EN-NM-normal", "(V09-MA)Lotus Petal/水蓮の花びら", "English NM", "V09", "7", matcher.FinishFoil},
		{"Promo-PF25-0001-JP-NM-foil", "【Foil】(Promo-Command_Fest)Swords to Plowshares/剣を鍬に", "English NM", "PF25", "12", matcher.FinishFoil},
		{"MB1-MW-0016-JP-NM-normal", "(MB1-MW)Angelic Destiny/天使の運命", "English NM", "PLST", "M12-3", matcher.FinishNonfoil},
		// A List index the store recodes lands on PLST's own number.
		{"PLIST-CU-0065-EN-NM-normal", "(PLIST-CU)Man-o'-War/大クラゲ", "English NM", "PLST", "VIS-37", matcher.FinishNonfoil},
		// A Mystery Booster card of several List printings takes the booster's own.
		{"MB1-MR-0991-JP-NM-normal", "(MB1-MR)Kiki-Jiki, Mirror Breaker/鏡割りのキキジキ", "English NM", "PLST", "MM2-121", matcher.FinishNonfoil},
		// The code names the set the title's tag does not.
		{"ALA-MM-250-JP-NM-normal", "【黄金時代】(SNC-MM)Rafiq of the Many/数多のラフィーク", "English NM", "ALA", "250", matcher.FinishNonfoil},
		// A promo whose code stands for a foil-only printing.
		{"Promo-ArenaLand-2002-5-EN-NM-normal", "(Promo-Arena)Forest/森 (2002, Betaイラスト)", "English NM", "PAL01", "11", matcher.FinishFoil},
		{"Summer_Magic-CL-297-EN-NM-normal", "(Summer_Magic-CL)Island/島 (C)", "English NM", "SUM", "297", matcher.FinishNonfoil},
		// The store numbers its basic lands in another order than the catalog.
		{"POR-CL-197-JP-NM-normal", "(POR-CL)Plains/平地 (B)", "English NM", "POR", "198", matcher.FinishNonfoil},
		{"4ED-CL-366-JP-NM-fbb", "(4ED-CL-FBB)Plains/平地 (C)", "Japanese NM", "4BB", "365", matcher.FinishNonfoil},
		// Commander's Arsenal shares the Anthology's code, and is all foil.
		{"CMA-RR-001-EN-NM-foil", "(CMA-RR)Chaos Warp/混沌のねじれ", "English NM", "CM1", "1", matcher.FinishFoil},
		// ZEN's regular-art "b" is the catalog's "a", and 30A runs one number short.
		{"ZEN-CL-230b-JP-NM-normal", "(ZEN-CL)Plains/平地【No.230, Regular Art】", "English NM", "ZEN", "230a", matcher.FinishNonfoil},
		{"A30-CG-502-EN-NM-normal", "【旧枠】(30A-CG)Llanowar Elves/ラノワールのエルフ", "English NM", "30A", "503", matcher.FinishNonfoil},
		// A title giving two groups, and one the title says is not foil.
		{"MID-UR-390-JP-NM-foil", "【Foil】(MID-promo)(MID-UR)Play with Fire/火遊び", "English NM", "MID", "390", matcher.FinishFoil},
		{"Promo-GP-1-015-EN-NM-foil", "(Promo-MagicFest)Lightning Bolt/稲妻【Non-Foil】", "English NM", "PF19", "1", matcher.FinishNonfoil},
		// A booster's origin is the plain code's printing, a serialized foil its "z".
		{"STA-MB-090-draft_set_booster-JP-NM-foil", "【Foil】【日本画】(STA-MB)Demonic Tutor/悪魔の教示者 ※ドラフト・セットブースター版", "Japanese NM", "STA", "90", matcher.FinishFoil},
		{"BRR-RA-115-JP-NM-foil-serial", "【ダブルレインボウ・Foil】【Serial Number】【レトロフレーム・設計図】(BRO-RA)Semblance Anvil/類似の金床", "English NM", "BRR", "115z", matcher.FinishFoil},
		{"HML-CR-065b-EN-NM-normal", "(HML-CR)Anaba Bodyguard/アナーバのボディガード (B)", "English NM", "HML", "66b", matcher.FinishNonfoil},
		{"Promo-TheEternalWanderer-0001-JP-NM-foil", "【Foil】(Promo-event)The Eternal Wanderer/永遠の放浪者", "Japanese NM", "PW26", "4", matcher.FinishFoil},
		// A recode keyed by finish.
		{"CN2-MM-075-JP-NM-foil", "【Foil】(CN2-MM)Kaya, Ghost Assassin/幽霊暗殺者、ケイヤ", "English NM", "CN2", "222", matcher.FinishFoil},
	} {
		l := storeListing{Code: tc.code, Title: tc.title}
		theCard, err := storeCard(b, l, tc.label)
		if err != nil {
			t.Errorf("%s %s: %v", tc.code, tc.label, err)
			continue
		}
		cardID, err := b.Match(theCard)
		if err != nil {
			t.Errorf("%s %s: %v", tc.code, tc.label, err)
			continue
		}
		co, err := b.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		finish := matcher.FinishNonfoil
		if co.Etched {
			finish = matcher.FinishEtched
		} else if co.Foil {
			finish = matcher.FinishFoil
		}
		if co.SetCode != tc.set || co.Number != tc.number || finish != tc.finish {
			t.Errorf("%s %s landed on %s %s %s, want %s %s %s", tc.code, tc.label, co.SetCode, co.Number, finish, tc.set, tc.number, tc.finish)
		}
	}

	// A bare List index names no printing of a card the List holds several times.
	list := storeListing{Code: "PLIST-CU-9999-EN-NM-normal", Title: "(PLIST-CU)Man-o'-War/大クラゲ"}
	_, listErr := storeCard(b, list, "English NM")
	if !errors.Is(listErr, matcher.ErrUnsupported) {
		t.Errorf("a bare List index gave %v, want ErrUnsupported", listErr)
	}

	// A Japanese copy of a printing made in English alone is not sold.
	l := storeListing{Code: "TRK-MW-0007-JP-normal", Title: "(TRK-MW)Captain Jean-Luc Picard/ジャン=リュック・ピカード艦長"}
	_, err := storeCard(b, l, "Japanese NM")
	if !errors.Is(err, matcher.ErrUnsupported) {
		t.Errorf("a Japanese TRK copy gave %v, want ErrUnsupported", err)
	}

	// A promo code naming a set is refused where the printing lacks its
	// finish: SLP 2 is foil alone.
	l = storeListing{Code: "Promo-SLP-0002-EN-NM-normal", Title: "(Promo-SLP)Ragavan, Nimble Pilferer/敏捷なこそ泥、ラガバン 【No.0002】"}
	theCard, err := storeCard(b, l, "English NM")
	if err == nil {
		t.Errorf("a nonfoil SLP 2 gave %+v, want an error", *theCard)
	}
}

// TestAddListing runs the fixture's listings through the path Load takes: the
// Library of Alexandria's PR copy sells as HP, and a row with no price or no
// stock is not sold.
func TestAddListing(t *testing.T) {
	en := NewScraper(gametest.Backend(t, matcher.GameMagic))
	body, err := os.ReadFile("testdata/product_list.html")
	if err != nil {
		t.Fatal(err)
	}
	listings, _, err := parseStorePage(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for _, listing := range listings {
		en.addListing(listing, 1)
	}
	var got []string
	for cardID, entries := range en.inventory {
		co, err := en.backend.GetUUID(cardID)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			got = append(got, fmt.Sprintf("%s %s %s %v %d", co.SetCode, co.Number, entry.Conditions, entry.Price, entry.Quantity))
		}
	}
	want := []string{"ARN 76 HP 199999 1"}
	if !slices.Equal(got, want) {
		t.Errorf("sold %q, want %q", got, want)
	}

	// A Simplified Chinese copy keeps its language through Match.
	en = NewScraper(gametest.Backend(t, matcher.GameMagic))
	en.addListing(storeListing{ID: "1", Title: "【中国語簡体字】(POR-CL)Plains/平地【No.196】", Code: "POR-CL-196s-CS-NM-normal", Rows: []storeRow{{Label: "Chinese Simplified NM", Price: 3999, Stock: 1}}}, 1)
	if len(en.inventory) != 1 {
		t.Errorf("sold %d Chinese Portal Plains, want 1", len(en.inventory))
	}

	// So does a Portuguese one.
	en.addListing(storeListing{ID: "2", Title: "(4ED-RW-FBB)Animate Wall/動く壁【ポルトガル語】", Code: "4ED-RW-004-PT-NM-fbb", Rows: []storeRow{{Label: "Portuguese NM", Price: 100, Stock: 1}}}, 1)
	if len(en.inventory) != 2 {
		t.Errorf("sold %d cards with the Portuguese Animate Wall, want 2", len(en.inventory))
	}
}
