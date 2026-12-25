package server

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// bl622Fill sets every exported field it can reach to a plain value: numbers 1, words "C" (a drive letter, so the
// volume walk keeps it), true, one element per list, the sample time for a time.
func bl622Fill(v reflect.Value, at time.Time, depth int) {
	if depth > 8 || !v.CanSet() {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		bl622Fill(v.Elem(), at, depth+1)
	case reflect.Struct:
		if v.Type() == reflect.TypeFor[time.Time]() {
			v.Set(reflect.ValueOf(at))
			return
		}
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				bl622Fill(v.Field(i), at, depth+1)
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		bl622Fill(v.Index(0), at, depth+1)
	case reflect.String:
		v.SetString("C")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	}
}

// BL-622, nit 3 (from #353): the web charts (isHostLine in web/src/lib/blackboxSeries.ts) take every line key without a
// dot, except diskFreePct, for a line of the host read, and break it across the series answer's hostBreaks. Ruled out
// with this test: a sample with every field and every group filled in gives dotless lines only for the host read's own
// numbers (the list TestBL622DotlessKeysAreTheHostRead in internal/blackbox pins to the host read) and diskFreePct. Every
// group, process, event, SQL and IIS log line has a dot, so none of them is taken for a host line.
func TestBL622DotlessSeriesKeysAreHostLines(t *testing.T) {
	start := time.Date(2026, 12, 22, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	var samples []blackbox.Sample
	for i := range 2 {
		var s blackbox.Sample
		at := start.Add(time.Duration(i) * 15 * time.Second)
		bl622Fill(reflect.ValueOf(&s).Elem(), at, 0)
		s.V, s.Run, s.Seq, s.T, s.Missing, s.Absent = 1, "run1", uint64(i+1), at, nil, nil
		in, out := uint64(1000*(i+1)), uint64(2000*(i+1)) // cumulative: the series draws the rate between the two
		s.NetIn, s.NetOut = &in, &out
		samples = append(samples, s)
	}
	a := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)

	var dotless, dotted []string
	for _, l := range a.Lines {
		if strings.Contains(l.Key, ".") {
			dotted = append(dotted, l.Key)
		} else {
			dotless = append(dotless, l.Key)
		}
	}
	slices.Sort(dotless)
	want := []string{"cpu", "diskFreePct", "diskMs", "diskQueue", "memAvail", "memCommit", "memCommitLimit", "memCommitPct",
		"netInBps", "netOutBps", "procExits", "procStarts", "procsMore", "sysHandles", "sysProcesses", "sysThreads"}
	if !slices.Equal(dotless, want) {
		t.Fatalf("dotless line keys %v, want the host read's own numbers and diskFreePct %v", dotless, want)
	}
	// The fill reached the groups too, so the rule was tried against them.
	for _, prefix := range []string{"tcp.", "http.", "diskCpu.", "events.", "volumes."} {
		if !slices.ContainsFunc(dotted, func(k string) bool { return strings.HasPrefix(k, prefix) }) {
			t.Errorf("no %s line in the answer: the fill did not reach that group (%d dotted lines)", prefix, len(dotted))
		}
	}
}
