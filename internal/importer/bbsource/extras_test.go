package bbsource

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
)

// BL-700: the owner's extra counters and the server facts become numbers, and no name from the server reaches an event.
func TestExtraCountersAndFactsCarryNumbersOnly(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	s := blackbox.Sample{V: blackbox.FormatVersion, Run: "run-1", Seq: 1, T: at, CPU: fp(10),
		ExtraCounters: &blackbox.ExtraCountersGroup{
			Values: map[string]float64{
				`\Processor(_Total)\% Processor Time`:                  12,
				`\process(` + sentinel + `Payroll)\Working Set`:        4096,
				`\` + sentinel + ` Billing\Orders/sec`:                 7,
				`\MSSQL$` + sentinel + `:Locks(_Total)\Lock Waits/sec`: 1,
			},
			Skipped: []string{`\` + sentinel + `\Gone`},
		},
		Facts: &blackbox.FactsGroup{OS: sentinel, TimeZone: sentinel, PendingReboot: true,
			SQL:      map[string]string{sentinel: sentinel},
			Services: []blackbox.ServiceFact{{Name: sentinel, State: "running"}, {Name: "Billing", State: "stopped"}},
			Certs: []blackbox.CertFact{{Subject: sentinel, Thumbprint: sentinel, NotAfter: "2026-11-01T00:00:00Z"},
				{Subject: "Payroll", NotAfter: "2026-12-11T10:00:00Z"}},
			Firewall: &blackbox.SetFact{Count: 80, Hash: sentinel},
			Hotfixes: []string{"KB5000001"},
		},
	}
	evs, rep, err := parse(t, programLines(t, s), importer.Options{Pseudonymize: keyed})
	if err != nil {
		t.Fatal(err)
	}
	noSentinel(t, evs)
	got := map[string]float64{}
	ids := map[string]bool{}
	for _, e := range evs {
		if ids[e.EvidenceID] {
			t.Errorf("repeated id %s", e.EvidenceID)
		}
		ids[e.EvidenceID] = true
		o := e.Attrs["object"]
		if o == ObjectFacts || strings.HasPrefix(o, evidence.ExtraObjectPrefix) {
			inst := e.Attrs["instance"]
			if strings.HasPrefix(inst, "instance-") {
				inst = "keyed"
			}
			got[o+"|"+e.Attrs["counter"]+"|"+inst] = *e.Value
		}
	}
	want := map[string]float64{
		"Blackbox Extra Processor|% Processor Time|_Total": 12,
		"Blackbox Extra Process|Working Set|keyed":         4096,
		ObjectFacts + "|Pending Restart|":                  1,
		ObjectFacts + "|Services Running|":                 1,
		ObjectFacts + "|Services Stopped|":                 1,
		ObjectFacts + "|Certificates Expired|":             1,
		ObjectFacts + "|Days To Next Certificate End|":     10,
		ObjectFacts + "|Installed Updates|":                1,
		ObjectFacts + "|Firewall Rules|":                   80,
	}
	if len(got) != len(want) {
		t.Errorf("got %v", got)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
		}
	}
	var gap bool
	for _, g := range rep.KnownGaps {
		gap = gap || g == GapExtraUnlisted
	}
	if !gap || evidence.LintCausal(GapExtraUnlisted) != nil {
		t.Errorf("gap said %v", gap)
	}
}

func TestFactsNotReadGiveNoFigure(t *testing.T) {
	s := blackbox.Sample{V: blackbox.FormatVersion, Run: "run-1", Seq: 1, T: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		Facts: &blackbox.FactsGroup{Unread: []string{"services", "certs"}}}
	evs, _, err := parse(t, programLines(t, s), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Attrs["object"] == ObjectFacts && e.Attrs["counter"] != "Pending Restart" {
			t.Errorf("unexpected %v", e.Attrs)
		}
	}
}
