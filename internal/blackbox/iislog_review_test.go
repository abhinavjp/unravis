package blackbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// siteIDs is the ids DiscoverIISLogSites lists, in order.
func siteIDs(d IISLogDiscovery) string {
	var ids []string
	for _, s := range d.Sites {
		ids = append(ids, s.ID)
	}
	return strings.Join(ids, ",")
}

func TestDiscoverIISLogSitesReadsOnlyDailyW3CAndInheritsSiteDefaults(t *testing.T) {
	site := func(id, logFile string) string {
		return fmt.Sprintf(`<site name="S%s" id="%s">%s</site>`, id, id, logFile)
	}
	for _, tc := range []struct {
		name, defaults, sites string
		want, why             string
	}{
		{"nothing said is W3C daily", ``, site("1", ``) + site("2", `<logFile/>`), "1,2", ""},
		{"explicit W3C daily, any case", ``, site("1", `<logFile logFormat="w3c" period="DAILY"/>`), "1", ""},
		{"hourly, weekly, monthly and size-based are not read", ``, site("1", `<logFile period="Hourly"/>`) + site("2", `<logFile period="Weekly"/>`) +
			site("3", `<logFile period="Monthly"/>`) + site("4", `<logFile period="MaxSize"/>`) + site("5", ``), "5", ""},
		{"NCSA, IIS and custom formats are not read", ``, site("1", `<logFile logFormat="NCSA"/>`) + site("2", `<logFile logFormat="IIS"/>`) +
			site("3", `<logFile logFormat="Custom"/>`) + site("4", ``), "4", ""},
		{"a site inherits the defaults' period", `period="Hourly"`, site("1", ``) + site("2", `<logFile period="Daily"/>`), "2", ""},
		{"a site inherits the defaults' format", `logFormat="NCSA"`, site("1", ``) + site("2", `<logFile logFormat="W3C"/>`), "2", ""},
		{"a site inherits logging off from the defaults", `enabled="false"`, site("1", ``) + site("2", `<logFile enabled="true"/>`), "2", ""},
		{"a site can switch logging off itself", ``, site("1", `<logFile enabled="False"/>`) + site("2", ``), "2", ""},
		{"no site writes daily W3C", ``, site("1", `<logFile period="Hourly"/>`) + site("2", `<logFile logFormat="NCSA"/>`), "", "no IIS site writes daily W3C logs"},
		{"logging off everywhere keeps its old reason", `enabled="false"`, site("1", ``), "", "switched off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMachine()
			m.iis(iisXML(tc.defaults, tc.sites, ``))
			disc := DiscoverIISLogSites(m.env())
			if got := siteIDs(disc); got != tc.want || disc.Failed {
				t.Fatalf("sites %q (failed %v), want %q: %+v", got, disc.Failed, tc.want, disc)
			}
			if tc.why != "" {
				if !strings.Contains(disc.Why, tc.why) {
					t.Fatalf("reason %q, want it to mention %q", disc.Why, tc.why)
				}
				_, err := newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery { return disc }})
				if disc.LeftOut.NotDaily > 0 || disc.LeftOut.Off > 0 || disc.LeftOut.Central > 0 {
					if err != nil {
						t.Fatalf("group with left-out sites, got %v", err)
					}
				} else if !errors.Is(err, errNotApplicable) || notApplicableReason(err) != disc.Why {
					t.Fatalf("not applicable with the reason, got %v", err)
				}
			}
		})
	}
	// The sources manifest still lists every site's folder (it names files to import, not the daily reader's folders).
	m := newMachine()
	m.iis(iisXML(`enabled="false"`, site("1", `<logFile period="Hourly" enabled="true"/>`)+site("2", ``), ``))
	doc := discover(m, Config{})
	if e := find(t, doc, "iis.site.1"); strings.Contains(e.Label, "logging off") {
		t.Errorf("a site that turns logging back on: %q", e.Label)
	}
	if e := find(t, doc, "iis.site.2"); !strings.HasSuffix(e.Label, "(logging off)") {
		t.Errorf("logging off inherited from the defaults: %q", e.Label)
	}
}

