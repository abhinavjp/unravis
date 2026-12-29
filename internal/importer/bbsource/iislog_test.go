package bbsource

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/importer"
)

// BL-AUD-076: the request log numbers become one series per website folder; a row that counted nothing gives no event,
// and no website name or route text leaves the line.
func TestIISLogSitesBecomeSeries(t *testing.T) {
	const rec = `{"v":1,"run":"r","seq":1,"t":"2026-10-20T08:00:00Z","iisLog":{"sites":[{"name":"W3SVC2","siteName":"ACME-SECRET","requests":12,"status5xx":3,"p95Ms":800,"maxMs":900,"timed":12},{"name":"W3SVC12","flags":["unreadable"]},{"name":"C:\\ACME-SECRET","requests":1}]}}
{"v":1,"run":"r","seq":2,"t":"2026-10-20T08:00:15Z","iisLog":{"sites":[{"name":"W3SVC2","requests":0}]}}
`
	got := map[string][]float64{}
	sites := 0
	evs, _, err := parse(t, rec, importer.Options{})
	for _, e := range evs {
		for _, v := range e.Attrs {
			if strings.Contains(v, "ACME") {
				t.Errorf("name text left the line: %v", e.Attrs)
			}
		}
		if e.Kind == KindIISSite {
			sites++
		}
		if e.Attrs["object"] == IISLogObject {
			k := e.Attrs["instance"] + " " + e.Attrs["counter"]
			got[k] = append(got[k], *e.Value)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if sites != 1 || len(got) != 4 {
		t.Fatalf("sites %d, series %v", sites, got)
	}
	if v := got["W3SVC2 IIS Log Requests"]; len(v) != 2 || v[0] != 12 || v[1] != 0 {
		t.Errorf("requests %v", v)
	}
	if v := got["W3SVC2 IIS Log Over 5 s"]; len(v) != 1 || v[0] != 0 {
		t.Errorf("over 5 s %v (a reading with no durations has none)", v)
	}
}
