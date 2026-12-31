package correlate

import (
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// A restart read from the Windows events is not a "change on the server"; an install is (the Find the cause demo).
func TestRestartEventsAreNotServerChanges(t *testing.T) {
	at := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	facts := func(t time.Time) blackbox.Sample {
		return blackbox.Sample{T: t, Facts: &blackbox.FactsGroup{OS: "Windows Server 2022 20348.1"}}
	}
	event := func(provider string, id uint32) blackbox.Sample {
		return blackbox.Sample{T: at.Add(30 * time.Minute), Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{
			{Channel: 1, Provider: blackbox.EventProviderCode(provider), EventID: id, Count: 1, T: at.Add(30 * time.Minute)}}}}
	}
	for _, c := range []struct {
		name     string
		provider string
		id       uint32
		named    bool
	}{{"unexpected restart", "Microsoft-Windows-Kernel-Power", 41, false}, {"service installed", "Service Control Manager", 7045, true}} {
		view := blackbox.BuildFactsView([]blackbox.Sample{facts(at), event(c.provider, c.id), facts(at.Add(time.Hour))})
		if len(view.Changes) != 1 {
			t.Fatalf("%s: changes = %+v", c.name, view.Changes)
		}
		in := Input{Samples: []blackbox.Sample{facts(at), event(c.provider, c.id), facts(at.Add(time.Hour))}}
		in.Incident.Start, in.Incident.End = at.Add(20*time.Minute), at.Add(40*time.Minute)
		got := (&ctx{in: in}).serverChange()
		if (got.Verdict == Named) != c.named {
			t.Errorf("%s: verdict %q", c.name, got.Verdict)
		}
	}
}
