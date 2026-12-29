package coolstuffinc

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const catalogBase = "https://www.coolstuffinc.com/"

// The new catalog uses different game names from the old sell list.
var catalogGames = map[matcher.Game]string{
	matcher.GameMagic:     "mtg",
	matcher.GameOnePiece:  "one-piece",
	matcher.GameYuGiOh:    "yu-gi-oh",
	matcher.GamePokemon:   "pokemon",
	matcher.GameRiftbound: "riftbound",
	matcher.GameGundam:    "gundam",
	matcher.GameLorcana:   "disney-lorcana",
}

var catalogRange = regexp.MustCompile(`^([0-9,]+)[–-]([0-9,]+) of ([0-9,]+) products?$`)

type catalogPage struct {
	cards *goquery.Selection
	total int
}

func (csi *Coolstuffinc) catalogPage(ctx context.Context, page, size, total int) (catalogPage, error) {
	game := catalogGames[csi.backend.Game]
	if game == "" {
		return catalogPage{}, fmt.Errorf("no singles catalog for %s", csi.backend.Game)
	}
	q := url.Values{
		"catalog": {"search"}, "game": {game}, "scope": {"singles"},
		"lang": {"en"}, "view": {"list"}, "per_page": {"50"}, "page": {strconv.Itoa(page)},
	}
	if !csi.includeOOS {
		q.Set("stock", "in")
	}
	doc, err := fetchSearchPage(ctx, csi.client, catalogBase+"?"+q.Encode())
	if err != nil {
		return catalogPage{}, err
	}
	return readCatalogPage(doc, page, size, total)
}

// Validate the range as well as the rows. A challenge, an abbreviated page
// or a repeated first page must never replace a complete inventory.
func readCatalogPage(doc *goquery.Document, page, size, total int) (catalogPage, error) {
	label := strings.Join(strings.Fields(doc.Find(".pager-range").First().Text()), " ")
	m := catalogRange.FindStringSubmatch(label)
	if m == nil {
		return catalogPage{}, fmt.Errorf("missing or empty catalog range %q", label)
	}
	var bounds [3]int
	for i, s := range m[1:] {
		n, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
		if err != nil {
			return catalogPage{}, err
		}
		bounds[i] = n
	}
	first, last, count := bounds[0], bounds[1], bounds[2]
	if page == 1 {
		size = last
		total = count
	}
	cards := doc.Find("article.magic-gallery-card")
	if size < 1 || size > 50 || count != total || first != (page-1)*size+1 || last != min(page*size, total) || cards.Length() != last-first+1 || cards.Length() == 0 {
		return catalogPage{}, fmt.Errorf("inconsistent catalog page %d: %q with %d cards", page, label, cards.Length())
	}
	return catalogPage{cards: cards, total: count}, nil
}

type catalogOffer struct {
	listing sellListing
	entry   mtgban.InventoryEntry
}

