package restarthandoff

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

var (
	base   = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	secret = strings.Repeat("a1B2", 12) // 48 visible characters
)

func TestWriteThenTakeGivesTheSameAddressAndSecretOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
		t.Fatal(err)
	}
	rec, ok := Take(path, base.Add(time.Minute))
	if !ok || rec.Port != 51234 || rec.Secret != secret {
		t.Fatalf("Take = %+v, %v", rec, ok)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the record must be gone after Take: %v", err)
	}
	if _, ok := Take(path, base.Add(time.Minute)); ok {
		t.Fatal("a handoff is used at most once")
	}
}

func TestTakeIgnoresAndDeletesAnExpiredRecordSoALaterStartNeverReusesAnOldSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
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
	good := `"port":51234,"secret":"` + secret + `","expires":"2026-12-02T10:02:00Z"`
	cases := map[string]string{ //nolint:gosec // fake test tokens
		"not json":          `{{{`,
		"port zero":         `{"port":0,"secret":"` + secret + `","expires":"2026-12-02T10:02:00Z"}`,
		"port too big":      `{"port":70000,"secret":"` + secret + `","expires":"2026-12-02T10:02:00Z"}`,
		"short secret":      `{"port":51234,"secret":"short","expires":"2026-12-02T10:02:00Z"}`,
		"space in secret":   `{"port":51234,"secret":"` + strings.Repeat("a b ", 12) + `","expires":"2026-12-02T10:02:00Z"}`,
		"no expiry":         `{"port":51234,"secret":"` + secret + `"}`,
		"expiry too far on": `{"port":51234,"secret":"` + secret + `","expires":"2027-12-02T10:05:00Z"}`,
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

func TestWriteRefusesAnUnusablePortOrSecretAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	for _, c := range []struct {
		port   int
		secret string
	}{{0, secret}, {65536, secret}, {51234, "short"}, {51234, ""}} {
		if err := Write(path, c.port, c.secret, base, nil); err == nil {
			t.Fatalf("Write(%d, %q) must fail", c.port, c.secret)
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("nothing may be left behind: %v", entries)
	}
}

func TestWriteRestrictsTheFileBeforeTheSecretGoesInAndWritesNothingWhenThatFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	var seenSize int64 = -1
	err := Write(path, 51234, secret, base, func(file string) error {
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
		t.Fatalf("the file held %d bytes when it was restricted: the secret must go in after", seenSize)
	}
	Remove(path)
	failing := func(string) error { return errors.New("no acl") }
	if err := Write(path, 51234, secret, base, failing); err == nil {
		t.Fatal("a file that cannot be restricted must not be written")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("no file with the secret may remain: %v", entries)
	}
}

// swapFileOps replaces the rename and remove steps for one test and puts them back after it.
func swapFileOps(t *testing.T, rename func(from, to string) error, remove func(string) error) {
	t.Helper()
	oldRename, oldRemove := renameFile, removeFile
	if rename != nil {
		renameFile = rename
	}
	if remove != nil {
		removeFile = remove
	}
	t.Cleanup(func() { renameFile, removeFile = oldRename, oldRemove })
}

func TestTakeNeverLeavesAReadableRecordWhenTheDeleteFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
		t.Fatal(err)
	}
	swapFileOps(t, nil, func(string) error { return errors.New("the file is locked") })
	rec, ok := Take(path, base.Add(time.Second))
	if !ok || rec.Secret != secret {
		t.Fatalf("the first start takes the record: %+v %v", rec, ok)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the record must not stay at its own name when it cannot be deleted: a second start would adopt it")
	}
	if _, ok := Take(path, base.Add(2*time.Second)); ok {
		t.Fatal("a second start must find no record")
	}
}

func TestTakeSweepsAClaimedRecordAnEarlierStartCouldNotDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	left := filepath.Join(dir, claimPrefix+"deadbeef00000000.json") // no readable time: old
	if err := os.WriteFile(left, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := Take(path, base); ok {
		t.Fatal("nothing to take")
	}
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Fatal("a leftover claimed record must be swept")
	}
}

func TestTakeWithAFailedClaimGivesNoRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
		t.Fatal(err)
	}
	swapFileOps(t, func(string, string) error { return errors.New("access denied") }, nil)
	if _, ok := Take(path, base.Add(time.Second)); ok {
		t.Fatal("a record that cannot be claimed must not be used")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the record that could not be claimed is deleted when it can be")
	}
}

func TestOnlyOneOfManyStartsClaimsTheRecord(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
		t.Fatal(err)
	}
	const starts = 16
	won := make(chan bool, starts)
	for i := 0; i < starts; i++ {
		go func() { _, ok := Take(path, base.Add(time.Second)); won <- ok }()
	}
	winners := 0
	for i := 0; i < starts; i++ {
		if <-won {
			winners++
		}
	}
	if winners > 1 {
		t.Fatalf("%d starts took the same record", winners)
	}
}

func TestWriteLeavesNoOldRecordWhenTheRenameOntoItFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := Write(path, 40000, secret, base.Add(-time.Hour), nil); err != nil {
		t.Fatal(err)
	}
	swapFileOps(t, func(string, string) error { return errors.New("the file is locked by another program") }, nil)
	if err := Write(path, 51234, secret, base, nil); err == nil {
		t.Fatal("the rename failed, so Write must say so")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a stale record must not remain for the next start to adopt")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("no temporary file may remain: %v", entries)
	}
}

func TestRemoveExpiredKeepsALiveRecordAndDeletesAnExpiredOrBrokenOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
		t.Fatal(err)
	}
	RemoveExpired(path, base.Add(time.Second))
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a record still in its life stays")
	}
	RemoveExpired(path, base.Add(Life))
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an expired record is deleted")
	}
	if err := os.WriteFile(path, []byte(`{{{`), 0o600); err != nil {
		t.Fatal(err)
	}
	RemoveExpired(path, base)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a broken record is deleted")
	}
	RemoveExpired(path, base) // nothing there: no panic
}

func TestRecordLifeIsShort(t *testing.T) {
	if Life > 3*time.Minute {
		t.Fatalf("a record left by a cancelled update must not outlive about two minutes, got %v", Life)
	}
}

func TestTakeSweepsLeftoverTempFilesAndOldClaimsButNeverAFreshClaim(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	old := base.Add(-time.Hour)
	mk := func(name string, mtime time.Time) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return p
	}
	staleTemp := mk(".restart-111.tmp", old)
	freshTemp := mk(".restart-222.tmp", base.Add(-Life/2)) // a write in progress
	staleClaim := mk(claimPrefix+strconv.FormatInt(base.Add(-time.Minute).Unix(), 10)+"-aa.json", base)
	freshClaim := mk(claimPrefix+strconv.FormatInt(base.Add(-3*time.Second).Unix(), 10)+"-bb.json", base) // another start's, begun just now
	if _, ok := Take(path, base); ok {
		t.Fatal("nothing to take")
	}
	for _, gone := range []string{staleTemp, staleClaim} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s should have been swept", filepath.Base(gone))
		}
	}
	for _, kept := range []string{freshTemp, freshClaim} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s is young and may belong to another start, but was deleted", filepath.Base(kept))
		}
	}
}

func TestAClaimMadeByTakeIsNotSweptByAnotherStartThatBeginsRightAfter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := Write(path, 51234, secret, base, nil); err != nil {
		t.Fatal(err)
	}
	claimed, err := claim(path, base)
	if err != nil {
		t.Fatal(err)
	}
	sweepLeftovers(dir, base.Add(2*time.Second))
	if _, err := os.Stat(claimed); err != nil {
		t.Fatal("a claim two seconds old belongs to a start that may still be reading it")
	}
	sweepLeftovers(dir, base.Add(claimGrace))
	if _, err := os.Stat(claimed); !os.IsNotExist(err) {
		t.Fatal("a claim older than the grace is a leftover and goes")
	}
}
