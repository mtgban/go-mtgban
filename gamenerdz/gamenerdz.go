// Package gamenerdz scrapes Game Nerdz.
package gamenerdz

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mtgban/go-mtgban/internal/storepass"
	"github.com/mtgban/go-mtgban/matcher"
	"github.com/mtgban/go-mtgban/matcher/magic"
	"github.com/mtgban/go-mtgban/mtgban"
)

const (
	defaultConcurrency = 8
)

// conditionMap spells the condition a buylist variant's title names. The
// storefront's offers hang off one untitled variant per product today, and
// an untitled variant names none: the grade is written into the display
// name instead, and the empty entry is what says to read it there. The
// platform writes that untitled variant two ways - the placeholder title it
// fills in, and a title of null or none at all - and both are the same
// offer. A titled variant spells its own, the way the platform's other
// stores already do.
var conditionMap = map[string]mtgban.Condition{
	"":                  "",
	"Default Title":     "",
	"Near Mint":         mtgban.NM,
	"Lightly Played":    mtgban.SP,
	"Moderately Played": mtgban.MP,
	"Heavily Played":    mtgban.HP,
	"Damaged":           mtgban.PO,
}

// gradeTag is the grade this storefront writes at the end of a display name
// when it lists a copy that is not near mint: "Legions Foil(MP)", "Revised
// Edition (MP)", "Base Holofoil (DMG)".
var gradeTag = regexp.MustCompile(`\(([A-Z]{1,3})\)$`)

// gradeMap spells those grades as the conditions mtgban keeps. It is a
// closed list on purpose: a name ending in some other bracketed capitals is
// a name, not a grade.
var gradeMap = map[string]mtgban.Condition{
	"NM":  mtgban.NM,
	"LP":  mtgban.SP,
	"MP":  mtgban.MP,
	"HP":  mtgban.HP,
	"D":   mtgban.PO,
	"DMG": mtgban.PO,
}

// grade reads the grade a display name ends in. A name ending in none, or
// in bracketed capitals that are not one, is the near mint this storefront
// leaves unwritten.
func grade(displayName string) mtgban.Condition {
	match := gradeTag.FindStringSubmatch(displayName)
	if match == nil {
		return mtgban.NM
	}
	cond, found := gradeMap[match[1]]
	if !found {
		return mtgban.NM
	}
	return cond
}

// The games this scraper covers, as the storefront names its product lines.
// YuGiOh and Riftbound are lines the store knows but holds nothing of today,
// so they are not wired up. Flesh and Blood is left out too: the store retired
// its buylist for it, and though the feed still answers and still looks like
// data, the links it hands back no longer work, which makes every listing
// inactionable, so the game is not kept for a retail
// side alone.
const (
	GameMagic    = "Magic: the Gathering"
	GameLorcana  = "Lorcana"
	GamePokemon  = "Pokemon"
	GameOnePiece = "One Piece"
)

// gnGames is what NewScraper is built through: it names the product line a
// game is sold under, and a game named nowhere here is not one Game Nerdz is
// read for. The lines themselves stay public, since NewGNClient takes one.
var gnGames = map[matcher.Game]string{
	matcher.GameMagic:    GameMagic,
	matcher.GameLorcana:  GameLorcana,
	matcher.GamePokemon:  GamePokemon,
	matcher.GameOnePiece: GameOnePiece,
}

// gameResolvers names the printing a product of each game is, given the mode
// it was read in and the TCGplayer id resolveProduct found for it.
var gameResolvers = map[matcher.Game]func(gn *Gamenerdz, mode string, product GNProduct, tcgID int64) (string, error){
	matcher.GameMagic:    resolveMagic,
	matcher.GameLorcana:  resolveLorcana,
	matcher.GamePokemon:  resolvePokemon,
	matcher.GameOnePiece: resolveOnePiece,
}

// buylistQuantity is how many copies of a card Game Nerdz buys at most; the
// feed states no limit of its own.
const buylistQuantity = 8

// Gamenerdz prices Game Nerdz's stock of one game. The storefront's two
// faces answer from one search endpoint in two modes, and neither list is a
// subset of the other - the store buys cards it does not retail and retails
// cards it does not buy - so retail and buylist are each their own crawl.
type Gamenerdz struct {
	logCallback    mtgban.LogCallbackFunc
	maxConcurrency int

	disableRetail  bool
	disableBuylist bool

	client  *GNClient
	backend *matcher.Backend
	line    string

	inventoryDate time.Time
	buylistDate   time.Time
	inventory     mtgban.InventoryRecord
	buylist       mtgban.BuylistRecord

	// retailIDs holds the TCGplayer id each retail product carries, by the
	// storefront's own product id. The buylist record of the same product
	// shares that id and carries no TCGplayer id of its own.
	retailIDs map[string]int64
}

