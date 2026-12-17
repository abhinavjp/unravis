package blackbox

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// R-10: a fake event service that refuses the structured query for System. The group falls back (per-row, then flat), the events
// are still recorded, the manifest note says which form opened, and Application, whose query is accepted, stays structured.
func TestEventsQueryFallbackOpensWhenTheServiceRefusesTheQuery(t *testing.T) {
	now := time.Unix(9000, 0)
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	sys.add(1, 3, now)
	var tried []string
	var notes []string
	open := func(channel uint8, form eventsQueryForm) (eventSource, error) {
		tried = append(tried, fmt.Sprintf("%d:%s", channel, form.code()))
		if channel == 1 {
			if form != eventsQueryFlat {
				return nil, fmt.Errorf("EvtSubscribe: %w", syscall.Errno(15001))
			}
			return sys, nil
		}
		return app, nil
	}
	subs := newEventSubscriptions(eventsOpenWithFallback(open, func(kind, detail string) { notes = append(notes, kind+" "+detail) }))
	g := &eventsGroup{query: subs.query, subs: subs}
	v, err := g.Collect(now, 15)
	if err != nil || v == nil {
		t.Fatalf("round = (%v, %v)", v, err)
	}
	if n := eventCount(v.(*EventsGroup)); n != 3 {
		t.Fatalf("recorded %d events after the fallback, want 3", n)
	}
	if got := strings.Join(tried, ","); got != "1:structured,1:per-row,1:flat,2:structured" {
		t.Fatalf("forms tried = %s", got)
	}
	if len(notes) != 1 || notes[0] != EventEventsQueryFallback+" flat:1" {
		t.Fatalf("manifest notes = %q", notes)
	}
	// A later round reads the same subscription: no new open, no new note.
	v.(*EventsGroup).Ack()
	if _, err := g.Collect(now.Add(15*time.Second), 15); err != nil {
		t.Fatal(err)
	}
	if len(tried) != 4 || len(notes) != 1 {
		t.Fatalf("a later round opened again: tried %v, notes %v", tried, notes)
	}
}

// Only a refusal of the query falls back. Access denied (or any other failure) is returned at once, and a query every form is refused
// in returns the refusal: the group reports the failure as before, never an empty reading.
func TestEventsQueryFallbackOnlyForARefusedQuery(t *testing.T) {
	denied := fmt.Errorf("EvtSubscribe: %w", syscall.Errno(5))
	n := 0
	open := eventsOpenWithFallback(func(uint8, eventsQueryForm) (eventSource, error) { n++; return nil, denied }, func(string, string) {
		t.Fatal("noted a fallback that did not open")
	})
	if _, err := open(1); !errors.Is(err, denied) || n != 1 {
		t.Fatalf("access denied: err %v after %d opens, want it at once", err, n)
	}
	n = 0
	open = eventsOpenWithFallback(func(uint8, eventsQueryForm) (eventSource, error) {
		n++
		return nil, fmt.Errorf("EvtSubscribe: %w", syscall.Errno(15008))
	}, nil)
	if _, err := open(2); !eventsQueryRefused(err) || n != len(eventsQueryForms) {
		t.Fatalf("every form refused: err %v after %d opens, want the refusal after %d", err, n, len(eventsQueryForms))
	}
}

// The fallback forms keep the subscription's rules: no cursor or time term, every Select within the comparison limit, and the flat
// form is the query the recorder used before the provider table, byte for byte.
func TestEventsQueryFallbackForms(t *testing.T) {
	selectRe := regexp.MustCompile(`<Select Path="[^"]+">\*\[System\[(.*?)\]\]</Select>`)
	for _, ch := range eventsChannels {
		for _, form := range eventsQueryForms {
			q := eventsQuery(ch.num, form)
			for _, bad := range []string{"EventRecordID", "TimeCreated", "timediff"} {
				if strings.Contains(q, bad) {
					t.Fatalf("%s %s query has %q", ch.name, form.code(), bad)
				}
			}
			if len(q) > eventsQueryMaxLen {
				t.Fatalf("%s %s query is %d characters", ch.name, form.code(), len(q))
			}
		}
		per := eventsQuery(ch.num, eventsQueryPerRow)
		sels := selectRe.FindAllStringSubmatch(per, -1)
		if len(sels) != len(eventsTerms(ch.num)) {
			t.Fatalf("%s per-row query has %d Selects for %d terms", ch.name, len(sels), len(eventsTerms(ch.num)))
		}
		for _, m := range sels {
			if c := strings.Count(m[1], "Provider[") + strings.Count(m[1], "EventID="); c > eventsSelectMaxTerms {
				t.Fatalf("%s per-row Select has %d comparisons", ch.name, c)
			}
		}
	}
	if got := eventsQuery(1, eventsQueryStructured); got != eventsXPathSubscribe(1) {
		t.Fatalf("structured form is not the designed query")
	}
	wantApp := `*[System[((Provider[@Name='Application Error'] and (EventID=1000 or EventID=1001 or EventID=1002)) or (Provider[@Name='.NET Runtime'] and (EventID=1026)))]]`
	if got := eventsQuery(2, eventsQueryFlat); got != wantApp {
		t.Fatalf("flat Application query = %s", got)
	}
	sys := eventsQuery(1, eventsQueryFlat)
	if !strings.HasPrefix(sys, `*[System[((Provider[@Name='disk'] and (EventID=7 or `) || !strings.HasSuffix(sys, `EventID=5186)))]]`) || strings.Contains(sys, "storvsc") {
		t.Fatalf("flat System query = %s", sys)
	}
}
