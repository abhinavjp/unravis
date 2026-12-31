package server

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1008f: a recorder that found none of the watched Windows services (and has no added name) writes no services block
// and names the group in the sample's absent list. The series cover counts those samples, so the chart can say "none
// installed" instead of "not recorded". An older recording without the list stays quiet. Every sample here is synthetic.
func TestBL1008fSeriesCountsAbsentGroup(t *testing.T) {
	absent := func(i int) blackbox.Sample {
		s := svcSample(i, nil)
		s.Absent = []string{"services", "iis"}
		return s
	}
	ans := svcBuild(t, []blackbox.Sample{absent(0), absent(1), svcSample(2, nil)})
	c := svcCover(t, ans)
	if c.Absent != 2 || c.Read != 0 || c.Missing != 0 {
		t.Fatalf("services cover = %+v, want absent 2, read 0, missing 0", c)
	}
	for _, g := range ans.Groups {
		if g.Group == "iis" && g.Absent != 2 {
			t.Errorf("iis cover = %+v, want absent 2: every group of the list is counted", g)
		}
		if g.Group != "services" && g.Group != "iis" && g.Absent != 0 {
			t.Errorf("%s counted absent %d, but the list never named it", g.Group, g.Absent)
		}
	}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"absent":2`) {
		t.Errorf("absent not in the answer: %s", raw)
	}

	// A recording written before the list existed: no block, no list. Nothing is said, so the chart keeps "not recorded".
	old := svcBuild(t, []blackbox.Sample{svcSample(0, nil), svcSample(1, nil)})
	if c := svcCover(t, old); c.Absent != 0 || c.Read != 0 {
		t.Errorf("older recording cover = %+v, want nothing", c)
	}
	if raw, _ := json.Marshal(svcCover(t, old)); strings.Contains(string(raw), "absent") {
		t.Errorf("absent written as 0: %s", raw)
	}

	// A word that is not a chart group is ignored.
	odd := svcSample(0, nil)
	odd.Absent = []string{"vmware-tools-not-a-group"}
	if c := svcCover(t, svcBuild(t, []blackbox.Sample{odd})); c.Absent != 0 {
		t.Errorf("unknown word counted: %+v", c)
	}
}