// NewScraper returns a scraper for the datastore's game.
func NewScraper(b *matcher.Backend) (*Gamenerdz, error) {
	game := b.Game
	line, ok := gnGames[game]
	if !ok {
		return nil, fmt.Errorf("unsupported game %q", game)
	}
	gn := Gamenerdz{}
	gn.inventory = mtgban.InventoryRecord{}
	gn.buylist = mtgban.BuylistRecord{}
	gn.client = NewGNClient(line)
	gn.backend = b
	gn.line = line
	gn.maxConcurrency = defaultConcurrency
	gn.retailIDs = map[string]int64{}
	return &gn, nil
}

// SetConfig applies options after the scraper was built. See
// mtgban.ScraperConfig.
func (gn *Gamenerdz) SetConfig(opt mtgban.ScraperOptions) {
	gn.disableRetail = opt.DisableRetail
	gn.disableBuylist = opt.DisableBuylist
}

func (gn *Gamenerdz) printf(format string, a ...any) {
	if gn.logCallback != nil {
		gn.logCallback("[GN] "+format, a...)
	}
}

// buylistURL is the buylist page searching one line for a product's name; the
// storefront gives an offer no page of its own.
func buylistURL(line, name string) string {
	u, _ := url.Parse("https://buylist.gamenerdz.com/retailer/buylist")
	q := u.Query()
	q.Set("product_line", line)
	q.Set("q", name)
	q.Set("sort", "Relevance")
	u.RawQuery = q.Encode()
	return u.String()
}

func (gn *Gamenerdz) processProduct(mode string, product GNProduct) error {
	cardID, err := gn.resolveProduct(mode, product)
	if err != nil {
		return err
	}
	if cardID == "" {
		return nil
	}

	if mode == modeBuylist {
		buylistLink := buylistURL(gn.line, product.DisplayName)

		for _, variant := range product.BuyVariants {
			if variant.OfferPrice == 0 || variant.OfferHidden {
				continue
			}

			cond, found := conditionMap[variant.Title]
			if !found {
				gn.printf("unsupported %s condition", variant.Title)
				continue
			}
			if cond == "" {
				cond = grade(product.DisplayName)
			}

			var priceRatio float64
			if product.Price > 0 {
				priceRatio = variant.OfferPrice / product.Price * 100
			}

			err = gn.buylist.Add(cardID, &mtgban.BuylistEntry{
				Conditions: cond,
				BuyPrice:   variant.OfferPrice,
				PriceRatio: priceRatio,
				Quantity:   buylistQuantity,
				URL:        buylistLink,
				OriginalID: strconv.FormatInt(product.ProductID, 10),
				InstanceID: strconv.FormatInt(variant.ID, 10),
			})
			if err != nil && !errors.Is(err, mtgban.ErrDuplicateEntry) {
				gn.printf("%d: %s", product.ProductID, err.Error())
			}
		}
		return nil
	}

	retailLink := "https://www.gamenerdz.com/search.php?search_query=" +
		url.QueryEscape(product.DisplayName)

	for _, variant := range product.RetailVariants {
		if variant.Price == 0 || variant.InventoryLevel < 1 || variant.PurchasingDisabled {
			continue
		}

		err = gn.inventory.Add(cardID, &mtgban.InventoryEntry{
			Conditions: grade(product.DisplayName),
			Price:      variant.Price,
			Quantity:   variant.InventoryLevel,
			URL:        retailLink,
			OriginalID: strconv.FormatInt(product.ProductID, 10),
			InstanceID: variant.SKU,
		})
		if err != nil && !errors.Is(err, mtgban.ErrDuplicateEntry) {
			gn.printf("%d: %s", product.ProductID, err.Error())
		}
	}

	return nil
}

// staleTCGIDs pairs the TCGplayer ids the retail feed still carries after
// TCGplayer deleted the product with the live id of the same card: Torgal's
// MagicFest listing, whose twin under the Las Vegas 2025 name carries 638804.
var staleTCGIDs = map[int64]int64{
	638819: 638804,
}

