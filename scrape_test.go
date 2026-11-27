package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const turboFixture = `<html><body>
<div class="products">
 <div class="products-i">
  <a class="products-i__link" href="/autos/111-chevrolet-equinox?ref=vip"></a>
  <div class="products-i__price"><div class="product-price">24 500 $</div></div>
  <div class="products-i__name">Chevrolet Equinox</div>
  <div class="products-i__attributes">2022, 1.5 L, 38&nbsp;000 km</div>
  <div class="products-i__datetime">Bakı, bugün 10:15</div>
 </div>
 <div class="products-i">
  <a class="products-i__link" href="/autos/222-chevrolet-equinox"></a>
  <div class="products-i__price">15 000 $</div>
  <div class="products-i__name">Chevrolet Equinox</div>
  <div class="products-i__attributes">2019, 1.5 L, 90 000 km</div>
 </div>
 <div class="products-i">
  <a class="products-i__link" href="/autos/333-chevrolet-malibu"></a>
  <div class="products-i__price">20 000 $</div>
  <div class="products-i__name">Chevrolet Malibu</div>
  <div class="products-i__attributes">2023, 1.5 L, 10 000 km</div>
 </div>
 <div class="products-i">
  <a class="products-i__link" href="/autos/444-chevrolet-equinox"></a>
  <div class="products-i__price">28 900 AZN</div>
  <div class="products-i__name">Chevrolet Equinox</div>
  <div class="products-i__attributes">2021, 2.0 L, 55 000 km</div>
 </div>
</div></body></html>`

func turboSource(u string) Source {
	return Source{Name: "turbo.az", Enabled: true, URL: u, BaseURL: "https://turbo.az", MaxPages: 1,
		Card: ".products-i", Link: "a.products-i__link", Title: ".products-i__name",
		Price: ".products-i__price", Attrs: ".products-i__attributes", Date: ".products-i__datetime"}
}

func TestParseFiltersModelAndYear(t *testing.T) {
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(turboFixture))
	sc := &Scraper{MinYear: 2021, Keyword: "equinox"}
	cards, ls := sc.ParseDocument(turboSource(""), doc)
	if cards != 4 {
		t.Fatalf("cards=%d want 4", cards)
	}
	if len(ls) != 2 {
		t.Fatalf("matched=%d want 2: %+v", len(ls), ls)
	}
	if ls[0].URL != "https://turbo.az/autos/111-chevrolet-equinox" || ls[0].Year != 2022 ||
		ls[0].Mileage != "38 000 km" || ls[0].Price != "24 500 $" {
		t.Fatalf("bad listing: %+v", ls[0])
	}
}

func TestStateMarksNewAfterFirstRun(t *testing.T) {
	st := &State{Seen: map[string]SeenEntry{}}
	now := time.Now()
	first := []Listing{{URL: "a"}}
	st.Mark(first, now, time.Hour)
	if first[0].IsNew {
		t.Fatal("first run must not flag everything as new")
	}
	second := []Listing{{URL: "a"}, {URL: "b"}}
	st.Mark(second, now.Add(time.Minute), time.Hour)
	if second[0].IsNew || !second[1].IsNew {
		t.Fatalf("got %+v", second)
	}
}

func TestBuildMessagesSplitsAndWarns(t *testing.T) {
	var ls []Listing
	for i := 0; i < 200; i++ {
		ls = append(ls, Listing{Source: "turbo.az", URL: "https://turbo.az/autos/" + strings.Repeat("x", 20), Year: 2022, Price: "20 000 $"})
	}
	msgs := BuildMessages(ls, []SourceResult{{Source: "tap.az", Cards: 0}}, 2021, time.Now())
	if len(msgs) < 2 {
		t.Fatalf("expected split, got %d", len(msgs))
	}
	for _, m := range msgs {
		if len(m) > 4096 {
			t.Fatalf("message too long: %d", len(m))
		}
	}
	if !strings.Contains(msgs[len(msgs)-1], "tap.az") {
		t.Fatal("missing health warning")
	}
}

func TestEndToEndWithFakeServers(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") != "" {
			w.Write([]byte("<html></html>"))
			return
		}
		w.Write([]byte(turboFixture))
	}))
	defer site.Close()
	var got []string
	tgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.URL.Path != "/botTOKEN/sendMessage" || r.Form.Get("chat_id") != "-100" {
			w.WriteHeader(400)
			w.Write([]byte(`{"ok":false,"description":"bad"}`))
			return
		}
		got = append(got, r.Form.Get("text"))
		w.Write([]byte(`{"ok":true}`))
	}))
	defer tgSrv.Close()

	src := turboSource(site.URL + "/autos")
	src.MaxPages = 3
	sc := &Scraper{Client: site.Client(), Delay: time.Millisecond, MinYear: 2021, Keyword: "equinox", UserAgent: "test"}
	r := sc.Run(context.Background(), src)
	if r.Err != nil || len(r.Listings) != 2 {
		t.Fatalf("run: %+v", r)
	}
	tg := &Telegram{Client: tgSrv.Client(), APIBase: tgSrv.URL, Token: "TOKEN", ChatID: "-100"}
	for _, m := range BuildMessages(r.Listings, []SourceResult{r}, 2021, time.Now()) {
		if err := tg.Send(context.Background(), m); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], "aktiv elanlar: <b>2</b>") {
		t.Fatalf("telegram got: %q", got)
	}
}
