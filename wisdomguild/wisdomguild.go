// Package wisdomguild prices Wisdom Guild, which collects the single-card
// listings of Japanese shops: the cheapest offer in stock per printing and
// grade that is in line with the others.
package wisdomguild

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	// MinimumPrice is the TCGplayer Low, in dollars, a printing has to
	// exceed for its card to be crawled. The site serves one card at a
	// time, so every card is at least one request.
	MinimumPrice = 1.0

	// pace is the Crawl-delay the site's robots.txt asks for.
	pace = 5 * time.Second

	// progressEvery is how often a run of many hours reports how far it is.
	progressEvery = 10 * time.Minute
)

// WisdomGuild prices the cheapest offers Wisdom Guild collects.
type WisdomGuild struct {
	logCallback mtgban.LogCallbackFunc

	backend *matcher.Backend
	rate    float64
	banKey  string

	inventoryDate time.Time
	inventory     mtgban.InventoryRecord

	client *http.Client
}

// NewScraper returns a scraper matching against b, choosing which cards to
// crawl by the BAN API prices sig signs for.
func NewScraper(b *matcher.Backend, sig string) *WisdomGuild {
	wg := WisdomGuild{backend: b, banKey: sig}
	wg.inventory = mtgban.InventoryRecord{}
	wg.client = mtgban.NewHTTPClient()
	return &wg
}

func (wg *WisdomGuild) printf(format string, a ...any) {
	if wg.logCallback != nil {
		wg.logCallback("[WG] "+format, a...)
	}
}

// setCodes are the site's codes for the sets the catalog codes otherwise.
var setCodes = map[string]string{
	"_MB": "MB1",
	"_BD": "BTD",
	"_BR": "BRB",
}

// queryNames are the cards the site spells otherwise than the catalog does,
// by the name to ask for.
var queryNames = map[string]string{
	"Ratonhnhaké꞉ton": "Ratonhnhake:ton",
	"_____ Goblin":    "________ Goblin",
}

// wgCondition reads a row's grade on the site's scale, NM, EX+, EX, VG, GD,
// PR.
func wgCondition(grade string) (mtgban.Condition, error) {
	switch grade {
	case "EX+":
		return mtgban.NM, nil
	case "VG":
		return mtgban.MP, nil
	case "GD":
		return mtgban.HP, nil
	case "PR":
		return mtgban.PO, nil
	}
	return mtgban.ParseCondition(grade)
}

// target is one card to crawl, the name to ask the site for, and the site's
// codes for the sets to ask for.
type target struct {
	name  string
	query string
	sets  []string
}

// targets lists every card with a printing over MinimumPrice in a set the
// site prices, with the sets holding those printings.
func (wg *WisdomGuild) targets(siteSets []string, prices map[string]float64) []target {
	catalogToSite := map[string]string{}
	for _, code := range siteSets {
		catalogToSite[cmp.Or(setCodes[code], code)] = code
	}

	byName := map[string]map[string]bool{}
	layouts := map[string]string{}
	for uuid, price := range prices {
		if price <= MinimumPrice {
			continue
		}
		co, err := wg.backend.GetUUID(uuid)
		if err != nil || co.Sealed {
			continue
		}
		code, found := catalogToSite[co.SetCode]
		if !found {
			continue
		}
		if byName[co.Name] == nil {
			byName[co.Name] = map[string]bool{}
		}
		byName[co.Name][code] = true
		layouts[co.Name] = co.Layout
	}

	var out []target
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		// A card of two faces is asked for by its front, as a full name
		// whose back is a card of its own answers with that card; a split
		// card is asked for whole, as the site has no page for a half.
		query := cmp.Or(queryNames[name], name)
		layout := layouts[name]
		if layout != "split" && layout != "aftermath" {
			query, _, _ = strings.Cut(query, " // ")
		}
		out = append(out, target{name: name, query: query, sets: slices.Sorted(maps.Keys(byName[name]))})
	}
	return out
}

// Load crawls every card over MinimumPrice. See mtgban.Scraper.
func (wg *WisdomGuild) Load(ctx context.Context) error {
	err := wg.load(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err)
	}
	return nil
}

// offerKey is what an offer prices.
type offerKey struct {
	cardID string
	grade  mtgban.Condition
}

// offer is one shop's in-stock copies of a printing.
type offer struct {
	shop  string
	grade mtgban.Condition
	foil  bool
	price int
	stock int
	link  string
}

// dragonStar lists foils far under every other shop, often as the only
// copy offered, so its foil counts only beside another shop's.
const dragonStar = "ドラゴンスター"

