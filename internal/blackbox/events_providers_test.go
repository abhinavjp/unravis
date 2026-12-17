package blackbox

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// selectRe pulls each <Select> predicate out of the structured query.
var selectRe = regexp.MustCompile(`<Select Path="([^"]+)">\*\[System\[(.*?)\]\]</Select>`)

// xpEval is a tiny evaluator for the subset the builder emits: parenthesised
// "a or b" / "a and b", Provider[@Name='x'] and EventID=n. It reports whether a
// (provider, id) event matches, the deepest nesting, and the comparisons seen,
// and fails on anything else (so a malformed query cannot pass).
type xpEval struct {
	s        string
	pos      int
	provider string
	id       uint32
	depth    int
	maxDepth int
	terms    int
}

func (e *xpEval) fail(msg string) { panic(fmt.Sprintf("%s at %d in %q", msg, e.pos, e.s)) }

func (e *xpEval) expr() bool {
	if strings.HasPrefix(e.s[e.pos:], "(") {
		e.pos++
		e.depth++
		e.maxDepth = max(e.maxDepth, e.depth)
		left := e.expr()
		var op string
		switch {
		case strings.HasPrefix(e.s[e.pos:], " or "):
			op, e.pos = "or", e.pos+4
		case strings.HasPrefix(e.s[e.pos:], " and "):
			op, e.pos = "and", e.pos+5
		default:
			e.fail("want one binary operator in a group")
		}
		right := e.expr()
		if !strings.HasPrefix(e.s[e.pos:], ")") {
			e.fail("want ) (a group holds exactly one operator)")
		}
		e.pos++
		e.depth--
		if op == "or" {
			return left || right
		}
		return left && right
	}
	e.terms++
	if strings.HasPrefix(e.s[e.pos:], "Provider[@Name='") {
		e.pos += len("Provider[@Name='")
		end := strings.Index(e.s[e.pos:], "']")
		if end < 0 {
			e.fail("unterminated provider")
		}
		name := e.s[e.pos : e.pos+end]
		e.pos += end + 2
		return name == e.provider
	}
	if strings.HasPrefix(e.s[e.pos:], "EventID=") {
		e.pos += len("EventID=")
		j := e.pos
		for j < len(e.s) && e.s[j] >= '0' && e.s[j] <= '9' {
			j++
		}
		n, err := strconv.ParseUint(e.s[e.pos:j], 10, 32)
		if err != nil {
			e.fail("bad id")
		}
		e.pos = j
		return uint32(n) == e.id
	}
	e.fail("unexpected term")
	return false
}

func evalSelect(t *testing.T, pred, provider string, id uint32) (match bool, depth, terms int) {
	t.Helper()
	e := &xpEval{s: pred, provider: provider, id: id}
	match = e.expr()
	if e.pos != len(pred) {
		t.Fatalf("trailing text in predicate: %q", pred[e.pos:])
	}
	return match, e.maxDepth, e.terms
}

// queryMatches reports whether any Select of the channel's query matches.
func queryMatches(t *testing.T, channel uint8, provider string, id uint32) bool {
	t.Helper()
	for _, m := range selectRe.FindAllStringSubmatch(eventsXPathSubscribe(channel), -1) {
		if ok, _, _ := evalSelect(t, m[2], provider, id); ok {
			return true
		}
	}
	return false
}

func TestEventsQueryIncludesEveryAllowlistedPair(t *testing.T) {
	pairs := 0
	for _, a := range eventsAllowlist {
		for _, c := range a.providers {
			name := EventProviderName(c)
			if name == "" {
				t.Fatalf("allowlist code %d has no provider name", c)
			}
			for _, id := range a.ids {
				pairs++
				if !queryMatches(t, a.channel, name, id) {
					t.Errorf("channel %d query does not match %s %d", a.channel, name, id)
				}
				if queryMatches(t, 3-a.channel, name, id) && !allowed(3-a.channel, c, id) {
					t.Errorf("%s %d also matches the other channel", name, id)
				}
			}
		}
	}
	if pairs < 60 {
		t.Fatalf("only %d pairs checked", pairs)
	}
	// The packet's must-haves are in the table (F1, F2, F3).
	for _, want := range []struct {
		ch   uint8
		name string
		id   uint32
	}{{1, "storvsc", 129}, {1, "LSI_SAS3", 129}, {1, "stornvme", 129}, {1, "disk", 153}, {2, "Windows Error Reporting", 1001},
		{2, "Application Hang", 1002}, {1, "Microsoft-Windows-Ntfs", 98}, {1, "Ntfs", 140}, {1, "Microsoft-Windows-Kernel-Power", 41}} {
		if !queryMatches(t, want.ch, want.name, want.id) {
			t.Errorf("query misses %s %d", want.name, want.id)
		}
	}
	// Not listed: an ID alone never matches under another provider (System 129 is the one any-provider row, R-09).
	for _, no := range []struct {
		ch   uint8
		name string
		id   uint32
	}{{1, "Microsoft-Windows-Time-Service", 153}, {1, "storvsc", 153}, {1, "storvsc", 7}, {2, "SomeOtherDriver", 129},
		{2, "Application Error", 1002}, {1, "Microsoft-Windows-Kernel-Power", 42}} {
		if queryMatches(t, no.ch, no.name, no.id) {
			t.Errorf("query matches unlisted %s %d", no.name, no.id)
		}
	}
}

