package blackbox

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func putFile(t testing.TB, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDeployPassReadsOnlyWhatChangedAndKeepsNoPaths(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "secret-site")
	putFile(t, filepath.Join(dir, "web.config"), `<configuration><connectionStrings>pw=hunter2</connectionStrings></configuration>`)
	putFile(t, filepath.Join(dir, "bin", "Contoso.Web.dll"), "one")
	putFile(t, filepath.Join(dir, "bin", "System.Text.Json.dll"), "lib")
	files, cut := appFiles(dir)
	if len(files) != 2 || cut {
		t.Fatalf("files %+v cut %v", files, cut)
	}
	scrub, err := LoadScrubber(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	w := &deployWatcher{}
	list := func() ([]deployFile, bool) { return files, false }
	first := w.read(list, scrub, time.Minute)
	if len(first.apps) != 2 || w.reads != 2 {
		t.Fatalf("first pass %+v, %d reads", first.apps, w.reads)
	}
	text, _ := json.Marshal(first.apps)
	if strings.Contains(string(text), "secret-site") || strings.Contains(string(text), "hunter2") {
		t.Fatalf("a path or content is kept: %s", text)
	}
	w.read(list, scrub, time.Minute)
	if w.reads != 2 {
		t.Fatalf("unchanged files were read again: %d reads", w.reads)
	}
	putFile(t, filepath.Join(dir, "bin", "Contoso.Web.dll"), "two, longer")
	next := w.read(list, scrub, time.Minute)
	if w.reads != 3 {
		t.Fatalf("%d reads after one change", w.reads)
	}
	got := diffChanges(time.Unix(0, 0), &ChangeFacts{Apps: first.apps}, &ChangeFacts{Apps: next.apps})
	if len(got) != 1 || got[0].What != "deploy" || got[0].Name != "Contoso.Web.dll" || got[0].From == got[0].To {
		t.Fatalf("changes %+v", got)
	}
}

func TestAppFilesTakesTheAspNetCoreProgram(t *testing.T) {
	dir := t.TempDir()
	putFile(t, filepath.Join(dir, "web.config"), `<configuration><location><system.webServer><aspNetCore processPath="dotnet" arguments=".\Shop.Api.dll"/></system.webServer></location></configuration>`)
	files, _ := appFiles(dir)
	if len(files) != 2 || files[1].name != "Shop.Api.dll" || files[1].role != roleMainBinary {
		t.Fatalf("%+v", files)
	}
	if f, _ := appFiles(`\\share\site`); f != nil {
		t.Fatal("a network share is read")
	}
}

func TestIISAppsAndServiceProgram(t *testing.T) {
	apps, err := iisApps([]byte(`<configuration><system.applicationHost><sites>
<site name="a"><application path="/" applicationPool="P1"><virtualDirectory path="/" physicalPath="C:\a"/></application>
<application path="/x"><virtualDirectory path="/" physicalPath="C:\x"/></application></site>
<applicationDefaults applicationPool="Def"/></sites></system.applicationHost></configuration>`))
	if err != nil || len(apps) != 2 || apps[0].pool != "P1" || apps[1].pool != "Def" || apps[1].dir != `C:\x` {
		t.Fatalf("%+v %v", apps, err)
	}
	for in, want := range map[string]string{`"C:\P F\a.exe" -s`: `C:\P F\a.exe`, `C:\b\c.EXE /x`: `C:\b\c.EXE`, `system32\drivers\x.sys`: ""} {
		if got := serviceProgram(in); got != want {
			t.Errorf("serviceProgram(%q) = %q", in, got)
		}
	}
}

func TestParseVersionResource(t *testing.T) {
	pad := func(b []byte) []byte {
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		return b
	}
	block := pad(append(make([]byte, 6), utf16Bytes("VS_VERSION_INFO\x00")...))
	for _, v := range []uint32{0xFEEF04BD, 0x10000, 2<<16 | 3, 4<<16 | 5} {
		block = binary.LittleEndian.AppendUint32(block, v)
	}
	block = append(pad(append(block, utf16Bytes("ProductVersion\x00")...)), utf16Bytes("2.3.0+0123456789abcdef0123456789abcdef01234567\x00")...)
	binary.LittleEndian.PutUint16(block, uint16(len(block))) //nolint:gosec // test data
	v, c := parseVersionResource(append([]byte("junk"), block...))
	if v != "2.3.4.5" || c != "0123456789ab" {
		t.Fatalf("%q %q", v, c)
	}
	if v, c := parseVersionResource([]byte("nothing")); v != "" || c != "" {
		t.Fatal("found a version in nothing")
	}
}

func TestRecoveryWords(t *testing.T) {
	b := make([]byte, 20+16)
	b[12] = 2
	b[20] = 1
	if got := recoveryWords(b); got != "restart,none" {
		t.Fatal(got)
	}
	if recoveryWords(nil) != "none" {
		t.Fatal("unset")
	}
}

func TestFactsViewPutsEveryChangeOnOneTimeLine(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	group := func(hash, software string, delayed bool) *FactsGroup {
		c := &ChangeFacts{Software: &SetFact{Count: 1, Hash: software}, Services: []ServiceStartFact{{Name: "W3SVC", Delayed: delayed, Recovery: "none"}}}
		if hash != "" {
			c.Apps = []AppFile{{App: "h:0000000000000001", Role: roleMainBinary, Name: "Shop.dll", Hash: hash}}
		}
		return &FactsGroup{Changes: c}
	}
	samples := []Sample{
		{T: t0, Facts: group("1111111111111111", "aaaaaaaaaaaaaaaa", false)},
		// The recorder restarted: the file pass had not finished at this reading.
		{T: t0.Add(time.Hour), Facts: group("", "aaaaaaaaaaaaaaaa", false)},
		{T: t0.Add(90 * time.Minute), Events: &EventsGroup{Events: []EventEntry{
			{Channel: 1, Provider: provUser32, EventID: 1074, Count: 1, T: t0.Add(90 * time.Minute), Reason: 0x80040001},
			{Channel: 2, Provider: provMsi, EventID: 1033, Count: 2, T: t0.Add(80 * time.Minute)},
		}}},
		{T: t0.Add(2 * time.Hour), Facts: group("2222222222222222", "bbbbbbbbbbbbbbbb", true)},
	}
	v := BuildFactsView(samples)
	var got []string
	for _, c := range v.Changes {
		got = append(got, c.Kind+":"+c.What+":"+c.To)
	}
	want := []string{"install:software-installed:x2", "restart:restart-requested:planned 0x80040001", "deploy:deploy:(22222222)",
		"install:installed-software:1 (bbbbbbbbbbbbbbbb)", "service:service-delayed-start:yes"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	if len(v.Latest.Apps) != 1 || len(v.Latest.ServiceStarts) != 1 {
		t.Fatalf("latest %+v", v.Latest)
	}
}

// One pass over files that did not change, and the cost of hashing, without the pacing.
func BenchmarkDeployPass(b *testing.B) {
	dir := b.TempDir()
	var files []deployFile
	for i := range 32 {
		name := "a" + strings.Repeat("a", i) + ".dll"
		putFile(b, filepath.Join(dir, name), strings.Repeat("x", 1<<20))
		files = append(files, deployFile{dir: dir, path: filepath.Join(dir, name), role: roleMainBinary, name: name})
	}
	b.Run("unchanged-32-files", func(b *testing.B) {
		w := &deployWatcher{}
		w.pass(files, false, nil)
		b.ReportAllocs()
		for b.Loop() {
			w.pass(files, false, nil)
		}
	})
	b.Run("all-changed-32MB", func(b *testing.B) {
		b.SetBytes(32 << 20)
		for b.Loop() {
			(&deployWatcher{}).pass(files, false, nil)
		}
	})
}