// unmadeProducts are the storefront ids of listings for a printing that was
// never made or cannot be sold apart: The List's Plains 0267, Chainer's and
// Clickslither's promos no set printed, Brisela's meld back face, a nonfoil
// Dragon's Hoard WPN promo (made only in foil, which sells under its own
// id), a Gengar and a Rayquaza cosmos holo TCGplayer has no product for, and
// Fairy Energy from a starter set and a Release Event Leader Luffy, both
// from TCGplayer products since deleted; no live Luffy carries the name, so
// there is no id to move the Release Event one to. A Sabo 2nd Anniversary
// Winner and a Japanese-only Pikachu neither catalog sells sit here too, with
// two products that are not cards: a board game and a Lorcana puzzle insert.
// Keyed by id, one id per finish, so that a revised display name does not
// bring them back.
var unmadeProducts = map[string]bool{
	"gNj4crD7UK": true,
	"OqViCLFgBL": true,
	"5uNFKdvViT": true,
	"7PgrDjdjkb": true,
	"dv1eIMuCGC": true,
	"vYLJJDFzKh": true,
	"jBGWXInwmy": true,
	"KxeSHdeeUG": true,
	"EKoP4ASXOf": true,
	"q4aZCev6lt": true,
	"mkVx4GcYVp": true,
	"1kx6t5IkEc": true,
	"28jqwxx3NZ": true,
}

// storefrontTCGIDs are the TCGplayer ids of products whose own id is missing
// or names another card, and win over the feed's: a buylist product whose
// retail twin is out of stock, so the in-stock crawl never reads the id it
// carries, a Prize Pack holofoil listed under its plain card's id or none, a
// Store Championship Maleficent, The List's Aerial Responder written over
// E01's 106 cards, a Foundations Burrog Befuddler whose tag names no set,
// Timeshifts shelved as the plain Modern Horizons, a Beta card carrying a
// Fourth Edition body, an Extra Booster whose every variant reads "(Alternate
// Art)", the two Sun & Moon basic energies the wording lands on the numbered
// row, the War of the Spark Japanese alternate arts written like the English
// cards, and any other listing whose wording alone names several printings.
var storefrontTCGIDs = map[string]int64{
	"S22bO11LL8": 650187,
	"zlv5Rh5Yws": 581243,
	"wIm3oGGMHt": 591659,
	"G5ap3pIVrK": 247301,
	"HO9Xn43HeR": 189781,
	"hNQaDKddqn": 91249,
	"6c6LaIao3V": 91249,
	"zu7Dg2Deih": 87590,
	"DnJRugUEU6": 86653,
	"9HraCFVdWW": 86667,
	"X5CdJBQR8P": 198228,
	"PMcVxol2If": 205307,
	"gLKNEdqR68": 556978,
	"quATEEJYGt": 710859,
	"JPn2ndPXVl": 692132,
	"ElKieZ4NDA": 681871,
	"KIK5JFzleS": 482237,
	"Yxip46Aenk": 239567,
	"EnAPlNWevX": 239569,
	"5ZJp5cHqMD": 240847,
	"fR0Rn37y2C": 240455,
	"Ipk8vt4j5H": 239833,
	"VQcUB8jU1z": 240856,
	"fG8dlI2BUC": 239581,
	"55m80nLGsB": 243684,
	"krdZgLCXgx": 239621,
	"a0eEd1FKyd": 240131,
	"3Wy1FdhlBh": 450467,
	"n32dnon8Vo": 8805,
	"I0RTPoUm1H": 724620,
	"xSf83IQ6Lt": 728077,
	"sdFpeYMiM8": 722645,
	"vf306vEQA2": 724683,
	"Ptm5EncSAL": 724623,
	"ufDa56Eeii": 722644,
	"EDe1Uw6G4F": 723248,
	"gtBuNszvoE": 723138,
	"riQRKpppfW": 723376,
	"DX8IQrIwxK": 724621,
	"qDDiZhz6ye": 127387,
	"C7WaBhkt8w": 127387,
	"0HceS18MjX": 127388,
	"nAZ3GZzuZx": 703844,
	"NB16AWIwJC": 703846,
	"hGmSmZEECK": 189015,
	"2XE6dQzvjJ": 189015,
	"zMW0v1rDDx": 189023,
	"lKIASunba1": 189024,
	"1S5Vz6ADrG": 189024,
}

