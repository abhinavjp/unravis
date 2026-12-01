package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

var redisStatusT0 = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func newStatusGroup(t *testing.T, f *redisFake) (*redisGroup, Config) {
	t.Helper()
	cfg := redisTestConfig(t, "")
	g, err := newRedisGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.(*redisGroup).Close() })
	return g.(*redisGroup), cfg
}

func collectAt(t *testing.T, g *redisGroup, now time.Time) *RedisGroup {
	t.Helper()
	v, err := g.Collect(now, 15)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*RedisGroup)
}

func statusBytes(t *testing.T, cfg Config) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(cfg.Folder, RedisStatusFile))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// plant replaces the status file with text the group would never write, so a later rewrite is visible.
func plant(t *testing.T, cfg Config, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cfg.Folder, RedisStatusFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRedisStatusWrittenOnlyOnChange(t *testing.T) {
	f := newRedisFake(t)
	g, cfg := newStatusGroup(t, f)
	collectAt(t, g, redisStatusT0)
	st := ReadRedisStatus(cfg.Folder, redisStatusT0)
	if st.State != RedisOK || st.VersionMajor != 3 || st.HasCredential || st.LastOK == nil {
		t.Fatalf("first write: %+v", st)
	}
	const marker = `{"planted":true}`
	plant(t, cfg, marker)
	for i := 1; i <= 10; i++ { // ten more unchanged samples: nothing is written
		collectAt(t, g, redisStatusT0.Add(time.Duration(i)*15*time.Second))
	}
	if got := string(statusBytes(t, cfg)); got != marker {
		t.Fatalf("an unchanged state rewrote the file: %s", got)
	}

	// A saved credential flips hasCredential; it is noticed within a minute and written.
	if err := bbredis.SaveCredential(RedisDataDir(cfg.Folder), "", "pw-1", xorSealer{}); err != nil {
		t.Fatal(err)
	}
	collectAt(t, g, redisStatusT0.Add(4*time.Minute))
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0.Add(4*time.Minute)); !st.HasCredential || st.State != RedisOK {
		t.Fatalf("after saving a credential: %+v", st)
	}

	// A change of state is written at once.
	plant(t, cfg, marker)
	f.mu.Lock()
	f.password = "needed-now"
	f.mu.Unlock()
	now := redisStatusT0.Add(4*time.Minute + 15*time.Second)
	if s := collectAt(t, g, now); s.State == RedisOK {
		t.Fatalf("the server wanted a password but the sample says %q", s.State)
	}
	if st := ReadRedisStatus(cfg.Folder, now); st.State == RedisOK || st.State == RedisWordUnknown {
		t.Fatalf("a change of state was not written: %+v", st)
	}
}

func TestRedisStatusGoesStaleAfterThreeRewrites(t *testing.T) {
	cfg := redisTestConfig(t, "")
	doc := func(at time.Time) string {
		return `{"state":"ok","redisVersionMajor":7,"hasCredential":true,"writtenAt":"` + at.UTC().Format(time.RFC3339) + `"}`
	}
	plant(t, cfg, doc(redisStatusT0))
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0.Add(redisStatusMaxAge-time.Minute)); st.State != RedisOK {
		t.Fatalf("a file inside three rewrites should be read: %+v", st)
	}
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0.Add(4*time.Hour)); st.State != RedisWordUnknown {
		t.Fatalf("a file four hours old said %q", st.State)
	}
}

func TestRedisStatusFailedWriteIsRetriedOnNextSample(t *testing.T) {
	f := newRedisFake(t)
	g, cfg := newStatusGroup(t, f)
	target := filepath.Join(cfg.Folder, RedisStatusFile)
	if err := os.Mkdir(target, 0o700); err != nil { // the rename cannot replace a folder
		t.Fatal(err)
	}
	collectAt(t, g, redisStatusT0)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	collectAt(t, g, redisStatusT0.Add(15*time.Second)) // same state: only a retry writes
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0.Add(15*time.Second)); st.State != RedisOK {
		t.Fatalf("the failed write was not retried: %+v", st)
	}
}

func TestRedisStatusHoldsNoSecretOrUser(t *testing.T) {
	const user, pw = "marker-user-7f3a91", "marker-pass-c5d20e" //nolint:gosec // test values, not real credentials
	f := newRedisFake(t)
	f.password, f.user = pw, user
	g, cfg := newStatusGroup(t, f)
	if err := bbredis.SaveCredential(RedisDataDir(cfg.Folder), user, pw, xorSealer{}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		collectAt(t, g, redisStatusT0.Add(time.Duration(i)*time.Minute))
	}
	raw := statusBytes(t, cfg)
	text := string(raw)
	escaped, _ := json.Marshal(cfg.Folder)
	for _, bad := range []string{user, pw, cfg.Folder, strings.Trim(string(escaped), `"`), RedisDataDir(cfg.Folder), filepath.Base(cfg.Folder), "127.0.0.1"} {
		if strings.Contains(text, bad) {
			t.Fatalf("the status file holds %q: %s", bad, text)
		}
	}
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0.Add(3*time.Minute)); st.State != RedisOK || !st.HasCredential {
		t.Fatalf("the file should say ok with a credential saved: %+v", st)
	}
}