func TestDiscoverIISLogSitesSeparatesAFailedReadFromNoIIS(t *testing.T) {
	read := func(data string, err error) IISLogDiscovery {
		m := newMachine()
		env := m.env()
		env.ReadFile = func(string, int64) ([]byte, error) { return []byte(data), err }
		return DiscoverIISLogSites(env)
	}
	good := iisXML(``, defSite, ``)
	if d := read(good, nil); d.Failed || len(d.Sites) != 1 {
		t.Fatalf("readable: %+v", d)
	}
	for name, d := range map[string]IISLogDiscovery{
		"sharing violation":        read("", &fs.PathError{Op: "open", Path: "applicationHost.config", Err: errors.New("The process cannot access the file")}),
		"access denied":            read("", &fs.PathError{Op: "open", Path: "applicationHost.config", Err: fs.ErrPermission}),
		"read mid-write":           read("", nil),
		"half a document":          read(good[:len(good)/2], nil),
		"not a document":           read("MZ\x00\x01 binary", nil),
		"cut off before the sites": read(`<?xml version="1.0" encoding="UTF-8"?><configuration><system.applicationHost><sites>`, nil),
	} {
		if !d.Failed || len(d.Sites) != 0 || d.Why == "" {
			t.Errorf("%s: a failed read must say so and list nothing: %+v", name, d)
		}
	}
	// IIS that is not installed is an answer, not a failure.
	if d := read("", &fs.PathError{Op: "open", Path: "applicationHost.config", Err: fs.ErrNotExist}); d.Failed || len(d.Sites) != 0 || d.Why == "" {
		t.Errorf("no IIS: %+v", d)
	}
	// A readable document with no sites is an empty list, not a failure.
	if d := read(iisXML(``, ``, ``), nil); d.Failed || len(d.Sites) != 0 {
		t.Errorf("no sites: %+v", d)
	}
}

func TestIISLogGroupKeepsItsFoldersWhenTheSettingsCannotBeRead(t *testing.T) {
	fx := newIISFixture(t, 1, 2)
	fail := false
	lists := 0
	list := func() IISLogDiscovery {
		lists++
		if fail {
			return IISLogDiscovery{Failed: true, Why: "the IIS settings could not be read just now"}
		}
		return fx.discovery()
	}
	g, err := newIISLogGroup(GroupDeps{IISLogSites: list})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
	collectIISLog(t, g, iisT0)
	readers := []any{g.(*iisLogGroup).folders[0].rd, g.(*iisLogGroup).folders[1].rd}
	fx.append(1, iisRow(200, 5), iisRow(503, 9))

	// The next refresh (on the manifest cadence) fails.
	fail = true
	now := iisT0.Add(iisLogRefreshEvery + time.Second)
	out := collectIISLog(t, g, now)
	one := iisRowOf(t, out, "W3SVC1")
	if one.Requests != 2 || one.Status503 != 1 || iisHasFlag(one, IISLogFlagReset) || len(out.Sites) != 2 {
		t.Fatalf("a failed read of the settings must not cost the cursors or the counts: %+v", out.Sites)
	}
	if g.(*iisLogGroup).folders[0].rd != readers[0] || g.(*iisLogGroup).folders[1].rd != readers[1] {
		t.Fatal("readers were replaced")
	}
	// It is asked again at the shorter cadence, not at once and not after a whole refresh period.
	before := lists
	for i := 1; i < 20; i++ { // 4 minutes 45 seconds
		collectIISLog(t, g, now.Add(time.Duration(i)*15*time.Second))
	}
	if lists != before {
		t.Fatalf("asked %d more times inside the retry period", lists-before)
	}
	fail = false
	fx.append(1, iisRow(200, 1))
	out = collectIISLog(t, g, now.Add(iisLogChangeRefreshMin+time.Second))
	if lists != before+1 {
		t.Fatalf("not asked again after the retry period: %d", lists-before)
	}
	if one := iisRowOf(t, out, "W3SVC1"); one.Requests != 1 || iisHasFlag(one, IISLogFlagReset) {
		t.Fatalf("after the settings are readable again: %+v", one)
	}

	// A successful read with no sites really does drop them.
	fx.sites = nil
	if _, err := g.Collect(now.Add(iisLogChangeRefreshMin+iisLogRefreshEvery+time.Minute), 15); !errors.Is(err, errNotApplicable) {
		t.Fatalf("an empty list that was read must drop the folders: %v", err)
	}
}

