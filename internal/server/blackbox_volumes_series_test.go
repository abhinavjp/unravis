package server

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// GAP-18 (BL-1056): the free space of each fixed volume is a pair of lines per drive letter, so the history of one drive can be read next to
// the others on every door. The letter is written by the monitored host and must be one letter; a recording with no volumes has no line.
func TestSeriesKeysVolumesByDriveLetter(t *testing.T) {
	start := time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(2 * time.Minute)}
	m := blackbox.Manifest{IntervalSeconds: 60}
	var samples []blackbox.Sample
	for i := 0; i < 3; i++ {
		samples = append(samples, blackbox.Sample{T: start.Add(time.Duration(i) * time.Minute), Volumes: []blackbox.VolumeFree{
			{D: "C", P: 60 - float64(i), F: uint64(100e9 - float64(i)*1e9)},
			{D: "d", P: 80, F: 400e9},
			{D: "C:\\evil", P: 1, F: 1},
			{D: "", P: 1, F: 1},
			{D: "1", P: 1, F: 1},
		}})
	}
	old := []blackbox.Sample{{T: start, CPU: f64(5)}}
	if l := lineOf(buildBBSeries(m, old, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 3), "volumes.C.p"); l != nil {
		t.Errorf("a recording without volumes has a line: %+v", l)
	}
	a := buildBBSeries(m, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 3)
	for _, tc := range []struct {
		key, unit, label string
		first, last      float64
	}{
		{"volumes.C.p", "pct", "C: drive free space, percent of the drive", 60, 58},
		{"volumes.C.f", "bytes", "C: drive free space, bytes", 100e9, 98e9},
		{"volumes.D.p", "pct", "D: drive free space, percent of the drive", 80, 80},
		{"volumes.D.f", "bytes", "D: drive free space, bytes", 400e9, 400e9},
	} {
		l := lineOf(a, tc.key)
		if l == nil || l.Group != "volumes" || l.Unit != tc.unit || l.Label != tc.label || len(l.Points) != 3 || l.Points[0][1] != tc.first || l.Points[2][1] != tc.last {
			t.Errorf("%s: %+v", tc.key, l)
		}
	}
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "volumes.") && (strings.Contains(l.Key, "evil") || strings.Contains(l.Key, "\\") || strings.Contains(l.Key, ".1.") || strings.Contains(l.Key, "..")) {
			t.Errorf("a hostile drive name made the line %q", l.Key)
		}
	}
	var cover *bbSeriesGroupCover
	for i := range a.Groups {
		if a.Groups[i].Group == "volumes" {
			cover = &a.Groups[i]
		}
	}
	if cover == nil || cover.Read != 3 {
		t.Errorf("the volumes group has no cover of 3 readings: %+v", a.Groups)
	}
}

func TestSeriesVolumesStayInsideTheLineCap(t *testing.T) {
	start := time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	var vols []blackbox.VolumeFree
	for c := 'A'; c <= 'Z'; c++ {
		vols = append(vols, blackbox.VolumeFree{D: string(c), P: 50, F: 1})
	}
	samples := []blackbox.Sample{{T: start, Volumes: vols}}
	a := buildBBSeries(blackbox.Manifest{IntervalSeconds: 60}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	n := 0
	for _, l := range a.Lines {
		if l.Group == "volumes" {
			n++
		}
	}
	if n != 52 || len(a.Lines) > bbSeriesMaxKeys {
		t.Errorf("volume lines %d, all lines %d (cap %d)", n, len(a.Lines), bbSeriesMaxKeys)
	}
}
