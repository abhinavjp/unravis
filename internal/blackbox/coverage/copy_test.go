package coverage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBL1005PulledThroughReadsRecord(t *testing.T) {
	for _, kind := range []string{"good", "missing", "damaged", "oversized", "link", "zero", "future"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, recordName)
			data := fmt.Sprintf(`{"finished":%q}`, time.Now().UTC().Add(-time.Minute).Format(time.RFC3339))
			switch kind {
			case "missing":
			case "damaged":
				data = "{"
			case "oversized":
				data = strings.Repeat("x", maxRecord+1)
			case "zero":
				data = `{"finished":"0001-01-01T00:00:00Z"}`
			case "future":
				data = fmt.Sprintf(`{"finished":%q}`, time.Now().UTC().Add(10*time.Minute).Format(time.RFC3339))
			case "link":
				target := filepath.Join(dir, "target")
				if err := os.WriteFile(target, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("cannot create symlink: %v", err)
				}
			}
			if kind != "missing" && kind != "link" {
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, ok := PulledThrough(dir, time.Now())
			if ok != (kind == "good") || ok && got.Location() != time.UTC {
				t.Fatalf("%v %v", got, ok)
			}
		})
	}
}

// The pull time is believed only when it can have made this copy, and the sentence is the approved one (BL-1185).
func TestBL1185CopyIsBelievedOnlyWhenItCanBeTrue(t *testing.T) {
	now := time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC)
	pulled := time.Date(2026, 12, 6, 13, 10, 0, 0, time.FixedZone("x", 4*3600)) // 09:10 UTC
	at := func(d time.Duration) *time.Time { v := pulled.Add(d); return &v }
	for _, c := range []struct {
		name           string
		pulled, newest *time.Time
		say            string
	}{
		{"just recorded", &pulled, at(-2 * time.Minute), "Saved copy. Last pulled 6 Dec 09:10 UTC."},
		{"stopped before the pull", &pulled, at(-20 * time.Minute), "Saved copy. Last pulled 6 Dec 09:10 UTC. The recorder had stopped."},
		{"server clock a little ahead", &pulled, at(5 * time.Minute), "Saved copy. Last pulled 6 Dec 09:10 UTC."},
		{"older than the newest sample", &pulled, at(5*time.Minute + time.Second), ""},
		{"long before any recording", &time.Time{}, at(0), ""},
		{"year one", func() *time.Time { v := time.Date(1, 1, 2, 0, 0, 0, 0, time.UTC); return &v }(), at(0), ""},
		{"future", func() *time.Time { v := now.Add(6 * time.Minute); return &v }(), at(0), ""},
		{"nothing recorded", &pulled, nil, ""},
		{"no pull", nil, at(0), ""},
	} {
		got := NewCopy(c.pulled, c.newest, now)
		if (got == nil) != (c.say == "") || got != nil && (got.Say != c.say || !got.PulledThrough.Equal(pulled) || got.PulledThrough.Location() != time.UTC) {
			t.Errorf("%s: %+v", c.name, got)
		}
		if want := now; got == nil && !got.AsOf(now).Equal(want) {
			t.Errorf("%s: not a copy, so it is judged now", c.name)
		}
	}
	if c := NewCopy(&pulled, at(0), now.AddDate(1, 0, 0)); c == nil || c.Say != "Saved copy. Last pulled 6 Dec 2026 09:10 UTC." {
		t.Errorf("a copy of another year names the year: %+v", c)
	}
}

// Whatever lies in the record, an old recording is judged at a time that leaves it old, and the read does not fail.
func TestBL1185HostileRecordNeverMakesAnOldCopyFresh(t *testing.T) {
	now := time.Now().UTC()
	newest := now.Add(-6 * time.Hour)
	for name, data := range map[string]string{
		"empty": "", "array": "[]", "null": "null", "number": `{"finished":1}`, "words": `{"finished":"yesterday"}`,
		"huge year": `{"finished":"99999-01-01T00:00:00Z"}`, "next century": `{"finished":"2126-01-01T00:00:00Z"}`,
		"before the recording": `{"finished":"1970-01-01T00:00:00Z"}`, "year zero": `{"finished":"0000-01-01T00:00:00Z"}`,
		"now": fmt.Sprintf(`{"finished":%q}`, now.Format(time.RFC3339)),
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, recordName), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		c := CopyOf(dir, &newest, now)
		if v := RowVerdict(Input{Type: TypeHost, Last: &newest, Heartbeat: &newest, Now: c.AsOf(now)}); v.Status != Stopped || !v.Stale {
			t.Errorf("%s: %+v judged %+v", name, c, v)
		}
	}
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, recordName), 0700); err != nil {
		t.Fatal(err)
	}
	if c := CopyOf(dir, &newest, now); c != nil {
		t.Errorf("a folder is no record: %+v", c)
	}
}