func TestRedisStatusAtomicAndCapped(t *testing.T) {
	f := newRedisFake(t)
	g, cfg := newStatusGroup(t, f)
	collectAt(t, g, redisStatusT0)
	fi, err := os.Lstat(filepath.Join(cfg.Folder, RedisStatusFile))
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > redisStatusMaxBytes/4 {
		t.Fatalf("status file: %v %v", fi, err)
	}
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0); st.State != RedisOK {
		t.Fatalf("read back: %+v", st)
	}

	// A write that cannot finish (the target is a folder) is silent and leaves no temp file behind.
	if err := os.Remove(filepath.Join(cfg.Folder, RedisStatusFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cfg.Folder, RedisStatusFile), 0o700); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.password = "needed-now"
	f.mu.Unlock()
	if s := collectAt(t, g, redisStatusT0.Add(time.Minute)); s.State == RedisOK {
		t.Fatalf("expected a change of state, got %q", s.State)
	}
	left, _ := filepath.Glob(filepath.Join(cfg.Folder, "redis-status-*.tmp"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
	if st := ReadRedisStatus(cfg.Folder, redisStatusT0.Add(time.Minute)); st.State != RedisWordUnknown {
		t.Fatalf("a folder is not a status file: %+v", st)
	}
}

func TestRedisStatusReadRefusesBadFiles(t *testing.T) {
	now := redisStatusT0
	good := `{"state":"ok","lastOK":"2026-11-26T11:59:00Z","redisVersionMajor":7,"hasCredential":true,"writtenAt":"2026-11-26T11:59:30Z"}`
	cases := []struct{ name, body string }{
		{"bad json", `{"state":"ok",`},
		{"unknown state word", strings.Replace(good, `"ok"`, `"evil"`, 1)},
		{"unknown field", strings.Replace(good, `"state"`, `"path":"C:\\x","state"`, 1)},
		{"trailing data", good + `{}`},
		{"missing state", `{"redisVersionMajor":7,"hasCredential":true,"writtenAt":"2026-11-26T11:59:30Z"}`},
		{"missing writtenAt", `{"state":"ok","redisVersionMajor":7,"hasCredential":true}`},
		{"negative version", strings.Replace(good, `:7,`, `:-1,`, 1)},
		{"lastOK in the future", strings.Replace(good, `11:59:00Z`, `13:00:00Z`, 1)},
		{"written over 24 hours ago", strings.Replace(good, `"writtenAt":"2026-11-26T11:59:30Z"`, `"writtenAt":"2026-11-25T11:00:00Z"`, 1)},
		{"oversize", good + strings.Repeat(" ", redisStatusMaxBytes)},
	}

	dir := t.TempDir()
	path := filepath.Join(dir, RedisStatusFile)
	if st := ReadRedisStatus(dir, now); st.State != RedisWordUnknown {
		t.Fatalf("missing file: %+v", st)
	}
	if err := os.WriteFile(path, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := ReadRedisStatus(dir, now); st.State != RedisOK || st.VersionMajor != 7 || !st.HasCredential || st.LastOK == nil {
		t.Fatalf("a good file was refused: %+v", st)
	}
	for _, c := range cases {
		if err := os.WriteFile(path, []byte(c.body), 0o600); err != nil {
			t.Fatal(err)
		}
		st := ReadRedisStatus(dir, now)
		if st.State != RedisWordUnknown || st.VersionMajor != 0 || st.HasCredential || st.LastOK != nil {
			t.Errorf("%s: %+v", c.name, st)
		}
	}

	// Not a regular file: a folder, and (where the account may make one) a link to a good file.
	_ = os.Remove(path)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if st := ReadRedisStatus(dir, now); st.State != RedisWordUnknown {
		t.Errorf("a folder: %+v", st)
	}
	_ = os.Remove(path)
	target := filepath.Join(dir, "elsewhere.json")
	if err := os.WriteFile(target, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("no symlink here: %v", err)
	}
	if st := ReadRedisStatus(dir, now); st.State != RedisWordUnknown {
		t.Errorf("a symlink: %+v", st)
	}
}

func TestRedisStatusRewrittenAfterAnHour(t *testing.T) {
	f := newRedisFake(t)
	g, cfg := newStatusGroup(t, f)
	collectAt(t, g, redisStatusT0)
	const marker = `{"planted":true}`
	plant(t, cfg, marker)
	collectAt(t, g, redisStatusT0.Add(59*time.Minute))
	if got := string(statusBytes(t, cfg)); got != marker {
		t.Fatalf("rewritten before the hour was up: %s", got)
	}
	at := redisStatusT0.Add(61 * time.Minute)
	collectAt(t, g, at)
	if st := ReadRedisStatus(cfg.Folder, at); st.State != RedisOK || !st.WrittenAt.Equal(at) {
		t.Fatalf("not rewritten after an hour: %+v", st)
	}
}
