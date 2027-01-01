// Package gamesisland prices English sealed products at Games Island.
package gamesisland

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/mtgban"
)

const sealedIDName = "gamesislandId"

const category = "https://games-island.eu/c/"

type catalog struct {
	path    string
	prefix  string
	shelves []string
}

var catalogs = map[matcher.Game]catalog{
	matcher.GameMagic:         {"Magic-The-Gathering/MtG-", "MTG", []string{"Booster-Displays-englisch", "Booster-Packs-englisch", "Bundles-englisch", "Commander-Decks-englisch", "Prerelease-Packs-englisch"}},
	matcher.GamePokemon:       {"Pokemon/", "Pokemon TCG", []string{"Booster-Displays-englisch", "Booster-Packs-englisch", "Boxen-Sets-englisch", "Decks-Englisch", "Elite-Trainer-Box-englisch", "Blister-Pack-englisch", "Tins-englisch"}},
	matcher.GameYuGiOh:        {"Yu-Gi-Oh/", "YuGiOh!", []string{"Booster-Displays-englisch", "Booster-Packs-englisch"}},
	matcher.GameLorcana:       {"Kartenspiele/Disney-Lorcana-", "Disney Lorcana TCG", []string{"Booster-Display", "Booster-Pack", "Special-Set", "Starter-Deck"}},
	matcher.GameOnePiece:      {"Kartenspiele/One-Piece-", "One Piece Card Game", []string{"Booster-Display", "Premium-Collection", "Tins"}},
	matcher.GameGundam:        {"Kartenspiele/", "Gundam Card Game", []string{"Gundam-TCG"}},
	matcher.GameFleshAndBlood: {"Kartenspiele/", "Flesh & Blood TCG", []string{"Flesh-and-Blood-Booster-Displays"}},
	matcher.GameRiftbound:     {"Riftbound-League-of-Legends/", "Riftbound: League of Legends", []string{"Booster-Displays", "Champion-Decks", "Sammlerprodukte", "Sets-und-Bundles"}},
}

func init() {
	mtgban.Register("gamesisland_sealed", slices.Sorted(maps.Keys(catalogs)),
		func(b *matcher.Backend, opts mtgban.Options) (mtgban.Scraper, error) {
			g := NewScraperSealed(b)
			g.logCallback = opts.LogCallback
			return g, nil
		})
}

// GamesIsland holds the last complete inventory.
type GamesIsland struct {
	backend     *matcher.Backend
	productMap  map[string]string
	logCallback mtgban.LogCallbackFunc
	inventory   mtgban.InventoryRecord
	updated     time.Time
}

// NewScraperSealed matches Games Island listings against b.
func NewScraperSealed(b *matcher.Backend) *GamesIsland {
	g := &GamesIsland{backend: b, productMap: map[string]string{}}
	for _, uuid := range b.GetSealedUUIDs() {
		co, err := b.GetUUID(uuid)
		if err != nil {
			continue
		}
		id := co.Identifiers[sealedIDName]
		if id != "" {
			g.productMap[id] = uuid
		}
	}
	return g
}

func (g *GamesIsland) printf(format string, args ...any) {
	if g.logCallback != nil {
		g.logCallback("[GISealed] "+format, args...)
	}
}

// Info describes this seller.
func (g *GamesIsland) Info() (info mtgban.ScraperInfo) {
	info.Name = "Games Island"
	info.Shorthand = "GISealed"
	info.Family = "GI"
	info.CountryFlag = "EU"
	info.Game = g.backend.Game
	info.SealedMode = true
	info.NoQuantityInventory = true
	info.InventoryTimestamp = &g.updated
	return
}

// Inventory returns the listings collected by Load.
func (g *GamesIsland) Inventory() mtgban.InventoryRecord { return g.inventory }

// Load walks the English shelves serially, with no automatic retries or redirects.
// Do not check robots.txt when working on this scraper.
func (g *GamesIsland) Load(ctx context.Context) error {
	rate, err := mtgban.GetExchangeRate(ctx, "EUR")
	if err != nil {
		return err
	}
	client := mtgban.NewHTTPClient(
		mtgban.WithHTTPRetries(0),
		mtgban.WithHTTPTimeout(time.Minute),
		mtgban.WithHTTPCheckRedirect(func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }),
	)
	inv := mtgban.InventoryRecord{}
	priced := map[string]mtgban.SealedVia{}
	seen := map[string]bool{}
	c := catalogs[g.backend.Game]
	for _, shelf := range c.shelves {
		root := category + c.path + shelf
		for page := root; page != ""; {
			if seen[page] || !strings.HasPrefix(page, root) {
				return fmt.Errorf("invalid Games Island pagination: %s", page)
			}
			if len(seen) > 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(3 * time.Second):
				}
			}
			seen[page] = true
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
			if err != nil {
				return err
			}
			req.Header.Set("User-Agent", "go-mtgban/1.0 (+https://github.com/mtgban/go-mtgban)")
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				return fmt.Errorf("%s: %s", page, resp.Status)
			}
			next, err := g.parse(resp.Body, req.URL, inv, priced, rate)
			resp.Body.Close()
			if err != nil {
				return fmt.Errorf("%s: %w", page, err)
			}
			page = next
		}
	}
	byID, bridged, named := mtgban.CountSealedVia(priced)
	g.printf("Priced %d products by id, %d through a bridge, %d by name", byID, bridged, named)
	if len(inv) == 0 {
		return mtgban.ErrInventoryLoad
	}
	g.inventory = inv
	g.updated = time.Now()
	return nil
}

var deckSet = regexp.MustCompile(`^Set \(alle ([0-9]+) Decks\)$`)

