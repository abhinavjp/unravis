package synth

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// Every recorder group and every SQL kind the registries know has data in the synthetic recording, and the recorder's own readers
// take every line of it. A new collector with no synthetic data fails here by its name.
func TestSynthRecordingHoldsEveryRegisteredCollection(t *testing.T) {
	dir := t.TempDir()
	rec, err := Write(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range blackbox.RegisteredGroups() {
		if rec.Groups[g.Name] == 0 {
			t.Errorf("group %q is registered but the synthetic recording has no sample with it (internal/blackbox/synth/host.go)", g.Name)
		}
	}
	kinds := map[string]bool{}
	for _, k := range bbsql.WrittenKinds() {
		kinds[k] = true
	}
	for k := range bbsql.SampleKinds {
		kinds[k] = true
	}
	for k := range bbsql.NotServedKinds {
		kinds[k] = true
	}
	for k := range kinds {
		if rec.SQLKinds[k] == 0 {
			t.Errorf("SQL kind %q can be written but the synthetic recording has no line of it (internal/blackbox/synth/sql.go)", k)
		}
	}
	for k := range rec.SQLKinds {
		if !kinds[k] {
			t.Errorf("the synthetic recording writes SQL kind %q, which no registry knows", k)
		}
	}

	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	m, err := blackbox.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	samples, rep, err := blackbox.ReadSamples(context.Background(), src, m, rec.Start, rec.End)
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != rec.Samples || len(rep.Torn)+len(rep.Dropped)+len(rep.Missing)+len(rep.Corrupt) != 0 || rep.Newer {
		t.Errorf("host read: %d samples of %d written, report %+v", len(samples), rec.Samples, rep)
	}
	if len(m.Runs) != 2 || len(m.Gaps) != 2 {
		t.Errorf("manifest: %d runs and %d gaps, want the restart (2 runs) and 2 gaps: %+v", len(m.Runs), len(m.Gaps), m.Gaps)
	}
	all := map[string]bool{} // every kind, the ones a read hands back only when asked included
	for k := range bbsql.SampleKinds {
		all[k] = true
	}
	sql, srep, err := blackbox.ReadSQLSamplesFor(context.Background(), src, rec.Start, rec.End, all)
	if err != nil {
		t.Fatal(err)
	}
	if srep.Corrupt != 0 || srep.Torn != 0 || srep.Dropped != 0 || srep.Limited || srep.Locked {
		t.Errorf("SQL read report: %+v", srep)
	}
	read := map[string]int{}
	for _, s := range append(sql, srep.Objects...) { // the objects of the statements come back as a table of their own (BL-1175)
		read[s.Kind]++
	}
	for k := range bbsql.SampleKinds {
		if read[k] != rec.SQLKinds[k] {
			t.Errorf("SQL kind %q: the reader kept %d of the %d lines written", k, read[k], rec.SQLKinds[k])
		}
	}
	// The statement text is in its own file and in no numbers file.
	names, _ := filepath.Glob(filepath.Join(dir, blackbox.SQLDataSubdir, bbsql.SamplePrefix+"*"))
	for _, n := range names {
		data, err := os.ReadFile(n) //nolint:gosec // a file this test wrote
		if err != nil {
			t.Fatal(err)
		}
		if len(data) == 0 || contains(data, StatementSentinel) {
			t.Errorf("%s is empty or holds statement text", filepath.Base(n))
		}
	}
}

func contains(data []byte, s string) bool { return bytes.Contains(data, []byte(s)) }

// The same options give the same bytes: no wall clock and no unseeded randomness.
func TestSynthRecordingIsDeterministic(t *testing.T) {
	sum := func() map[string]int {
		dir := t.TempDir()
		if _, err := Write(dir, Options{}); err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				data, _ := os.ReadFile(p) //nolint:gosec // a file this test wrote
				h := 0
				for _, c := range data {
					h = h*31 + int(c)
				}
				rel, _ := filepath.Rel(dir, p)
				out[rel] = h
			}
			return nil
		})
		return out
	}
	a, b := sum(), sum()
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("%d files, then %d", len(a), len(b))
	}
	for name, h := range a {
		if b[name] != h {
			t.Errorf("%s differs between two runs", name)
		}
	}
}
