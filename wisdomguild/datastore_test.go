package wisdomguild

import (
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/mtgban/go-mtgban/internal/datastore"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"

	_ "github.com/mtgban/go-mtgban/matcher/magic"
)

var (
	magicOnce sync.Once
	magicErr  error
	magicB    *matcher.Backend
)

// withMagic loads AllPrintings the first time a test asks for it, and skips
// where the run carries none.
func withMagic(t *testing.T) *matcher.Backend {
	t.Helper()
	magicOnce.Do(func() {
		path := os.Getenv("ALLPRINTINGS5_PATH")
		if path == "" {
			return
		}
		magicB, magicErr = datastore.Read("magic", path)
	})
	if magicErr != nil {
		t.Fatal(magicErr)
	}
	if magicB == nil {
		t.Skip("Need ALLPRINTINGS5_PATH set to run this test")
	}
	return magicB
}

// TestCheapest runs a page's rows through match, as Load does, and checks
// the cheapest offer kept per printing and grade.
func TestCheapest(t *testing.T) {
	b := withMagic(t)
	wg := NewScraper(b, "")

	type want struct {
		set, number string
		foil        bool
		grade       mtgban.Condition
		price       int
	}
	for _, tc := range []struct {
		file, name string
		want       []want
	}{
		// The rows naming no grade, LEA's only one among them, are skipped.
		{"testdata/bolt_alpha_beta.html", "Lightning Bolt", []want{
			{"LEB", "162", false, mtgban.NM, 70000},
			{"LEB", "162", false, mtgban.SP, 49000},
			{"LEB", "162", false, mtgban.MP, 39999},
			{"LEB", "162", false, mtgban.HP, 69800},
			{"LEB", "162", false, mtgban.PO, 49800},
			{"2ED", "162", false, mtgban.SP, 3499},
			{"2ED", "162", false, mtgban.MP, 2499},
		}},
		// Every row names no set or a frame it does not say which of.
		{"testdata/sheoldred.html", "Sheoldred, the Apocalypse", nil},
		// Foil and nonfoil rows of the plain printing; the special frames
		// are skipped.
		{"testdata/sheoldred_dmu.html", "Sheoldred, the Apocalypse", []want{
			{"DMU", "107", false, mtgban.NM, 13000},
			{"DMU", "107", false, mtgban.SP, 13500},
			{"DMU", "107", true, mtgban.NM, 16000},
			{"DMU", "107", true, mtgban.SP, 15840},
		}},
	} {
		page := readPage(t, tc.file)
		tg := target{name: tc.name}
		cheapest := map[offerKey]offer{}
		for _, row := range page.Rows {
			wg.keepCheapest(cheapest, tg, row)
		}

		got := map[want]bool{}
		for key, o := range cheapest {
			co, err := b.GetUUID(key.cardID)
			if err != nil {
				t.Fatal(err)
			}
			got[want{co.SetCode, co.Number, co.Foil, key.grade, o.price}] = true
			if strings.Contains(o.link, "quality%5B%5D=foil") != co.Foil {
				t.Errorf("%s links to %s", co, o.link)
			}
		}
		for _, w := range tc.want {
			if !got[w] {
				t.Errorf("%s: no %+v", tc.name, w)
			}
		}
		if len(got) != len(tc.want) {
			t.Errorf("%s: kept %d offers, want %d: %v", tc.name, len(got), len(tc.want), got)
		}
	}
}
