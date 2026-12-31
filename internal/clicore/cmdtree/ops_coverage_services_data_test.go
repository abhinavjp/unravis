package cmdtree

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1008 P-06 (REQ-013): `unravis ops coverage` (and MCP ops_coverage, which runs the same verb) reads the services rounds of this
// item's recorder shape (Sample.Services) from the recording files. The file reader finds the group through the presence entry of P-07
// (clioffline.GroupsPresent); BL-1005 owns the kind, the "always listed" rule and the status words. The recording is written by the
// recorder's own store (blackbox.OpenStore), so the files are the real format.

// opsRecordServicesCov writes one hour of rounds, 15 s apart, from 10:00:00 to 10:59:45 (240 rounds; the window 10:00 to 11:00 ends
// before 11:00:00, so no round is written there). Every round has the
// host numbers; a round carries the services block (W3SVC running, MSSQLSERVER stopped) when withServices says so.
func opsRecordServicesCov(t *testing.T, withServices func(at time.Time) bool) string {
	t.Helper()
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	exit := uint32(0)
	i := 0
	for at := opsFixT0; at.Before(opsFixT0.Add(time.Hour)); at = at.Add(15 * time.Second) {
		now = at
		cpu := 20.0
		s := blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: at, CPU: &cpu}
		i++
		if withServices(at) {
			s.Services = &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{
				{Name: "MSSQLSERVER", State: blackbox.ServiceStopped, ExitCode: &exit},
				{Name: "W3SVC", State: blackbox.ServiceRunning},
			}}
		}
		if err := st.Append(s, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestOpsCoverageServicesData(t *testing.T) {
	lastRound := opsFixT0.Add(time.Hour - 15*time.Second)
	holeFrom, holeTo := opsFixT0.Add(20*time.Minute), opsFixT0.Add(40*time.Minute)
	for name, c := range map[string]struct {
		with     func(at time.Time) bool
		recorded bool
		gaps     float64
		rows     float64
		status   string
	}{
		// 240 rounds, every one with the block.
		"recorded every round": {func(time.Time) bool { return true }, true, 0, 240, "recording"},
		// A recorder without the group: BL-1005's not-recorded row, never an error.
		"not recorded": {func(time.Time) bool { return false }, false, 0, 0, "not-recorded"},
		// Twenty minutes with no block (10:20:15 to 10:39:45 dropped: 79 rounds) while the host goes on: one gap of services alone.
		"a hole in the group": {func(at time.Time) bool { return !at.After(holeFrom) || !at.Before(holeTo) }, true, 1, 240 - 79, "recording"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newOpsEnv(t)
			e.useRecording(opsRecordServicesCov(t, c.with))
			opsNow = func() time.Time { return lastRound.Add(10 * time.Second) } // restored by useRecording's cleanup
			d := bbData(t, e.bbRun("coverage", "2026-12-01T10:00:00Z", "2026-12-01T11:00:00Z"))
			types := map[string]map[string]any{}
			for _, dt := range d["dataTypes"].([]any) {
				m := dt.(map[string]any)
				types[m["type"].(string)] = m
			}
			row := types["services"]
			if row == nil {
				t.Fatalf("no services row: BL-1005 lists all seven kinds always (%v)", d["dataTypes"])
			}
			if row["recorded"] != c.recorded || row["readable"] != c.recorded || row["gaps"] != c.gaps || row["rows"] != c.rows || row["status"] != c.status {
				t.Errorf("services row: recorded %v readable %v gaps %v rows %v status %v, want %v %v %v %v %v (%v)",
					row["recorded"], row["readable"], row["gaps"], row["rows"], row["status"], c.recorded, c.recorded, c.gaps, c.rows, c.status, row)
			}
			if c.recorded {
				if row["first"] != "2026-12-01T10:00:00Z" || row["last"] != "2026-12-01T10:59:45Z" || row["lagSeconds"] != float64(10) || row["stale"] != false {
					t.Errorf("services times: first %v last %v lag %v stale %v (%v)", row["first"], row["last"], row["lagSeconds"], row["stale"], row)
				}
			} else if row["first"] != nil || row["last"] != nil || row["lagSeconds"] != nil {
				t.Errorf("a type with no record has no first, last or lag: %v", row)
			}
			// The host rides on every round: recorded, fresh and with no gap in every case, so a services hole is a gap of services only.
			host := types["host_metrics"]
			if host["recorded"] != true || host["gaps"] != float64(0) || host["status"] != "recording" || d["gaps"] != float64(0) {
				t.Errorf("host row %v, recording gaps %v", host, d["gaps"])
			}
			for typ, r := range types {
				if typ != "services" && r["gaps"] != float64(0) {
					t.Errorf("%s has %v gaps; only services may count its own hole (%v)", typ, r["gaps"], r)
				}
			}
		})
	}
}