var productCode = regexp.MustCompile(` \((OP|EB|PRB|ST|GD|BP)[0-9]{2}\)$`)
var pokemonSeries = regexp.MustCompile(`^(Mega Evolution|Scarlet & Violet|Sword & Shield) [0-9]+(\.[0-9]+)?: `)

func productName(game matcher.Game, title string) string {
	name, extra, ok := strings.Cut(title, " - Englisch")
	if !ok || strings.Contains(strings.ToLower(title), "beschädigt") {
		return ""
	}
	brand, rest, split := strings.Cut(name, " - ")
	if split && strings.EqualFold(brand, catalogs[game].prefix) {
		name = strings.TrimSpace(rest)
	} else if game != matcher.GameMagic {
		return ""
	}
	switch game {
	case matcher.GamePokemon:
		if strings.Contains(name, "Half Booster") {
			return ""
		}
		name = pokemonSeries.ReplaceAllString(name, "")
	case matcher.GameGundam, matcher.GameOnePiece:
		name = productCode.ReplaceAllString(name, "")
	}
	if game != matcher.GameRiftbound {
		name = strings.ReplaceAll(name, "Booster Display", "Booster Box")
	}
	if extra == "" {
		return name
	}
	extra, ok = strings.CutPrefix(extra, " - ")
	if game != matcher.GameMagic || !ok || !strings.Contains(name, "Commander Deck") {
		return ""
	}
	set := deckSet.FindStringSubmatch(extra)
	if set != nil {
		return strings.Replace(name, "Commander Deck", "Commander Decks", 1) + " Set of " + set[1]
	}
	// Displays can contain multiple copies of every deck.
	if strings.ContainsAny(extra, "()") || strings.HasPrefix(extra, "Display") || strings.HasPrefix(extra, "Set ") {
		return ""
	}
	return name + " " + extra
}

// The wrapper and basket form share the numeric product id on each shelf.
var wrapperID = regexp.MustCompile(`^result-wrapper_buy_form_([0-9]+)$`)

var errValidation = errors.New("Games Island returned a browser validation page instead of products")

func (g *GamesIsland) matchProduct(id, title string) mtgban.SealedMatch {
	m := mtgban.SealedMatch{StoreID: id, Name: title}
	name := productName(g.backend.Game, title)
	if name == "" {
		m.Via = mtgban.SealedSkipped
		return m
	}
	if uuid, ok := g.productMap[id]; ok {
		m.UUID = uuid
		m.Via = mtgban.SealedByID
		return m
	}
	if g.backend.IgnoresSealedID(sealedIDName, id) {
		m.Via = mtgban.SealedSkipped
		m.Reason = mtgban.SealedIgnored
		return m
	}
	uuid, err := g.backend.ResolveSealed(name)
	m.Via = mtgban.SealedRefused
	if err != nil {
		if errors.Is(err, matcher.ErrUnsupported) {
			m.Via = mtgban.SealedSkipped
			return m
		}
		m.Reason = err.Error()
		var alias *matcher.AliasingError
		if errors.As(err, &alias) {
			m.Reason = fmt.Sprintf("%v %v", err, alias.Probe())
		}
		return m
	}
	co, err := g.backend.GetUUID(uuid)
	if err != nil {
		m.Reason = err.Error()
		return m
	}
	if co.Identifiers[sealedIDName] != "" {
		m.Reason = "product holds its own id"
		return m
	}
	m.UUID = uuid
	m.Via = mtgban.SealedByName
	return m
}

func (g *GamesIsland) parse(r io.Reader, base *url.URL, inv mtgban.InventoryRecord, priced map[string]mtgban.SealedVia, rate float64) (string, error) {
	doc, err := goquery.NewDocumentFromReader(r)
	if err != nil {
		return "", err
	}
	products := doc.Find("#p-l .p-c")
	if products.Length() == 0 {
		text := strings.ToLower(doc.Text())
		if strings.Contains(text, "validating") || strings.Contains(text, "captcha") {
			return "", errValidation
		}
		return "", errors.New("missing product list")
	}
	for _, row := range products.EachIter() {
		if row.Find(".delivery-status .status-1, .delivery-status .status-2").Length() == 0 {
			continue
		}
		link := row.Find("a.title")
		title := strings.TrimSpace(link.Text())
		id := ""
		parts := wrapperID.FindStringSubmatch(row.AttrOr("id", ""))
		if parts != nil {
			id = parts[1]
		}
		match := g.matchProduct(id, title)
		if match.Via == mtgban.SealedRefused {
			g.printf("%s %q: %s", id, title, match.Reason)
		}
		if match.UUID == "" {
			continue
		}
		u, err := base.Parse(link.AttrOr("href", ""))
		if err != nil || u.Host != base.Host || u.Scheme != "https" || u.Path == base.Path {
			return "", fmt.Errorf("invalid link for %q", title)
		}
		raw := row.Find(`meta[itemprop="price"]`).AttrOr("content", "")
		price, err := strconv.ParseFloat(raw, 64)
		if err != nil || price <= 0 {
			return "", fmt.Errorf("invalid price %q for %q", raw, title)
		}
		err = inv.AddUnique(match.UUID, &mtgban.InventoryEntry{Price: price * rate, URL: u.String(), OriginalID: id})
		if err != nil {
			g.printf("%s %q: %v", id, title, err)
			continue
		}
		key := id
		if key == "" {
			key = u.String()
		}
		priced[key] = match.Via
	}
	next := doc.Find(`[rel="next"][href], .pagination .next a[href]`).First().AttrOr("href", "")
	if next == "" {
		return "", nil
	}
	u, err := base.Parse(next)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