func TestIISLogGroupAFailedFirstReadIsNotApplicableWithTheReason(t *testing.T) {
	_, err := newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery {
		return IISLogDiscovery{Failed: true, Why: "the IIS settings could not be read just now"}
	}})
	if !errors.Is(err, errNotApplicable) || !strings.Contains(notApplicableReason(err), "could not be read") {
		t.Fatalf("got %v", err)
	}
}

func TestIISLogGroupFolderWithNoReadableDailyFileIsSilent(t *testing.T) {
	fx := newIISFixture(t, 1)
	// A second site whose folder holds only hourly, size-based and stray files.
	fx.add(2, "Hourly", "")
	for _, name := range []string{"u_ex26120612.log", "u_extend1.log", "u_inex261206.log", "notes.txt"} {
		writeFile(t, filepath.Join(fx.dir(2), name), []byte(iisFields+iisRow(200, 1)))
	}
	g := fx.group(t)
	for i := 0; i < 12; i++ {
		now := iisT0.Add(time.Duration(i) * 15 * time.Second)
		out := collectIISLog(t, g, now)
		if len(out.Sites) != 1 || out.Sites[0].Name != "W3SVC1" {
			t.Fatalf("round %d: a folder with no readable daily file must have no row, never zeros: %+v", i, out.Sites)
		}
		fx.append(1, iisRow(200, 1))
	}
	// Alone, it is silence for the whole group.
	only := newIISFixture(t)
	only.add(2, "Hourly", "")
	writeFile(t, filepath.Join(only.dir(2), "u_ex26120612.log"), []byte(iisFields+iisRow(200, 1)))
	g2 := only.group(t)
	for i := 0; i < 8; i++ {
		if v, err := g2.Collect(iisT0.Add(time.Duration(i)*15*time.Second), 15); v != nil || !errors.Is(err, errNotApplicable) {
			t.Fatalf("round %d: %v, %v", i, v, err)
		}
	}
}

func TestIISLogGroupFirstFileInAnEmptyFolderIsCountedFromItsStart(t *testing.T) {
	fx := newIISFixture(t)
	fx.add(1, "Empty", "")
	g := fx.group(t)
	for i := 0; i < 3; i++ {
		if v, err := g.Collect(iisT0.Add(time.Duration(i)*15*time.Second), 15); v != nil || !errors.Is(err, errNotApplicable) {
			t.Fatalf("round %d: %v, %v", i, v, err)
		}
	}
	writeFile(t, filepath.Join(fx.dir(1), iisDay), []byte(iisFields+iisRow(200, 1)+iisRow(500, 2)))
	// The folder is looked at again when its write time changes or on the reader's own cadence (5 minutes).
	var row IISLogSite
	for i := 3; i < 3+25; i++ {
		v, err := g.Collect(iisT0.Add(time.Duration(i)*15*time.Second), 15)
		if err == nil {
			row = iisRowOf(t, v.(*IISLogGroup), "W3SVC1")
			break
		}
	}
	if row.IISLogCounts == nil || row.Requests != 2 || row.Status500 != 1 {
		t.Fatalf("first file of a folder that was empty: %+v", row)
	}
}

func TestIISLogGroupFolderOrFileGoneAfterAttachIsNeverZeroCounts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove func(fx *iisFixture)
	}{
		{"the log file is deleted", func(fx *iisFixture) {
			if err := os.Remove(filepath.Join(fx.dir(1), iisDay)); err != nil {
				t.Fatal(err)
			}
		}},
		{"the whole folder is deleted", func(fx *iisFixture) {
			if err := os.RemoveAll(fx.dir(1)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fx := newIISFixture(t, 1, 2)
			g := fx.group(t)
			collectIISLog(t, g, iisT0)
			fx.append(1, iisRow(200, 1))
			if r := iisRowOf(t, collectIISLog(t, g, iisT0.Add(15*time.Second)), "W3SVC1"); r.Requests != 1 {
				t.Fatalf("before: %+v", r)
			}
			tc.remove(fx)
			for i := 2; i < 10; i++ {
				out := collectIISLog(t, g, iisT0.Add(time.Duration(i)*15*time.Second))
				for _, s := range out.Sites {
					if s.Name == "W3SVC1" && (s.IISLogCounts != nil || s.IISLogTimes != nil) {
						t.Fatalf("round %d: a folder with nothing to read must not write counts: %+v", i, s)
					}
				}
				if i >= 3 {
					for _, s := range out.Sites {
						if s.Name == "W3SVC1" {
							t.Fatalf("round %d: still a row for a folder that is gone: %+v", i, s)
						}
					}
				}
				if iisRowOf(t, out, "W3SVC2").IISLogCounts == nil {
					t.Fatalf("round %d: the other site is unaffected", i)
				}
			}
		})
	}
}

