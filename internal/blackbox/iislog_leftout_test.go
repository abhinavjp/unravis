package blackbox

import (
	"encoding/json"
	"testing"
)

func TestIISLogLeftOutCounts(t *testing.T) {
	const off = `<site name="Off" id="2"><logFile enabled="false" period="Hourly"/></site>`
	const hourly = `<site name="Hourly" id="3"><logFile period="Hourly"/></site>`
	const ncsa = `<site name="NCSA" id="4"><logFile logFormat="NCSA"/></site>`
	for _, tc := range []struct {
		name, defaults, sites string
		wantRows              int
		want                  IISLogLeftOut
	}{
		{"mixed host", ``, defSite + off + hourly + ncsa, 1, IISLogLeftOut{NotDaily: 2, Off: 1}},
		{"all left out", ``, off + hourly + ncsa, 0, IISLogLeftOut{NotDaily: 2, Off: 1}},
		{"central log", `centralLogFileMode="CentralW3C"`, defSite + off + hourly, 0, IISLogLeftOut{Off: 1, Central: 2}},
		{"none left out", ``, defSite, 1, IISLogLeftOut{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMachine()
			m.iis(iisXML(tc.defaults, tc.sites, ``))
			env := m.env()
			read := env.ReadFile
			reads := 0
			env.ReadFile = func(path string, limit int64) ([]byte, error) {
				reads++
				return read(path, limit)
			}
			disc := DiscoverIISLogSites(env)
			if reads != 1 || disc.Failed || disc.LeftOut != tc.want || len(disc.Sites) != tc.wantRows {
				t.Fatalf("discovery after %d reads: %+v, want %d folders and %+v", reads, disc, tc.wantRows, tc.want)
			}
			if tc.wantRows > 0 {
				fx := newIISFixture(t, 1)
				disc.Sites[0].Dir = fx.dir(1)
			}
			g, err := newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery { return disc }})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
			out := collectIISLog(t, g, iisT0)
			if len(out.Sites) != tc.wantRows {
				t.Fatalf("got %d site rows, want %d", len(out.Sites), tc.wantRows)
			}
			if tc.want != (IISLogLeftOut{}) && (out.LeftOut == nil || *out.LeftOut != tc.want) {
				t.Fatalf("excluded sites: got %+v, want %+v", out.LeftOut, tc.want)
			}
			data, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			if _, present := fields["leftOut"]; present != (tc.want != (IISLogLeftOut{})) {
				t.Fatalf("unexpected leftOut field presence in %s", data)
			}
			if _, present := fields["sites"]; present != (tc.wantRows > 0) {
				t.Fatalf("unexpected sites field presence in %s", data)
			}
		})
	}
}

func TestIISLogLeftOutSampleBytes(t *testing.T) {
	// Even one-digit site IDs need this many bytes per declaration. Using the bound for all three counts at once
	// is conservative because they share one settings file and a site contributes to only one count.
	const maxCount = maxIISConfigBytes / len(`<site id="1"/>`)
	sample := Sample{IISLog: &IISLogGroup{Sites: []IISLogSite{{Name: "W3SVC1"}}}}
	without, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	sample.IISLog.LeftOut = &IISLogLeftOut{NotDaily: maxCount, Off: maxCount, Central: maxCount}
	with, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}
	added := len(with) - len(without)
	t.Logf("leftOut added %d bytes", added)
	if added <= 0 || added > 64 {
		t.Fatalf("leftOut added %d bytes, want 1 to 64", added)
	}
}
