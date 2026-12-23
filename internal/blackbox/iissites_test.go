package blackbox

import (
	"strconv"
	"testing"
	"time"
)

func sitePath(site, counter string) string { return `\Web Service(` + site + `)\` + counter }

func newSitesTestGroup(t *testing.T, src *httpFakeSource, changed func() bool) *iisSitesGroup {
	t.Helper()
	g, err := newIISSitesGroup(GroupDeps{Source: src, Cores: 4, ProcessSetChanged: changed})
	if err != nil {
		t.Fatal(err)
	}
	return g.(*iisSitesGroup)
}

func TestIISSitesGroupMapsSitesAndSkipsTotal(t *testing.T) {
	src := &httpFakeSource{}
	for _, site := range []string{"Shop (Staging)", "Default Web Site", "_Total"} {
		for _, c := range iisSiteCounters {
			src.paths = append(src.paths, sitePath(site, c.counter))
			src.readings = append(src.readings, CounterReading{Path: sitePath(site, c.counter), Value: 5, OK: true})
		}
	}
	g := newSitesTestGroup(t, src, nil)
	now := time.Unix(1000, 0)
	var out any
	for i := range 3 { // rates need two baselines
		v, err := g.Collect(now.Add(time.Duration(i*5)*time.Second), 5)
		if err != nil {
			t.Fatal(err)
		}
		out = v
	}
	grp := out.(*IISSitesGroup)
	if len(grp.Rows) != 2 || grp.Rows[0].Name != "Default Web Site" || grp.Rows[1].Name != "Shop (Staging)" {
		t.Fatalf("rows = %+v", grp.Rows)
	}
	r := grp.Rows[0]
	if r.CurrentConnections == nil || r.RequestsPerSec == nil || r.UptimeSec == nil || *r.RequestsPerSec != 5 {
		t.Fatalf("row = %+v", r)
	}
}

// A counter that is not read stays absent, and a failed reading never becomes a zero.
func TestIISSitesGroupLeavesUnreadAbsent(t *testing.T) {
	src := &httpFakeSource{paths: []string{sitePath("a", "Current Connections"), sitePath("a", "Service Uptime")}}
	src.readings = []CounterReading{{Path: src.paths[0], Value: 2, OK: true}, {Path: src.paths[1], OK: false}}
	g := newSitesTestGroup(t, src, nil)
	v, err := g.Collect(time.Unix(1000, 0), 5)
	if err != nil {
		t.Fatal(err)
	}
	r := v.(*IISSitesGroup).Rows[0]
	if r.UptimeSec != nil || r.RequestsPerSec != nil || r.CurrentConnections == nil {
		t.Fatalf("row = %+v", r)
	}
}

func TestIISSitesGroupCapsAndRefreshes(t *testing.T) {
	src := &httpFakeSource{}
	for i := range iisSiteCap + 3 {
		p := sitePath("s"+strconv.Itoa(1000+i), "Current Connections")
		src.paths = append(src.paths, p)
		src.readings = append(src.readings, CounterReading{Path: p, Value: 1, OK: true})
	}
	changed := false
	g := newSitesTestGroup(t, src, func() bool { return changed })
	v, err := g.Collect(time.Unix(1000, 0), 5)
	if err != nil {
		t.Fatal(err)
	}
	if grp := v.(*IISSitesGroup); len(grp.Rows) != iisSiteCap || grp.RowsMore != 3 {
		t.Fatalf("rows %d more %d", len(grp.Rows), grp.RowsMore)
	}
	changed = true
	if _, err := g.Collect(time.Unix(1005, 0), 5); err != nil || src.refreshes != 1 {
		t.Fatalf("refreshes %d err %v", src.refreshes, err)
	}
	if err := g.Close(); err != nil || src.closed {
		t.Fatal("a source the factory did not create must stay open")
	}
}
