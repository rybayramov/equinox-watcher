package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// State remembers when each listing URL was first and last seen, so new adverts can be flagged.
type State struct {
	Seen map[string]SeenEntry `json:"seen"`
}

type SeenEntry struct {
	FirstSeen time.Time `json:"first_seen"`
	LastSeen  time.Time `json:"last_seen"`
}

func LoadState(path string) (*State, error) {
	st := &State{Seen: map[string]SeenEntry{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, st); err != nil {
		return nil, err
	}
	if st.Seen == nil {
		st.Seen = map[string]SeenEntry{}
	}
	return st, nil
}

// Mark flags listings not seen before and refreshes last-seen; entries unseen for `retain` are pruned.
// firstRun suppresses the 🆕 flag when there is no history yet, to avoid marking everything as new.
func (s *State) Mark(listings []Listing, now time.Time, retain time.Duration) {
	firstRun := len(s.Seen) == 0
	for i := range listings {
		e, ok := s.Seen[listings[i].URL]
		if !ok {
			e.FirstSeen = now
			listings[i].IsNew = !firstRun
		}
		e.LastSeen = now
		s.Seen[listings[i].URL] = e
	}
	for u, e := range s.Seen {
		if now.Sub(e.LastSeen) > retain {
			delete(s.Seen, u)
		}
	}
}

func (s *State) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
