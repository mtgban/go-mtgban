package arcanafrisia

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	baseURL    = "https://buylist.arcanafrisia.com"
	buylistURL = baseURL + "/buylist.csv"
	setsURL    = baseURL + "/buy/sets"
)

// Card is one offer of the buylist, from a set page or from the feed.
type Card struct {
	Name            string
	SetCode         string
	CollectorNumber string
	ScryfallID      string
	TCGplayerID     string
	Condition       string
	Finish          string
	PriceEUR        float64
	BuyLimit        int
	Language        string
	URL             string
}

func get(ctx context.Context, client *http.Client, link string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return nil, err
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: unexpected status %s", link, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

func getDocument(ctx context.Context, client *http.Client, link string) (*goquery.Document, error) {
	body, err := get(ctx, client, link)
	if err != nil {
		return nil, err
	}
	return goquery.NewDocumentFromReader(bytes.NewReader(body))
}

// GetBuylist downloads the published buylist feed. The server stops it after
// about a minute, so it may hold only part of the list, and a cut between two
// records cannot be told. It also reports a cut inside a record, in which case
// only the complete records are returned.
func GetBuylist(ctx context.Context, client *http.Client) ([]Card, bool, error) {
	// Bust any cache in front of the feed so the daily scrape gets a fresh copy
	body, err := get(ctx, client, buylistURL+"?v="+strconv.FormatInt(time.Now().Unix(), 10))
	if err != nil {
		return nil, false, err
	}
	return parseBuylist(body)
}

// parseBuylist reads a buylist body. The server stops the response after about
// a minute wherever it is, so the text after the last newline is a partial
// record and is dropped, which the returned bool reports; no field in the feed
// holds a newline.
func parseBuylist(body []byte) ([]Card, bool, error) {
	// Discard a possible UTF-8 BOM before it trips up the csv parser
	body = bytes.TrimPrefix(body, []byte("\ufeff"))
	end := bytes.LastIndexByte(body, '\n')
	if end < 0 {
		return nil, false, errors.New("could not read csv header")
	}
	cut := end < len(body)-1

	reader := csv.NewReader(bytes.NewReader(body[:end+1]))

	header, err := reader.Read()
	if err != nil {
		return nil, false, fmt.Errorf("could not read csv header: %w", err)
	}
	column := map[string]int{}
	for i, name := range header {
		column[name] = i
	}

	var cards []Card
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, err
		}

		price, err := strconv.ParseFloat(record[column["unit_price_eur"]], 64)
		if err != nil {
			continue
		}
		limit, _ := strconv.Atoi(record[column["buy_limit"]])

		cards = append(cards, Card{
			Name:            record[column["card_name"]],
			SetCode:         record[column["set_code"]],
			CollectorNumber: record[column["collector_number"]],
			ScryfallID:      record[column["scryfall_id"]],
			TCGplayerID:     record[column["tcgplayer_id"]],
			Condition:       record[column["condition"]],
			Finish:          record[column["finish"]],
			PriceEUR:        price,
			BuyLimit:        limit,
			Language:        record[column["language"]],
			URL:             record[column["card_url"]],
		})
	}

	return cards, cut, nil
}

// getSets returns the path of every set page listed on the sets index.
func getSets(ctx context.Context, client *http.Client) ([]string, error) {
	doc, err := getDocument(ctx, client, setsURL)
	if err != nil {
		return nil, err
	}
	return parseSets(doc)
}

// parseSets reads the sets index, failing when it lists fewer sets than it
// says it has.
func parseSets(doc *goquery.Document) ([]string, error) {
	var sets []string
	doc.Find("a.af-public-set-tile").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		sets = append(sets, href)
	})

	total, err := countBefore(doc.Find(".af-public-set-hero div").Text(), setCountRe)
	if err != nil {
		return nil, err
	}
	if len(sets) != total {
		return nil, fmt.Errorf("%d sets listed out of %d", len(sets), total)
	}
	return sets, nil
}

