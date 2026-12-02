//go:build windows

package blackbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// junctionTo makes a junction (mklink /J, no privilege needed) or skips the test when one cannot be made here.
func junctionTo(t *testing.T, link, target string) {
	t.Helper()
	if err := makeJunction(link, target); err != nil {
		t.Skipf("could not make a junction here: %v", err)
	}
}

// A real junction: Lstat reports it as a link for IsLinkAt (it is ModeIrregular on Windows, not ModeSymlink).
func TestIsLinkAtSeesARealJunction(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "alias")
	junctionTo(t, link, target)
	li, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if !IsLinkAt(li.Mode(), link, "") {
		t.Errorf("a junction was not seen as a link: mode %v", li.Mode())
	}
	if ti, _ := os.Lstat(target); IsLinkAt(ti.Mode(), target, "") {
		t.Errorf("a plain folder was seen as a link: mode %v", ti.Mode())
	}
}

// SWP-1126-3 on a real junction: the paths collector reports "link" for the junction and for a path below it, and
// reads nothing about what it points at; a plain path next to them is reported as before.
func TestPathsGroupReportsARealJunctionAsLink(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "target")
	if err := os.Mkdir(target, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(target, "minion")
	if err := os.WriteFile(secret, []byte("master: x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "Salt Project")
	junctionTo(t, link, target)
	plain := filepath.Join(root, "plain.conf")
	if err := os.WriteFile(plain, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t)
	cfg.LogPaths = nil
	cfg.Paths = &PathSettings{Extra: []string{link, filepath.Join(link, "minion"), plain}}
	g, err := newPathsGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	v, err := g.Collect(time.Now(), 15)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]PathFact{}
	for _, f := range v.(*PathsGroup).Paths {
		byPath[f.Path] = f
	}
	for _, p := range []string{link, filepath.Join(link, "minion")} {
		if f := byPath[p]; f.Err != "link" || f.Exists || f.Size != 0 || f.ModT != 0 {
			t.Errorf("%s: want only Err \"link\", got %+v", p, f)
		}
	}
	if f := byPath[plain]; f.Err != "" || !f.Exists || f.Size != 1 {
		t.Errorf("plain path: %+v", f)
	}
}

// SWP-1123-2 for the logs catalogue: a junction root and a junction folder under a root are not followed, so a log
// behind them never enters the catalogue; a plain log still does.
func TestCatalogueLogsSkipsJunctions(t *testing.T) {
	root := t.TempDir()
	behind := filepath.Join(t.TempDir(), "behind")
	if err := os.Mkdir(behind, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(behind, "hidden.log"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "plain.log"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	junctionTo(t, filepath.Join(root, "alias"), behind)
	got, st := CatalogueLogsStatus([]string{root})
	if len(got) != 1 || filepath.Base(got[0].Path) != "plain.log" {
		t.Fatalf("a junction was followed: %+v", got)
	}
	aliasRoot := filepath.Join(t.TempDir(), "rootalias")
	junctionTo(t, aliasRoot, behind)
	got2, st2 := CatalogueLogsStatus([]string{aliasRoot})
	if len(got2) != 0 || st2.Unreadable != 1 {
		t.Fatalf("a junction root was followed or not reported: %+v %+v", got2, st2)
	}
	_ = st
}