func allowed(ch, code uint8, id uint32) bool {
	for _, a := range eventsAllowlist {
		if a.channel != ch {
			continue
		}
		for _, c := range a.providers {
			for _, x := range a.ids {
				if c == code && x == id {
					return true
				}
			}
		}
	}
	return false
}

// The event log refuses a query that is too deep (KB970453; a flat or-chain
// fails above about 22 terms) and Microsoft asks for a structured query above
// 20 expressions. Every Select stays within those bounds, and the whole query
// within our own length bound.
func TestEventsQueryStaysUnderTheEventLogLimits(t *testing.T) {
	for _, ch := range eventsChannels {
		q := eventsXPathSubscribe(ch.num)
		if len(q) > eventsQueryMaxLen {
			t.Errorf("%s query is %d characters, over %d", ch.name, len(q), eventsQueryMaxLen)
		}
		if !strings.HasPrefix(q, `<QueryList><Query Id="0" Path="`+ch.name+`">`) || !strings.HasSuffix(q, `</Query></QueryList>`) {
			t.Fatalf("%s query is not a structured query: %s", ch.name, q)
		}
		sels := selectRe.FindAllStringSubmatch(q, -1)
		if len(sels) == 0 || strings.Count(q, "<Select") != len(sels) {
			t.Fatalf("%s query: %d selects parsed of %d", ch.name, len(sels), strings.Count(q, "<Select"))
		}
		for _, m := range sels {
			if m[1] != ch.name {
				t.Errorf("select path %q on channel %s", m[1], ch.name)
			}
			_, depth, terms := evalSelect(t, m[2], "", 0)
			// +2 for the *[System[...]] wrapper around the predicate.
			if depth+2 > eventsSelectMaxDepth {
				t.Errorf("%s select nests %d deep, over %d: %s", ch.name, depth+2, eventsSelectMaxDepth, m[2])
			}
			if terms > eventsSelectMaxTerms {
				t.Errorf("%s select has %d comparisons, over %d", ch.name, terms, eventsSelectMaxTerms)
			}
		}
		t.Logf("%s: %d selects, %d characters", ch.name, len(sels), len(q))
	}
}

func TestEventProviderTable(t *testing.T) {
	seen := map[uint8]string{}
	names := map[string]bool{}
	check := func(code uint8, name string) {
		if code == 0 {
			t.Errorf("%s uses code 0 (reserved for not known)", name)
		}
		if prev, dup := seen[code]; dup {
			t.Errorf("code %d used by %s and %s", code, prev, name)
		}
		seen[code] = name
		if names[strings.ToLower(name)] {
			t.Errorf("provider %s listed twice", name)
		}
		names[strings.ToLower(name)] = true
		if strings.ContainsAny(name, `'"<>&`) || name == "" {
			t.Errorf("provider name %q cannot go into the query as is", name)
		}
		if got := eventProviderCode(name); got != code {
			t.Errorf("eventProviderCode(%s) = %d, want %d", name, got, code)
		}
		if got := eventProviderCode(strings.ToUpper(name)); got != code {
			t.Errorf("lookup is case-sensitive for %s", name)
		}
		if EventProviderName(code) != name || EventMeaning(code, 999999) == "" {
			t.Errorf("code %d does not map back to %s with a meaning", code, name)
		}
	}
	for _, p := range eventProviders {
		if p.code >= provMiniportFirst {
			t.Errorf("%s code %d is in the miniport range", p.name, p.code)
		}
		check(p.code, p.name)
	}
	for i, n := range eventMiniports {
		check(provMiniportFirst+uint8(i), n)
	}
	if eventProviderCode("Some-Unknown-Provider") != 0 || EventProviderName(0) != "" || EventMeaning(0, 129) != "" || EventProviderName(250) != "" {
		t.Fatal("unknown provider must be code 0 with no name or meaning")
	}
	// 129 means different things under different providers.
	if a, b := EventMeaning(provMiniportFirst, 129), EventMeaning(provTimeService, 129); a == b || !strings.Contains(a, "reset") || !strings.Contains(b, "time") {
		t.Fatalf("129 meanings: storvsc %q, time service %q", a, b)
	}
	// Every allowlisted pair has a specific meaning except the shared disk ID list.
	for _, a := range eventsAllowlist {
		for _, c := range a.providers {
			for _, id := range a.ids {
				if m := EventMeaning(c, id); m == "" || len(m) > 140 {
					t.Errorf("%s %d meaning %q", EventProviderName(c), id, m)
				}
			}
		}
	}
	// The code fits the uint8 field with room to grow.
	if int(provMiniportFirst)+len(eventMiniports) > 127 {
		t.Fatal("miniport codes overflow their range")
	}
}

