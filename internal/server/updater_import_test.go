package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"api-audit-explorer/internal/update"
)

// folder writes the release the rig's feed last published into a new folder, as a person would carry it to an offline PC.
func (rg *installRig) folder(edit func(*update.Manifest)) string {
	rg.t.Helper()
	body, sig := rg.feed.body["/rc.json"], rg.feed.body["/rc.json.sig"]
	var m update.Manifest
	if err := json.Unmarshal(body, &m); err != nil {
		rg.t.Fatal(err)
	}
	setup := m.Assets[update.AssetSetup].Name
	payload := rg.feed.body["/v"+m.Version+"/"+setup]
	if edit != nil {
		edit(&m)
		body, _ = json.Marshal(m)
		sig = []byte(update.FormatSignature(rg.key.Pub, signBytes(rg.priv, body)))
	}
	dir := rg.t.TempDir()
	for name, b := range map[string][]byte{update.OfflineManifestName: body, update.OfflineSignatureName: sig, setup: payload} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			rg.t.Fatal(err)
		}
	}
	return dir
}

func (rg *installRig) importFolder(dir string) importReply {
	rg.t.Helper()
	b, _ := json.Marshal(map[string]string{"folder": dir})
	rec := request(rg.h, http.MethodPost, "/api/update/import", string(b), true)
	if rec.Code != http.StatusOK {
		rg.t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	var out importReply
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		rg.t.Fatal(err)
	}
	return out
}

func (rg *installRig) refused(dir, code string) {
	rg.t.Helper()
	got := rg.importFolder(dir)
	if got.Started || got.Code != code {
		rg.t.Fatalf("got %+v, want refusal %q", got, code)
	}
	if n := rg.launch.Load(); n != 0 {
		rg.t.Fatalf("%q started setup %d times", code, n)
	}
}

func TestBL149ImportGoodFolderStartsTheCheckedCopy(t *testing.T) {
	rg := newInstallRig(t)
	dir := rg.folder(nil)
	got := rg.importFolder(`"` + dir + `"`) // as pasted by "Copy as path"
	if !got.Started || got.Code != "started" || got.Version != "0.1.0-rc.48" {
		t.Fatalf("%+v", got)
	}
	if rg.launch.Load() != 1 {
		t.Fatalf("launches %d", rg.launch.Load())
	}
	path, sha, ver := rg.args[0], rg.args[1], rg.args[2]
	if filepath.Dir(path) != rg.u.dl.Dir || ver != "0.1.0-rc.48" {
		t.Fatalf("not the cached copy or wrong version: %v", rg.args)
	}
	// The picked folder may change now: what was started is the checked copy.
	if err := os.WriteFile(filepath.Join(dir, rg.setupName), []byte("swapped"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path) //nolint:gosec // a path inside the test temp folder
	if err != nil || !bytes.Equal(b, rg.payload) || sha != importSum(rg.payload) {
		t.Fatalf("copy or pin wrong: %v %s", err, sha)
	}
}

func TestBL149ImportRefusesBadFolders(t *testing.T) {
	remove := func(rg *installRig, name string) string {
		dir := rg.folder(nil)
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			rg.t.Fatal(err)
		}
		return dir
	}
	write := func(rg *installRig, name string, b []byte) string {
		dir := rg.folder(nil)
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			rg.t.Fatal(err)
		}
		return dir
	}
	for _, c := range []struct {
		name, code string
		dir        func(rg *installRig) string
	}{
		{"no manifest", "manifest-missing", func(rg *installRig) string { return remove(rg, update.OfflineManifestName) }},
		{"no signature", "signature-missing", func(rg *installRig) string { return remove(rg, update.OfflineSignatureName) }},
		{"no setup", "setup-missing", func(rg *installRig) string { return remove(rg, rg.setupName) }},
		{"changed manifest", "not-genuine", func(rg *installRig) string {
			return write(rg, update.OfflineManifestName, append(rg.feed.body["/rc.json"], ' '))
		}},
		{"untrusted key", "not-genuine", func(rg *installRig) string {
			_, other := rcKey(rg.t)
			b := rg.feed.body["/rc.json"]
			return write(rg, update.OfflineSignatureName, []byte(update.FormatSignature(rg.key.Pub, signBytes(other, b))))
		}},
		{"changed setup", "bad-hash", func(rg *installRig) string {
			return write(rg, rg.setupName, bytes.Repeat([]byte("x"), len(rg.payload)))
		}},
		{"expired", "expired", func(rg *installRig) string {
			return rg.folder(func(m *update.Manifest) {
				m.Published = time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Second)
				m.Expires = time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
			})
		}},
		{"same version", "same-version", func(rg *installRig) string {
			setVersion(rg.t, "0.1.0-rc.48")
			rg.u.fetcher.Current = "0.1.0-rc.48"
			return rg.folder(nil)
		}},
		{"downgrade", "older-version", func(rg *installRig) string { rg.u.fetcher.Current = "0.1.0-rc.50"; return rg.folder(nil) }},
		{"older than one seen", "older-release", func(rg *installRig) string {
			rg.publish("0.1.0-rc.49", 4901, rg.payload)
			rg.u.CheckNow(rg.t.Context())
			rg.publish("0.1.0-rc.48", 4801, rg.payload)
			return rg.folder(nil)
		}},
		{"damaged update memory", "memory-unreadable", func(rg *installRig) string {
			if err := os.WriteFile(rg.u.fetcher.StatePath, []byte("{"), 0o600); err != nil {
				rg.t.Fatal(err)
			}
			return rg.folder(nil)
		}},
		{"network path", "folder-network", func(*installRig) string { return `\\server\share\release` }},
		{"slash network path", "folder-network", func(*installRig) string { return `//server/share/release` }},
		{"relative path", "folder-path", func(*installRig) string { return `release` }},
		{"missing folder", "folder-missing", func(rg *installRig) string { return filepath.Join(rg.t.TempDir(), "nothing") }},
		{"a link", "folder-link", func(rg *installRig) string { return importLink(rg.t, rg.folder(nil)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			rg := newInstallRig(t)
			rg.refused(c.dir(rg), c.code)
		})
	}
}

// importLink makes a junction (Windows) or symbolic link to target.
func importLink(t *testing.T, target string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil { //nolint:gosec // fixed command making a junction in a temp folder
			t.Fatalf("mklink: %v %s", err, out)
		}
		t.Cleanup(func() { _ = os.Remove(link) })
		return link
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func TestBL149ImportNeedsTheSessionTokenAndABuildThatInstalls(t *testing.T) {
	rg := newInstallRig(t)
	b, _ := json.Marshal(map[string]string{"folder": rg.folder(nil)})
	if rec := request(rg.h, http.MethodPost, "/api/update/import", string(b), false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: %d", rec.Code)
	}
	rg.u.launch = nil
	rg.refused(t.TempDir(), "not-available")
}

func importSum(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
