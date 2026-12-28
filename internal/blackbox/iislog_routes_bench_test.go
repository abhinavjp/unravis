package blackbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// iisRealisticRows is n requests of a payroll site: 24 routes with a long tail, ids and names in the paths, static files, a scanner,
// and a browser's user agent. Synthetic: no real log was used.
func iisRealisticRows(n int) string {
	areas := []string{"Employees", "PayRun", "Payslips", "Absence", "Timesheets", "Reports", "Pensions", "Documents"}
	ms := []int{3, 8, 15, 17, 24, 31, 48, 62, 96, 140, 210, 420, 790, 1800, 7200}
	var b strings.Builder
	for i := 0; i < n; i++ {
		area := areas[(i*i)%len(areas)]
		method, path, status := "GET", "", 200
		switch i % 10 {
		case 0, 1, 2:
			path = fmt.Sprintf("/api/v2/%s/%06d", area, i*37%50000)
		case 3, 4:
			path = "/api/v2/" + area + "/Search"
		case 5:
			method, path = "POST", "/api/v2/"+area+"/Save"
			if i%50 == 5 {
				status = 500
			}
		case 6:
			path = fmt.Sprintf("/api/v2/Employees/%06d/Payslips/%d", i*37%50000, i%12)
		case 7:
			path = fmt.Sprintf("/scripts/app.%08x.js", i)
			status = 304
		case 8:
			path = "/Home/Dashboard"
		default:
			path, status = fmt.Sprintf("/wp-%x/setup.php", i*7919), 404
		}
		fmt.Fprintf(&b, "2026-12-06 01:%02d:%02d 10.0.0.5 %s %s tenant=example&month=2026-12 443 synthetic-user 198.51.100.89 Mozilla/5.0+(Windows+NT+10.0;+Win64;+x64)+AppleWebKit/537.36+Chrome/140.0.0.0+Safari/537.36 - - %d %d\r\n",
			i/60%60, i%60, method, path, status, ms[(i*13)%len(ms)])
	}
	return b.String()
}

// BenchmarkIISLogRoutes compares one 15 second round of the iisLog group with the per-route split off and on, at 1,000 requests a
// second in all, on one site and spread over eight.
//
//	go test ./internal/blackbox/ -run '^$' -bench BenchmarkIISLogRoutes -benchmem -benchtime=100x -count=5 -cpu=1
func BenchmarkIISLogRoutes(b *testing.B) {
	for _, sites := range []int{1, 8} {
		for _, split := range []bool{false, true} {
			b.Run(fmt.Sprintf("1000rps/%dsites/routes=%v", sites, split), func(b *testing.B) {
				root := b.TempDir()
				fx := &iisFixture{root: root}
				data := iisRealisticRows(1000 * iisBenchSeconds / sites)
				paths := benchSiteLogs(b, fx, sites)
				g, err := newIISLogGroup(GroupDeps{IISLogSites: fx.discovery, Config: Config{Collectors: map[string]CollectorSetting{IISRoutesCollector: {On: &split}}}})
				if err != nil {
					b.Fatal(err)
				}
				now := iisT0
				if _, err := g.Collect(now, 15); err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.SetBytes(int64(len(data) * sites))
				for b.Loop() {
					b.StopTimer()
					for _, p := range paths {
						benchAppend(b, p, data)
					}
					now = now.Add(iisBenchSeconds * time.Second)
					b.StartTimer()
					v, err := g.Collect(now, 15)
					if err != nil {
						b.Fatal(err)
					}
					for _, s := range v.(*IISLogGroup).Sites {
						if s.Requests != uint64(1000*iisBenchSeconds/sites) || s.Skipped != 0 || (s.Routes != nil) != split { //nolint:gosec // small constants
							b.Fatalf("%+v", s)
						}
					}
				}
			})
		}
	}
}

func benchSiteLogs(b *testing.B, fx *iisFixture, sites int) []string {
	b.Helper()
	var paths []string
	for id := 1; id <= sites; id++ {
		dir := fx.dir(id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			b.Fatal(err)
		}
		path := filepath.Join(dir, iisDay)
		if err := os.WriteFile(path, []byte(iisRouteFields), 0o600); err != nil {
			b.Fatal(err)
		}
		paths = append(paths, path)
		fx.sites = append(fx.sites, IISLogSiteDir{ID: fmt.Sprint(id), Name: "Site", Dir: dir})
	}
	return paths
}

func benchAppend(b *testing.B, path, data string) {
	b.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // a benchmark file under b.TempDir()
	if err != nil {
		b.Fatal(err)
	}
	if _, err := f.WriteString(data); err != nil {
		b.Fatal(err)
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
}
