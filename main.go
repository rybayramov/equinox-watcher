// Command equinox-watcher collects active Chevrolet Equinox (2021+) adverts from Baku
// classifieds sites and posts a digest to a Telegram group.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func main() {
	sourcesPath := flag.String("sources", env("SOURCES_FILE", "sources.json"), "sources config")
	statePath := flag.String("state", env("STATE_FILE", "state/seen.json"), "state file")
	dryRun := flag.Bool("dry-run", env("DRY_RUN", "false") == "true", "print instead of sending")
	flag.Parse()

	minYear, err := strconv.Atoi(env("MIN_YEAR", "2021"))
	if err != nil {
		log.Fatalf("MIN_YEAR: %v", err)
	}
	token, chatID := os.Getenv("TELEGRAM_BOT_TOKEN"), os.Getenv("TELEGRAM_CHAT_ID")
	if !*dryRun && (token == "" || chatID == "") {
		log.Fatal("TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID must be set (or use -dry-run)")
	}

	raw, err := os.ReadFile(*sourcesPath)
	if err != nil {
		log.Fatalf("read sources: %v", err)
	}
	var sources []Source
	if err := json.Unmarshal(raw, &sources); err != nil {
		log.Fatalf("parse sources: %v", err)
	}

	loc, err := time.LoadLocation("Asia/Baku")
	if err != nil {
		loc = time.FixedZone("AZT", 4*3600)
	}
	now := time.Now().In(loc)

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	client := &http.Client{Timeout: 30 * time.Second}
	sc := &Scraper{
		Client:    client,
		UserAgent: env("USER_AGENT", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36"),
		Delay:     3 * time.Second,
		MinYear:   minYear,
		Keyword:   strings.ToLower(env("MODEL_KEYWORD", "equinox")),
	}

	var results []SourceResult
	byURL := map[string]Listing{}
	okSources := 0
	for _, src := range sources {
		if !src.Enabled {
			continue
		}
		if strings.Contains(src.URL, "REPLACE_ME") {
			log.Printf("[%s] skipped: url still contains REPLACE_ME", src.Name)
			results = append(results, SourceResult{Source: src.Name, Err: fmt.Errorf("sources.json-da URL konfiqurasiya edilməyib")})
			continue
		}
		r := sc.Run(ctx, src)
		log.Printf("[%s] cards=%d matched=%d err=%v", src.Name, r.Cards, len(r.Listings), r.Err)
		if r.Err == nil && r.Cards > 0 {
			okSources++
		}
		for _, l := range r.Listings {
			if _, dup := byURL[l.URL]; !dup {
				byURL[l.URL] = l
			}
		}
		results = append(results, r)
	}

	listings := make([]Listing, 0, len(byURL))
	for _, l := range byURL {
		listings = append(listings, l)
	}

	st, err := LoadState(*statePath)
	if err != nil {
		log.Fatalf("load state: %v", err)
	}
	st.Mark(listings, now, 30*24*time.Hour)

	// New first, then newest model year, then URL for a stable order.
	sort.Slice(listings, func(i, j int) bool {
		a, b := listings[i], listings[j]
		if a.IsNew != b.IsNew {
			return a.IsNew
		}
		if a.Year != b.Year {
			return a.Year > b.Year
		}
		return a.URL < b.URL
	})

	msgs := BuildMessages(listings, results, minYear, now)

	if *dryRun {
		for i, m := range msgs {
			fmt.Printf("----- message %d/%d -----\n%s\n", i+1, len(msgs), m)
		}
	} else {
		tg := &Telegram{Client: client, APIBase: env("TELEGRAM_API_BASE", "https://api.telegram.org"), Token: token, ChatID: chatID}
		for _, m := range msgs {
			if err := tg.Send(ctx, m); err != nil {
				log.Fatalf("send: %v", err) // state not saved => next run retries the same "new" items
			}
			time.Sleep(1 * time.Second)
		}
	}

	// Only persist state when at least one source worked, so a blocked run doesn't wipe history.
	if okSources > 0 && !*dryRun {
		if err := st.Save(*statePath); err != nil {
			log.Fatalf("save state: %v", err)
		}
	}
	if okSources == 0 {
		log.Println("no source returned data; failing the run so it is visible in Actions")
		os.Exit(2)
	}
}