// pick returns one printing's offer per grade: the cheapest that is at least
// half the next offer in the same or a worse grade. One far under every
// other is likely another product listed as this one.
func pick(offers []offer) map[mtgban.Condition]offer {
	lone := !slices.ContainsFunc(offers, func(o offer) bool { return o.shop != dragonStar })
	if lone && offers[0].foil {
		return nil
	}

	slices.SortStableFunc(offers, func(a, b offer) int { return cmp.Compare(a.price, b.price) })
	rank := func(grade mtgban.Condition) int { return slices.Index(mtgban.FullGradeTags, grade) }
	out := map[mtgban.Condition]offer{}
	for i, o := range offers {
		if _, found := out[o.grade]; found {
			continue
		}
		next := slices.IndexFunc(offers[i+1:], func(n offer) bool { return rank(n.grade) >= rank(o.grade) })
		if next < 0 || o.price*2 >= offers[i+1+next].price {
			out[o.grade] = o
		}
	}
	return out
}

// priced picks each printing's offer per grade.
func priced(offers map[string][]offer) map[offerKey]offer {
	out := map[offerKey]offer{}
	for cardID, list := range offers {
		for grade, o := range pick(list) {
			out[offerKey{cardID: cardID, grade: grade}] = o
		}
	}
	return out
}

func (wg *WisdomGuild) load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "JPY")
	if err != nil {
		return err
	}
	wg.rate = rate
	siteSets, err := GetSets(ctx, wg.client)
	if err != nil {
		return err
	}
	prices, err := getTCGLow(ctx, wg.client, wg.banKey)
	if err != nil {
		return err
	}
	targets := wg.targets(siteSets, prices)
	wg.printf("Crawling %d cards over $%.0f, one page every %s", len(targets), MinimumPrice, pace)

	cheapest, err := wg.crawl(ctx, targets)
	if err != nil {
		return err
	}
	for key, o := range cheapest {
		err := wg.inventory.Add(key.cardID, &mtgban.InventoryEntry{
			Conditions: key.grade,
			Price:      float64(o.price) * rate,
			Quantity:   o.stock,
			URL:        o.link,
		})
		if err != nil {
			wg.printf("%v", err)
		}
	}
	wg.inventoryDate = time.Now()
	return nil
}

// crawl reads every page of in-stock offers on each target, one every pace,
// and returns the offer priced per printing and grade. A card with a page
// that fails is left out whole, so a price is never picked from part of its
// offers; the run fails only when every card did.
func (wg *WisdomGuild) crawl(ctx context.Context, targets []target) (map[offerKey]offer, error) {
	tick := time.NewTicker(pace)
	defer tick.Stop()

	cheapest := map[offerKey]offer{}
	var pages, failed int
	var absent []string
	start := time.Now()
	reported := start
	for i, t := range targets {
		if i > 0 && time.Since(reported) >= progressEvery {
			reported = time.Now()
			eta := start.Add(time.Since(start) * time.Duration(len(targets)) / time.Duration(i))
			wg.printf("%d/%d cards (%d left), %d pages, %d failed, ETA %s",
				i, len(targets), len(targets)-i, pages, failed, eta.UTC().Format("Jan 2 15:04 MST"))
		}
		offers, read, err := wg.crawlCard(ctx, tick, t)
		pages += read
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, ErrNotCarried) {
			absent = append(absent, t.name)
			continue
		}
		if err != nil {
			failed++
			wg.printf("%s: %v", t.name, err)
			continue
		}
		// A card's printings are its own, so no two cards share a key.
		maps.Copy(cheapest, offers)
	}
	if len(targets) > 0 && failed+len(absent) == len(targets) {
		return nil, fmt.Errorf("all %d cards failed, %d not on the site", len(targets), len(absent))
	}
	slices.Sort(absent)
	if len(absent) > 0 {
		wg.printf("%d cards not on the site: %s", len(absent), strings.Join(absent, ", "))
	}
	wg.printf("Read %d pages, %d cards failed", pages, failed)
	return cheapest, nil
}

// crawlCard reads every page of one target, waiting for tick before each,
// and returns its offers priced and the pages it read.
func (wg *WisdomGuild) crawlCard(ctx context.Context, tick *time.Ticker, t target) (map[offerKey]offer, int, error) {
	offers := map[string][]offer{}
	for page := 1; ; page++ {
		select {
		case <-ctx.Done():
			return nil, page - 1, ctx.Err()
		case <-tick.C:
		}
		p, err := GetPage(ctx, wg.client, t.query, t.sets, page)
		if err != nil {
			return nil, page - 1, err
		}
		if !sameCard(p.Name, t.name) && !wg.flavorNamed(p.Name, t.name) {
			return nil, page, fmt.Errorf("answered with %q", p.Name)
		}
		for _, err := range p.Unread {
			wg.printf("%s page %d: %v", t.name, page, err)
		}
		for _, row := range p.Rows {
			wg.collect(offers, t, row)
		}
		if page >= p.LastPage {
			return priced(offers), page, nil
		}
	}
}

// sameCard reports whether the page is for the card asked for: the site
// answers a name it does not know with the nearest it does. It titles a
// double-faced card by its front, and a split card "Fire+Ice".
func sameCard(title, name string) bool {
	front, _, _ := strings.Cut(name, " // ")
	return matcher.Normalize(title) == matcher.Normalize(front) ||
		matcher.Normalize(strings.ReplaceAll(title, "+", " // ")) == matcher.Normalize(name)
}

