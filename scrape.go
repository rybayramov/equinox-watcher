package main

import (
	"context"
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

// Source describes one classifieds site and the CSS selectors used to read its listing cards.
type Source struct {
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	URL      string `json:"url"`
	BaseURL  string `json:"base_url"`
	MaxPages int    `json:"max_pages"`
	Card     string `json:"card"`
	Link     string `json:"link"`
	Title    string `json:"title"`
	Price    string `json:"price"`
	Attrs    string `json:"attrs"`
	Date     string `json:"date"`
}

// Listing is one normalised advert.
type Listing struct {
	Source  string `json:"source"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	Price   string `json:"price"`
	Year    int    `json:"year"`
	Mileage string `json:"mileage"`
	Date    string `json:"date"`
	IsNew   bool   `json:"-"`
}

// SourceResult carries what one source produced, including health info for alerting.
type SourceResult struct {
	Source   string
	Cards    int // raw cards parsed (0 => selectors likely outdated or site blocked us)
	Listings []Listing
	Err      error
}

var (
	yearRe    = regexp.MustCompile(`\b(19[89]\d|20[0-4]\d)\b`)
	mileageRe = regexp.MustCompile(`(?i)([\d\s\x{00a0}]+)\s*km`)
	spaceRe   = regexp.MustCompile(`\s+`)
)

func clean(s string) string {
	return strings.TrimSpace(spaceRe.ReplaceAllString(strings.ReplaceAll(s, " ", " "), " "))
}

type Scraper struct {
	Client    *http.Client
	UserAgent string
	Delay     time.Duration
	MinYear   int
	Keyword   string // lower-case model keyword, e.g. "equinox"
}

func (s *Scraper) fetch(ctx context.Context, u string) (*goquery.Document, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "az,ru;q=0.8,en;q=0.6")
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, u)
	}
	return goquery.NewDocumentFromReader(io.LimitReader(resp.Body, 10<<20))
}

func pageURL(raw string, page int) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if page > 1 {
		q := u.Query()
		q.Set("page", strconv.Itoa(page))
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

// ParseDocument extracts listings from one results page. Exported for tests.
func (s *Scraper) ParseDocument(src Source, doc *goquery.Document) (cards int, out []Listing) {
	base, _ := url.Parse(src.BaseURL)
	doc.Find(src.Card).Each(func(_ int, card *goquery.Selection) {
		cards++
		linkSel := card.Find(src.Link).First()
		if src.Link == "" || linkSel.Length() == 0 {
			linkSel = card.Filter("a")
		}
		href, ok := linkSel.Attr("href")
		if !ok || href == "" {
			return
		}
		ref, err := url.Parse(href)
		if err != nil {
			return
		}
		abs := ref.String()
		if base != nil {
			abs = base.ResolveReference(ref).String()
		}
		abs = strings.SplitN(abs, "?", 2)[0] // drop tracking params so dedup is stable

		title := clean(card.Find(src.Title).First().Text())
		attrs := ""
		if src.Attrs != "" {
			attrs = clean(card.Find(src.Attrs).First().Text())
		}
		hay := strings.ToLower(title + " " + attrs + " " + abs)
		if !strings.Contains(hay, s.Keyword) {
			return
		}
		year := 0
		if m := yearRe.FindString(attrs + " " + title); m != "" {
			year, _ = strconv.Atoi(m)
		}
		if year < s.MinYear { // unknown year (0) is excluded on purpose: requirement is strictly 2021+
			return
		}
		mileage := ""
		if m := mileageRe.FindStringSubmatch(attrs); m != nil {
			mileage = clean(m[1]) + " km"
		}
		l := Listing{
			Source:  src.Name,
			URL:     abs,
			Title:   title,
			Price:   clean(card.Find(src.Price).First().Text()),
			Year:    year,
			Mileage: mileage,
		}
		if src.Date != "" {
			l.Date = clean(card.Find(src.Date).First().Text())
		}
		out = append(out, l)
	})
	return cards, out
}

func (s *Scraper) Run(ctx context.Context, src Source) SourceResult {
	res := SourceResult{Source: src.Name}
	pages := src.MaxPages
	if pages < 1 {
		pages = 1
	}
	for p := 1; p <= pages; p++ {
		if p > 1 {
			select {
			case <-ctx.Done():
				res.Err = ctx.Err()
				return res
			case <-time.After(s.Delay):
			}
		}
		u, err := pageURL(src.URL, p)
		if err != nil {
			res.Err = err
			return res
		}
		doc, err := s.fetch(ctx, u)
		if err != nil {
			if p == 1 {
				res.Err = err
			}
			return res
		}
		n, ls := s.ParseDocument(src, doc)
		res.Cards += n
		res.Listings = append(res.Listings, ls...)
		if n == 0 {
			break // past the last page
		}
	}
	return res
}
