package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// The events table of the web "What happened" view reads eventProviders: one row per source, with the everyday word, the
// meaning and the first and last time, all from the fixed table. Two rows that differ only in the source both stay.
func TestBL1141SeriesServesSourceWordsForTheEventsTable(t *testing.T) {
	ans := seriesWithProviders(t)
	var storage, clock *bbSeriesEventID
	for i, e := range ans.EventProviders {
		if e.EventID != 129 {
			continue
		}
		switch e.ProviderName {
		case "storvsc":
			storage = &ans.EventProviders[i]
		case "Microsoft-Windows-Time-Service":
			clock = &ans.EventProviders[i]
		}
	}
	if storage == nil || clock == nil {
		t.Fatalf("event 129 from two sources is not two rows: %+v", ans.EventProviders)
	}
	if storage.Channel != clock.Channel || storage.Level != clock.Level {
		t.Fatalf("the two rows should differ only in the source: %+v %+v", storage, clock)
	}
	if storage.ProviderPlain != "Storage driver" || clock.ProviderPlain != "Windows clock" {
		t.Errorf("everyday words = %q and %q", storage.ProviderPlain, clock.ProviderPlain)
	}
	if storage.Meaning == "" || clock.Meaning == "" || storage.Meaning == clock.Meaning {
		t.Errorf("meanings = %q and %q", storage.Meaning, clock.Meaning)
	}
	if storage.FirstAt == nil || storage.LastAt == nil {
		t.Errorf("the storage row has no time: %+v", storage)
	}
	if storage.ProviderLabel != "" {
		t.Errorf("a named source needs no label, got %q", storage.ProviderLabel)
	}
}

// The two codes without a name carry their word, an older line carries nothing, and the website worker events have a meaning.
func TestBL1141SourceWordsOfUnnamedAndOlderRows(t *testing.T) {
	at := time.Date(2026, 12, 1, 8, 0, 15, 0, time.UTC)
	was := blackbox.EventProviderCode("Microsoft-Windows-WAS")
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, []blackbox.Sample{{T: at, Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{
		{Channel: 1, EventID: 129, Level: 3, Count: 1, T: at},
		{Channel: 1, Provider: blackbox.EventProviderUnread, EventID: 129, Level: 3, Count: 1, T: at},
		{Channel: 1, Provider: blackbox.EventProviderUnlisted, EventID: 129, Level: 3, Count: 1, T: at},
		{Channel: 1, Provider: was, EventID: 5011, Level: 3, Count: 1, T: at},
	}}}}, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: at.Add(-time.Minute), End: at.Add(10 * time.Minute)}, 60)
	got := map[uint8]bbSeriesEventID{}
	for _, e := range ans.EventProviders {
		got[e.Provider] = e
	}
	if len(got) != 4 {
		t.Fatalf("rows = %+v", ans.EventProviders)
	}
	if e := got[0]; e.ProviderName != "" || e.ProviderPlain != "" || e.ProviderLabel != "" || e.Meaning != "" {
		t.Errorf("an older line says a source: %+v", e)
	}
	if e := got[blackbox.EventProviderUnread]; e.ProviderLabel != "source not read" {
		t.Errorf("unread label = %q", e.ProviderLabel)
	}
	if e := got[blackbox.EventProviderUnlisted]; e.ProviderLabel != "unlisted source" {
		t.Errorf("unlisted label = %q", e.ProviderLabel)
	}
	if e := got[was]; e.ProviderPlain != "Website workers" || e.Meaning != "A website worker failed, restarted or was stopped" {
		t.Errorf("website worker row = %+v", e)
	}
}

// Server details reads the watched paths from the facts route: each fixed path with its everyday name, a path added in the
// settings without its text, and a link or an unreadable path never as missing (BL-1178).
func TestBL1178FactsRouteServesTheWatchedPathsForServerDetails(t *testing.T) {
	b := newBBEnv(t, nil)
	addedPath := `D:\Private\customer-name\app.log` // winok: a string handed to a pure function, never opened as a file
	b.world.put(share, bbRec("web-f", func(r *simRec) {
		factsRec(r)
		fixed := blackbox.FixedPaths()
		r.Paths = func(t time.Time) *blackbox.PathsGroup {
			if t.Minute() != 0 || t.Second() != 0 {
				return nil
			}
			return &blackbox.PathsGroup{Paths: []blackbox.PathFact{
				{Path: fixed[0], Exists: true, Dir: true, ModT: t.Unix()},
				{Path: fixed[1]},
				{Path: fixed[6], Err: "link"},
				{Path: fixed[8], Err: "access denied"},
				{Path: addedPath, Exists: true, Size: 4096, ModT: t.Unix()},
			}}
		}
	}))
	it := b.mustAdd(share, "")
	win := `{"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"}`
	res := b.post("/api/blackbox/"+it.ID+"/facts", win)
	if res.Code != http.StatusOK {
		t.Fatalf("facts = %d %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), "customer-name") {
		t.Fatalf("the text of an added path was served: %s", res.Body)
	}
	var ans bbFactsAnswer
	decodeBody(t, res, &ans)
	if len(ans.Paths) != 5 || ans.PathsAt == nil {
		t.Fatalf("paths = %+v at %v", ans.Paths, ans.PathsAt)
	}
	p := ans.Paths
	if p[0].Title != "Web server error log" || !p[0].LogFolder || !p[0].Exists || !p[0].Folder || p[0].ModTime == nil {
		t.Errorf("found folder = %+v", p[0])
	}
	if p[1].Title != "Failed web request traces" || p[1].Exists || p[1].Problem != "" {
		t.Errorf("not found = %+v", p[1])
	}
	if p[2].Problem != "link" || p[3].Problem != "unreadable" || p[2].Title == "" || p[3].Title == "" {
		t.Errorf("could not be read = %+v %+v", p[2], p[3])
	}
	if !p[4].Added || p[4].Name != "added path 1" || p[4].Title != "" || p[4].Bytes != 4096 {
		t.Errorf("added path = %+v", p[4])
	}
	raw, err := json.Marshal(ans.Paths[1])
	if err != nil || strings.Contains(string(raw), "logFolder\":false") {
		t.Errorf("JSON = %s (%v)", raw, err)
	}

	// A recording with facts and no paths block (the collector is off, or an older recorder): no paths, no time.
	b2 := newBBEnv(t, nil)
	b2.world.put(share, bbRec("web-f", func(r *simRec) { factsRec(r) }))
	it2 := b2.mustAdd(share, "")
	res = b2.post("/api/blackbox/"+it2.ID+"/facts", win)
	var none bbFactsAnswer
	decodeBody(t, res, &none)
	if none.Missing || none.Paths != nil || none.PathsAt != nil || strings.Contains(res.Body.String(), `"paths"`) {
		t.Fatalf("no paths block should leave paths out: %s", res.Body)
	}
}

// Every fixed path has an everyday name, so the screen never shows a bare path as its own title.
func TestBL1178EveryFixedPathHasATitle(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range blackbox.FixedPaths() {
		title, _ := blackbox.FixedPathTitle(strings.ToUpper(p))
		if title == "" || seen[title] {
			t.Errorf("%s: title %q is empty or used twice", p, title)
		}
		seen[title] = true
	}
	if title, logs := blackbox.FixedPathTitle(`D:\other`); title != "" || logs { // winok: a string handed to a pure function, never opened as a file
		t.Errorf("an unknown path has a title: %q", title)
	}
}
