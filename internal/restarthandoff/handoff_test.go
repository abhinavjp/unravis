package restarthandoff

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	base  = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	token = strings.Repeat("a1B2", 12) // 48 visible characters
)

func TestWriteThenTakeGivesTheSameAddressAndSessionOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := Write(path, 51234, token, base, nil); err != nil {
		t.Fatal(err)
	}
	rec, ok := Take(path, base.Add(time.Minute))
	if !ok || rec.Port != 51234 || rec.Token != token {
		t.Fatalf("Take = %+v, %v", rec, ok)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the record must be gone after Take: %v", err)
	}
	if _, ok := Take(path, base.Add(time.Minute)); ok {
		t.Fatal("a handoff is used at most once")
	}
}

func TestTakeIgnoresAndDeletesAnExpiredRecordSoALaterStartNeverReusesAnOldSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := Write(path, 51234, token, base, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok := Take(path, base.Add(Life)); ok {
		t.Fatal("an expired record must not be used")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an expired record must still be deleted")
	}
}

func TestTakeRejectsBadRecords(t *testing.T) {
	good := `"port":51234,"token":"` + token + `","expires":"2026-12-02T10:05:00Z"`
	cases := map[string]string{
		"not json":          `{{{`,
		"port zero":         `{"port":0,"token":"` + token + `","expires":"2026-12-02T10:05:00Z"}`,
		"port too big":      `{"port":70000,"token":"` + token + `","expires":"2026-12-02T10:05:00Z"}`,
		"short token":       `{"port":51234,"token":"short","expires":"2026-12-02T10:05:00Z"}`,
		"space in token":    `{"port":51234,"token":"` + strings.Repeat("a b ", 12) + `","expires":"2026-12-02T10:05:00Z"}`,
		"no expiry":         `{"port":51234,"token":"` + token + `"}`,
		"expiry too far on": `{"port":51234,"token":"` + token + `","expires":"2027-12-02T10:05:00Z"}`,
		"oversized":         `{` + good + `,"pad":"` + strings.Repeat("x", maxRecordBytes) + `"}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), FileName)
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, ok := Take(path, base); ok {
				t.Fatal("a bad record must not be used")
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("a bad record must still be deleted")
			}
		})
	}
	if _, ok := Take(filepath.Join(t.TempDir(), "missing.json"), base); ok {
		t.Fatal("a missing record is not a handoff")
	}
}

func TestWriteRefusesAnUnusablePortOrTokenAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	for _, c := range []struct {
		port  int
		token string
	}{{0, token}, {65536, token}, {51234, "short"}, {51234, ""}} {
		if err := Write(path, c.port, c.token, base, nil); err == nil {
			t.Fatalf("Write(%d, %q) must fail", c.port, c.token)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("nothing may be left behind: %v", entries)
	}
}

func TestWriteRestrictsTheFileBeforeTheTokenGoesInAndWritesNothingWhenThatFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	var seenSize int64 = -1
	err := Write(path, 51234, token, base, func(file string) error {
		info, statErr := os.Stat(file)
		if statErr != nil {
			return statErr
		}
		seenSize = info.Size()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if seenSize != 0 {
		t.Fatalf("the file held %d bytes when it was restricted: the token must go in after", seenSize)
	}
	Remove(path)
	failing := func(string) error { return errors.New("no acl") }
	if err := Write(path, 51234, token, base, failing); err == nil {
		t.Fatal("a file that cannot be restricted must not be written")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("no file with the token may remain: %v", entries)
	}
}
