//go:build windows

package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// These tests use real junctions (mklink /J, no privilege needed) for the three places that read a folder the recorder
// does not own: the crash-dump scan (dumps.go), the recordings folder reader (reader.go) and the recordings file
// server (server.go). A junction to an ordinary folder is still refused everywhere and plain files and folders still
// work. (The entries the callers now allow, cloud placeholders, dedup files and volume mount folders, cannot be made
// without those features, so that rule is covered by the IsLinkAt, IsPlainFileAt and reparseIsLink tests.)

func TestDumpsScanRefusesJunctionToOrdinaryFolder(t *testing.T) {
	root := t.TempDir()
	behind := t.TempDir()
	writeDump(t, filepath.Join(behind, "behind.dmp"), []byte("x"), time.Unix(2000, 0))
	writeDump(t, filepath.Join(root, "plain.dmp"), []byte("x"), time.Unix(1000, 0))
	writeDump(t, filepath.Join(root, "sub", "inner.dmp"), []byte("x"), time.Unix(900, 0))
	alias := filepath.Join(root, "alias")
	junctionTo(t, alias, behind)
	got, st := catalogueDumps([]string{root})
	names := map[string]bool{}
	for _, d := range got {
		names[d.Name] = true
	}
	if !names["plain.dmp"] || !names["inner.dmp"] || names["behind.dmp"] || len(got) != 2 {
		t.Fatalf("a junction folder was followed or a plain folder was skipped: %+v (%+v)", got, st)
	}
	got2, st2 := catalogueDumps([]string{alias})
	if len(got2) != 0 || st2.Unreadable != 1 {
		t.Fatalf("a junction root was followed or not reported: %+v %+v", got2, st2)
	}
}

func TestDirAccessRefusesJunctionAndReadsPlainFolder(t *testing.T) {
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, "bb-20261027-10.ndjson"), []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// A plain folder still reads.
	if b, err := (DirAccess{Dir: real}).ReadFile("bb-20261027-10.ndjson"); err != nil || string(b) != `{"v":1}` {
		t.Fatalf("a plain folder: %q %v", b, err)
	}
	parent := t.TempDir()
	linkRoot := filepath.Join(parent, "recordings")
	junctionTo(t, linkRoot, real)
	// The folder itself is a junction.
	if _, err := (DirAccess{Dir: linkRoot}).ReadFile("bb-20261027-10.ndjson"); !errors.Is(err, errLinkRefused) {
		t.Fatalf("a junction folder was read: %v", err)
	}
	// An ancestor of the folder is a junction.
	if _, err := (DirAccess{Dir: filepath.Join(linkRoot, "x")}).ReadFile("bb-20261027-10.ndjson"); err == nil {
		t.Fatal("a folder below a junction was read")
	}
}

func TestOpenRecordingFileRefusesJunctionAndOpensPlain(t *testing.T) {
	real := t.TempDir()
	name := "bb-20261027-10.ndjson"
	if err := os.WriteFile(filepath.Join(real, name), []byte(`{"v":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openRecordingFile(real, name)
	if err != nil {
		t.Fatalf("a plain folder and file: %v", err)
	}
	_ = f.Close()
	// A junction as the recordings folder, and a junction to a folder carrying a recording name.
	linkRoot := filepath.Join(t.TempDir(), "recordings")
	junctionTo(t, linkRoot, real)
	if f, err := openRecordingFile(linkRoot, name); err == nil {
		_ = f.Close()
		t.Fatal("a junction folder was opened")
	} else if !errors.Is(err, errRecordingRefused) {
		t.Fatalf("want the fixed refusal, got %v", err)
	}
	priv := t.TempDir()
	junctionTo(t, filepath.Join(real, "bb-20261027-11.ndjson"), priv)
	if f, err := openRecordingFile(real, "bb-20261027-11.ndjson"); err == nil {
		_ = f.Close()
		t.Fatal("a junction entry was opened")
	}
}
