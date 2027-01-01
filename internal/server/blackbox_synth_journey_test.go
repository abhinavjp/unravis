package server

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

// synthEnv is the server over the synthetic whole-stack recording (internal/blackbox/synth), read from its folder by the real folder
// reader. The saved place is a share name, because a folder path of this machine is only accepted on Windows; what answers is the folder.
type synthEnv struct {
	*bbEnv
	rec *synth.Recording
	id  string
	raw []string // every series and suspects answer, as sent
}

func newSynthEnv(t *testing.T, opt synth.Options) *synthEnv {
	t.Helper()
	dir := t.TempDir()
	rec, err := synth.Write(dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	b := newBBEnvWith(t, func(d *BlackboxDeps) {
		d.Open = func(blackbox.Location, string) blackbox.Source {
			return blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
		}
	})
	b.setNow(rec.End.Add(10 * time.Second))
	res := b.add(share, "")
	if res.Code != http.StatusOK && res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	return &synthEnv{bbEnv: b, rec: rec, id: b.list().Items[0].ID}
}

// series asks the real series route and keeps the raw answer, so the statement-text check reads what a client receives.
func (e *synthEnv) series(t *testing.T, from, to time.Time, more string) bbSeriesAnswer {
	t.Helper()
	body := `{"start":"` + from.Format(time.RFC3339) + `","end":"` + to.Format(time.RFC3339) + `"` + more + `}`
	res := e.post("/api/blackbox/"+e.id+"/series", body)
	if res.Code != http.StatusOK {
		t.Fatalf("series = %d %s", res.Code, res.Body)
	}
	e.raw = append(e.raw, res.Body.String())
	var ans bbSeriesAnswer
	decodeBody(t, res, &ans)
	return ans
}

// synthLines indexes the lines of one or more answers by key.
type synthLines map[string]bbSeriesLine

func (ls synthLines) add(ans bbSeriesAnswer) {
	for _, l := range ans.Lines {
		if len(l.Points) > 0 {
			ls[l.Key] = l
		}
	}
}

// find returns the keys of group whose key holds every part, sorted.
func (ls synthLines) find(group string, parts ...string) []string {
	var out []string
next:
	for k, l := range ls {
		if l.Group != group {
			continue
		}
		for _, p := range parts {
			if !strings.Contains(k, p) {
				continue next
			}
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// synthAt is the average of the bucket that holds t, and whether the line has a point there.
func synthAt(l bbSeriesLine, t time.Time, bucket int) (float64, bool) {
	at := float64(t.Truncate(time.Duration(bucket) * time.Second).UnixMilli())
	for _, p := range l.Points {
		if p[0] == at {
			return p[1], true
		}
	}
	return 0, false
}

type synthMatrixRow struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Group string `json:"group"`
	Impl  bool   `json:"implemented"`
	Doors struct {
		Chart struct{ State, Reason string } `json:"chart"`
	} `json:"doors"`
}

const synthMustProve = "a journey test must prove it"

// synthChartRows are the rows of the generated collection matrix that claim a chart: chart door "yes", and the rows the matrix cannot
// judge and leaves to a journey test. The file is the output of matrix.Build (TestMatrixFile fails when it is stale); this package cannot
// call the builder, which imports it. TestSyntheticChartEvidenceMatchesTheMatrix (internal/blackbox/matrix) holds the same list against
// the builder itself.
func synthChartRows(t *testing.T) []synthMatrixRow {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "blackbox", "collection-matrix.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Rows []synthMatrixRow }
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	var out []synthMatrixRow
	for _, r := range m.Rows {
		c := r.Doors.Chart
		if r.Impl && (c.State == "yes" || c.State == "not_applicable" && strings.Contains(c.Reason, synthMustProve)) {
			out = append(out, r)
		}
	}
	if len(out) < 40 {
		t.Fatalf("only %d matrix rows claim a chart: the matrix file was not read as expected", len(out))
	}
	return out
}

// synthValue is one exact figure a chart must show: the line of group whose key holds every part, at a time, with its unit.
type synthValue struct {
	group string
	parts []string
	when  func(r *synth.Recording) time.Time
	want  float64
	unit  string
}

func mid(w func(r *synth.Recording) synth.Window) func(r *synth.Recording) time.Time {
	return func(r *synth.Recording) time.Time { x := w(r); return x.From.Add(x.To.Sub(x.From) / 2) }
}

var (
	synthQuiet    = func(r *synth.Recording) time.Time { return r.Start.Add(5 * time.Minute) }
	synthBlocking = mid(func(r *synth.Recording) synth.Window { return r.Blocking })
	synthSpike    = mid(func(r *synth.Recording) synth.Window { return r.CPUSpike })
	synthStall    = mid(func(r *synth.Recording) synth.Window { return r.RedisStall })
	synthSlow     = mid(func(r *synth.Recording) synth.Window { return r.MongoSlow })
	synthQueue    = mid(func(r *synth.Recording) synth.Window { return r.IISQueue })
	synthLate     = func(r *synth.Recording) time.Time { return r.End.Add(-5 * time.Minute) }
)

// synthValues are the exact figures of the controlled workloads, at least one per recorder group that draws lines. The numbers are the
// names of internal/blackbox/synth, so the writer and this check cannot drift apart.
var synthValues = []synthValue{
	{"host", []string{"cpu"}, synthQuiet, synth.CPUQuiet, "pct"},
	{"host", []string{"cpu"}, synthSpike, synth.CPUSpike, "pct"},
	{"host", []string{"diskFreePct"}, synthQuiet, synth.DiskFreePct, "pct"},
	{"aspnet", []string{"requestsQueued"}, synthQueue, 150, "count"},
	{"aspnet", []string{"requestsQueued"}, synthQuiet, 0, "count"},
	{"aspnet", []string{"requestWaitTimeMs"}, synthQueue, 8500, "ms"},
	{"clr", []string{synth.Pool, "pctTimeInGC"}, synthQueue, 21, "pct"},
	{"diskCpu", []string{"cpu.queueLength"}, synthSpike, 14, "count"},
	{"extraCounters", []string{synth.ExtraCounterPath}, synthSpike, 14, "count"},
	{"http", []string{synth.Pool, "currentQueueSize"}, synthQueue, synth.QueueBuilt, "count"},
	{"http", []string{synth.Pool, "currentQueueSize"}, synthQuiet, synth.QueueQuiet, "count"},
	{"http", []string{synth.Pool, "maxQueueItemAge"}, synthQueue, synth.QueueAgeBuiltMs, "ms"},
	{"http", []string{synth.Pool, "arrivalRate"}, synthQueue, 260, "perSec"},
	{"httpErr", []string{"status503"}, synthQueue, synth.Rejected503, "count"},
	{"httpErr", []string{"status503"}, synthQuiet, 0, "count"},
	{"iis", []string{synth.Pool, "activeRequests"}, synthQueue, 200, "count"},
	{"iisLog", []string{"status503"}, synthQueue, 310, "count"},
	{"iisSites", []string{"currentConnections"}, synthQueue, 800, "count"},
	{"memPressure", []string{"hardFaultsPerSec"}, synthSpike, 240, "perSec"},
	{"mongo", []string{"queueReaders"}, synthSlow, 40, "count"},
	{"mongoLog", []string{"slowOperations"}, synthSlow, synth.MongoSlowCount, "count"},
	{"mongoOps", []string{"longestMs"}, synthSlow, synth.MongoLongSecs * 1000, "ms"},
	{"mongoOps", []string{"slowCount"}, synthSlow, synth.MongoSlowCount, "count"},
	{"netCore", []string{"requestsQueued"}, synthQueue, 110, "count"},
	{"proc10", []string{synth.Pool, "cpuPct"}, synthQueue, 9, "pct"},
	{"procIO", []string{synth.Pool, "ioReadBytesPerSec"}, synthQuiet, 200 << 10, "bytesPerSec"},
	{"redis", []string{"instantaneous_ops_per_sec"}, synthQuiet, synth.RedisOpsQuiet, "perSec"},
	{"redis", []string{"instantaneous_ops_per_sec"}, synthStall, synth.RedisOpsStall, "perSec"},
	{"redis", []string{"clients.blocked"}, synthStall, synth.RedisBlockedStall, "count"},
	{"redisLog", []string{"warnings"}, synthStall, 2, "count"},
	{"services", []string{"W3SVC", "restarts"}, synthLate, 1, "count"},
	{"services", []string{"W3SVC", "restarts"}, synthQuiet, 0, "count"},
	{"sqlHost", []string{"processesBlocked"}, synthBlocking, synth.BlockedTasks, "count"},
	{"sqlHost", []string{"batchRequestsPerSec"}, synthSpike, 2400, "perSec"},
	{"tcp", []string{"retransmitsPerSec"}, synthQuiet, 0.2, "perSec"},
	{"vm", []string{"stealPct"}, synthSpike, 3, "pct"},
	{"facts", []string{"dotNetRelease"}, func(r *synth.Recording) time.Time { return r.Start }, 533320, "count"},
	// The SQL service's lines.
	{bbDmvGroup, []string{"requests.blocked"}, synthBlocking, synth.BlockedTasks, "count"},
	{bbDmvGroup, []string{"requests.blocked"}, synthQuiet, 0, "count"},
	{bbDmvGroup, []string{"sqlDmv.blocking.tasks"}, synthBlocking, synth.BlockedTasks, "count"},
	{bbDmvGroup, []string{"sqlDmv.blocking.maxDepth"}, synthBlocking, 2, "count"},
	{bbDmvGroup, []string{"blockingByHeadQuery." + synth.HeadQuery}, synthBlocking, synth.BlockedTasks, "count"},
	{bbDmvGroup, []string{"sqlDmv.waiting.blocked"}, synthBlocking, synth.BlockedTasks, "count"},
	{bbDmvGroup, []string{"locks.notGranted"}, synthBlocking, synth.BlockedTasks, "count"},
	{bbDmvGroup, []string{"schedulers.runnableTasks"}, synthSpike, 18, "count"},
	{bbDmvGroup, []string{"tempdb.userBytes"}, synthQuiet, 5000 * sqlPageBytes, "bytes"},
	{bbDmvGroup, []string{"sqlDmv.fileStats.readLatencyMs"}, synthQuiet, 260.0 / 80, "ms"},
	{bbDmvGroup, []string{"ag.synchronized"}, synthQuiet, 2, "count"},
	{bbDmvGroup, []string{"semaphores.", ".waiters"}, synthQuiet, 0, "count"},
	{bbDmvGroup, []string{"waits.LCK_M_X.deltaMs"}, synthBlocking, 360000, "ms"},
	{bbDmvGroup, []string{"health.deadlocks"}, func(r *synth.Recording) time.Time { return r.DeadlockAt }, 1, "count"},
	{bbDmvGroup, []string{"health.longWaits"}, func(r *synth.Recording) time.Time { return r.LongWaitAt }, 1, "count"},
}

// synthKindLines names, for each SQL sample kind, a part of the key of a line (or of a card, see synthKindCards) that only that kind
// draws. A kind with no entry here, in synthKindCards or in synthNotDrawn fails the journey by its name.
var synthKindLines = map[string]string{
	"requests": "sqlDmv.requests.", "waits": "sqlDmv.waits.", "schedulers": "sqlDmv.schedulers.", "semaphores": "sqlDmv.semaphores.",
	"tempdb": "sqlDmv.tempdb.", "filestats": "sqlDmv.fileStats.", "ag": "sqlDmv.ag.", "health": "sqlDmv.health.longWaits",
	"deadlocks": "sqlDmv.health.deadlocks", "qhash": "sqlDmv.qhash.", "waiting": "sqlDmv.waiting.", "blocking": "sqlDmv.blocking.",
	"locks": "sqlDmv.locks.", "pendingio": "sqlDmv.pendingIo.", "grants": "sqlDmv.grants.", "workers": "sqlDmv.workers.",
	"trans": "sqlDmv.trans.", "conns": "sqlDmv.conns.", "mem": "sqlDmv.mem.", "memclerks": "sqlDmv.memClerks.", "latches": "sqlDmv.latches.",
	"rg": "sqlDmv.rg.", "traceflags": "sqlDmv.traceFlags.", "agdetail": "sqlDmv.agDetail.", "perfctr": "sqlDmv.perfBuffer.", "factsdb": "sqlDmv.factsDb.",
	"facts": "sqlDmv.server.", "factscfg": "sqlDmv.settings.",
	"logreuse": "sqlDmv.logReuse.", "connerrors": "sqlDmv.connErrors.", "exceptions": "sqlDmv.exceptions.", "vlf": "sqlDmv.vlf.",
	"memnodes": "sqlDmv.memNodes.", "versionstore": "sqlDmv.versionStore.", "replica": "sqlDmv.replica.", "spinlocks": "sqlDmv.spinlocks.",
	"plancache": "sqlDmv.planCache.", "mirroring": "sqlDmv.mirroring.",
	"quorum": "sqlDmv.quorum.", "clusternodes": "sqlDmv.clusterNodes.", "pvs": "sqlDmv.pvs.", "membrokers": "sqlDmv.memBrokers.",
	"clockhands": "sqlDmv.clockHands.",
}

// synthKindCards names the SQL Server card that reads a kind (blackbox.SQLCardKinds).
var synthKindCards = map[string]string{
	"cpusplit": "cpu", "backups": "backups", "checkdb": "checks", "suspect": "checks", "jobfails": "jobs", "jobsrunning": "jobs", "querystore": "queryStore",
}

// synthNotDrawn are the rows the matrix leaves to a journey that the series route does not draw, each with the reason. The journey
// checks that this is still true, so a row leaves this list when it gets its line.
var synthNotDrawn = map[string]string{
	"sqlkind:qobject": "names, not figures: topStatements[].objects of the answer carries them (BL-1175); the screen column waits for the Blackbox screen fidelity gate",
}

// synthEvidencePath is the evidence file tools/blackbox/coverage-status.mjs counts as "drawn from the synthetic recording".
var synthEvidencePath = filepath.Join("..", "..", "docs", "blackbox", "synthetic-charts.json")

type synthEvidence struct {
	Note     string              `json:"note"`
	Charts   []map[string]string `json:"charts"`
	NotDrawn []map[string]string `json:"notDrawn"`
}

// Every collection the matrix says has a chart is drawn by the real series route from the synthetic recording, with the figures of the
// controlled workloads at the times they happened.
func TestSynthChartJourneyDrawsEveryMatrixRow(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	rec := e.rec
	plain := e.series(t, rec.Start, rec.End, `,"points":240,"sqlChecks":true`)
	bucket := plain.BucketSeconds
	if bucket != 60 || plain.IntervalSeconds != rec.IntervalSeconds || plain.Samples != rec.Samples {
		t.Fatalf("bucket %d s, interval %d s, %d samples (wrote %d)", bucket, plain.IntervalSeconds, plain.Samples, rec.Samples)
	}
	if plain.Truncated || len(plain.Dropped) > 0 {
		t.Fatalf("the plain answer left lines out: %+v", plain.Dropped)
	}
	if plain.SQL == nil || plain.SQL.Corrupt+plain.SQL.Torn+plain.SQL.Dropped+plain.SQL.Missing != 0 || plain.SQL.Limited || plain.SQL.Failed {
		t.Fatalf("SQL part: %+v", plain.SQL)
	}
	lines := synthLines{}
	lines.add(plain)
	kinds := map[string]int{}
	for k, n := range plain.SQL.RowsByKind {
		kinds[k] = n
	}
	// One answer per SQL sub-selector: its lines are the ones the plain answer does not have.
	selectorLines := map[string][]string{}
	for _, sel := range blackbox.SQLExtraSelectors() {
		ans := e.series(t, rec.Start, rec.End, `,"points":240,"sqlGroups":`+jb([]string{sel}))
		if ans.Truncated || len(ans.Dropped) > 0 {
			t.Errorf("%s: lines left out: %+v", sel, ans.Dropped)
		}
		for k, n := range ans.SQL.RowsByKind {
			kinds[k] = max(kinds[k], n)
		}
		families := blackbox.SQLExtraFamilies(sel)
		for _, l := range ans.Lines {
			if _, old := lines[l.Key]; old || len(l.Points) == 0 || l.Group != bbDmvGroup {
				continue
			}
			fam, _, _ := strings.Cut(strings.TrimPrefix(l.Key, bbDmvGroup+"."), ".")
			if !slices.Contains(families, fam) {
				t.Errorf("%s drew %s, which is not one of its families %v", sel, l.Key, families)
			}
			selectorLines[sel] = append(selectorLines[sel], l.Key)
		}
		lines.add(ans)
	}

	// The exact figures, their units, and where they are.
	for _, v := range synthValues {
		keys := lines.find(v.group, v.parts...)
		if len(keys) == 0 {
			t.Errorf("%s: no line with %v", v.group, v.parts)
			continue
		}
		l, at := lines[keys[0]], v.when(rec)
		got, ok := synthAt(l, at, bucket)
		if !ok || math.Abs(got-v.want) > 1e-9*math.Max(1, math.Abs(v.want)) {
			t.Errorf("%s at %s = %v (point there: %v), want %v", l.Key, at.Format("15:04"), got, ok, v.want)
		}
		if l.Unit != v.unit {
			t.Errorf("%s has unit %q, want %q", l.Key, l.Unit, v.unit)
		}
	}
	synthCheckMarks(t, e, plain, lines)
	synthCheckQueries(t, rec, lines, bucket)
	// Only the busiest plans of a window get lines (blackbox.SQLQueryCostPairs). Before the change the old plan is one of them.
	early := synthLines{}
	early.add(e.series(t, rec.Start, rec.PlanChangeAt.Add(-5*time.Minute), `,"points":240`))
	before := early.find(bbDmvGroup, "qhash."+synth.PlanQuery+"."+synth.PlanBefore, "qCpuUs")
	if len(before) == 0 || len(early.find(bbDmvGroup, synth.PlanAfter)) != 0 {
		t.Errorf("before the plan change: lines of the old plan %v, of the new plan %v", before, early.find(bbDmvGroup, synth.PlanAfter))
	}
	cards := synthCheckCards(t, rec, plain)

	// Every matrix row that claims a chart.
	var proven, notDrawn []map[string]string
	for _, row := range synthChartRows(t) {
		name := row.ID[strings.Index(row.ID, ":")+1:]
		how := ""
		switch {
		case synthNotDrawn[row.ID] != "":
			for key, l := range lines {
				if fam, _, _ := strings.Cut(strings.TrimPrefix(key, bbDmvGroup+"."), "."); l.Group == bbDmvGroup && strings.EqualFold(fam, name) {
					t.Errorf("%s is listed as not drawn but the series route now draws %s: prove it and take it off synthNotDrawn", row.ID, key)
				}
			}
			notDrawn = append(notDrawn, map[string]string{"id": row.ID, "reason": synthNotDrawn[row.ID]})
			continue
		case row.Kind == "group" && name == "dumps":
			if len(plain.Dumps) == 1 {
				how = "the dumps list of the answer"
			}
		case row.Kind == "group" && name == "paths":
			// Not a series line: the Server details screen lists the watched paths from the facts route answer (BL-1178).
			res := e.post("/api/blackbox/"+e.id+"/facts", `{"start":"`+rec.Start.Format(time.RFC3339)+`","end":"`+rec.End.Format(time.RFC3339)+`"}`)
			var facts bbFactsAnswer
			if res.Code == http.StatusOK {
				decodeBody(t, res, &facts)
			}
			if len(facts.Paths) > 0 && facts.PathsAt != nil {
				how = "the paths list of the facts route answer (Server details)"
			}
		case row.Kind == "group":
			if n := len(lines.find(name)); n > 0 {
				how = "lines of group " + name
			}
		case row.ID == "catalogue:mongo.slow":
			if len(lines.find("mongoOps", "slowCount")) == 1 && len(lines.find("mongoOps", "slowMaxMs")) == 1 {
				how = "lines mongoOps.slowCount and mongoOps.slowMaxMs"
			}
		case row.ID == "catalogue:host.tcpports":
			if n := len(lines.find("tcp", "dynamicPorts", "timeWaitInRange")); n > 0 {
				how = "lines tcp.dynamicPorts.*"
			}
		case row.Kind == "sqlkind" && synthKindCards[name] != "":
			if slices.Contains(blackbox.SQLCardKinds(), name) && cards[synthKindCards[name]] && kinds[name] > 0 {
				how = "SQL Server card " + synthKindCards[name]
			}
		case row.Kind == "sqlkind":
			if part := synthKindLines[name]; part != "" && kinds[name] > 0 && len(lines.find(bbDmvGroup, part)) > 0 {
				how = "lines " + part + "*"
			}
		case row.Kind == "sqlselector" && blackbox.IsSQLExtraSelector(name):
			if len(selectorLines[name]) > 0 {
				how = "lines asked for with sqlGroups " + name
			}
		case row.Kind == "sqlselector":
			if part := strings.TrimPrefix(name, bbDmvGroup+"."); len(lines.find(bbDmvGroup, bbDmvGroup+"."+part+".")) > 0 {
				how = "lines " + name + ".*"
			}
		}
		if how == "" {
			t.Errorf("%s (%s) claims a chart and the series route drew nothing for it from the synthetic recording", row.ID, row.Doors.Chart.State)
			continue
		}
		proven = append(proven, map[string]string{"id": row.ID, "how": how})
	}
	// A SQL kind the registry serves must be judged here even before the matrix file is regenerated.
	for k := range bbsql.SampleKinds {
		if synthKindLines[k] == "" && synthKindCards[k] == "" && synthNotDrawn["sqlkind:"+k] == "" {
			t.Errorf("SQL kind %q has no chart proof in this journey (synthKindLines, synthKindCards or synthNotDrawn)", k)
		}
	}
	for _, g := range blackbox.RegisteredGroups() {
		if rec.Groups[g.Name] == 0 {
			t.Errorf("group %q has no synthetic data", g.Name)
		}
	}

	// BL-1175: the answer names the procedure of a top statement, and keeps the ids of one whose name the login may not see.
	objects := map[string]bbTopObject{}
	for _, s := range plain.SQL.TopStatements {
		for _, o := range s.Objects {
			objects[s.Hash] = o
		}
	}
	if objects[synth.PlanQuery].Name != "GetPriceList" || objects[synth.SpikeQuery].Name != "" || objects[synth.SpikeQuery].ObjectID == 0 {
		t.Errorf("objects of the top statements: %+v", objects)
	}

	// No SQL statement text in anything the route sent.
	for i, raw := range e.raw {
		// The recording's only statement text is the planted one (its own file). A line label may hold a fixed help sentence of the product
		// with SQL words in it; that is not recorded text, so the check is the planted text and the table it names.
		if strings.Contains(raw, synth.StatementSentinel) || strings.Contains(raw, "WHERE k =") {
			t.Errorf("series answer %d holds the recorded statement text", i)
		}
	}
	if len(e.raw) < 2 || !strings.Contains(e.raw[0], synth.PlanQuery) {
		t.Errorf("the answers were not kept for the statement-text check")
	}

	want := synthEvidence{
		Note: "Rows of docs/blackbox/collection-matrix.json whose chart the series route drew from the synthetic recording (internal/blackbox/synth). " +
			"Written and checked by TestSynthChartJourneyDrawsEveryMatrixRow (internal/server); synthetic data, never a real recording.",
		Charts: proven, NotDrawn: notDrawn,
	}
	if t.Failed() {
		return
	}
	text, err := json.MarshalIndent(want, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	text = append(text, '\n')
	if os.Getenv("SYNTH_EVIDENCE_WRITE") != "" {
		if err := os.WriteFile(synthEvidencePath, text, 0o644); err != nil { //nolint:gosec // a repository file
			t.Fatal(err)
		}
	}
	have, err := os.ReadFile(synthEvidencePath) //nolint:gosec // a repository file
	// A Windows checkout may turn the line ends into CRLF; the content is what counts.
	if err != nil || strings.ReplaceAll(string(have), "\r\n", "\n") != string(text) {
		t.Errorf("%s does not match what this journey proves (%v). Regenerate: SYNTH_EVIDENCE_WRITE=1 go test ./internal/server -run TestSynthChartJourneyDrawsEveryMatrixRow", synthEvidencePath, err)
	}
}

// synthCheckMarks checks the gap, restart, note, deadlock and dump marks, and that a stretch with no reading is a hole and not a zero.
func synthCheckMarks(t *testing.T, e *synthEnv, plain bbSeriesAnswer, lines synthLines) {
	t.Helper()
	rec, step, bucket := e.rec, time.Duration(e.rec.IntervalSeconds)*time.Second, plain.BucketSeconds
	wantGaps := []bbSeriesGap{
		{From: rec.RestartHole.From.Add(-step), To: rec.RestartHole.To, Seconds: int((rec.RestartHole.To.Sub(rec.RestartHole.From) + step).Seconds()), Cause: blackbox.CauseRestart},
		{From: rec.Gap.From.Add(-step), To: rec.Gap.To, Seconds: int((rec.Gap.To.Sub(rec.Gap.From) + step).Seconds()), Cause: blackbox.CauseLate},
	}
	if len(plain.Gaps) != len(wantGaps) {
		t.Fatalf("gaps = %+v, want %+v", plain.Gaps, wantGaps)
	}
	for i, g := range plain.Gaps {
		if w := wantGaps[i]; !g.From.Equal(w.From) || !g.To.Equal(w.To) || g.Seconds != w.Seconds || g.Cause != w.Cause {
			t.Errorf("gap %d = %+v, want %+v", i, g, w)
		}
	}
	marks := map[string]bbSeriesMarker{}
	for _, m := range plain.Markers {
		marks[m.Kind] = m
	}
	if m := marks[blackbox.EventRestart]; !m.T.Equal(rec.RestartHole.To) || m.Detail != blackbox.RestartAfterStop {
		t.Errorf("restart mark = %+v, want one at %s after a clean stop", m, rec.RestartHole.To.Format("15:04"))
	}
	if m := marks[blackbox.EventHousekeeping]; !m.T.Equal(rec.MarkerAt) || m.Detail != synth.MarkerDetail {
		t.Errorf("recorder note = %+v", m)
	}
	if m := marks["deadlock"]; !m.T.Equal(rec.DeadlockAt) || plain.SQL.DeadlocksTotal != 1 {
		t.Errorf("deadlock mark = %+v, total %d", m, plain.SQL.DeadlocksTotal)
	}
	if len(plain.Dumps) != 1 || plain.Dumps[0].Name != synth.DumpName || plain.Dumps[0].Size != synth.DumpBytes || !plain.Dumps[0].MTime.Equal(rec.DumpAt) || plain.Dumps[0].Target != synth.Pool {
		t.Errorf("dumps = %+v", plain.Dumps)
	}
	levels := map[uint32]uint32{}
	for _, ev := range plain.EventIDs {
		levels[ev.EventID] += ev.Count
	}
	if levels[1002] != 1 || levels[1000] != 1 {
		t.Errorf("Windows events = %+v", plain.EventIDs)
	}
	// Nothing was sampled in the restart hole and the gap: no host or group line may have a point there, least of all a zero.
	for _, hole := range []synth.Window{rec.RestartHole, rec.Gap} {
		in := hole.From.Add(2 * time.Minute)
		for key, l := range lines {
			if l.Group == bbDmvGroup {
				continue // the SQL service is its own service and kept sampling
			}
			if v, ok := synthAt(l, in, bucket); ok {
				t.Errorf("%s has a point (%v) at %s, inside a stretch with no sample", key, v, in.Format("15:04"))
			}
		}
		for _, side := range []time.Time{hole.From.Add(-2 * time.Minute), hole.To.Add(2 * time.Minute)} {
			if _, ok := synthAt(lines["cpu"], side, bucket); !ok {
				t.Errorf("cpu has no point at %s, beside the hole", side.Format("15:04"))
			}
		}
	}
	// Redis was not read for a while and everything else was: its lines stop, the others carry on.
	in := rec.RedisUnread.From.Add(3 * time.Minute)
	redis := lines.find("redis")
	if len(redis) == 0 {
		t.Fatal("no redis line")
	}
	for _, key := range redis {
		if v, ok := synthAt(lines[key], in, bucket); ok {
			t.Errorf("%s has a point (%v) at %s, while Redis was not read", key, v, in.Format("15:04"))
		}
		if _, ok := synthAt(lines[key], rec.RedisUnread.To.Add(2*time.Minute), bucket); !ok && !strings.Contains(key, "slow") && !strings.Contains(key, "latency") {
			t.Errorf("%s does not come back after Redis was read again", key)
		}
	}
	if v, ok := synthAt(lines["cpu"], in, bucket); !ok || v != synth.CPUQuiet {
		t.Errorf("cpu at %s = %v (%v), want it to carry on while Redis was not read", in.Format("15:04"), v, ok)
	}
}

// synthCheckQueries checks the query lines: the plan change, the longest run that followed and the query that used the processor.
func synthCheckQueries(t *testing.T, rec *synth.Recording, lines synthLines, bucket int) {
	t.Helper()
	peak := func(parts ...string) (best float64, unit string) {
		for _, key := range lines.find(bbDmvGroup, parts...) {
			if !strings.HasSuffix(key, "."+parts[len(parts)-1]) {
				continue
			}
			for _, p := range lines[key].Points {
				if p[3] > best {
					best, unit = p[3], lines[key].Unit
				}
			}
		}
		return best, unit
	}
	after := "qhash." + synth.PlanQuery + "." + synth.PlanAfter
	if v, unit := peak(after, "qMaxElapsedUs"); v != synth.LongestRunUs || unit != "us" {
		t.Errorf("longest run of the changed plan = %v %s, want %v us", v, unit, float64(synth.LongestRunUs))
	}
	for _, key := range lines.find(bbDmvGroup, after) {
		if _, ok := synthAt(lines[key], rec.PlanChangeAt.Add(-10*time.Minute), bucket); ok {
			t.Errorf("%s has a point before the plan existed", key)
		}
	}
	if keys := lines.find(bbDmvGroup, after, "qPlanChange"); len(keys) != 1 {
		t.Errorf("plan change lines = %v", keys)
	} else if v, ok := synthAt(lines[keys[0]], rec.PlanChangeAt, bucket); !ok || v != 1 {
		t.Errorf("%s at the change = %v (%v), want 1", keys[0], v, ok)
	}
	if v, unit := peak("qhash."+synth.SpikeQuery, "qCpuUs"); v != synth.SpikeQueryCPUUs || unit != "us" {
		t.Errorf("processor time of the spike query = %v %s, want %v us", v, unit, float64(synth.SpikeQueryCPUUs))
	}
}

// synthCheckCards checks the five SQL Server cards and the processor card's drawing, and returns the cards that hold a reading.
func synthCheckCards(t *testing.T, rec *synth.Recording, plain bbSeriesAnswer) map[string]bool {
	t.Helper()
	reading := map[string]bool{}
	for _, c := range plain.SQL.Checks {
		if c.State == "reading" && c.ReadAt != nil {
			reading[c.ID] = true
		}
	}
	if len(plain.SQL.Checks) != 5 || len(reading) != 5 {
		t.Errorf("SQL Server cards with a reading: %v of %d", reading, len(plain.SQL.Checks))
	}
	at := float64(synthSpike(rec).Truncate(time.Duration(plain.BucketSeconds) * time.Second).UnixMilli())
	found := false
	for _, p := range plain.SQL.CPUPoints {
		if float64(p.T) == at {
			found = p.SQL == synth.SQLSharePctSpike
		}
	}
	if !found {
		t.Errorf("the processor card does not show SQL Server at %d percent in the spike", synth.SQLSharePctSpike)
	}
	return reading
}
