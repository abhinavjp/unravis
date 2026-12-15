package bbsource

import (
	"testing"

	"api-audit-explorer/internal/importer"
)

// C20: the start and exit counts of a sample become two "Blackbox Processes" counters and each started image name one
// process-start event with the stored process label; a baseline sample (no counts) gives none of them, never a 0.
func TestProcessStartsAndExitsAreImported(t *testing.T) {
	line := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:46:45Z","procBaseline":true}` + "\n" +
		`{"v":1,"run":"r","seq":2,"t":"2001-09-09T01:47:00Z","procStarts":3,"procExits":1,"procStartNames":["sqlservr.exe","TiWorker.exe"],"procStartNamesMore":1}` + "\n"
	evs, _, err := parse(t, line, importer.Options{Pseudonymize: func(kind, v string) string { return "instance-" + v }})
	if err != nil {
		t.Fatal(err)
	}
	counters := map[string]float64{}
	var labels []string
	for _, e := range evs {
		switch {
		case e.Kind == KindCounter && e.Attrs["object"] == "Blackbox Processes":
			if e.Start.Second() != 0 {
				t.Errorf("a churn counter on the baseline sample: %+v", e)
			}
			counters[e.Attrs["counter"]] = *e.Value
			if e.Unit != "count" {
				t.Errorf("unit %q", e.Unit)
			}
		case e.Kind == KindProcStart:
			if *e.Value != 1 || e.Attrs["pid"] != "" {
				t.Errorf("process-start event %+v", e)
			}
			labels = append(labels, e.Attrs["process"])
		}
	}
	if len(counters) != 2 || counters["Process Starts"] != 3 || counters["Process Exits"] != 1 {
		t.Fatalf("counters = %v", counters)
	}
	if len(labels) != 2 || labels[0] != "sqlservr" || labels[1] != "instance-tiworker" {
		t.Fatalf("labels = %v, want the server image kept and the other pseudonymized", labels)
	}
}
