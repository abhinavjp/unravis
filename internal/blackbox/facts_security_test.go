package blackbox

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Security product and filter driver names must not leave the server: not in the recorded sample (which pulls, bundles
// and exports copy) and not in what the readers answer.
func TestBL1674NoProductNameLeaves(t *testing.T) {
	raw := []rawFilter{
		{Name: "CSAgent", Group: "FSFilter Activity Monitor", Altitude: "321410", Loaded: true},
		{Name: "SentinelMonitor", Group: "FSFilter Activity Monitor", Altitude: "389040"},
		{Name: "WdFilter", Group: "FSFilter Anti-Virus", Altitude: "328010", Loaded: true},
	}
	key := []byte("installation key")
	recorded := boundFacts(&FactsGroup{Security: &SecurityFacts{Filters: maskFilters(key, raw)}})
	// A writer that slipped a name in is cut on the way out as well.
	hostile := &SecurityFacts{
		BuiltInAV: &BuiltInAV{Realtime: "CSAgent", SignatureVersion: "SentinelMonitor", SignatureDate: "WdFilter"},
		Services:  []SecurityService{{Role: "CSAgent", State: "running"}, {Role: "antivirus", State: "SentinelMonitor", Start: "WdFilter"}},
		Filters:   []SecurityFilter{{ID: "CSAgent", Class: "other"}, {ID: "filter-0123abcd", Class: "SentinelMonitor"}},
		Events:    []EventTally{{Kind: "CSAgent", Count: 1, Last: "WdFilter"}},
	}
	for _, f := range []*FactsGroup{recorded, {Security: hostile}} {
		view := BuildFactsView([]Sample{{T: time.Now(), Facts: f}})
		stored := f
		if f.Security == hostile {
			stored = boundFacts(f)
		}
		for _, v := range []any{stored, view} {
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"csagent", "sentinel", "wdfilter", "windefend", "defender", "321410", "389040"} {
				if strings.Contains(strings.ToLower(string(b)), name) {
					t.Fatalf("%q left the server: %s", name, b)
				}
			}
		}
	}
	got := recorded.Security.Filters
	if len(got) != 3 || got[0].Class != "anti-virus" || got[1].ID != filterID(key, "wdfilter") || got[1].ID == filterID([]byte("other"), "wdfilter") {
		t.Fatalf("%+v", got)
	}
	if maskFilters(nil, raw)[0].ID != "filter-n1" {
		t.Fatal("without a key the placeholder must be a number")
	}
}

func TestBL1674SecurityChanges(t *testing.T) {
	read := func(realtime string, loaded bool, sig string) Sample {
		return Sample{T: time.Now(), Facts: &FactsGroup{Security: &SecurityFacts{
			BuiltInAV: &BuiltInAV{Realtime: realtime, SignatureVersion: sig},
			Services:  []SecurityService{{Role: "antivirus", State: "running", Start: "auto"}},
			Filters:   []SecurityFilter{{ID: "filter-0123abcd", Class: "anti-virus", Loaded: loaded}}}}}
	}
	v := BuildFactsView([]Sample{read("on", true, "1.2.3.4"), read("off", false, "1.2.3.5")})
	var whats []string
	for _, c := range v.Changes {
		whats = append(whats, c.What)
	}
	if got := strings.Join(whats, ","); got != "av-realtime,av-signatures,filter-loaded" {
		t.Fatal(got)
	}
}