// resolveProduct names the printing a product is, by the way its game reads
// one. The buylist feed carries no TCGplayer id, but its product shares the
// storefront's id with the retail product of the same card, so it is handed
// the id that product carried. An empty id under a nil error is a product
// the catalog does not carry.
func (gn *Gamenerdz) resolveProduct(mode string, product GNProduct) (string, error) {
	if unmadeProducts[product.ID] {
		return "", nil
	}
	tcgID := product.ProductData.TCGProductID
	if mode == modeRetail {
		gn.retailIDs[product.ID] = tcgID
	} else {
		tcgID = gn.retailIDs[product.ID]
	}
	fixed, ok := storefrontTCGIDs[product.ID]
	if ok {
		tcgID = fixed
	}
	live, found := staleTCGIDs[tcgID]
	if found {
		tcgID = live
	}
	resolve, found := gameResolvers[gn.backend.Game]
	if !found {
		return "", fmt.Errorf("unsupported game %q", gn.backend.Game)
	}
	return resolve(gn, mode, product, tcgID)
}

// unread is what a product whose wording cannot be read answers: nothing
// where it is unsupported, else the error naming it. A reason alone says a
// listing was dropped without saying which, and a bucket nobody can read is
// a bucket nobody empties.
func unread(product GNProduct, err error) error {
	if errors.Is(err, matcher.ErrUnsupported) {
		return nil
	}
	return fmt.Errorf("%s %q: %w", product.ID, product.DisplayName, err)
}

// refuse reports a product its wording places nowhere, unless it is
// unsupported.
func (gn *Gamenerdz) refuse(product GNProduct, err error) {
	if errors.Is(err, matcher.ErrUnsupported) {
		return
	}
	gn.printf("%v", err)
	gn.printf("%s: %q", product.ID, product.DisplayName)
}

// matchByID places a product of a game read by its wording by the TCGplayer
// id its retail record carries, as long as the id names the card the wording
// does and not another number than the one it wrote, and by its wording
// otherwise. Where the two agree on that much the id is right: it names the
// promo the wording files under its set. Wording the matcher calls
// unsupported stays unplaced whatever the id says. It also reports whether
// the id placed the product.
func (gn *Gamenerdz) matchByID(product GNProduct, theCard *matcher.InputCard, tcgID int64) (string, bool, error) {
	idCard := ""
	if tcgID != 0 {
		found, err := gn.backend.MatchIDFinish(strconv.FormatInt(tcgID, 10), product.SelectedFinish)
		if err == nil && storepass.NamesCard(gn.backend, found, product.DisplayName, theCard.Name) && !gn.numberConflicts(found, theCard.Variation) {
			idCard = found
		}
	}
	// The id is read first, since the matcher rewrites the card it is handed.
	cardID, err := gn.backend.Match(theCard)
	if idCard != "" && !errors.Is(err, matcher.ErrUnsupported) {
		return idCard, true, nil
	}
	return cardID, false, err
}

// linkedElsewhere reports whether a product's TCGplayer id names a card its
// display does not, and the number in its sku is not that card's.
func (gn *Gamenerdz) linkedElsewhere(product GNProduct, theCard *matcher.InputCard, tcgID int64) bool {
	if tcgID == 0 {
		return false
	}
	found, err := gn.backend.MatchIDFinish(strconv.FormatInt(tcgID, 10), product.SelectedFinish)
	return err == nil && !storepass.NamesCard(gn.backend, found, product.DisplayName, theCard.Name) && gn.skuConflicts(found, skuSetNumber(product))
}

// rescue places a product the wording turned down where the listing's finish
// settles an aliasing refusal it alone tells apart.
func (gn *Gamenerdz) rescue(product GNProduct, err error) (string, error) {
	tied := finishTiebreak(gn.backend, product, err)
	if tied != "" {
		return tied, nil
	}
	return "", err
}