func TestIISLogGroupWithOnlyAVanishedFolderIsSilent(t *testing.T) {
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	collectIISLog(t, g, iisT0)
	if err := os.RemoveAll(fx.dir(1)); err != nil {
		t.Fatal(err)
	}
	gone := collectIISLog(t, g, iisT0.Add(15*time.Second))
	if len(gone.Sites) != 1 || gone.Sites[0].IISLogCounts != nil || !iisHasFlag(gone.Sites[0], IISLogFlagReset) {
		t.Fatalf("the round that finds it gone says so once, with no counts: %+v", gone.Sites)
	}
	for i := 2; i < 8; i++ {
		if v, err := g.Collect(iisT0.Add(time.Duration(i)*15*time.Second), 15); v != nil || !errors.Is(err, errNotApplicable) {
			t.Fatalf("round %d: %v, %v", i, v, err)
		}
	}
}

func TestIISLogGroupSecondPassIsSkippedWhenNoByteIsLeftForAFolder(t *testing.T) {
	fx := newIISFixture(t, 1)
	g := fx.group(t)
	var limits []uint64
	g.beforeRead = func(_ int, limit uint64) { limits = append(limits, limit) }
	collectIISLog(t, g, iisT0)
	limits = nil
	// More than one folder's own cap of 4 MiB, with plenty of the group's 16 MiB left: the folder stops at its own cap
	// and gets nothing more this round (the second pass has 0 bytes to give it).
	row := iisRow(200, 5)
	fx.append(1, strings.Repeat(row, 4<<20/len(row)+10))
	out := collectIISLog(t, g, iisT0.Add(15*time.Second))
	one := iisRowOf(t, out, "W3SVC1")
	if !out.ReadCapped || !iisHasFlag(one, IISLogFlagBehind) || one.BehindBytes == 0 || one.Requests != uint64(4<<20/len(row)) {
		t.Fatalf("folder cap: %+v", one)
	}
	if len(limits) != 1 {
		t.Fatalf("reads this round with their byte limits: %v", limits)
	}
	for _, l := range limits {
		if l == 0 {
			t.Fatalf("a read with a limit of 0 bytes: %v", limits)
		}
	}
}

func TestIISLogGroupFailedSettingsReadIsRetriedAtMostEveryFiveMinutesWhateverTheProcessSetDoes(t *testing.T) {
	fx := newIISFixture(t, 1)
	fail, lists := false, 0
	list := func() IISLogDiscovery {
		lists++
		if fail {
			return IISLogDiscovery{Failed: true, Why: "the IIS settings could not be read just now"}
		}
		return fx.discovery()
	}
	g, err := newIISLogGroup(GroupDeps{IISLogSites: list, ProcessSetChanged: func() bool { return true }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
	collectIISLog(t, g, iisT0)
	fail = true
	now := iisT0.Add(iisLogRefreshEvery + time.Second) // the read that fails
	collectIISLog(t, g, now)
	lists = 0
	for i := 1; i <= 8*60; i++ { // 2 hours of ticks at 15 s, the settings failing the whole time
		collectIISLog(t, g, now.Add(time.Duration(i)*15*time.Second))
	}
	if want := 2 * 60 / 5; lists > want || lists < want-1 {
		t.Fatalf("%d reads of the settings in 2 hours of failures, want one per 5 minutes (%d)", lists, want)
	}
}
