package atomicempire

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const itemsPage = `<div>1-5 of 5 results</div>
<div class="row item-row py-1" itemid="1" itemtype="1"><h5><a href="/Item/1">Booster Box (36) - Odyssey</a>
<small class="text-muted">by <a href="/Item/list?dev=1">Wizards of the Coast</a></small></h5>
<div class="price"><strong>$1,049.99</strong></div>
<div class="alert alert-success small mt-1 status-notice  mb-0"><strong>In stock</strong></div></div>
<div class="row item-row py-1" itemid="2" itemtype="1"><h5><a href="/Item/2">Booster Pack - Odyssey</a>
<small class="text-muted">by <a href="/Item/list?dev=1">Wizards of the Coast</a></small></h5>
<div class="price"><strong>$69.99</strong></div>
<div class="alert alert-success small mt-1 status-notice pickup-only mb-0"><strong>In stock</strong></div></div>
<div class="row item-row py-1" itemid="3" itemtype="1"><h5><a href="/Item/3">Booster Pack - Odyssey</a>
<small class="text-muted">by <a href="/Item/list?dev=1">Wizards of the Coast</a></small></h5>
<div class="price"><strong>$71.80</strong></div>
<div class="alert alert-success small mt-1 status-notice  mb-0"><strong>In stock</strong></div></div>
<div class="row item-row py-1" itemid="4" itemtype="1"><h5><a href="/Item/4">Booster Pack - Odyssey</a>
<small class="text-muted">by <a href="/Item/list?dev=1">Ravensburger</a></small></h5>
<div class="price"><strong>$5.99</strong></div>
<div class="alert alert-success small mt-1 status-notice  mb-0"><strong>In stock</strong></div></div>
<div class="row item-row py-1" itemid="5" itemtype="1"><h5><a href="/Item/5">Playmat - Odyssey</a>
<small class="text-muted">by <a href="/Item/list?dev=1">Wizards of the Coast</a></small></h5>
<div class="price"><strong>$19.99</strong></div>
<div class="alert alert-success small mt-1 status-notice  mb-0"><strong>In stock</strong></div></div>
`

func TestSealedLoad(t *testing.T) {
	const box, pack = "Odyssey Booster Box", "Odyssey Booster Pack"
	b := &matcher.Backend{
		Game:           matcher.GameMagic,
		UUIDs:          map[string]*matcher.CardObject{},
		CanonicalNames: map[string]string{},
		Hashes:         map[string][]string{},
		SetSealedUUIDs: map[string][]string{},
		Sets:           map[string]*matcher.Set{"ODY": {Name: "Odyssey", Code: "ODY"}},
	}
	b.AddSealed(box, box, "ODY", "", nil)
	b.AddSealed(pack, pack, "ODY", "", nil)
	b.SortSealed()
	b.IndexSets()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Item/List" || r.URL.Query().Get("cat") != "2914" || r.URL.Query().Get("instock") != "1" {
			t.Errorf("asked for %s", r.URL)
		}
		fmt.Fprint(w, itemsPage)
	}))
	defer server.Close()

	s := newSealedScraper(b)
	s.client.url = server.URL
	err := s.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Inventory()) != 2 {
		t.Errorf("got %+v, want two products", s.Inventory())
	}
	for uuid, want := range map[string]mtgban.InventoryEntry{
		box:  {Price: 1049.99, OriginalID: "1", URL: storeURL + "/Item/1"},
		pack: {Price: 71.8, OriginalID: "3", URL: storeURL + "/Item/3"},
	} {
		got := s.Inventory()[uuid]
		if len(got) != 1 {
			t.Errorf("%s: got %+v, want one", uuid, got)
			continue
		}
		if g := got[0]; g.Price != want.Price || g.OriginalID != want.OriginalID || g.URL != want.URL || g.Conditions != mtgban.NM {
			t.Errorf("%s: got %+v, want %+v", uuid, g, want)
		}
	}
}
