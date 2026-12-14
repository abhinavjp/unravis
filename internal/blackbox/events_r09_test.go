package blackbox

import (
	"strings"
	"testing"
)

// R-09: event 129 on System is matched from any provider, in every query form that carries the new rows, within the
// event log's limits; a provider the table does not list is recorded as the fixed unlisted code, and Time-Service 129
// keeps its own code.
func TestR09_SystemQueryMatches129FromAnyProvider(t *testing.T) {
	for _, form := range []eventsQueryForm{eventsQueryStructured, eventsQueryPerRow} {
		q := eventsQuery(1, form)
		sels := selectRe.FindAllStringSubmatch(q, -1)
		if len(sels) == 0 {
			t.Fatalf("%s: no select in %s", form.code(), q)
		}
		match := func(provider string, id uint32) bool {
			for _, m := range sels {
				ok, depth, terms := evalSelect(t, m[2], provider, id)
				if depth+2 > eventsSelectMaxDepth || terms > eventsSelectMaxTerms {
					t.Errorf("%s: select over the limits (depth %d, terms %d)", form.code(), depth+2, terms)
				}
				if ok {
					return true
				}
			}
			return false
		}
		for _, p := range []string{"storvsc", "megasas2i", "megasas35", "HpSAMD", "vioscsi", "SomeVendorRaid", "Microsoft-Windows-Time-Service", "disk"} {
			if !match(p, 129) {
				t.Errorf("%s: System query misses %s 129", form.code(), p)
			}
		}
		if match("SomeVendorRaid", 130) || match("storvsc", 153) {
			t.Errorf("%s: an any-provider row matched more than event 129", form.code())
		}
		if len(q) > eventsQueryMaxLen {
			t.Errorf("%s: %d characters, over %d", form.code(), len(q), eventsQueryMaxLen)
		}
	}
	// The Application channel is unchanged: no ID alone there.
	for _, m := range selectRe.FindAllStringSubmatch(eventsQuery(2, eventsQueryStructured), -1) {
		if ok, _, _ := evalSelect(t, m[2], "SomeVendorRaid", 129); ok {
			t.Fatal("Application query matches 129 from any provider")
		}
	}
	// The flat fallback keeps the pre-change rows only (stated in the note).
	if flat := eventsQuery(1, eventsQueryFlat); strings.Contains(flat, "megasas2i") || strings.Contains(flat, "storvsc") {
		t.Fatal("the flat fallback gained rows it never had")
	}
}

func TestR09_UnlistedProviderIsAFixedCodeAndTimeServiceStaysApart(t *testing.T) {
	if c := eventRenderedProviderCode("SomeVendorRaid"); c != EventProviderUnlisted {
		t.Fatalf("unlisted provider code %d, want %d", c, EventProviderUnlisted)
	}
	for _, n := range []string{"megasas2i", "megasas35", "HpSAMD", "vioscsi"} {
		c := eventRenderedProviderCode(n)
		if c < provMiniportFirst || c == EventProviderUnlisted || EventMeaning(c, 129) != eventMiniportResetMeaning {
			t.Errorf("%s: code %d meaning %q", n, c, EventMeaning(c, 129))
		}
	}
	ts := eventRenderedProviderCode("Microsoft-Windows-Time-Service")
	if ts != provTimeService || strings.Contains(EventMeaning(ts, 129), "reset") {
		t.Fatalf("Time-Service 129 code %d meaning %q", ts, EventMeaning(ts, 129))
	}
	if EventProviderName(EventProviderUnlisted) != "" || EventProviderLabel(EventProviderUnlisted) != "unlisted source" {
		t.Fatal("the unlisted code must have no provider name and a fixed label")
	}
	if m := EventMeaning(EventProviderUnlisted, 129); !strings.Contains(m, "storage driver") || !strings.Contains(m, "not recorded") {
		t.Fatalf("unlisted 129 meaning %q", m)
	}
	note := EventsStorageResetNote()
	if !strings.Contains(note, "any source") || !strings.Contains(note, "254") || !strings.Contains(note, EventEventsQueryFallback) {
		t.Fatalf("note does not state the limit: %s", note)
	}
}
