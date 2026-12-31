package blackbox

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// L3 (BL-818): with the port figures on, a round in which every TCP read failed is no reading: the group is left out
// (and so named missing), not recorded as a group that holds reasons alone. One count that was read is a reading.
func TestBL818ReviewATotalTCPFailureIsNotAReading(t *testing.T) {
	boom := errors.New("boom")
	ports := &dynamicPorts{rng: settledRange(portRange{}, noRangeDenied),
		counts: func(portRange) (tcpStates, error) { return tcpStates{}, boom },
		v6:     func() (uint32, bool, error) { return 0, false, boom }}
	g := &tcpGroup{src: &memPressureFakeSource{}, eng: NewEngine(nil, 1), counts: tcpOKCounts, ports: ports}
	if v, err := g.Collect(time.Unix(1015, 0), 15); v != nil || err != nil {
		raw, _ := json.Marshal(v)
		t.Fatalf("every read failed, yet the group was recorded: %s %v", raw, err)
	}
	ports.v6 = func() (uint32, bool, error) { return 3, true, nil }
	v, err := g.Collect(time.Unix(1030, 0), 15)
	grp, _ := v.(*TCPGroup)
	if err != nil || grp == nil || grp.DynamicPorts == nil || *grp.DynamicPorts.V6.TimeWait != 3 || grp.DynamicPorts.V4.NoCount != noCountUnread {
		t.Fatalf("one count was read: %+v %v", v, err)
	}
	// The range alone is a reading too.
	ports.v6 = func() (uint32, bool, error) { return 0, false, boom }
	ports.rng = settledRange(portRange{1025, 255}, "")
	if v, _ := g.Collect(time.Unix(1045, 0), 15); v == nil || v.(*TCPGroup).DynamicPorts.V4.RangeStart == nil {
		t.Fatalf("the range was read: %+v", v)
	}
}

// L4 (BL-697): the starting point of the low disk trigger is per drive. A drive first read later that is already short is
// where it started, not news; it fires once it has been seen with room and then runs short.
func TestBL697ReviewADriveFirstSeenLaterAndAlreadyShortDoesNotFire(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{LowDisk: true})
	limit := float64(r.cfg.MinFreePercent)
	r.round(0, Sample{Volumes: []VolumeFree{{D: "E", P: 50}}})
	r.round(time.Minute, Sample{Volumes: []VolumeFree{{D: "E", P: 50}}})
	late := func(p float64) Sample { return Sample{Volumes: []VolumeFree{{D: "E", P: 50}, {D: "G", P: p}}} }
	r.round(time.Minute, late(3)) // G shows up for the first time, already short
	r.round(5*time.Minute, late(3))
	r.round(5*time.Minute, late(3))
	if len(r.made) != 0 {
		t.Fatalf("a drive that was short at its first reading fired: %+v", r.made)
	}
	r.restart() // the starting point is kept over a restart
	r.round(time.Minute, late(3))
	r.round(5*time.Minute, late(3))
	if len(r.made) != 0 {
		t.Fatalf("fired after a restart: %+v", r.made)
	}
	r.round(time.Hour, late(50))
	r.round(time.Minute, late(limit+4))
	r.round(5*time.Minute, late(limit+4))
	if len(r.made) != 1 || !slices.Equal(r.made[0].Triggers, []AutoTrigger{{AutoLowDisk, "G"}}) {
		t.Fatalf("a drive that ran short after it was seen with room did not fire: %+v", r.made)
	}
	// Bounded: drives past the limit never get a starting point and never fire.
	var many Sample
	for i := range autoMaxDrives + 8 {
		many.Volumes = append(many.Volumes, VolumeFree{D: "v" + string(rune('a'+i%26)) + string(rune('a'+i/26)), P: 50})
	}
	r.round(time.Hour, many)
	r.round(time.Minute, many) // the state is written by the round after
	if st, _ := readAutoState(r.cfg.Folder); len(st.Drives) != autoMaxDrives {
		t.Fatalf("%d drives kept", len(st.Drives))
	}
}

// L5 (BL-697): a half bundle that cannot be removed at the start stays on record and is removed as soon as it can be.
func TestBL697ReviewAHalfBundleThatCannotBeRemovedStaysOnRecord(t *testing.T) {
	r := newAutoRig(t, AutoSnapshotSettings{ServiceRestart: true})
	dir := filepath.Join(r.cfg.Folder, SnapshotsDir)
	st := autoState{Version: 1, Making: "auto-20261126-122900", MakingAt: r.now, Pending: []AutoTrigger{{Kind: AutoServiceRestart, Subject: "W3SVC"}}, PendingAt: r.now}
	raw, _ := json.Marshal(st)
	if _, err := makeSnapshotsDir(r.cfg.Folder); err != nil {
		t.Fatal(err)
	}
	// The zip cannot be removed: here a folder that is not empty stands in for a file something holds open.
	zip := filepath.Join(dir, st.Making+".zip")
	if err := os.MkdirAll(filepath.Join(zip, "held"), 0o750); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, st.Making+".manifest.json"), nil)
	put(t, autoStatePath(r.cfg.Folder), raw)
	r.a = nil
	r.restart()
	r.round(0, svcSample(0))
	r.round(time.Minute, svcSample(0))
	got, err := readAutoState(r.cfg.Folder)
	if err != nil || got.Making != "" || !slices.Equal(got.Partials, []string{st.Making}) {
		t.Fatalf("the half bundle is not on record: %+v %v", got, err)
	}
	if it := r.status().Items[0]; it.Result != AutoFailed || it.Reason != autoReasonInterrupted || len(r.status().Items) != 1 {
		t.Fatalf("%+v", r.status().Items)
	}
	// A restart while it is still held keeps it on record, with no second line for the same bundle.
	r.restart()
	r.round(time.Minute, svcSample(0))
	if got, _ = readAutoState(r.cfg.Folder); !slices.Equal(got.Partials, []string{st.Making}) || len(got.Items) != 1 {
		t.Fatalf("after a restart: %+v", got)
	}
	// It can be removed now: the next work of the same run removes it.
	if err := os.RemoveAll(zip); err != nil {
		t.Fatal(err)
	}
	put(t, zip, []byte("half a zip"))
	r.round(time.Minute, svcSample(1))
	r.round(5*time.Minute, svcSample(1))
	r.round(time.Minute, svcSample(1))
	if _, err := os.Lstat(zip); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the half bundle is still there: %v", err)
	}
	if got, _ = readAutoState(r.cfg.Folder); len(got.Partials) != 0 {
		t.Fatalf("after the removal: %+v", got)
	}
	// A name in the state file that is not a bundle of ours is never used as a path.
	if left := retryPartials(dir, []string{"../../x", "auto-20261126-122900"}); len(left) != 0 {
		t.Fatalf("%v", left)
	}
}