var (
	setCountRe      = regexp.MustCompile(`([\d,]+)\s+sets? available`)
	printingCountRe = regexp.MustCompile(`([\d,]+)\s+English printings?`)
	scryfallImageRe = regexp.MustCompile(`/([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})\.`)
	copiesRe        = regexp.MustCompile(`^Up to (\d+) cop(?:y|ies)$`)
)

// countBefore reads the number re captures in text, thousands separators and all.
func countBefore(text string, re *regexp.Regexp) (int, error) {
	match := re.FindStringSubmatch(text)
	if match == nil {
		return 0, fmt.Errorf("no count found in %q", text)
	}
	return strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
}

// getSet walks the pages of one set until every printing it counts is read,
// and returns the offers on them.
func getSet(ctx context.Context, client *http.Client, path string) ([]Card, error) {
	var cards []Card
	seen := 0
	for page := 1; ; page++ {
		link := baseURL + path + "?page=" + strconv.Itoa(page)
		doc, err := getDocument(ctx, client, link)
		if err != nil {
			return nil, err
		}
		offers, listed, total, err := parseSetPage(doc)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", link, err)
		}
		cards = append(cards, offers...)

		seen += listed
		if seen >= total {
			return cards, nil
		}
		if listed == 0 {
			return nil, fmt.Errorf("%s: %d printings read out of %d", link, seen, total)
		}
	}
}

// parseSetPage reads one page of a set: the offers on it, how many printings
// it lists, bought or not, and how many the whole set has. Each printing shows
// a single offer, the NM one where it is bought; its other grades and finish
// are only on its own page.
func parseSetPage(doc *goquery.Document) ([]Card, int, int, error) {
	total, err := countBefore(doc.Find(".af-public-set-hero div").Text(), printingCountRe)
	if err != nil {
		return nil, 0, 0, err
	}

	var cards []Card
	printings := doc.Find("a.af-public-set-card")
	for i := range printings.Nodes {
		s := printings.Eq(i)
		if s.AttrOr("data-buy-status", "") != "BUYING" {
			continue
		}

		href := s.AttrOr("href", "")
		price := s.Find(".af-public-set-card__offer strong").Text()
		details := s.Find(".af-public-set-card__offer small").Text()

		// "NM · non-foil · Up to 10 copies"
		fields := strings.Split(details, " · ")
		if len(fields) != 3 {
			return nil, 0, 0, fmt.Errorf("unreadable offer %q for %s", details, href)
		}
		finish := fields[1]
		switch finish {
		case "non-foil":
			finish = "normal"
		case "foil":
		default:
			return nil, 0, 0, fmt.Errorf("unknown finish %q for %s", finish, href)
		}
		copies := copiesRe.FindStringSubmatch(fields[2])
		if copies == nil {
			return nil, 0, 0, fmt.Errorf("unreadable limit %q for %s", fields[2], href)
		}
		limit, err := strconv.Atoi(copies[1])
		if err != nil {
			return nil, 0, 0, err
		}

		// Prices are written as "€ 1.234,56"
		amount := strings.TrimSpace(strings.TrimPrefix(price, "€"))
		amount = strings.ReplaceAll(amount, ".", "")
		priceEUR, err := strconv.ParseFloat(strings.ReplaceAll(amount, ",", "."), 64)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("unreadable price %q for %s", price, href)
		}

		card := Card{
			Name:      s.Find("h2").Text(),
			Condition: fields[0],
			Finish:    finish,
			PriceEUR:  priceEUR,
			BuyLimit:  limit,
			Language:  "EN",
			URL:       baseURL + href,
		}
		// The picture is Scryfall's, named by the printing's id
		image := scryfallImageRe.FindStringSubmatch(s.Find("img").AttrOr("src", ""))
		if image != nil {
			card.ScryfallID = image[1]
		}
		// "/card/<set>/<number>/<name>?..."
		link, err := url.Parse(href)
		if err != nil {
			return nil, 0, 0, err
		}
		parts := strings.Split(link.Path, "/")
		if len(parts) > 3 {
			card.SetCode, card.CollectorNumber = parts[2], parts[3]
		}
		cards = append(cards, card)
	}

	return cards, printings.Length(), total, nil
}
