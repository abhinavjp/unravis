package capture

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Retention of saved results.
const (
	KeepPerKind   = 20                  // newest results kept of each kind
	KeepFor       = 30 * 24 * time.Hour // and none older than this
	maxResultSize = 256 << 10           // a result larger than this is not read
	filePrefix    = "capture-"
)

// Store is the folder the results live in. Write and Trust come from the caller, because on Windows the folder is the Blackbox's
// administrator-locked public folder: a result is written owned by the administrators and a reader believes only such a file.
type Store struct {
	Dir string
	// Write writes one file atomically. nil means the ordinary write.
	Write func(path string, data []byte) error
	// Trust says whether the file at path may be believed. nil means yes.
	Trust func(path string) error
}

// ErrNoStore is a PC with no folder for results. ErrNotFound is an id with no result.
var (
	ErrNoStore  = errors.New("this PC has no folder for capture results")
	ErrNotFound = errors.New("there is no capture result with that id")
)

func (s Store) path(id string) string { return filepath.Join(s.Dir, filePrefix+id+".json") }

// Save writes res and then applies the retention.
func (s Store) Save(res SavedCapture, now time.Time) error {
	if s.Dir == "" {
		return ErrNoStore
	}
	if !ValidID(res.ID) {
		return errors.New("capture: bad result id")
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	write := s.Write
	if write == nil {
		write = func(p string, d []byte) error { return os.WriteFile(p, d, 0o644) } //nolint:gosec // a result holds nothing private and every account reads it
	}
	if err := write(s.path(res.ID), append(data, '\n')); err != nil {
		return err
	}
	s.prune(now)
	return nil
}

// ids lists the ids that have a file, newest first.
func (s Store) ids() []string {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, filePrefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		if id := strings.TrimSuffix(strings.TrimPrefix(name, filePrefix), ".json"); ValidID(id) {
			out = append(out, id)
		}
	}
	// The time is the same fixed-width text in every id, after the kind.
	sort.Slice(out, func(i, j int) bool {
		return stamp(out[i]) > stamp(out[j]) || (stamp(out[i]) == stamp(out[j]) && out[i] < out[j])
	})
	return out
}

func stamp(id string) string { return id[strings.IndexByte(id, '-')+1:] }

func kindOf(id string) string { return id[:strings.IndexByte(id, '-')] }

// prune deletes results past the retention. Best effort.
func (s Store) prune(now time.Time) {
	// A write cut short by a crash leaves its temporary file beside the results.
	if left, err := filepath.Glob(filepath.Join(s.Dir, filePrefix+"*.json.tmp-*")); err == nil {
		for _, p := range left {
			_ = os.Remove(p)
		}
	}
	oldest := now.Add(-KeepFor).UTC().Format("20060102T150405Z")
	seen := map[string]int{}
	for _, id := range s.ids() {
		seen[kindOf(id)]++
		if seen[kindOf(id)] > KeepPerKind || stamp(id) < oldest {
			_ = os.Remove(s.path(id))
		}
	}
}

// Read returns the result with that id; "latest", "latest-network" and "latest-defender" name the newest one.
func (s Store) Read(id string) (SavedCapture, error) {
	if s.Dir == "" {
		return SavedCapture{}, ErrNoStore
	}
	if kind, ok := strings.CutPrefix(id, "latest"); ok {
		kind = strings.TrimPrefix(kind, "-")
		id = ""
		for _, have := range s.ids() {
			if kind == "" || kindOf(have) == kind {
				id = have
				break
			}
		}
	}
	if !ValidID(id) {
		return SavedCapture{}, ErrNotFound
	}
	p := s.path(id)
	if s.Trust != nil {
		if _, err := os.Lstat(p); err != nil {
			return SavedCapture{}, ErrNotFound
		}
		if err := s.Trust(p); err != nil {
			return SavedCapture{}, errors.New("the capture result is not a file the administrators wrote, so it is not shown")
		}
	}
	f, err := os.Open(p) //nolint:gosec // the name is built from a checked id
	if err != nil {
		return SavedCapture{}, ErrNotFound
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxResultSize+1))
	if err != nil || len(data) > maxResultSize {
		return SavedCapture{}, errors.New("the capture result cannot be read")
	}
	var res SavedCapture
	if err := json.Unmarshal(data, &res); err != nil || res.ID != id || res.Kind != kindOf(id) {
		return SavedCapture{}, errors.New("the capture result is damaged")
	}
	return res, nil
}

// SavedSummary is one line of the list of results.
type SavedSummary struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	StartedUTC string `json:"startedUtc"`
	Seconds    int    `json:"seconds"`
	State      string `json:"state"`
	Say        string `json:"say"`
}

// List returns the readable results, newest first.
func (s Store) List() []SavedSummary {
	out := []SavedSummary{}
	for _, id := range s.ids() {
		if res, err := s.Read(id); err == nil {
			out = append(out, SavedSummary{ID: res.ID, Kind: res.Kind, StartedUTC: res.StartedUTC, Seconds: res.Seconds, State: res.State, Say: res.Say})
		}
	}
	return out
}

// HowToStart is the one way a capture starts, said by every door that only reads.
const HowToStart = "A capture is started by a person on the server itself, from PowerShell opened as administrator: " +
	"unravis-blackbox capture network --seconds 30, or unravis-blackbox capture defender --seconds 30. " +
	"It cannot be started from here."

// Overview is what the reading doors return: the list, the newest result of each kind in full, and how a capture is started.
type Overview struct {
	Captures   []SavedSummary `json:"captures"`
	Network    *SavedCapture  `json:"network,omitempty"`  // the newest network capture
	Defender   *SavedCapture  `json:"defender,omitempty"` // the newest Defender capture
	HowToStart string         `json:"howToStart"`
}

// Overview reads the store once for the doors.
func (s Store) Overview() Overview {
	o := Overview{Captures: s.List(), HowToStart: HowToStart}
	if r, err := s.Read("latest-" + KindNetwork); err == nil {
		o.Network = &r
	}
	if r, err := s.Read("latest-" + KindDefender); err == nil {
		o.Defender = &r
	}
	return o
}
