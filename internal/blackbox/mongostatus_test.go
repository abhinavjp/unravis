package blackbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

func mongoStatusBytes(t *testing.T, r *mongoRig) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.cfg.Folder, MongoStatusFile))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// mongoPlant replaces the status file with text the group would never write, so a later rewrite is visible.
func mongoPlant(t *testing.T, r *mongoRig, text string) {
	t.Helper()
	if err := os.MkdirAll(r.cfg.Folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.cfg.Folder, MongoStatusFile), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mongoVersioned(t *testing.T, version string) bson.Raw {
	return mongoDoc(t, bson.D{
		{Key: "version", Value: version},
		{Key: "uptime", Value: float64(100)},
		{Key: "connections", Value: bson.D{{Key: "current", Value: 12}, {Key: "available", Value: 800}}},
		{Key: "opcounters", Value: bson.D{{Key: "query", Value: 1000}}},
		{Key: "ok", Value: 1},
	})
}

func TestMongoStatusWrittenOnlyOnChange(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.replies[bbmongo.CmdServerStatus] = mongoVersioned(t, "7.0.14")
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	r.collect(g)
	st := ReadMongoStatus(r.cfg.Folder, r.clock)
	if st.State != MongoOK || st.VersionMajor != 7 || !st.HasCredential || st.ReplicaSet || st.Wide || st.LastOK == nil {
		t.Fatalf("first write: %+v", st)
	}
	const marker = `{"planted":true}`
	mongoPlant(t, r, marker)
	for i := 0; i < 10; i++ { // ten more unchanged rounds: nothing is written
		r.collect(g)
	}
	if got := string(mongoStatusBytes(t, r)); got != marker {
		t.Fatalf("an unchanged state rewrote the file: %s", got)
	}

	// Removing the credential flips hasCredential; it is noticed within a minute and written.
	if err := bbmongo.RemoveCredential(MongoDataDir(r.cfg.Folder)); err != nil {
		t.Fatal(err)
	}
	r.clock = r.clock.Add(2 * time.Minute)
	r.collect(g)
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.HasCredential || st.State != MongoOK {
		t.Fatalf("after removing the credential: %+v", st)
	}

	// A change of state is written at once.
	mongoPlant(t, r, marker)
	r.fake.errs[bbmongo.CmdServerStatus] = errors.New("boom")
	if s := r.collect(g); s.State != MongoDown {
		t.Fatalf("expected down, got %q", s.State)
	}
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoDown || st.LastOK == nil {
		t.Fatalf("a change of state was not written: %+v", st)
	}
}

func TestMongoStatusReplicaSetAndWideFlags(t *testing.T) {
	r := newMongoRig(t, false)
	r.saveCredential(mongoTestCredential()) // no accept flag: a wide login is a warning, not a refusal
	r.fake.replies[bbmongo.CmdConnectionStatus] = mongoPrivs(t, bson.D{{Key: "anyResource", Value: true}}, "anyAction")
	r.fake.replies[bbmongo.CmdHello] = mongoDoc(t, bson.D{{Key: "setName", Value: "rs0"}, {Key: "ok", Value: 1}})
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	r.collect(g)
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoOK || !st.ReplicaSet || !st.Wide {
		t.Fatalf("replica set and the wide warning were not written: %+v", st)
	}
}

func TestMongoStatusGoesStaleAfterADay(t *testing.T) {
	r := newMongoRig(t, false)
	doc := func(at time.Time) string {
		return `{"state":"ok","versionMajor":7,"hasCredential":true,"replicaSet":false,"wide":false,"writtenAt":"` + at.UTC().Format(time.RFC3339) + `"}`
	}
	mongoPlant(t, r, doc(r.clock))
	if st := ReadMongoStatus(r.cfg.Folder, r.clock.Add(mongoStatusMaxAge-time.Minute)); st.State != MongoOK {
		t.Fatalf("a file inside a day should be read: %+v", st)
	}
	if st := ReadMongoStatus(r.cfg.Folder, r.clock.Add(25*time.Hour)); st.State != MongoWordUnknown {
		t.Fatalf("a file 25 hours old said %q", st.State)
	}
}

func TestMongoStatusFailedWriteIsRetriedOnNextRound(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	target := filepath.Join(r.cfg.Folder, MongoStatusFile)
	if err := os.Mkdir(target, 0o700); err != nil { // the rename cannot replace a folder
		t.Fatal(err)
	}
	r.collect(g)
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	r.collect(g) // same state: only a retry writes
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoOK {
		t.Fatalf("the failed write was not retried: %+v", st)
	}
}

func TestMongoStatusHoldsNoSecretOrUser(t *testing.T) {
	const db = "marker-authdb-91c4"
	r := newMongoRig(t, false)
	c := mongoTestCredential()
	c.AuthDB = db
	r.saveCredential(c)
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	for i := 0; i < 3; i++ {
		r.collect(g)
	}
	text := string(mongoStatusBytes(t, r))
	escaped, _ := json.Marshal(r.cfg.Folder)
	for _, bad := range []string{mongoTestUser, mongoTestPass, db, r.cfg.Folder, strings.Trim(string(escaped), `"`), MongoDataDir(r.cfg.Folder), filepath.Base(r.cfg.Folder), "127.0.0.1", "27017"} {
		if strings.Contains(text, bad) {
			t.Fatalf("the status file holds %q: %s", bad, text)
		}
	}
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoOK || !st.HasCredential {
		t.Fatalf("the file should say ok with a credential saved: %+v", st)
	}
}

func TestMongoStatusAtomicAndCapped(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	r.collect(g)
	fi, err := os.Lstat(filepath.Join(r.cfg.Folder, MongoStatusFile))
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > mongoStatusMaxBytes/4 {
		t.Fatalf("status file: %v %v", fi, err)
	}

	// A write that cannot finish (the target is a folder) is silent and leaves no temp file behind.
	path := filepath.Join(r.cfg.Folder, MongoStatusFile)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	r.fake.errs[bbmongo.CmdServerStatus] = errors.New("boom")
	if s := r.collect(g); s.State == MongoOK {
		t.Fatalf("expected a change of state, got %q", s.State)
	}
	left, _ := filepath.Glob(filepath.Join(r.cfg.Folder, "mongo-status-*.tmp"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoWordUnknown {
		t.Fatalf("a folder is not a status file: %+v", st)
	}
}

func TestMongoStatusReadRefusesBadFiles(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	good := `{"state":"ok","lastOK":"2026-12-01T11:59:00Z","versionMajor":7,"hasCredential":true,"replicaSet":true,"wide":false,"writtenAt":"2026-12-01T11:59:30Z"}`
	cases := []struct{ name, body string }{
		{"bad json", `{"state":"ok",`},
		{"unknown state word", strings.Replace(good, `"ok"`, `"evil"`, 1)},
		{"unknown field", strings.Replace(good, `"state"`, `"path":"C:\\x","state"`, 1)},
		{"trailing data", good + `{}`},
		{"missing state", strings.Replace(good, `"state":"ok",`, ``, 1)},
		{"missing writtenAt", `{"state":"ok","versionMajor":7,"hasCredential":true,"replicaSet":true,"wide":false}`},
		{"missing wide", strings.Replace(good, `"wide":false,`, ``, 1)},
		{"negative version", strings.Replace(good, `:7,`, `:-1,`, 1)},
		{"lastOK in the future", strings.Replace(good, `11:59:00Z`, `13:00:00Z`, 1)},
		{"written ahead of the clock", strings.Replace(good, `11:59:30Z"}`, `12:30:00Z"}`, 1)},
		{"written over 24 hours ago", strings.Replace(good, `"writtenAt":"2026-12-01T11:59:30Z"`, `"writtenAt":"2026-11-30T11:00:00Z"`, 1)},
		{"oversize", good + strings.Repeat(" ", mongoStatusMaxBytes)},
	}

	dir := t.TempDir()
	path := filepath.Join(dir, MongoStatusFile)
	if st := ReadMongoStatus(dir, now); st.State != MongoWordUnknown {
		t.Fatalf("missing file: %+v", st)
	}
	if err := os.WriteFile(path, []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	if st := ReadMongoStatus(dir, now); st.State != MongoOK || st.VersionMajor != 7 || !st.HasCredential || !st.ReplicaSet || st.LastOK == nil {
		t.Fatalf("a good file was refused: %+v", st)
	}
	for _, c := range cases {
		if err := os.WriteFile(path, []byte(c.body), 0o600); err != nil {
			t.Fatal(err)
		}
		st := ReadMongoStatus(dir, now)
		if st.State != MongoWordUnknown || st.VersionMajor != 0 || st.HasCredential || st.ReplicaSet || st.LastOK != nil {
			t.Errorf("%s: %+v", c.name, st)
		}
	}

	// Not a regular file: a folder, and (where the account may make one) a link to a good file.
	_ = os.Remove(path)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if st := ReadMongoStatus(dir, now); st.State != MongoWordUnknown {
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
	if st := ReadMongoStatus(dir, now); st.State != MongoWordUnknown {
		t.Errorf("a symlink: %+v", st)
	}
}

func TestMongoStatusRewrittenAfterAnHour(t *testing.T) {
	r := newMongoRig(t, true)
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	r.collect(g)
	const marker = `{"planted":true}`
	mongoPlant(t, r, marker)
	r.clock = r.clock.Add(58 * time.Minute)
	r.collect(g)
	if got := string(mongoStatusBytes(t, r)); got != marker {
		t.Fatalf("rewritten before the hour was up: %s", got)
	}
	r.clock = r.clock.Add(3 * time.Minute)
	r.collect(g)
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoOK || !st.WrittenAt.Equal(r.clock) {
		t.Fatalf("not rewritten after an hour: %+v", st)
	}
}

func TestMongoMajorOf(t *testing.T) {
	for v, want := range map[string]int{"7.0.14": 7, "4.4.29": 4, "": 0, "x": 0, "12345.1": 0, "100": 100} {
		if got := mongoMajorOf(v); got != want {
			t.Errorf("%q: %d, want %d", v, got, want)
		}
	}
}

// A held not-trusted state reaches the public status file, which the words and the this-PC block read.
func TestMongoStatusFileCarriesNotTrusted(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrUntrustedListener
	g := r.group()
	t.Cleanup(func() { _ = g.Close() })
	if s := r.collect(g); s.State != MongoNotTrusted {
		t.Fatalf("state = %q", s.State)
	}
	if st := ReadMongoStatus(r.cfg.Folder, r.clock); st.State != MongoNotTrusted || !st.HasCredential {
		t.Fatalf("status file: %+v", st)
	}
}
