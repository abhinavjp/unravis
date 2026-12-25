package blackbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbredis"
)

func redisSettingsRun(t *testing.T, f *redisFake, cfg Config, ticks int) (map[string]float64, map[string]string, string) {
	t.Helper()
	g, err := newRedisGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g.(*redisGroup).Close() }()
	nums, words := map[string]float64{}, map[string]string{}
	var all strings.Builder
	for _, s := range collectN(t, g, ticks) {
		for k, v := range s.Numbers {
			nums[k] = v
		}
		for k, v := range s.Words {
			words[k] = v
		}
		b, _ := json.Marshal(s)
		all.Write(b)
	}
	return nums, words, all.String()
}

// BL-796 and BL-1381: CONFIG GET settings and the size and age of the RDB and AOF files.
func TestRedisSettingsFilesAndErrorsAreRecordedAsNumbers(t *testing.T) {
	dir := t.TempDir()
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	dir = filepath.Join(dir, "private-folder")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, n int) {
		if err := os.WriteFile(path, make([]byte, n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "secret-dump.rdb"), 100)
	if err := os.Mkdir(filepath.Join(dir, "appendonlydir"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(dir, "appendonlydir", "a.aof.1.base.rdb"), 10)
	write(filepath.Join(dir, "appendonlydir", "a.aof.1.incr.aof"), 5)

	f := newRedisFake(t)
	f.config = map[string]string{
		"maxmemory": "1048576", "maxmemory-policy": "allkeys-lru", "save": "3600 1 300 100", "appendonly": "yes",
		"appendfsync": "everysec", "dir": dir, "dbfilename": "secret-dump.rdb", "appenddirname": "appendonlydir",
		"requirepass": "hunter2",
	}
	nums, words, raw := redisSettingsRun(t, f, redisTestConfig(t, RedisProfileStandard), 12)
	for k, want := range map[string]float64{
		"cfg_maxmemory": 1048576, "cfg_appendonly": 1, "cfg_save_rules": 2, "cfg_save_shortest_sec": 300,
		"rdb_file_bytes": 100, "aof_file_bytes": 15, "errors_WRONGTYPE": 3, "errors_other": 2,
	} {
		if nums[k] != want {
			t.Errorf("%s = %v, want %v", k, nums[k], want)
		}
	}
	if words["cfg_maxmemory_policy"] != "allkeys-lru" || words["cfg_appendfsync"] != "everysec" || words["data_files"] != "ok" {
		t.Errorf("words %v", words)
	}
	for _, secret := range []string{"hunter2", "secret-dump", "SECRETNAME", "appendonlydir", filepath.Base(dir)} {
		if strings.Contains(raw, secret) {
			t.Errorf("%q is in a sample", secret)
		}
	}
	for _, c := range f.commands() {
		if strings.EqualFold(c[0], "CONFIG") && bbredis.Allowed(c) != nil {
			t.Errorf("sent %v", c)
		}
	}
	gets := 0
	for _, c := range f.commands() {
		if strings.EqualFold(c[0], "CONFIG") {
			gets++
		}
	}
	if gets != len(bbredis.ConfigNames) {
		t.Errorf("%d CONFIG GET in three minutes, want one pass of %d", gets, len(bbredis.ConfigNames))
	}
}

func TestRedisDataFilesAreNotLookedAtWhenTheListenerIsNotTrusted(t *testing.T) {
	f := newRedisFake(t)
	f.config = map[string]string{"dir": t.TempDir(), "dbfilename": "dump.rdb"}
	cfg := redisTestConfig(t, RedisProfileStandard)
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { return bbredis.ErrUntrustedListener }
	_, words, _ := redisSettingsRun(t, f, cfg, 12)
	if words["data_files"] != redisFilesSkipped {
		t.Errorf("data_files %q", words["data_files"])
	}
}

func TestRedisPathsFromTheServerAreChecked(t *testing.T) {
	for _, bad := range []string{"", "data", `\\attacker\share`, "//attacker/share", "a\x00b"} {
		if _, state := localDir(bad); state == redisFilesOK {
			t.Errorf("folder %q accepted", bad)
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, `c:x`, "../x"} {
		if fileName(bad) != "" {
			t.Errorf("file name %q accepted", bad)
		}
	}
	real := t.TempDir()
	if r, err := filepath.EvalSymlinks(real); err == nil {
		real = r
	}
	link := filepath.Join(real, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks here")
	}
	for _, p := range []string{link, filepath.Join(link, "below")} {
		if _, state := localDir(p); state == redisFilesOK {
			t.Errorf("linked folder %q accepted", p)
		}
	}
}

func TestRedisSettingWordsAreOnlyRedisOwn(t *testing.T) {
	_, words := bbredis.ConfigFigures(map[string]string{"maxmemory-policy": "Customer-Acme", "appendfsync": "everysec"})
	if words["cfg_maxmemory_policy"] != "other" || words["cfg_appendfsync"] != "everysec" {
		t.Errorf("%v", words)
	}
}

func TestRedisSettingsNotPermittedIsSaidOnce(t *testing.T) {
	f := newRedisFake(t)
	f.noperm["CONFIG"] = true
	g, _ := newRedisGroup(GroupDeps{Config: redisTestConfig(t, RedisProfileStandard)})
	defer func() { _ = g.(*redisGroup).Close() }()
	s := collectN(t, g, 30)
	last := s[len(s)-1]
	if len(last.Denied) != 1 || last.Denied[0] != "config" || last.State != RedisOK {
		t.Fatalf("%+v", last)
	}
	n := 0
	for _, c := range f.commands() {
		if strings.EqualFold(c[0], "CONFIG") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("CONFIG tried %d times", n)
	}
}
