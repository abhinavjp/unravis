package iislog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	benchSeconds   = 15
	benchLineBytes = 256
	benchFields    = "#Fields: date time s-ip cs-method cs-uri-stem cs-uri-query s-port cs-username c-ip sc-status sc-substatus sc-win32-status time-taken cs(User-Agent)\r\n"
	benchHeader    = "#Software: Microsoft Internet Information Services 10.0\r\n#Version: 1.0\r\n" + benchFields
)

// Windows supplies the process CPU clock. Go's ns/op is elapsed on every OS.
var benchmarkCPUClock func(testing.TB) time.Duration

func cpuClock(b testing.TB) time.Duration {
	if benchmarkCPUClock != nil {
		return benchmarkCPUClock(b)
	}
	return 0
}

func reportReadCost(b *testing.B, read uint64, cpu time.Duration) {
	b.ReportMetric(float64(read)/float64(b.N), "read-B/op")
	b.ReportMetric(float64(read)/b.Elapsed().Seconds(), "read-B/s")
	b.ReportMetric(float64(read)/float64(b.N*benchSeconds), "cadence-B/s")
	if benchmarkCPUClock != nil {
		b.ReportMetric(float64(cpu.Nanoseconds())/float64(b.N), "cpu-ns/op")
	}
}

func requestLine(i, second int) string {
	status := [...]int{200, 201, 204, 302, 401, 404, 429, 500, 502, 503, 504}
	ms := [...]int{0, 17, 48, 96, 210, 420, 790, 1800, 3100, 7200, 31000}
	prefix := fmt.Sprintf("2026-12-06 01:02:%02d 192.0.2.1 GET /api/v2/payroll/employee/%06d tenant=example&month=2026-12 443 synthetic-user 198.51.100.89 %d 0 0 %d Mozilla/5.0+(Windows+NT+10.0;+Win64;+x64)+AppleWebKit/537.36+Chrome/140.0.0.0+Safari/537.36",
		second, i, status[i%len(status)], ms[i%len(ms)])
	return prefix + strings.Repeat("x", benchLineBytes-len(prefix)-2) + "\r\n"
}

func syntheticRound(rps int) string {
	var data strings.Builder
	data.Grow(rps * benchSeconds * benchLineBytes)
	for i := 0; i < rps*benchSeconds; i++ {
		data.WriteString(requestLine(i, i/rps))
	}
	return data.String()
}

func BenchmarkRound(b *testing.B) {
	for _, rps := range []int{0, 20, 100, 500} {
		for _, sites := range []int{1, 8} {
			b.Run(fmt.Sprintf("%drps/%dsites", rps, sites), func(b *testing.B) {
				benchmarkRound(b, rps, sites)
			})
		}
	}
}

func benchmarkRound(b *testing.B, rps, sites int) {
	root := b.TempDir()
	data := syntheticRound(rps)
	readers := make([]*Reader, sites)
	anchors := make([]cursor, sites)
	for i := range readers {
		folder := filepath.Join(root, fmt.Sprintf("W3SVC%d", i+1))
		if err := os.Mkdir(folder, 0700); err != nil {
			b.Fatal(err)
		}
		for day := 1; day <= 30; day++ {
			putLog(b, folder, fmt.Sprintf("u_ex2611%02d.log", day), "")
		}
		path := putLog(b, folder, dayOne, benchHeader+requestLine(0, 0))
		r := newTestReader(b, folder)
		round(b, r)
		readers[i], anchors[i] = r, r.current
		if data != "" {
			appendLog(b, path, data)
		}
	}
	wantRequests := uint64(rps * benchSeconds) //nolint:gosec // small positive benchmark constants
	wantBytes := uint64(len(data))
	b.ReportAllocs()
	var read uint64
	before := cpuClock(b)
	for b.Loop() {
		for i, r := range readers {
			r.current = anchors[i] // Replay newly appended bytes without timed fixture writes.
			got, err := r.ReadRound()
			if err != nil || got.Requests != wantRequests || got.TimedRequests != wantRequests || got.BytesRead != wantBytes || got.BehindBytes != 0 || got.LinesSkipped != 0 || got.Markers != 0 {
				b.Fatalf("reader %d: %+v, %v", i, got, err)
			}
			read += got.BytesRead
		}
	}
	reportReadCost(b, read, cpuClock(b)-before)
}