// resolveMagic answers by the TCGplayer id first. The retail feed carries
// the catalog's own id for nearly every Magic product: the display name is
// the storefront's own wording, and where the two disagree the id is right -
// a name copied from another card, a promo pack printing named as the plain
// one. A buylist product answers with its retail twin's id where that id
// names the card the display does. Anything the id does not place is read by
// its wording, and the retail ids are what that reading is measured against.
// A product whose id names another card than the display does is dropped when
// the number in the product's own sku is not that card's: the storefront
// linked the product to another card's record, price included, and the
// buylist twin carries that record's offer too. A display naming a List
// reprint keeps no id outside The List: the storefront links some of them to
// the printing they were reprinted from.
func resolveMagic(gn *Gamenerdz, mode string, product GNProduct, tcgID int64) (string, error) {
	etched := saysEtched(product)
	if tcgID != 0 {
		foil := strings.EqualFold(product.SelectedFinish, "foil") || nameSaysFoil(product.DisplayName)
		idStr := strconv.FormatInt(tcgID, 10)
		idCard, idErr := gn.backend.GetUUID(gn.backend.ConvertID(matcher.IDSpaceTCGplayer, idStr))
		if idErr == nil && idCard.Etched {
			etched = true
		}
		cardID, err := gn.backend.MatchID(idStr, foil, etched)
		named := err == nil && storepass.NamesCard(gn.backend, cardID, product.DisplayName, magicName(gn.backend, product.DisplayName))
		if err == nil && !named && gn.skuConflicts(cardID, skuNumber(product)) {
			if mode == modeRetail {
				gn.printf("%s %q: dropped, its catalog link names another card", product.ID, product.DisplayName)
			}
			return "", nil
		}
		_, listed := listReprint(gn.backend, product)
		offList := listed && !gn.onTheList(cardID)
		if err == nil && !offList && (mode == modeRetail || named) {
			if foil && mintedRipple(gn.backend, cardID, product.DisplayName) {
				return "", nil
			}
			return cardID, nil
		}
	}

	theCard, err := preprocessMagic(gn.backend, product)
	if err != nil {
		return "", unread(product, err)
	}
	foil := theCard.Foil
	cardID, err := gn.backend.Match(theCard)
	if errors.Is(err, matcher.ErrUnsupported) {
		return "", nil
	} else if err != nil {
		// A body naming another set than the display's known one carries the
		// price of another product, and a letterless product beside its
		// lettered ones names no printing: neither is worth reporting.
		if !foreignBody(gn.backend, product) && !letteredOnly(gn.backend, theCard) {
			gn.refuse(product, err)
		}
		return "", nil
	}

	// The finish a listing names has to be one the printing was sold in.
	// This storefront mints a "-F-" sku beside the plain one whether or not
	// the set ever printed a foil, and where it did not both listings answer
	// with the single printing there is - the minted one carrying a price of
	// its own, which the buylist keeps whenever it is the higher of the two.
	// Nothing else was printed to move it to, so let it go.
	if !finishPrinted(gn.backend, cardID, foil, etched) {
		return "", nil
	}
	if foil && mintedRipple(gn.backend, cardID, product.DisplayName) {
		return "", nil
	}
	return cardID, nil
}

// resolveLorcana reads a product by its id where it names the card, and by
// its wording otherwise.
func resolveLorcana(gn *Gamenerdz, _ string, product GNProduct, tcgID int64) (string, error) {
	theCard, err := preprocessLorcana(product)
	if err != nil {
		return "", unread(product, err)
	}
	foil := theCard.Foil
	cardID, _, err := gn.matchByID(product, theCard, tcgID)
	if err != nil {
		cardID, err = gn.rescue(product, err)
	}
	if err != nil {
		gn.refuse(product, err)
		return "", nil
	}
	// A "(N)" promo number names its printing without saying its finish, so
	// a plain listing can land on a printing that was only ever made foil.
	if !foil && !finishPrinted(gn.backend, cardID, false, false) {
		return "", nil
	}
	// A shelf ending on a foil finish over a card sold in none is a foil of
	// the regular art, which we do not carry: its Panorama is a product of
	// its own.
	if statedFinish(product.DisplayName).Foil && !finishPrinted(gn.backend, cardID, true, false) {
		return "", nil
	}
	return cardID, nil
}

// resolvePokemon reads a product by its id where it names the card, and by
// its wording otherwise, respelled where the storefront's own fails, and keeps
// it only on the shelf and the printing it states. A product linked to another
// card's record, whose sku is not that card's, is dropped: the record's prices
// are the other card's.
func resolvePokemon(gn *Gamenerdz, mode string, product GNProduct, tcgID int64) (string, error) {
	theCard, err := preprocessPokemon(gn.backend, product)
	if err != nil {
		return "", unread(product, err)
	}
	if gn.linkedElsewhere(product, theCard, tcgID) {
		if mode == modeRetail {
			gn.printf("%s %q: dropped, its catalog link names another card", product.ID, product.DisplayName)
		}
		return "", nil
	}
	cardID, _, err := gn.matchByID(product, theCard, tcgID)
	if err != nil && !errors.Is(err, matcher.ErrUnsupported) {
		retried, found := retryPokemon(gn.backend, product, theCard)
		if found {
			cardID, err = retried, nil
		}
	}
	if err != nil {
		cardID, err = gn.rescue(product, err)
	}
	if err != nil {
		gn.refuse(product, err)
		return "", nil
	}
	if gn.leftShelf(cardID, product) {
		return "", nil
	}
	return pokemonStatedPrinting(gn.backend, cardID, product), nil
}

