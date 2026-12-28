package blackbox

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/update"
)

// liteRig is a signed feed in a folder (test key), the real fetcher, downloader and updater, and a recorder program folder.
type liteRig struct {
	t          *testing.T
	feed, prog string
	priv       ed25519.PrivateKey
	pub        ed25519.PublicKey
	u          *SelfUpdater
	l          *liteRefresher
	seq        uint64
	logs       []string
}

const liteZipName = "unravis-lite-v1.2.0-windows-x64.zip"

func newLiteRig(t *testing.T) *liteRig {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	r := &liteRig{t: t, feed: t.TempDir(), prog: t.TempDir(), pub: pub, priv: priv}
	dir := filepath.Join(r.prog, "updates")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f := &update.Fetcher{Keys: []update.Key{{Role: update.ChannelStable, Pub: pub}}, Build: update.ChannelStable,
		Current: "1.2.0", StatePath: filepath.Join(dir, "state.json"), Folder: r.feed}
	r.l = newLiteRefresher(r.prog, &update.Downloader{Dir: dir, Current: "1.2.0", Folder: r.feed})
	r.u = &SelfUpdater{Mode: UpdateInstall, Version: "1.2.0", Dir: dir, Check: f.Check, Lite: r.l.run,
		Log: func(f string, a ...any) { r.logs = append(r.logs, f) }}
	return r
}

// publish signs a release whose Lite package holds files; served (when not nil) is what the folder really holds under that name.
func (r *liteRig) publish(files map[string][]byte, served []byte) {
	r.t.Helper()
	b, err := os.ReadFile(makeZip(r.t, files))
	if err != nil {
		r.t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	other := func(n string) update.Asset { return update.Asset{Name: n, SHA256: strings.Repeat("a", 64), Size: 1} }
	r.seq++
	m := update.Manifest{Schema: update.SchemaVersion, Product: update.Product, Version: "1.2.0", Channel: update.ChannelStable,
		Seq: r.seq, Commit: strings.Repeat("b", 40), Published: time.Now().Add(-time.Hour).UTC(), Expires: time.Now().Add(24 * time.Hour).UTC(),
		BlackboxExeSHA256: strings.Repeat("c", 64), Assets: map[string]update.Asset{
			update.AssetSetup:    other("unravis-setup-v1.2.0-windows-x64.exe"),
			update.AssetApp:      other("unravis-v1.2.0-windows-x64.zip"),
			update.AssetBlackbox: other("unravis-blackbox-v1.2.0-windows-x64.zip"),
			update.AssetLite:     {Name: liteZipName, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b))},
		}}
	body, err := json.Marshal(m)
	if err != nil {
		r.t.Fatal(err)
	}
	if served != nil {
		b = served
	}
	for name, data := range map[string][]byte{"stable.json": body,
		"stable.json.sig": []byte(update.FormatSignature(r.pub, ed25519.Sign(r.priv, body))), liteZipName: b} {
		if err := os.WriteFile(filepath.Join(r.feed, name), data, 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *liteRig) install(content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.prog, liteProgramName), []byte(content), 0o755); err != nil { //nolint:gosec // a stand-in program file in a temp folder
		r.t.Fatal(err)
	}
}

// check runs one updater check and requires Lite to hold want ("" means: no Lite file).
func (r *liteRig) check(want string) {
	r.t.Helper()
	res := r.u.CheckOnce(context.Background())
	if res.Status != update.StatusLatest {
		r.t.Fatalf("feed: %s %s", res.Status, res.Detail)
	}
	if s := r.u.Status(); s.State == "failed" {
		r.t.Fatalf("the recorder update is marked failed: %+v", s)
	}
	b, err := os.ReadFile(filepath.Join(r.prog, liteProgramName))
	if want == "" {
		if !errors.Is(err, os.ErrNotExist) {
			r.t.Fatalf("a Lite appeared: %v", err)
		}
	} else if string(b) != want {
		r.t.Fatalf("Lite holds %q, want %q (%v)", b, want, r.logs)
	}
	if left, _ := filepath.Glob(filepath.Join(r.prog, liteTempPattern)); len(left) != 0 {
		r.t.Fatalf("left behind: %v", left)
	}
}

func newLite() map[string][]byte {
	return map[string][]byte{liteProgramName: []byte("new lite"), "README.txt": []byte("x")}
}

