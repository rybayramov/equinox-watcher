package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const telegramLimit = 4000 // API hard limit is 4096; keep headroom for safety

type Telegram struct {
	Client  *http.Client
	APIBase string // https://api.telegram.org (overridable for tests)
	Token   string
	ChatID  string
}

func (t *Telegram) Send(ctx context.Context, text string) error {
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", strings.TrimRight(t.APIBase, "/"), t.Token)
	form := url.Values{
		"chat_id":                  {t.ChatID},
		"text":                     {text},
		"parse_mode":               {"HTML"},
		"disable_web_page_preview": {"true"},
	}
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := t.Client.Do(req)
		if err != nil {
			if attempt == 3 {
				return err
			}
			time.Sleep(time.Duration(attempt) * 2 * time.Second)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		var r struct {
			OK          bool   `json:"ok"`
			Description string `json:"description"`
			Parameters  struct {
				RetryAfter int `json:"retry_after"`
			} `json:"parameters"`
		}
		_ = json.Unmarshal(body, &r)
		if r.OK {
			return nil
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			time.Sleep(time.Duration(r.Parameters.RetryAfter+1) * time.Second)
			continue
		}
		// Never log the token: the endpoint is deliberately not included in the error.
		return fmt.Errorf("telegram: HTTP %d: %s", resp.StatusCode, r.Description)
	}
	return fmt.Errorf("telegram: retries exhausted")
}

func esc(s string) string { return html.EscapeString(s) }

// BuildMessages renders the digest and splits it into Telegram-sized chunks on line boundaries.
func BuildMessages(listings []Listing, results []SourceResult, minYear int, now time.Time) []string {
	newCount := 0
	for _, l := range listings {
		if l.IsNew {
			newCount++
		}
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("🚙 <b>Chevrolet Equinox %d+</b> — aktiv elanlar: <b>%d</b> (yeni: <b>%d</b>)",
		minYear, len(listings), newCount))
	lines = append(lines, "🕒 "+now.Format("02.01.2006 15:04")+" (Bakı)")
	lines = append(lines, "")

	if len(listings) == 0 {
		lines = append(lines, "Hazırda uyğun elan tapılmadı.")
	}
	for _, l := range listings {
		mark := "•"
		if l.IsNew {
			mark = "🆕"
		}
		parts := []string{fmt.Sprintf("<b>%d</b>", l.Year)}
		if l.Price != "" {
			parts = append(parts, esc(l.Price))
		}
		if l.Mileage != "" {
			parts = append(parts, esc(l.Mileage))
		}
		if l.Date != "" {
			parts = append(parts, esc(l.Date))
		}
		lines = append(lines, fmt.Sprintf(`%s %s — <a href="%s">%s</a>`,
			mark, strings.Join(parts, " · "), esc(l.URL), esc(l.Source)))
	}

	var warn []string
	for _, r := range results {
		switch {
		case r.Err != nil:
			warn = append(warn, fmt.Sprintf("⚠️ %s: xəta — %s", esc(r.Source), esc(r.Err.Error())))
		case r.Cards == 0:
			warn = append(warn, fmt.Sprintf("⚠️ %s: heç bir elan kartı oxunmadı (selector köhnəlib və ya sayt bloklayıb)", esc(r.Source)))
		}
	}
	if len(warn) > 0 {
		lines = append(lines, "")
		lines = append(lines, warn...)
	}

	var msgs []string
	var b strings.Builder
	for _, ln := range lines {
		if b.Len()+len(ln)+1 > telegramLimit && b.Len() > 0 {
			msgs = append(msgs, b.String())
			b.Reset()
		}
		b.WriteString(ln)
		b.WriteByte('\n')
	}
	if b.Len() > 0 {
		msgs = append(msgs, strings.TrimRight(b.String(), "\n"))
	}
	return msgs
}