// resolveOnePiece reads a product by its id where it names the card, and by
// its wording otherwise. One without a card code is kept only where it lands
// on a promo leader, and one the wording places outside its shelf is refused.
func resolveOnePiece(gn *Gamenerdz, _ string, product GNProduct, tcgID int64) (string, error) {
	theCard, err := preprocessOnePiece(product)
	if err != nil {
		return "", unread(product, err)
	}
	// The matcher rewrites the card it is handed, so the code is read first.
	code := theCard.Variation
	cardID, byID, err := gn.matchByID(product, theCard, tcgID)
	if err != nil {
		cardID, err = gn.rescue(product, err)
	}
	if err == nil && onePieceCodeless(product.DisplayName) && !landedOnLeader(gn.backend, cardID) {
		err = errors.New("no card code in display name, and no promo leader answers it")
	}
	if err == nil && !byID && gn.leftOnePieceShelf(cardID, product, code) {
		err = errors.New("landed outside the set its shelf names, which prints the card at its code")
	}
	if err != nil {
		gn.refuse(product, err)
		return "", nil
	}
	return cardID, nil
}

// finishTiebreak settles an aliasing refusal between printings that differ
// only in finish, or in a promo the wording does not name: the listing's own
// finish keeps one of them. It answers when exactly one candidate is printed
// in that finish and either every candidate sits at one set and number, or
// the survivor is in the set the storefront shelved the product under; a
// plain Base Set Seel whose body says Shadowless is not one.
func finishTiebreak(b *matcher.Backend, product GNProduct, aliasErr error) string {
	var alias *matcher.AliasingError
	if !errors.As(aliasErr, &alias) {
		return ""
	}
	finish := product.SelectedFinish
	if finish == "" {
		finish = "Normal"
	}
	want := matcher.FinishSlug(finish)

	var kept *matcher.CardObject
	keptID := ""
	sameSpot := true
	var first *matcher.CardObject
	for _, id := range alias.Probe() {
		co, err := b.GetUUID(id)
		if err != nil {
			return ""
		}
		if first == nil {
			first = co
		} else if co.SetCode != first.SetCode || co.Number != first.Number {
			sameSpot = false
		}
		if co.Finish != want {
			continue
		}
		if kept != nil {
			return ""
		}
		kept, keptID = co, id
	}
	if kept == nil {
		return ""
	}
	if sameSpot {
		return keptID
	}
	shelf, err := b.GetSetByName(product.ProductData.SetName)
	if err != nil || !strings.EqualFold(shelf.Code, kept.SetCode) {
		return ""
	}
	return keptID
}

// letteredOnly reports a listing written over a bare number whose set prints
// that card only as two or more lettered variants of the number. The
// storefront lists such a parent beside its lettered products, and it names
// none of them. A promo pack "p" or prerelease "s" is not an art letter.
func letteredOnly(b *matcher.Backend, card *matcher.InputCard) bool {
	number := strings.TrimLeft(card.Variation, "0")
	if number == "" || strings.Trim(number, "0123456789") != "" {
		return false
	}
	set, err := b.GetSetByName(card.Edition)
	if err != nil {
		return false
	}
	lettered := 0
	for _, co := range b.MatchInSet(card.Name, set.Code) {
		if co.Number == number {
			return false
		}
		if strings.TrimRight(co.Number, "abcdefghijklmnoqrtuvwxyz") == number {
			lettered++
		}
	}
	return lettered > 1
}

// mintedRipple reports a foil listing that landed the ripple foil star twin
// of a number printed plain only, without the display naming the ripple. The
// storefront mints a "-F-" sku beside every plain Modern Horizons 3 Commander
// card, and the ripple foil it would stand for is listed under its own name.
func mintedRipple(b *matcher.Backend, cardID, displayName string) bool {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return false
	}
	return strings.HasSuffix(co.Number, "★") && co.HasPromoType(magic.PromoTypeRippleFoil) &&
		!strings.Contains(strings.ToLower(displayName), "ripple")
}

// numberConflicts reports whether the number a variation opens with is not the
// printing's own. Only the digits are compared, so "95" and "095a" agree and
// "98" and "105" do not; a variation or a printing with no digits says nothing.
func (gn *Gamenerdz) numberConflicts(cardID, variation string) bool {
	co, err := gn.backend.GetUUID(cardID)
	if err != nil {
		return false
	}
	fields := strings.Fields(variation)
	if len(fields) == 0 {
		return false
	}
	written, _, _ := strings.Cut(fields[0], "/")
	wrote := storepass.NumberDigits(written)
	return wrote != "" && storepass.NumberDigits(co.Number) != "" && wrote != storepass.NumberDigits(co.Number)
}

