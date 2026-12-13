package bbsql_test

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clioffline"
)

// sqlDirSource is the smallest blackbox source that serves the SQL service's hourly files
// from one folder: what the recorder's /sql/files route does, without the network.
type sqlDirSource struct{ dir string }

func (sqlDirSource) Manifest(context.Context) (blackbox.ManifestRead, error) {
	return blackbox.ManifestRead{}, errors.New("no manifest")
}
func (sqlDirSource) Status(context.Context) (*blackbox.StatusDoc, error) { return nil, nil }
func (sqlDirSource) OpenFile(context.Context, string) (io.ReadCloser, error) {
	return nil, fs.ErrNotExist
}
func (s sqlDirSource) OpenSQLFile(_ context.Context, name string) (io.ReadCloser, error) {
	if !blackbox.ValidSQLFileName(name) {
		return nil, fs.ErrInvalid
	}
	return os.OpenInRoot(s.dir, name)
}

// TestEveryWrittenKindReadsBackWithNoDamagedLine is the BL-1130 round trip: the real writer
// (Runner.Tick with every Standard sampler and the whole deep profile, query text on) writes
// its hourly file from fake SQL replies; the real reader reads it back. Every kind the writer
// can put in the numbers file must decode with zero damaged lines, the query text must stay in
// its own file and, if a copy of one of its lines turns up in the numbers file, be counted as
// not served (never damaged); and the figures the charts and the ops reader draw must carry the
// expected names for every kind.
func TestEveryWrittenKindReadsBackWithNoDamagedLine(t *testing.T) {
	t0 := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	dir := bbsql.WriteEveryKindForTest(t, t0)

	// The query text went to its own file, never into the numbers file the read key serves.
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	textName, err := filepath.Rel(dir, bbsql.TextSamplePathForTest(dir, t0))
	if err != nil {
		t.Fatal(err)
	}
	text, err := root.ReadFile(textName)
	if err != nil || !strings.Contains(string(text), `"kind":"qtext"`) {
		t.Fatalf("no query-text file written (%v)", err)
	}
	numbers := blackbox.SQLFileNameFor(t0)
	data, err := root.ReadFile(numbers)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"kind":"qtext"`) {
		t.Fatal("a qtext line was written into the numbers file")
	}
	// Plant one real qtext line in the numbers file: it must be skipped as not served.
	firstText := strings.SplitN(string(text), "\n", 2)[0]
	if err := root.WriteFile(numbers, append(data, []byte(firstText+"\n")...), 0o600); err != nil {
		t.Fatal(err)
	}

	samples, rep, err := blackbox.ReadSQLSamples(context.Background(), sqlDirSource{dir}, t0, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Corrupt != 0 || rep.Torn != 0 || rep.Dropped != 0 || rep.Newer || rep.Limited {
		t.Fatalf("damaged read: %+v", rep)
	}
	if rep.NotServed != 1 {
		t.Errorf("NotServed = %d, want the one planted qtext line", rep.NotServed)
	}
	if rep.Samples != rep.Lines-rep.NotServed {
		t.Errorf("%d lines read, %d kept, %d not served", rep.Lines, rep.Samples, rep.NotServed)
	}

	// Every kind the writer can put in the numbers file came back, with data.
	got := map[string]int{}
	for _, s := range samples {
		got[s.Kind]++
	}
	t.Logf("read back: %+v; samples by kind %v", rep, got)
	kinds := bbsql.RealWrittenKindsForTest()
	if len(kinds) < 25 {
		t.Fatalf("only %d real kinds: %v", len(kinds), kinds)
	}
	for _, k := range kinds {
		if _, skip := bbsql.NotServedKinds[k]; skip {
			continue
		}
		if k == "health" {
			continue // the legacy ring-buffer sampler is switched off in this build (healthEnabled = false)
		}
		if got[k] == 0 {
			t.Errorf("kind %s: no sample read back (read %v)", k, got)
		}
	}

	// The figures (chart line names without "sqlDmv.", and the ops reader rows) of every kind.
	figs := map[string]bool{}
	b := clioffline.NewSQLRowBuilder(t0, t0.Add(time.Hour), []string{clioffline.SQLGroup})
	for _, row := range b.Add(samples) {
		for k, v := range row.Figures {
			figs[k] = true
			// R-07: the fake counters grow by 1000 batches, 300 db5 transactions and 1 deadlock
			// per 15 s tick, so the per-second figures are those over 15 s whatever the cadence.
			want, rate := map[string]float64{"perfctr.ss.batchRequestsPerSec": 1000.0 / 15, "perfctr.byDb.db5.transactionsPerSec": 300.0 / 15,
				"perfctr.lk.deadlocksPerSec": 1.0 / 15}[k]
			if rate && math.Abs(v-want) > 1e-9 {
				t.Errorf("%s = %v, want %v per second", k, v, want)
			}
		}
	}
	want := []string{
		"requests.tasks", "requests.headBlocker.s61.0x0011223344556677.maxBlockMs", "requests.headBlocker.s61.0x0011223344556677.blockedTasks",
		"requests.maintOps", "requests.maintMaxPct",
		"latches.waits", "latches.waitMs", "latches.byClass.BUFFER.waitMs",
		"trans.open", "trans.oldestSec", "grants.total", "grants.grantedBytes", "workers.runnable", "pendingio.disk",
		"mem.processBytes", "mem.pageFaults", "memclerks.byType.MEMORYCLERK_SQLBUFFERPOOL.pagesBytes", "conns.idleInTransactionSec",
		"rg.pools", "rg.pool2.cpuMs", "rg.pool2.usedBytes",
		"perfctr.bm.pleSec", "perfctr.bm.hitPct", "perfctr.ss.batchRequestsPerSec", "perfctr.lk.deadlocksPerSec", "perfctr.db.transactionsPerSec",
		"perfctr.byDb.db5.transactionsPerSec", "perfctr.byDb.db5.dataFileBytes",
		"agdetail.replicas", "agdetail.byDb.db5.sendQueueBytes", "agdetail.byDb.db5.redoRateBytesPerSec",
		"facts.versionMajor", "facts.cpus", "facts.uptimeSec",
		"factsdb.databases", "factsdb.autoShrinkOn", "factsdb.byDb.db5.compatLevel",
		"factscfg.maxDegreeOfParallelism", "factscfg.maxServerMemoryBytes", "factscfg.settings",
	}
	var missing []string
	for _, k := range want {
		if !figs[k] {
			missing = append(missing, k)
		}
	}
	for _, k := range blackbox.SQLExtraFigureKinds {
		found := false
		for f := range figs {
			if strings.HasPrefix(f, k+".") {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, k+".*")
		}
	}
	if len(missing) > 0 {
		all := make([]string, 0, len(figs))
		for k := range figs {
			all = append(all, k)
		}
		sort.Strings(all)
		t.Errorf("missing figures %v\nhave %v", missing, all)
	}
	for k := range figs {
		if strings.Contains(strings.ToLower(k), "qtext") || strings.Contains(k, "SELECT") {
			t.Errorf("a figure carries query text: %s", k)
		}
	}
}
