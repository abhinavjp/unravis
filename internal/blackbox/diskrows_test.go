package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

func typedVol(letter, typ string) VolumeRead { return VolumeRead{Letter: letter, Type: typ} }

func lettersOf(v []VolumeFree) string {
	var s []string
	for _, x := range v {
		s = append(s, x.D)
	}
	return strings.Join(s, "")
}

func rowLetters(rows []DiskRow) string {
	var s []string
	for _, r := range rows {
		s = append(s, r.Letter+":"+r.State)
	}
	return strings.Join(s, " ")
}

func selFor(d *DiskDrivesSettings) diskSel {
	c := Default()
	c.Folder = `D:\UnravisBlackbox`
	c.DiskDrives = d
	return c.diskSelection()
}

// Absent: every fixed drive goes in the sample and there are no rows, exactly as in BL-802.
func TestDiskFilterAbsentKeepsEveryFixedDrive(t *testing.T) {
	f := &fakeVolumes{list: []VolumeRead{fixedVol("C"), fixedVol("D"), fixedVol("E"), typedVol("F", DiskTypeRemovable)}}
	c := volumeCache{lister: f}
	if got := lettersOf(c.get(time.Unix(1000, 0))); got != "CDE" {
		t.Fatalf("got %s, want CDE", got)
	}
	if rows := c.snapshot(); len(rows) != 0 {
		t.Fatalf("absent selection must make no rows: %+v", rows)
	}
}

func TestDiskFilterModes(t *testing.T) {
	list := []VolumeRead{fixedVol("C"), fixedVol("D"), fixedVol("E"), fixedVol("G"), typedVol("F", DiskTypeRemovable)}
	cases := []struct {
		name string
		d    *DiskDrivesSettings
		vols string
		rows string
	}{
		{"recording", &DiskDrivesSettings{Mode: "recording"}, "D", "D:ok"},
		{"selected adds the recording drive", &DiskDrivesSettings{Mode: "selected", Letters: []string{"E"}}, "DE", "D:ok E:ok"},
		{"selected a removable letter is skipped", &DiskDrivesSettings{Mode: "selected", Letters: []string{"F"}}, "D", "D:ok F:skipped"},
		{"selected a letter this PC lacks", &DiskDrivesSettings{Mode: "selected", Letters: []string{"Z"}}, "D", "D:ok Z:unreachable"},
		{"all lists fixed only", &DiskDrivesSettings{Mode: "all"}, "CDEG", "C:ok D:ok E:ok G:ok"},
	}
	for _, tc := range cases {
		c := volumeCache{lister: &fakeVolumes{list: list}, sel: selFor(tc.d)}
		if got := lettersOf(c.get(time.Unix(1000, 0))); got != tc.vols {
			t.Errorf("%s: sample volumes %q, want %q", tc.name, got, tc.vols)
		}
		if got := rowLetters(c.snapshot()); got != tc.rows {
			t.Errorf("%s: rows %q, want %q", tc.name, got, tc.rows)
		}
	}
}

