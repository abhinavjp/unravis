package cmdtree

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1360, at the command line: a PC without IIS records the HTTP.sys error log and says iisLog does not apply. Coverage must not say
// IIS logs were recorded.
func TestBL1360CoverageHTTPErrOnAPCWithoutIISIsNoIISLog(t *testing.T) {
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 30; i++ {
		now = opsFixT0.Add(time.Duration(i) * 20 * time.Second)
		cpu := 1.0
		s := blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, CPU: &cpu, HTTPErr: &blackbox.HTTPErrGroup{}, Absent: []string{"iis", "iisLog"}}
		if err := st.Append(s, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	e := newOpsEnv(t)
	e.useRecording(dir)
	d := bbData(t, e.bbRun("coverage", bbFrom, bbTo))
	for _, dt := range d["dataTypes"].([]any) {
		if m := dt.(map[string]any); m["type"] == "iis_log" {
			if m["recorded"] != false || m["rows"] != float64(0) {
				t.Errorf("iis_log %v", m)
			}
			return
		}
	}
	t.Fatal("no iis_log type")
}