// flavorNamed reports whether title is the flavor name an English printing
// of the card carries, which the site files a few cards under: Zilortha's
// page is "Godzilla, King of the Monsters".
func (wg *WisdomGuild) flavorNamed(title, name string) bool {
	uuids, err := wg.backend.SearchEquals(name)
	if err != nil {
		return false
	}
	for _, uuid := range uuids {
		co, err := wg.backend.GetUUID(uuid)
		if err != nil || co.Name != name || co.Language != "English" || co.FlavorName == "" {
			continue
		}
		if matcher.Normalize(co.FlavorName) == matcher.Normalize(title) {
			return true
		}
	}
	return false
}

// collect adds the row to the offers on the printing it stands for.
func (wg *WisdomGuild) collect(offers map[string][]offer, t target, row Row) {
	// A shop that names no grade could be selling any; the site has none
	// to give either, and files the row as unknown.
	if row.Grade == "" {
		return
	}
	cardID, err := wg.match(t.name, row)
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	if err != nil {
		wg.printf("%v", err)
		return
	}
	grade, err := wgCondition(row.Grade)
	if err != nil {
		wg.printf("unsupported %s condition", row.Grade)
		return
	}

	link := PriceURL(t.query, row.Set)
	if row.Foil {
		link += "&" + url.Values{"quality[]": {"foil"}}.Encode()
	}
	offers[cardID] = append(offers[cardID], offer{
		shop:  row.Shop,
		grade: grade,
		foil:  row.Foil,
		price: row.Price,
		stock: row.Stock,
		link:  link,
	})
}

// match finds the printing a row stands for. A row naming no set, or a
// promo it does not say which of, could be any printing, and a copy in
// another language than English is another product: those are
// ErrUnsupported, and so is a set the row does not tell apart.
func (wg *WisdomGuild) match(name string, row Row) (string, error) {
	if row.Set == "" || row.Promo || row.Language != "ENG" {
		return "", matcher.ErrUnsupported
	}
	edition := cmp.Or(setCodes[row.Set], row.Set)
	if row.Special {
		return wg.matchSpecial(name, edition, row.Foil)
	}
	cardID, err := wg.backend.Match(&matcher.InputCard{
		Name:    name,
		Edition: edition,
		Foil:    row.Foil,
	})
	var alias *matcher.AliasingError
	if errors.As(err, &alias) {
		return "", matcher.ErrUnsupported
	}
	if err != nil {
		return "", fmt.Errorf("%s in %s: %w", name, row.Set, err)
	}

	// A set without the card widens to every printing, and a finish the
	// printing lacks is clamped to one it has.
	co, err := wg.backend.GetUUID(cardID)
	if err != nil {
		return "", err
	}
	if co.SetCode != edition || co.Language != "English" || co.Foil != row.Foil || co.Etched {
		return "", matcher.ErrUnsupported
	}
	return cardID, nil
}

// specialFrames are the promo types of a printing in a frame or art of its
// own, any of which the site marks the same way.
var specialFrames = []string{
	magic.PromoTypeBoosterfun, magic.PromoTypeBorderless, magic.PromoTypeExtendedArt,
	magic.PromoTypeShowcase, magic.PromoTypeRetroFrame,
}

// matchSpecial finds the printing of a row marked as a frame or art other than
// the plain one. The site does not name which, so it is told only where the
// set holds one such printing in the row's finish, beside one plain at most.
// An etched copy may be sold as a foil, so a foil row is left open by one.
func (wg *WisdomGuild) matchSpecial(name, set string, foil bool) (string, error) {
	finish := matcher.FinishNonfoil
	if foil {
		finish = matcher.FinishFoil
	}
	var special []matcher.Card
	plain := 0
	for _, card := range wg.backend.MatchInSet(name, set) {
		if card.Language != "English" {
			continue
		}
		if foil && card.HasFinish(matcher.FinishEtched) {
			return "", matcher.ErrUnsupported
		}
		if !card.HasFinish(finish) {
			continue
		}
		if slices.ContainsFunc(specialFrames, card.HasPromoType) {
			special = append(special, card)
		} else {
			plain++
		}
	}
	if len(special) != 1 || plain > 1 {
		return "", matcher.ErrUnsupported
	}
	return wg.backend.MatchIDFinish(special[0].UUID, finish)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (wg *WisdomGuild) Inventory() mtgban.InventoryRecord {
	return wg.inventory
}

// Info describes this scraper. See mtgban.Scraper.
func (wg *WisdomGuild) Info() (info mtgban.ScraperInfo) {
	info.Name = "Wisdom Guild"
	info.Shorthand = "WG"
	info.Family = "WG"
	info.CountryFlag = "JP"
	info.Currency, info.CurrencyRate = "JPY", wg.rate
	info.InventoryTimestamp = &wg.inventoryDate
	info.Game = wg.backend.Game
	return
}
