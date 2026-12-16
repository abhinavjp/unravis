package blackbox

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func bl1045HTTPCollector(t *testing.T, pools map[string]string, config func() string) *httpGroup {
	t.Helper()
	src := &httpFakeSource{}
	for pool, counter := range pools {
		src.paths = append(src.paths, httpPath(pool, counter))
		src.readings = append(src.readings, httpReading(pool, counter, 3))
	}
	g := newHTTPTestGroup(t, src, nil)
	g.loadPoolSites = func() map[string]iisPoolSites {
		env := SourcesEnv{ReadFile: func(string, int64) ([]byte, error) {
			return []byte(`<configuration><system.applicationHost><sites>` + config() + `</sites></system.applicationHost></configuration>`), nil
		}}
		cfg, err := readIISConfig(env, `C:\Windows`)
		if err != nil {
			t.Fatal(err)
		}
		return cfg.queueSites()
	}
	return g
}

// BL-1045 records all IIS sites using a pool, including modes where the IIS log collector may have no rows.
func TestBL1045HTTPQueueSitesFromConfig(t *testing.T) {
	const sites = `
<site name="Shop" id="10"><logFile enabled="false"/><application path="/" applicationPool="OrdersPool"/></site>
<site name="API" id="2">
  <application path="/" applicationPool="ordersPool"/>
  <application path="/legacy" applicationPool="OrdersPool"/>
  <application path="/other" applicationPool="ChildPool"/>
</site>
<site name="Solo" id="3"><application path="/" applicationPool="SoloPool"/></site>
<site name="Plain" id="4"><application path="/"/></site>
<site id="5"><application path="/" applicationPool="NamelessPool"/></site>
<site name="Empty" id="6"/>`
	for _, tc := range []struct {
		name     string
		defaults string
		implicit string
	}{
		{"built-in default", "", "DefaultAppPool"},
		{"site default", `<siteDefaults><applicationDefaults applicationPool="InheritedPool"/></siteDefaults>`, "InheritedPool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := bl1045HTTPCollector(t, map[string]string{
				"OrdersPool": "CurrentQueueSize", "SoloPool": "MaxQueueItemAge", "NamelessPool": "CurrentQueueSize",
				"DefaultAppPool": "CurrentQueueSize", "InheritedPool": "CurrentQueueSize", "UnknownPool": "CurrentQueueSize",
				"ChildPool": "CurrentQueueSize",
			}, func() string { return sites + tc.defaults })
			want := map[string][]string{
				"OrdersPool": {"API (W3SVC2)", "Shop (W3SVC10)"}, "SoloPool": {"Solo (W3SVC3)"}, "ChildPool": {"API (W3SVC2)"},
				"NamelessPool": {"W3SVC5"}, tc.implicit: {"Plain (W3SVC4)"},
			}
			out, err := g.Collect(time.Unix(1000, 0), 15)
			if err != nil {
				t.Fatal(err)
			}
			grp, ok := out.(*HTTPGroup)
			if !ok || len(grp.Queues) != 7 {
				t.Fatalf("expected seven queues, got %+v", out)
			}
			for _, q := range grp.Queues {
				if !slices.Equal(q.Sites, want[q.Pool]) || q.SitesMore != 0 {
					t.Errorf("%s: got %q and %d more, want %q", q.Pool, q.Sites, q.SitesMore, want[q.Pool])
				}
			}
		})
	}
}

// BL-1045 counts sites beyond the display limit and records refreshed names on later readings.
func TestBL1045HTTPQueueSitesOverflowAndRefresh(t *testing.T) {
	var config strings.Builder
	for i := 70; i > 0; i-- {
		fmt.Fprintf(&config, `<site name="S%d" id="%d"><application path="/" applicationPool="OrdersPool"/></site>`, i, i)
	}
	reads := 0
	g := bl1045HTTPCollector(t, map[string]string{"OrdersPool": "CurrentQueueSize"}, func() string {
		reads++
		return config.String()
	})
	start := time.Unix(1000, 0)
	check := func(now time.Time, want string) {
		t.Helper()
		out, err := g.Collect(now, 15)
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	const before = `{"queues":[{"pool":"OrdersPool","currentQueueSize":3,"sites":["S1 (W3SVC1)","S2 (W3SVC2)","S3 (W3SVC3)"],"sitesMore":67}]}`
	check(start, before)
	config.Reset()
	config.WriteString(`<site name="Shop" id="2"><application path="/" applicationPool="OrdersPool"/></site>`)
	check(start.Add(15*time.Second), before)
	check(start.Add(sourcesRefreshMin*time.Minute), `{"queues":[{"pool":"OrdersPool","currentQueueSize":3,"sites":["Shop (W3SVC2)"]}]}`)
	if reads != 2 {
		t.Errorf("IIS configuration read %d times, want 2", reads)
	}
}

// BL-1088: PoolSitesFromConfig reuses the same pool-to-site map and ordering/limit rules as HTTP queue labels.
func TestBL1088PoolSitesFromConfig(t *testing.T) {
	const xml = `<configuration><system.applicationHost><sites>` +
		`<site name="Shop" id="10"><application path="/" applicationPool="twoSitesPool"/></site>` +
		`<site name="API" id="2"><application path="/" applicationPool="TwoSitesPool"/></site>` +
		`<site id="5"><application path="/" applicationPool="NamelessPool"/></site>` +
		`<site name="S9" id="9"><application path="/" applicationPool="FivePool"/></site>` +
		`<site name="S1" id="1"><application path="/" applicationPool="FivePool"/></site>` +
		`<site name="S4" id="4"><application path="/" applicationPool="FivePool"/></site>` +
		`<site name="S3" id="3"><application path="/" applicationPool="FivePool"/></site>` +
		`<site name="S20" id="20"><application path="/" applicationPool="FivePool"/></site>` +
		`</sites></system.applicationHost></configuration>`
	got := PoolSitesFromConfig([]byte(xml))
	if got == nil {
		t.Fatal("PoolSitesFromConfig returned nil")
	}
	two := got["twositespool"]
	if two.More != 0 || !slices.Equal(two.Sites, []PoolSite{{Name: "API", ID: "2"}, {Name: "Shop", ID: "10"}}) {
		t.Errorf("TwoSitesPool = %+v", two)
	}
	five := got["fivepool"]
	if five.More != 2 || !slices.Equal(five.Sites, []PoolSite{{Name: "S1", ID: "1"}, {Name: "S3", ID: "3"}, {Name: "S4", ID: "4"}}) {
		t.Errorf("FivePool = %+v", five)
	}
	nameless := got["namelesspool"]
	if nameless.More != 0 || !slices.Equal(nameless.Sites, []PoolSite{{Name: "", ID: "5"}}) {
		t.Errorf("NamelessPool = %+v", nameless)
	}
	if none, ok := got["unusedpool"]; ok || none.More != 0 || len(none.Sites) != 0 {
		t.Errorf("UnusedPool = %+v, ok=%v", none, ok)
	}
}
