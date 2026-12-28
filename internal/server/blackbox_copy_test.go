package server

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
)

func bbWritePull(t *testing.T, dir string, finished time.Time) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pull-record.json"), []byte(fmt.Sprintf(`{"finished":%q}`, finished.UTC().Format(time.RFC3339))), 0o600); err != nil {
		t.Fatal(err)
	}
}

// BL-1185: the list tells the other doors when a copied folder was pulled; a live folder, the recorder on this PC and a place read over the
// network never carry it.
func TestBL1185ListFactsCarryThePullTime(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	last, pulled := now.Add(-6*time.Hour), now.Add(-6*time.Hour+2*time.Minute)
	copied, live := t.TempDir(), t.TempDir()
	bbWritePull(t, copied, pulled)
	hub := &blackboxHub{deps: BlackboxDeps{Now: func() time.Time { return now }}}
	look := bbLook{Reading: &blackbox.Reading{Manifest: blackbox.Manifest{LastSample: &last}}}
	for _, c := range []struct {
		name string
		e    bbsaved.Entry
		copy bool
	}{
		{"copied folder", bbsaved.Entry{Kind: blackbox.LocFolder, Location: copied}, true},
		{"live folder", bbsaved.Entry{Kind: blackbox.LocFolder, Location: live}, false},
		{"this PC", bbsaved.Entry{Kind: blackbox.LocFolder, Location: copied, ThisPC: true}, false},
		{"over the network", bbsaved.Entry{Kind: "url", Location: copied}, false},
	} {
		f := hub.item(c.e, look).Facts
		if (f.PulledThrough != nil) != c.copy || c.copy && !f.PulledThrough.Equal(pulled) {
			t.Errorf("%s: %v", c.name, f.PulledThrough)
		}
		st := hub.savedState(c.e, blackbox.StateInfo{State: blackbox.SRunningLate, Label: "late"}, &last)
		if (st.Label == "Pulled copy") != c.copy {
			t.Errorf("%s: state %+v", c.name, st)
		}
	}
}

func TestBL1185CoverageWindowRouteSaysSavedCopy(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	b := newBBEnv(t, nil)
	folder := filepath.Join(t.TempDir(), "rec-a")
	b.world.put(folder, bbRec("web-a", nil))
	if res := b.add(folder, ""); res.Code != http.StatusOK && res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	it := b.list().Items[0]
	path := "/api/blackbox/" + it.ID + "/coverage-window"
	body := jb(map[string]any{"from": invT0, "to": invT0.Add(time.Hour)})
	if res := b.post(path, body); res.Code != http.StatusOK || strings.Contains(res.Body.String(), `"copy"`) {
		t.Fatalf("live: %d %s", res.Code, res.Body)
	}
	bbWritePull(t, folder, it.Facts.LastSample.Add(2*time.Minute))
	if res := b.post(path, body); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"say":"Saved copy. Last pulled `) {
		t.Errorf("copy: %d %s", res.Code, res.Body)
	}
	last := it.Facts.LastSample.UTC()
	bbWritePull(t, folder, last) // the test clock stands 10 seconds after the last sample, so this pull is before it
	late := jb(map[string]any{"from": last.Add(-time.Hour), "to": last.Add(time.Hour)})
	if res := b.post(path, late); res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"clampedToPull":true`) {
		t.Errorf("a window past the pull: %d %s", res.Code, res.Body)
	}
}