func TestDiskRowsValuesTypesAndReasons(t *testing.T) {
	at := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	in := []VolumeRead{
		{Letter: "C", Fixed: true, Type: DiskTypeFixed, Label: "Windows", Info: DiskInfo{Free: 25, Total: 100}},
		{Letter: "D", Fixed: true, Type: DiskTypeFixed, Err: syscall.Errno(21)},
		{Letter: "E", Fixed: true, Type: DiskTypeFixed, Err: errors.New("odd")},
		{Letter: "G", Fixed: true, Type: DiskTypeFixed},
		typedVol("F", DiskTypeRemovable),
		typedVol("H", DiskTypeNetwork),
		typedVol("I", DiskTypeOptical),
	}
	s := selFor(&DiskDrivesSettings{Mode: "selected", Letters: []string{"C", "E", "G", "F", "H", "I"}})
	rows := s.localRows(in, at)
	by := map[string]DiskRow{}
	for _, r := range rows {
		by[r.Letter] = r
	}
	c := by["C"]
	if c.State != DiskOK || c.Label != "Windows" || c.Type != DiskTypeFixed || *c.FreePercent != 25 || *c.FreeBytes != 25 || *c.TotalBytes != 100 || !c.LastGoodAt.Equal(at) || c.Recording {
		t.Errorf("C: %+v", c)
	}
	if d := by["D"]; d.State != DiskUnreachable || d.Reason != ReasonNotReady || !d.Recording || d.FreePercent != nil {
		t.Errorf("D: %+v", d)
	}
	if e := by["E"]; e.State != DiskUnreachable || e.Reason != ReasonUnreadable {
		t.Errorf("E: %+v", e)
	}
	if g := by["G"]; g.State != DiskUnreachable || g.Reason != ReasonUnreadable {
		t.Errorf("G (no size): %+v", g)
	}
	for _, l := range []string{"F", "H", "I"} {
		if r := by[l]; r.State != DiskSkipped || r.FreePercent != nil || r.Label != "" || r.Reason != "" {
			t.Errorf("%s: %+v, want skipped with no value", l, r)
		}
	}
	if by["F"].Type != DiskTypeRemovable || by["H"].Type != DiskTypeNetwork || by["I"].Type != DiskTypeOptical {
		t.Errorf("types: %+v", by)
	}
	ls := make([]string, 0, len(rows))
	for _, r := range rows {
		ls = append(ls, r.Letter)
	}
	if !sort.StringsAreSorted(ls) {
		t.Errorf("rows are in letter order: %v", ls)
	}
}

// Only the recording drive is marked, and the floor stays with it: it is the only row with Recording set.
func TestDiskRowsMarkTheRecordingDrive(t *testing.T) {
	s := selFor(&DiskDrivesSettings{Mode: "all"})
	rows := s.localRows([]VolumeRead{fixedVol("C"), fixedVol("D")}, time.Now())
	if rows[0].Recording || !rows[1].Recording {
		t.Fatalf("%+v", rows)
	}
}

// A local read that does not answer within volumesWait leaves the rows as "waiting" with the last good values.
func TestDiskLocalRowsWaitWhenTheReadHangs(t *testing.T) {
	old := volumesWait
	volumesWait = 30 * time.Millisecond
	t.Cleanup(func() { volumesWait = old })
	b := &blockingVolumes{release: make(chan struct{}), list: []VolumeRead{fixedVol("D")}}
	c := volumeCache{lister: &firstThenBlock{first: []VolumeRead{fixedVol("D")}, b: b}, sel: selFor(&DiskDrivesSettings{Mode: "recording"})}
	t0 := time.Unix(1000, 0)
	c.get(t0)
	if got := rowLetters(c.snapshot()); got != "D:ok" {
		t.Fatalf("first read: %q", got)
	}
	c.get(t0.Add(2 * time.Minute)) // the second read hangs
	r := c.snapshot()
	if len(r) != 1 || r[0].State != DiskWaiting || r[0].FreePercent == nil || r[0].LastGoodAt == nil {
		t.Fatalf("hung read: %+v, want waiting with the last good value", r)
	}
	close(b.release)
	waitFor(t, "late read", func() bool { c.get(t0.Add(3 * time.Minute)); return c.snapshot()[0].State == DiskOK })
}

type firstThenBlock struct {
	first []VolumeRead
	n     int
	b     *blockingVolumes
}

func (f *firstThenBlock) Volumes() []VolumeRead {
	f.n++
	if f.n == 1 {
		return f.first
	}
	return f.b.Volumes()
}

