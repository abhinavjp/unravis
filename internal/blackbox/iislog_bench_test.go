package blackbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BenchmarkIISLogGroup measures the integrated iisLog group (docs/blackbox/IIS-REQUEST-LOG-FOOTPRINT.md, "Integrated").
// One operation is one sample: 15 seconds of requests have been appended to every site's log (outside the measured
// interval) and the group reads, parses and builds its row. The rates are workload assumptions, not UK-01 traffic.
//
//	go test ./internal/blackbox/ -run '^$' -bench BenchmarkIISLogGroup -benchmem -benchtime=20x
const (
	iisBenchSeconds   = 15
	iisBenchLineBytes = 256
)

// iisBenchCPU is the process CPU clock in seconds. Windows sets it; elsewhere cpu-ns/op is not reported.
var iisBenchCPU func() float64

// iisBenchSetup runs once before the measured loop (Windows calibrates the cycle counter).
var iisBenchSetup func()

func iisBenchRows(rps int) string {
	status := [...]int{200, 201, 204, 302, 401, 404, 429, 500, 502, 503, 504}
	ms := [...]int{0, 17, 48, 96, 210, 420, 790, 1800, 3100, 7200, 31000}
	var b strings.Builder
	b.Grow(rps * iisBenchSeconds * iisBenchLineBytes)
	for i := 0; i < rps*iisBenchSeconds; i++ {
		row := func(pad string) string {
			return fmt.Sprintf("2026-12-06 01:02:%02d /api/v2/payroll/employee/%06d tenant=example&month=2026-12&pad=%s 198.51.100.89 synthetic-user sid=abc %d %d\r\n",
				(i/max(rps, 1))%60, i, pad, status[i%len(status)], ms[i%len(ms)])
		}
		b.WriteString(row(strings.Repeat("x", iisBenchLineBytes-len(row("")))))
	}
	return b.String()
}

func BenchmarkIISLogGroup(b *testing.B) {
	for _, rps := range []int{20, 100, 500} {
		for _, sites := range []int{1, 8} {
			b.Run(fmt.Sprintf("%drps/%dsites", rps, sites), func(b *testing.B) { benchIISLogGroup(b, rps, sites) })
		}
	}
}

func benchIISLogGroup(b *testing.B, rps, sites int) {
	root, err := os.MkdirTemp("", "iislogbench")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = os.RemoveAll(root) })
	var list []IISLogSiteDir
	var paths []string
	for i := 1; i <= sites; i++ {
		dir := filepath.Join(root, fmt.Sprintf("W3SVC%d", i))
		if err := os.Mkdir(dir, 0o700); err != nil {
			b.Fatal(err)
		}
		for day := 1; day <= 30; day++ { // thirty older files, as in the reader benchmark
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("u_ex2611%02d.log", day)), nil, 0o600); err != nil {
				b.Fatal(err)
			}
		}
		path := filepath.Join(dir, iisDay)
		if err := os.WriteFile(path, []byte("#Software: Microsoft Internet Information Services 10.0\r\n#Version: 1.0\r\n#Fields: date time cs-uri-stem cs-uri-query c-ip cs-username cs(Cookie) sc-status time-taken\r\n"), 0o600); err != nil {
			b.Fatal(err)
		}
		paths = append(paths, path)
		list = append(list, IISLogSiteDir{ID: fmt.Sprint(i), Name: fmt.Sprintf("Site %d", i), Dir: dir})
	}
	g, err := newIISLogGroup(GroupDeps{IISLogSites: func() IISLogDiscovery { return IISLogDiscovery{Sites: list} }})
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = g.(*iisLogGroup).Close() })
	data := []byte(iisBenchRows(rps))
	now := iisT0
	if _, err := g.Collect(now, 15); err != nil { // attach
		b.Fatal(err)
	}
	if iisBenchSetup != nil {
		iisBenchSetup()
	}
	b.ReportAllocs()
	var cpu float64
	var read uint64
	for b.Loop() {
		b.StopTimer()
		for _, p := range paths {
			f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // a benchmark file under b.TempDir()
			if err != nil {
				b.Fatal(err)
			}
			if _, err := f.Write(data); err != nil {
				b.Fatal(err)
			}
			_ = f.Close()
		}
		now = now.Add(iisBenchSeconds * time.Second)
		b.StartTimer()
		var before float64
		if iisBenchCPU != nil {
			before = iisBenchCPU()
		}
		v, err := g.Collect(now, 15)
		if iisBenchCPU != nil {
			cpu += iisBenchCPU() - before
		}
		out, _ := v.(*IISLogGroup)
		if err != nil || out == nil || len(out.Sites) != sites || out.ReadCapped {
			b.Fatalf("collect: %v %+v", err, out)
		}
		for _, s := range out.Sites {
			if s.IISLogCounts == nil || s.Requests != uint64(rps*iisBenchSeconds) || s.Skipped != 0 || s.BehindBytes != 0 { //nolint:gosec // small positive benchmark constants
				b.Fatalf("row: %+v", s)
			}
		}
		read += uint64(len(data)) * uint64(sites) //nolint:gosec // small positive benchmark sizes
	}
	b.ReportMetric(float64(read)/float64(b.N), "read-B/op")
	b.ReportMetric(float64(read)/float64(b.N*iisBenchSeconds), "cadence-B/s")
	if iisBenchCPU != nil {
		b.ReportMetric(cpu*1e9/float64(b.N), "cpu-ns/op")
	}
}