// onTheList reports whether a printing is one of The List's.
func (gn *Gamenerdz) onTheList(cardID string) bool {
	co, err := gn.backend.GetUUID(cardID)
	return err == nil && listCodes[co.SetCode]
}

// skuConflicts reports whether the collector number a product's sku wrote is
// not the printing's own. Game Nerdz links some products to another card's
// catalog record, and the id, body and price all come from that record; the
// sku is the product's own. A sku with no number, or a printing with none,
// says nothing.
func (gn *Gamenerdz) skuConflicts(cardID, wrote string) bool {
	co, err := gn.backend.GetUUID(cardID)
	if err != nil {
		return false
	}
	own := storepass.NumberDigits(co.Number)
	return wrote != "" && own != "" && wrote != own
}

// pokemonMiscShelf is the shelf the storefront files its promos under, and
// the name of a set of the catalog's own.
const pokemonMiscShelf = "Miscellaneous Cards & Products"

// leftShelf reports whether a cosmos holo listing on the miscellaneous shelf
// was answered by a printing outside that set. The shelf's cosmos holo promos
// are not the cards they are cut from: a Galarian Zapdos the catalog does not
// carry would take the price of the Evolving Skies card.
func (gn *Gamenerdz) leftShelf(cardID string, product GNProduct) bool {
	if product.ProductData.SetName != pokemonMiscShelf ||
		!strings.Contains(pokemonLabels.Replace(product.DisplayName), "(Cosmos Holo)") {
		return false
	}
	shelf, err := gn.backend.GetSetByName(pokemonMiscShelf)
	if err != nil {
		return false
	}
	co, err := gn.backend.GetUUID(cardID)
	return err == nil && co.SetCode != shelf.Code
}

// leftOnePieceShelf reports whether a One Piece listing landed outside the
// set its shelf names while that set prints the card at the listing's code:
// a reprint the wording labels the way another set files its own printing.
func (gn *Gamenerdz) leftOnePieceShelf(cardID string, product GNProduct, code string) bool {
	shelf, err := gn.backend.GetSetByName(product.ProductData.SetName)
	if err != nil {
		return false
	}
	co, err := gn.backend.GetUUID(cardID)
	if err != nil || co.SetCode == shelf.Code {
		return false
	}
	return len(gn.backend.MatchInSetNumber(co.Name, shelf.Code, code)) > 0
}

// finishPrinted reports whether the printing a product resolved to was sold in
// the finish the product names. An id the catalog cannot place says nothing
// either way and is left alone.
func finishPrinted(b *matcher.Backend, cardID string, foil, etched bool) bool {
	co, err := b.GetUUID(cardID)
	if err != nil {
		return true
	}
	switch {
	case etched:
		return co.HasFinish(matcher.FinishEtched)
	case foil:
		return co.HasFinish(matcher.FinishFoil)
	}
	return co.HasFinish(matcher.FinishNonfoil)
}

// release decides the products the crawl held back, now that it has been
// everywhere. A body naming a set the display name does not is this
// storefront's own shelf code where the product's other finish carries the
// same body - a promo pack is coded "ppm21" where the name writes PPM21, on
// both of them, and a Special Guest keeps its own code under either name -
// and a body belonging to another product where the two finishes disagree
// about it. Game Nerdz resolves a body by matching a product's number
// against other skus as a substring, so MTG-WOE-199-WC5VKQJZA2 takes the
// body, the price and the finish of MTG-MOC-103-QXUYX199FD, whose hash
// happens to spell 199. The twin escapes because its own sku string does not
// match, and that is what makes the pair worth comparing. The products whose
// finish field is the only thing saying foil are held for the same reason,
// and read against the price of their foil sibling.
func (gn *Gamenerdz) release(mode string, state *crawlState) {
	var dropped int
	for _, held := range state.held {
		product, ok := state.settle(held)
		if !ok {
			dropped++
			continue
		}
		err := gn.processProduct(mode, product)
		if err != nil {
			gn.printf("process error: %s", err.Error())
		}
	}
	state.held = nil
	if dropped > 0 {
		gn.printf("%s dropped %d products whose body belongs to another", mode, dropped)
	}
}

