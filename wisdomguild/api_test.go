package wisdomguild

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/mtgban/go-mtgban/mtgban"
)

func readPage(t *testing.T, path string) *Page {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	page, err := parsePage(f)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestParsePage(t *testing.T) {
	page := readPage(t, "testdata/sheoldred.html")
	if page.Name != "Sheoldred, the Apocalypse" || page.LastPage != 4 || len(page.Rows) != 8 {
		t.Fatalf("read %q, %d rows over %d pages", page.Name, len(page.Rows), page.LastPage)
	}
	want := Row{Shop: "カードショップ抜忍", Price: 7500, Language: "JPN", Stock: 2, Grade: "NM", Special: true}
	if page.Rows[0] != want {
		t.Errorf("first row read as %+v", page.Rows[0])
	}

	page = readPage(t, "testdata/bolt_alpha_beta.html")
	if page.LastPage != 1 || len(page.Rows) != 18 {
		t.Fatalf("read %d rows over %d pages", len(page.Rows), page.LastPage)
	}
	idx := slices.IndexFunc(page.Rows, func(row Row) bool { return row.Price == 35000 })
	if idx < 0 || page.Rows[idx].Set != "LEB" || page.Rows[idx].Grade != "" {
		t.Errorf("ungraded row read as %+v", page.Rows)
	}

	page = readPage(t, "testdata/fire_ice.html")
	if page.Name != "Fire+Ice" {
		t.Errorf("split card titled %q", page.Name)
	}

	for title, want := range map[string]string{
		"Mox Sapphire": "Mox Sapphire",
		"召喚：バハムート/Summon: Bahamut":                     "Summon: Bahamut",
		"シーモア：終異体/Seymour Flux":                        "Seymour Flux",
		"Vault 101：誕生日パーティー/Vault 101: Birthday Party": "Vault 101: Birthday Party",
	} {
		page, err := parsePage(strings.NewReader("<title>" + title + "：シングル価格 - Wisdom Guild</title>"))
		if err != nil || page.Name != want {
			t.Errorf("%s read as %+v, %v", title, page, err)
		}
	}
}

func TestParsePageUnreadRow(t *testing.T) {
	const row = `<tr><td>%s</td><td><strong>%s</strong> 円</td><td>LEB</td><td>ENG</td><td>1 枚</td><td></td><td>NM</td></tr>`
	html := `<title>稲妻/Lightning Bolt：シングル価格 - Wisdom Guild</title>
<div class="wg-wonder-price-table"><table class="table-main"><tbody>` +
		fmt.Sprintf(row, "A", "七万") + fmt.Sprintf(row, "B", "70,000") + `</tbody></table></div>`
	page, err := parsePage(strings.NewReader(html))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 1 || page.Rows[0].Shop != "B" || len(page.Unread) != 1 {
		t.Errorf("read %+v, unread %v", page.Rows, page.Unread)
	}
}

func TestParseSets(t *testing.T) {
	f, err := os.Open("testdata/front.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sets, err := parseSets(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"LEA", "DMU", "_BD"} {
		if !slices.Contains(sets, code) {
			t.Errorf("%s missing from %d sets", code, len(sets))
		}
	}
}

func TestSameCard(t *testing.T) {
	for _, tc := range []struct {
		title, name string
		want        bool
	}{
		{"Lightning Bolt", "Lightning Bolt", true},
		{"Delver of Secrets", "Delver of Secrets // Insectile Aberration", true},
		{"Fire+Ice", "Fire // Ice", true},
		{"Lim-Dul's Vault", "Lim-Dûl's Vault", true},
		{"Lightning Helix", "Lightning Bolt", false},
	} {
		got := sameCard(tc.title, tc.name)
		if got != tc.want {
			t.Errorf("sameCard(%q, %q) = %v", tc.title, tc.name, got)
		}
	}
}

func TestCondition(t *testing.T) {
	for _, tc := range []struct {
		grade string
		want  mtgban.Condition
	}{
		{"NM", mtgban.NM},
		{"EX+", mtgban.NM},
		{"EX", mtgban.SP},
		{"VG", mtgban.MP},
		{"GD", mtgban.HP},
		{"PR", mtgban.PO},
	} {
		got, err := wgCondition(tc.grade)
		if err != nil || got != tc.want {
			t.Errorf("wgCondition(%q) = %q, %v", tc.grade, got, err)
		}
	}
	for _, grade := range []string{"", "A"} {
		_, err := wgCondition(grade)
		if err == nil {
			t.Errorf("grade %q read", grade)
		}
	}
}

// TestPick runs rows read off the site through pick.
func TestPick(t *testing.T) {
	const (
		hareruya = "晴れる屋"
		goodgame = "GOODGAME"
		nukenin  = "カードショップ抜忍"
	)
	for _, tc := range []struct {
		name   string
		foil   bool
		offers []offer
		want   map[mtgban.Condition]int
	}{
		// The only NM copy is under half of the EX one.
		{"One with Nothing", true, []offer{
			{shop: dragonStar, grade: mtgban.NM, price: 100},
			{shop: hareruya, grade: mtgban.SP, price: 3600},
		}, map[mtgban.Condition]int{mtgban.SP: 3600}},
		{"Patron of the Moon", true, []offer{
			{shop: dragonStar, grade: mtgban.NM, price: 200},
			{shop: goodgame, grade: mtgban.NM, price: 4000},
			{shop: hareruya, grade: mtgban.NM, price: 4000},
		}, map[mtgban.Condition]int{mtgban.NM: 4000}},
		{"Tezzeret, Cruel Captain", false, []offer{
			{shop: nukenin, grade: mtgban.NM, price: 50},
			{shop: hareruya, grade: mtgban.NM, price: 4000},
			{shop: goodgame, grade: mtgban.NM, price: 4500},
		}, map[mtgban.Condition]int{mtgban.NM: 4000}},
		{"Sliver Queen", false, []offer{
			{shop: hareruya, grade: mtgban.MP, price: 21000},
			{shop: hareruya, grade: mtgban.SP, price: 24500},
			{shop: "BIGWEB", grade: mtgban.HP, price: 28000},
			{shop: "カードラッシュ", grade: mtgban.MP, price: 28800},
		}, map[mtgban.Condition]int{mtgban.MP: 21000, mtgban.SP: 24500, mtgban.HP: 28000}},
		// Not caught: the worst grade listed has nothing to be measured
		// against, and two cheap copies vouch for each other.
		{"worst grade", false, []offer{
			{shop: nukenin, grade: mtgban.HP, price: 50},
			{shop: hareruya, grade: mtgban.NM, price: 4000},
		}, map[mtgban.Condition]int{mtgban.HP: 50, mtgban.NM: 4000}},
		{"two cheap copies", false, []offer{
			{shop: nukenin, grade: mtgban.NM, price: 50},
			{shop: goodgame, grade: mtgban.NM, price: 60},
			{shop: hareruya, grade: mtgban.NM, price: 4000},
		}, map[mtgban.Condition]int{mtgban.NM: 50}},
		// A lone foil counts, unless Dragon Star's.
		{"Levitation", true, []offer{
			{shop: hareruya, grade: mtgban.NM, price: 2500},
		}, map[mtgban.Condition]int{mtgban.NM: 2500}},
		{"Treasonous Ogre", true, []offer{
			{shop: dragonStar, grade: mtgban.NM, price: 4000},
		}, map[mtgban.Condition]int{}},
		{"Night's Whisper", false, []offer{
			{shop: dragonStar, grade: mtgban.NM, price: 200},
		}, map[mtgban.Condition]int{mtgban.NM: 200}},
	} {
		for i := range tc.offers {
			tc.offers[i].foil = tc.foil
		}
		got := map[mtgban.Condition]int{}
		for grade, o := range pick(tc.offers) {
			got[grade] = o.price
		}
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s: picked %v, want %v", tc.name, got, tc.want)
		}
	}
}
