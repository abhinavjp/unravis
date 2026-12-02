package releasedash

import (
	"api-audit-explorer/internal/localci"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegressionStartOnlyAndRecommendationCap(t *testing.T) {
	f := newCIFixture(t)
	host, err := os.Hostname()
	must(t, err)
	must(t, localci.WriteStart(f.dir, "drained", localci.StartInfo{Host: host}))
	must(t, localci.WriteStart(f.dir, "remote-drained", localci.StartInfo{Host: host + "-remote"}))
	h := localci.Heartbeat{Name: "cores96", State: "ready", LastSeen: time.Now(), Specs: &localci.Specs{LogicalCores: 96}}
	b, err := json.Marshal(h)
	must(t, err)
	writeFile(t, filepath.Join(f.dir, "agents", "cores96.json"), string(b))
	out := decode[HSPolicy](t, f.get(t, "/api/policy"))
	by := map[string]HSMachine{}
	for _, m := range out.Machines {
		by[m.Name] = m
	}
	m := by["drained"]
	if m.State != "gone" || !m.CanStart || m.Slots != 0 || m.Running != 0 || m.LastSeen != "" || m.Specs != nil {
		t.Fatal(m)
	}
	if by["remote-drained"].CanStart {
		t.Fatal(by["remote-drained"])
	}
	if a := by["cores96"].Advice; a == nil || a.Recommended != 64 {
		t.Fatal(a)
	}
	b, err = json.Marshal(HSSpecs{LogicalCores: 96})
	must(t, err)
	for _, k := range []string{"ramGb", "freeDiskGb", "minFreeGb"} {
		if strings.Contains(string(b), k) {
			t.Fatal(string(b))
		}
	}
}

func TestHistoryWidthUsesSlotStartAndLegacyStart(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		t.Run(map[bool]string{false: "ran", true: "legacy"}[legacy], func(t *testing.T) {
			dir := t.TempDir()
			store, err := localci.OpenStore(dir)
			must(t, err)
			start := time.Now().UTC().Truncate(time.Second)
			id, runDir, err := store.NewRun(start, "ci")
			must(t, err)
			jobs := make([]*localci.JobResult, 6)
			for i := range jobs {
				ran := start.Add(time.Duration(i/2) * time.Minute)
				jobs[i] = &localci.JobResult{Start: start, Ran: ran, End: ran.Add(time.Minute)}
				if legacy {
					jobs[i].Start, jobs[i].Ran = ran, time.Time{}
				}
			}
			must(t, localci.WriteRunRecord(runDir, &localci.RunResult{Workflow: "ci.yml", Jobs: jobs}))
			must(t, store.AppendIndex(localci.IndexEntry{RunID: id, Repo: "o/r"}, nil))
			width, _, _ := historyWidth(dir, map[string]bool{"o/r": true})
			if width != 2 {
				t.Fatalf("width = %d, want 2", width)
			}
		})
	}
}