// settle reads a held product against the rest of the crawl: it is not a
// product at all where its body belongs to another one, and it is plain
// where its finish field says foil but its price is not its foil sibling's.
func (state *crawlState) settle(product GNProduct) (GNProduct, bool) {
	family := skuFamily(product)
	if len(state.bodies[family]) > 1 {
		return product, false
	}
	price, found := state.foilPrices[family]
	if doubtfulFoil(product) && found && price != product.Price {
		product.SelectedFinish = "nonfoil"
	}
	return product, true
}

// crawlState is what one mode's crawl accumulates for the products it holds
// back.
type crawlState struct {
	// A product whose body names a set its own display name does not is
	// held back until the crawl has been everywhere: what tells a body
	// belonging to another product from a shelf this storefront simply
	// codes its own way is whether the finish twin beside it carries the
	// same body. See release.
	bodies map[string]map[string]bool
	held   []GNProduct
	// What a product's own foil sibling is priced at, by sku family. A
	// product whose finish field alone says foil waits for it too: see
	// doubtfulFoil.
	foilPrices map[string]float64
}

func (gn *Gamenerdz) scrape(ctx context.Context, mode string) error {
	state := &crawlState{
		bodies:     map[string]map[string]bool{},
		foilPrices: map[string]float64{},
	}
	crawler := storepass.Crawler{
		Client:         gn.client,
		MaxConcurrency: gn.maxConcurrency,
		Logf:           gn.printf,
	}
	seen, err := crawler.Crawl(ctx, mode, func(product GNProduct) {
		if gn.admit(product, state) {
			state.held = append(state.held, product)
			return
		}
		err := gn.processProduct(mode, product)
		if err != nil {
			gn.printf("process error: %s", err.Error())
		}
	})
	if err != nil {
		return err
	}
	gn.release(mode, state)
	gn.printf("%s processed %d products", mode, seen)
	if mode == modeBuylist {
		gn.dropUnbought()
	}

	return nil
}

// dropUnbought removes the cards the store makes no NM offer on. Each grade
// is a product of its own, so only the whole crawl says whether a card has
// one, and the store buys nothing of a card it does not buy near mint.
func (gn *Gamenerdz) dropUnbought() {
	var dropped int
	for cardID, entries := range gn.buylist {
		if entries[0].Conditions != mtgban.NM {
			delete(gn.buylist, cardID)
			dropped++
		}
	}
	gn.printf("buylist dropped %d cards with no NM offer", dropped)
}

// admit notes what a Magic product tells the crawl about the others, and
// reports whether it has to wait until the crawl has been everywhere.
func (gn *Gamenerdz) admit(product GNProduct, state *crawlState) bool {
	if gn.backend.Game != matcher.GameMagic {
		return false
	}
	family := skuFamily(product)
	if family == "" {
		return false
	}
	if state.bodies[family] == nil {
		state.bodies[family] = map[string]bool{}
	}
	state.bodies[family][strings.ToLower(string(product.ProductData.Set))] = true
	if skuMarker(product) == "F" {
		state.foilPrices[family] = product.Price
	}
	return !bodyNamesOwnSet(product) || doubtfulFoil(product)
}

// Load fetches everything this scraper offers. See mtgban.Scraper.
func (gn *Gamenerdz) Load(ctx context.Context) error {
	var errs []error

	if !gn.disableRetail {
		err := gn.scrape(ctx, modeRetail)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrInventoryLoad, err))
		} else {
			gn.inventoryDate = time.Now()
		}
	}

	if !gn.disableBuylist {
		err := gn.scrape(ctx, modeBuylist)
		if err != nil {
			errs = append(errs, fmt.Errorf("%w: %w", mtgban.ErrBuylistLoad, err))
		} else {
			gn.buylistDate = time.Now()
		}
	}

	return errors.Join(errs...)
}

// Inventory returns what Load collected. See mtgban.Seller.
func (gn *Gamenerdz) Inventory() mtgban.InventoryRecord {
	return gn.inventory
}

// Buylist returns what Load collected. See mtgban.Vendor.
func (gn *Gamenerdz) Buylist() mtgban.BuylistRecord {
	return gn.buylist
}

// Info describes this scraper. See mtgban.Scraper.
func (gn *Gamenerdz) Info() (info mtgban.ScraperInfo) {
	info.Name = "Game Nerdz"
	info.Shorthand = "GN"
	info.Family = "GN"
	info.InventoryTimestamp = &gn.inventoryDate
	info.BuylistTimestamp = &gn.buylistDate
	// The storefront quotes its buylist in cash and pays 25% over it in
	// store credit, a ratio its own feed restates on every offer.
	info.CreditMultiplier = 1.25
	info.Game = gn.backend.Game
	return
}