// Two providers' identical IDs stay apart: storvsc 129 (a disk reset) is not
// added to Time-Service 129 (a time-source failure).
func TestAggregateEventsKeepsProvidersApart(t *testing.T) {
	t0 := time.Unix(1000, 0)
	storvsc := provMiniportFirst // storvsc is the first miniport
	rows := []rawEvent{
		{Channel: 1, Provider: storvsc, EventID: 129, Level: 3, T: t0, RecordID: 1},
		{Channel: 1, Provider: storvsc, EventID: 129, Level: 3, T: t0.Add(time.Second), RecordID: 2},
		{Channel: 1, Provider: provTimeService, EventID: 129, Level: 3, T: t0, RecordID: 3},
		{Channel: 1, EventID: 129, Level: 3, T: t0, RecordID: 4}, // provider not known
	}
	got := aggregateEvents(rows)
	if len(got) != 3 {
		t.Fatalf("entries = %+v, want 3 (one per provider)", got)
	}
	by := map[uint8]uint32{}
	for _, e := range got {
		by[e.Provider] = e.Count
	}
	if by[storvsc] != 2 || by[provTimeService] != 1 || by[0] != 1 {
		t.Fatalf("counts by provider = %v", by)
	}
}

// A line written before the provider code existed still decodes: provider 0
// (not known), everything else as before. A new line round-trips the code.
func TestEventEntryOldLineDecodes(t *testing.T) {
	var old EventsGroup
	if err := json.Unmarshal([]byte(`{"events":[{"channel":1,"eventId":41,"level":1,"count":2,"t":"2026-12-01T08:00:00Z"}]}`), &old); err != nil {
		t.Fatal(err)
	}
	if len(old.Events) != 1 || old.Events[0].Provider != 0 || old.Events[0].EventID != 41 || old.Events[0].Count != 2 {
		t.Fatalf("old line = %+v", old.Events)
	}
	if EventProviderName(old.Events[0].Provider) != "" {
		t.Fatal("an old line must read as source not recorded")
	}
	e := EventEntry{Channel: 1, Provider: provKernelPower, EventID: 41, Level: 1, Count: 1, T: time.Unix(5, 0).UTC()}
	b, _ := json.Marshal(e)
	if !strings.Contains(string(b), `"provider":11`) {
		t.Fatalf("line = %s", b)
	}
	b0, _ := json.Marshal(EventEntry{Channel: 1, EventID: 41})
	if strings.Contains(string(b0), "provider") {
		t.Fatalf("an unknown provider is written as absent, not 0: %s", b0)
	}
}

// A storvsc 129 burst from the (fake) subscription is recorded with its
// provider code, written as a sample line, read back, and maps to its meaning.
func TestEventsStorvscResetBurstRecordedAndReadBack(t *testing.T) {
	now := time.Unix(7000, 0)
	storvsc := eventProviderCode("storvsc")
	timeSvc := eventProviderCode("Microsoft-Windows-Time-Service")
	sys := &fakeSubscription{}
	for i := 1; i <= 5; i++ {
		sys.records = append(sys.records, rawEvent{Channel: 1, Provider: storvsc, EventID: 129, Level: 3, T: now.Add(time.Duration(i) * time.Second), RecordID: uint64(i)})
	}
	sys.records = append(sys.records, rawEvent{Channel: 1, Provider: timeSvc, EventID: 129, Level: 3, T: now.Add(9 * time.Second), RecordID: 6})
	g, _ := subsGroup(sys, &fakeSubscription{})
	v, err := g.Collect(now.Add(15*time.Second), 15)
	if err != nil || v == nil {
		t.Fatalf("collect = %v, %v", v, err)
	}
	line, err := json.Marshal(Sample{V: 1, T: now.Add(15 * time.Second), Events: v.(*EventsGroup)})
	if err != nil {
		t.Fatal(err)
	}
	var back Sample
	if err := json.Unmarshal(line, &back); err != nil {
		t.Fatal(err)
	}
	if back.Events == nil || len(back.Events.Events) != 2 {
		t.Fatalf("read back %s", line)
	}
	var reset *EventEntry
	for i := range back.Events.Events {
		if back.Events.Events[i].Provider == storvsc {
			reset = &back.Events.Events[i]
		}
	}
	if reset == nil || reset.Count != 5 || reset.EventID != 129 {
		t.Fatalf("storvsc entry = %+v in %s", reset, line)
	}
	if EventProviderName(reset.Provider) != "storvsc" || !strings.Contains(EventMeaning(reset.Provider, reset.EventID), "reset") {
		t.Fatalf("read back as %q: %q", EventProviderName(reset.Provider), EventMeaning(reset.Provider, reset.EventID))
	}
	if strings.Contains(string(line), "storvsc") {
		t.Fatalf("the provider name was written as text: %s", line)
	}
}