func TestBL617LiteBesideTheRecorderIsRefreshedFromTheSignedPackage(t *testing.T) {
	r := newLiteRig(t)
	r.publish(newLite(), nil)
	r.install("old lite")
	r.check("new lite")
	// Already current: the package is not fetched again.
	if err := os.Remove(filepath.Join(r.feed, liteZipName)); err != nil {
		t.Fatal(err)
	}
	n := len(r.logs)
	r.check("new lite")
	if len(r.logs) != n {
		t.Fatalf("it tried again: %v", r.logs[n:])
	}
}

func TestBL617ATamperedPackageLeavesTheOldLite(t *testing.T) {
	r := newLiteRig(t)
	good, err := os.ReadFile(makeZip(t, newLite()))
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), good...)
	bad[len(bad)/2] ^= 1 // same size, other hash
	r.publish(newLite(), bad)
	r.install("old lite")
	r.check("old lite")
	if len(r.logs) == 0 {
		t.Fatal("the refusal was not logged")
	}
}

func TestBL617APackageWithoutTheProgramLeavesTheOldLite(t *testing.T) {
	r := newLiteRig(t)
	r.publish(map[string][]byte{"other.exe": []byte("x")}, nil)
	r.install("old lite")
	r.check("old lite")
}

func TestBL617ALockedLiteIsTriedAgainLater(t *testing.T) {
	r := newLiteRig(t)
	r.publish(newLite(), nil)
	r.install("old lite")
	real := r.l.replace
	r.l.replace = func(string, string) error { return errors.New("sharing violation") }
	r.check("old lite")
	r.l.replace = real
	r.check("new lite")
}

func TestBL617NoLiteMeansNothingIsFetchedOrCreated(t *testing.T) {
	r := newLiteRig(t)
	r.publish(newLite(), nil)
	r.check("")
	if _, err := os.Stat(filepath.Join(r.u.Dir, liteZipName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the package was fetched: %v", err)
	}
}

func TestBL617OnlyAnInstallingRecorderOnThisReleaseTouchesLite(t *testing.T) {
	for name, set := range map[string]func(*SelfUpdater){
		"notify":        func(u *SelfUpdater) { u.Mode = UpdateNotify },
		"managed":       func(u *SelfUpdater) { u.Managed = func() bool { return true } },
		"other version": func(u *SelfUpdater) { u.Version = "1.3.0" },
	} {
		t.Run(name, func(t *testing.T) {
			r := newLiteRig(t)
			r.publish(newLite(), nil)
			r.install("old lite")
			set(r.u)
			r.u.CheckOnce(context.Background())
			if b, _ := os.ReadFile(filepath.Join(r.prog, liteProgramName)); string(b) != "old lite" {
				t.Fatalf("Lite was changed to %q", b)
			}
		})
	}
}

// The internet path: an unchanged feed answers 304, and a Lite that was locked must still be retried then.
func TestBL617ALockedLiteIsRetriedWhenTheHTTPSFeedSaysUnchanged(t *testing.T) {
	r := newLiteRig(t)
	r.publish(newLite(), nil)
	r.install("old lite")
	notModified := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		b, err := os.ReadFile(filepath.Join(r.feed, filepath.Base(q.URL.Path)))
		if err != nil {
			http.NotFound(w, q)
			return
		}
		if q.Header.Get("If-None-Match") == `"v1"` && strings.HasSuffix(q.URL.Path, ".json") {
			notModified++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		_, _ = w.Write(b) //nolint:gosec // test feed serving its own bytes
	}))
	defer srv.Close()
	allow := func(string) bool { return true }
	f := &update.Fetcher{Keys: []update.Key{{Role: update.ChannelStable, Pub: r.pub}}, Build: update.ChannelStable, Current: "1.2.0",
		StatePath: filepath.Join(r.u.Dir, "state.json"), Base: srv.URL, HTTP: srv.Client(), AllowHost: allow}
	r.l = newLiteRefresher(r.prog, &update.Downloader{Dir: r.u.Dir, Current: "1.2.0", Base: srv.URL, HTTP: srv.Client(), AllowHost: allow})
	r.u.Check, r.u.Lite = f.Check, r.l.run
	real := r.l.replace
	r.l.replace = func(string, string) error { return errors.New("sharing violation") }
	r.check("old lite")
	r.l.replace = real
	r.check("new lite")
	if notModified != 1 {
		t.Fatalf("the second check should have been answered 304, got %d", notModified)
	}
}