func (csi *Coolstuffinc) catalogCard(card *goquery.Selection) ([]catalogOffer, error) {
	game := csi.backend.Game
	info := card.Find(".magic-gallery-info")
	anchor := info.Find("strong a")
	href, _ := anchor.Attr("href")
	link, err := url.Parse(href)
	if err != nil {
		return nil, err
	}
	q := link.Query()
	item := q.Get("item")
	if q.Get("catalog") != "product" || q.Get("game") != catalogGames[game] || item == "" || q.Get("variant") == "" {
		return nil, fmt.Errorf("invalid catalog product %q", href)
	}
	if csi.partner != "" {
		q.Set("utm_referrer", csi.partner)
	}
	// An item is not a legacy PID. Never use it in the old PID override tables.
	l := sellListing{
		name:    strings.TrimSpace(anchor.Text()),
		edition: strings.TrimSpace(info.Find(".printing-edition").Text()),
		rarity:  strings.TrimSpace(info.Find(".printing-classification").Text()),
	}
	if csi.targetEdition != "" && csi.targetEdition != l.edition {
		return nil, nil
	}
	l.image, _ = card.Find(".magic-gallery-art").Attr("href")
	number := strings.TrimSpace(info.Find(".printing-detail > span").Not(".printing-classification").Last().Text())
	l.notes = strings.TrimPrefix(number, "#")
	// CSI numbers Celebrations reprints by catalog position (Pikachu
	// CC008), while the card and the datastore use the original number (24).
	if game == matcher.GamePokemon && l.edition == "Celebrations Classic Collection" && strings.HasPrefix(l.notes, "CC") {
		l.edition = "Celebrations: Classic Collection"
		l.notes = ""
	}
	rows := card.Find(".magic-offer-table tbody tr")
	if l.name == "" || l.edition == "" || rows.Length() == 0 {
		return nil, fmt.Errorf("incomplete catalog product %s", item)
	}
	var offers []catalogOffer
	for i := range rows.Length() {
		row := rows.Eq(i)
		stock := strings.TrimSpace(row.Find(".offer-stock").Text())
		if strings.EqualFold(stock, "Out of stock") {
			continue
		}
		qtyText, ok := strings.CutSuffix(stock, " in stock")
		qty, err := strconv.Atoi(strings.TrimSuffix(qtyText, "+"))
		if !ok || err != nil || qty < 1 {
			return nil, fmt.Errorf("item %s: unexpected stock %q", item, stock)
		}
		raw := strings.TrimSpace(row.Find(".offer-price").Text())
		amount, ok := strings.CutPrefix(raw, "$")
		price, err := strconv.ParseFloat(strings.ReplaceAll(amount, ",", ""), 64)
		if !ok || err != nil || price <= 0 || math.IsNaN(price) || math.IsInf(price, 0) {
			return nil, fmt.Errorf("item %s: unexpected price %q", item, raw)
		}
		label := strings.TrimSpace(row.Find(".offer-label").Text())
		parts := strings.Split(label, " · ")
		if len(parts) < 2 {
			return nil, fmt.Errorf("item %s: unexpected offer %q", item, label)
		}
		listing := l
		finish := parts[0]
		switch {
		case game == matcher.GameYuGiOh && finish == l.rarity, finish == "Nonfoil":
		case finish == "Foil":
			listing.foil = true
		case finish == "Reverse" && game == matcher.GamePokemon:
			listing.foil = true
			listing.notes += " Reverse Foil"
		case finish == "Reverse Holofoil" || finish == "Reverse Holo" || finish == "Holofoil":
			listing.foil = true
			listing.notes = strings.TrimSpace(listing.notes + " " + finish)
		default:
			csi.printf("unsupported %s finish for item %s", finish, item)
			continue
		}
		detail := strings.Join(parts[1:len(parts)-1], " ")
		if detail == "Standard printing" {
			detail = ""
		}
		listing.run = conditionRun(detail)
		if game == matcher.GamePokemon {
			switch {
			case finish == "Reverse" || finish == "Reverse Holo" || finish == "Reverse Holofoil":
				listing.run = []string{"Reverse Holofoil"}
			case listing.run != nil && !listing.foil:
				listing.run = []string{"1st Edition"}
			case listing.run != nil:
				listing.run = []string{"1st Edition Holofoil"}
			}
		}
		listing.notes = strings.TrimSpace(listing.notes + " " + detail)
		grade, err := mtgban.ParseCondition(parts[len(parts)-1])
		if err != nil {
			csi.printf("unsupported %s condition", label)
			continue
		}
		if csiSignedBy.MatchString(l.name) {
			grade = mtgban.HP
		}
		offers = append(offers, catalogOffer{listing: listing, entry: mtgban.InventoryEntry{
			Conditions: grade, Price: price, Quantity: qty,
			OriginalID: item, URL: catalogBase + "?" + q.Encode(),
			SellerName: availableMarketNames[0],
		}})
	}
	return offers, nil
}

func (csi *Coolstuffinc) catalogRows(p catalogPage, send func(responseChan)) error {
	resolve := retailResolvers[csi.backend.Game]
	for i := range p.cards.Length() {
		offers, err := csi.catalogCard(p.cards.Eq(i))
		if err != nil {
			return err
		}
		for _, offer := range offers {
			l := offer.listing

			card, id, err := resolve(csi, l)
			if errors.Is(err, matcher.ErrUnsupported) {
				continue
			}
			if err != nil {
				csi.printf("%s: %v: %v", offer.entry.URL, card, err)
				var alias *matcher.AliasingError
				if errors.As(err, &alias) {
					csi.printf("candidates: %v", alias.Probe())
				}
				continue
			}
			send(responseChan{cardID: id, invEntry: &offer.entry})
		}
	}
	return nil
}

func (csi *Coolstuffinc) scrape(ctx context.Context) error {
	first, err := csi.catalogPage(ctx, 1, 0, 0)
	if err != nil {
		return err
	}
	size := first.cards.Length()
	pages := 1 + (first.total-1)/size
	csi.printf("%d singles over %d pages", first.total, pages)
	inventory := mtgban.InventoryRecord{}
	seen := map[string]bool{}
	collect := func(r responseChan) {
		if offerSeen(seen, r) {
			return
		}
		err := inventory.Add(r.cardID, r.invEntry)
		if err != nil {
			csi.printf("%v", err)
		}
	}
	err = csi.catalogRows(first, collect)
	if err != nil {
		return err
	}
	remaining := make([]int, pages-1)
	for i := range remaining {
		remaining[i] = i + 2
	}
	walkCtx, walk := newWalk(ctx)
	defer walk.stop()
	mtgban.WorkerPool(walkCtx, csi.maxConcurrency, remaining, func(ctx context.Context, page int, out chan<- responseChan) error {
		p, err := csi.catalogPage(ctx, page, size, first.total)
		if err == nil {
			err = csi.catalogRows(p, func(r responseChan) { out <- r })
		}
		if err != nil {
			err = fmt.Errorf("page %d: %w", page, err)
		}
		return walk.add(err)
	}, collect, csi.printf)
	err = walk.lostError(ctx, len(remaining), "remaining pages")
	if err != nil {
		return err
	}
	err = ctx.Err()
	if err != nil {
		return err
	}
	if len(inventory) == 0 && csi.targetEdition == "" {
		return errors.New("no listings matched in singles catalog")
	}
	csi.inventory = inventory
	csi.inventoryDate = time.Now()
	return nil
}