func TestComposeDiskStatusCapsAt16KeepsRecordingAndShares(t *testing.T) {
	var local []DiskRow
	for i := 0; i < 16; i++ {
		l := string(rune('A' + i))
		local = append(local, DiskRow{Letter: l, Type: DiskTypeFixed, State: DiskOK, Recording: l == "P"})
	}
	var shares []DiskRow
	for i := 0; i < 5; i++ {
		shares = append(shares, DiskRow{Path: `\\s\x` + string(rune('a'+i)), Type: DiskTypeShare, State: DiskWaiting})
	}
	st := composeDiskStatus("all", local, shares)
	if len(st.Rows) != MaxDiskEntries || st.More != 5 {
		t.Fatalf("%d rows, more %d; want 16 and 5", len(st.Rows), st.More)
	}
	var gotRec bool
	n := 0
	for _, r := range st.Rows {
		if r.Recording {
			gotRec = true
		}
		if r.Path != "" {
			n++
		}
	}
	if !gotRec || n != 5 {
		t.Fatalf("recording kept %v, shares kept %d: %+v", gotRec, n, st.Rows)
	}
}

// /status: the document keeps its exact old shape without a selection and gets one new key with it.
func TestStatusDocDisksKey(t *testing.T) {
	without := BuildStatusDoc(time.Now(), Default(), Manifest{}, RecorderStatus{State: StateRunning}, true)
	b, _ := json.Marshal(without)
	if strings.Contains(string(b), `"disks"`) {
		t.Fatalf("no selection must mean no disks key: %s", b)
	}
	p := 25.0
	b2 := 100.0
	_ = b2
	with := BuildStatusDoc(time.Now(), Default(), Manifest{}, RecorderStatus{State: StateRunning, Disks: &DiskStatus{Mode: "all", Rows: []DiskRow{{Letter: "D", Type: "fixed", State: "ok", Recording: true, FreePercent: &p}}}}, true)
	raw, _ := json.Marshal(with)
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	if _, ok := keys["disks"]; !ok {
		t.Fatalf("disks key missing: %s", raw)
	}
	var got struct {
		Disks struct {
			Mode string
			Rows []map[string]any
		}
	}
	_ = json.Unmarshal(raw, &got)
	if got.Disks.Mode != "all" || got.Disks.Rows[0]["letter"] != "D" || got.Disks.Rows[0]["recording"] != true || got.Disks.Rows[0]["freePercent"] != 25.0 {
		t.Fatalf("shape: %s", raw)
	}
	if _, has := got.Disks.Rows[0]["path"]; has {
		t.Fatalf("a drive row carries no path: %s", raw)
	}
}

// End to end: a tick with a selection records only the chosen drives in the sample, and Status carries the rows.
func TestTickWithASelectionFiltersTheSampleAndFillsStatus(t *testing.T) {
	g := newRig(t, func(c *Config) { c.DiskDrives = &DiskDrivesSettings{Mode: "selected", Letters: []string{"E"}} })
	g.r.sel.rec, g.r.vols.sel.rec = "D", "D"
	g.r.vols.lister = &fakeVolumes{list: []VolumeRead{fixedVol("C"), fixedVol("D"), fixedVol("E"), fixedVol("G")}}
	g.r.Tick(g.clk.t)
	got, _, err := ReadSamples(context.Background(), portableFolderSource(g.s.Dir()), g.s.Manifest(), t0, t0.Add(time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatalf("%d samples, %v", len(got), err)
	}
	if lettersOf(got[0].Volumes) != "DE" {
		t.Fatalf("sample volumes %q, want DE", lettersOf(got[0].Volumes))
	}
	st := g.r.Status(g.clk.t)
	if st.Disks == nil || st.Disks.Mode != "selected" || rowLetters(st.Disks.Rows) != "D:ok E:ok" {
		t.Fatalf("status disks %+v", st.Disks)
	}
	// Without a selection the status carries none and the sample keeps every fixed drive.
	g2 := newRig(t, nil)
	g2.r.vols.lister = &fakeVolumes{list: []VolumeRead{fixedVol("C"), fixedVol("D")}}
	g2.r.Tick(g2.clk.t)
	if g2.r.Status(g2.clk.t).Disks != nil {
		t.Fatal("no selection, no disks")
	}
}
