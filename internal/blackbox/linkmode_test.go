package blackbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsLinkMode(t *testing.T) {
	for _, tc := range []struct {
		name string
		m    fs.FileMode
		want bool
	}{
		{"plain file", 0o644, false},
		{"plain folder", fs.ModeDir | 0o755, false},
		{"symlink", fs.ModeSymlink, true},
		{"junction (Go reports ModeIrregular with ModeDir)", fs.ModeIrregular | fs.ModeDir, true},
		{"other reparse alias", fs.ModeIrregular, true},
	} {
		if got := IsLinkMode(tc.m); got != tc.want {
			t.Errorf("%s: IsLinkMode(%v) = %v, want %v", tc.name, tc.m, got, tc.want)
		}
	}
}

// lgFakeStat is a FileInfo with a chosen mode.
type lgFakeStat struct {
	name string
	mode fs.FileMode
}

func (f lgFakeStat) Name() string       { return f.name }
func (f lgFakeStat) Size() int64        { return 7 }
func (f lgFakeStat) Mode() fs.FileMode  { return f.mode }
func (f lgFakeStat) ModTime() time.Time { return time.Unix(1000, 0) }
func (f lgFakeStat) IsDir() bool        { return f.mode.IsDir() }
func (f lgFakeStat) Sys() any           { return nil }

// SWP-1126-3: a link at any element of a path (the second one here) is reported as "link" and the path is never
// stat'ed, because a stat would follow the link as SYSTEM.
func TestPathsGroupDoesNotFollowALinkInTheMiddleOfAPath(t *testing.T) {
	g, _ := newPathsGroup(GroupDeps{Config: testConfig(t)})
	pg := g.(*pathsGroup)
	root := string(filepath.Separator)
	if vol := filepath.VolumeName(os.TempDir()); vol != "" {
		root = vol + root
	}
	linkDir := filepath.Join(root, "ProgramData", "Salt Project")
	under := filepath.Join(linkDir, "Salt", "var", "log", "minion")
	plain := filepath.Join(root, "inetpub", "logs")
	pg.list = []string{under, linkDir, plain}
	var lstats []string
	pg.lstat = func(p string) (os.FileInfo, error) {
		lstats = append(lstats, p)
		if p == linkDir {
			return lgFakeStat{name: "Salt Project", mode: fs.ModeIrregular | fs.ModeDir}, nil // a junction
		}
		return lgFakeStat{name: filepath.Base(p), mode: fs.ModeDir | 0o755}, nil
	}
	var statted []string
	pg.stat = func(p string) (os.FileInfo, error) {
		statted = append(statted, p)
		return lgFakeStat{name: filepath.Base(p), mode: fs.ModeDir | 0o755}, nil
	}
	v, err := g.Collect(time.Now(), 15)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]PathFact{}
	for _, f := range v.(*PathsGroup).Paths {
		byPath[f.Path] = f
	}
	for _, p := range []string{under, linkDir} {
		if f := byPath[p]; f.Err != "link" || f.Exists || f.Dir || f.ModT != 0 {
			t.Errorf("%s: want only Err \"link\", got %+v", p, f)
		}
	}
	if f := byPath[plain]; f.Err != "" || !f.Exists || !f.Dir {
		t.Errorf("a path with no link was changed: %+v", f)
	}
	if len(statted) != 1 || statted[0] != plain {
		t.Errorf("stat ran for %v, want only the plain path: a link must never be stat'ed", statted)
	}
	for _, p := range lstats {
		if len(p) > len(linkDir) && p[:len(linkDir)] == linkDir && p != linkDir {
			t.Errorf("the walk went on below the link: lstat %s", p)
		}
	}
}

// A missing element, or one that cannot be read, ends the walk without a verdict: the stat answers (absent, denied).
func TestPathsGroupLinkWalkLeavesMissingAndDeniedToStat(t *testing.T) {
	g, _ := newPathsGroup(GroupDeps{Config: testConfig(t)})
	pg := g.(*pathsGroup)
	root := string(filepath.Separator)
	if vol := filepath.VolumeName(os.TempDir()); vol != "" {
		root = vol + root
	}
	pg.list = []string{filepath.Join(root, "nope", "a"), filepath.Join(root, "locked", "b")}
	pg.lstat = func(p string) (os.FileInfo, error) {
		if filepath.Base(p) == "locked" {
			return nil, fs.ErrPermission
		}
		return nil, fs.ErrNotExist
	}
	pg.stat = func(p string) (os.FileInfo, error) {
		if filepath.Base(filepath.Dir(p)) == "locked" {
			return nil, fs.ErrPermission
		}
		return nil, errors.Join(fs.ErrNotExist)
	}
	v, _ := g.Collect(time.Now(), 15)
	got := v.(*PathsGroup).Paths
	if got[0].Err != "denied" && got[1].Err != "denied" {
		t.Errorf("no denied reported: %+v", got)
	}
	for _, f := range got {
		if f.Err == "link" {
			t.Errorf("a link was invented: %+v", f)
		}
	}
}
