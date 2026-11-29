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
