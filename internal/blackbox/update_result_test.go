package blackbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// BL-710: the helper that runs an update records what became of it, and Reconcile decides from that record instead of the age of the
// pending marker. The file is <update folder>/result.json, beside pending.json; the words are never-started, rolled-back and done.
// The tests write and read the file by its documented shape, so they fail on the current code instead of failing to compile.

const bl710ResultName = "result.json"

type bl710Result struct {
	From    string    `json:"from"`
	To      string    `json:"to"`
	Marker  string    `json:"marker,omitempty"` // the marker's word; left out, the file has the shape of the first build of BL-710
	Outcome string    `json:"outcome"`
	At      time.Time `json:"at"`
}

func bl710UpdatesDir(progDir string) string { return filepath.Join(progDir, "updates") }

// bl710StartFor writes the marker this helper is started for and pins the helper to it, as the recorder's own updater does when it
// starts the update program.
func bl710StartFor(t *testing.T, g *svcRig, p pending) {
	t.Helper()
	bl710WriteMarker(t, g.prog, p)
	g.m.ForMarker = markerToken(p)
}

func bl710WriteMarker(t *testing.T, progDir string, p pending) {
	t.Helper()
	dir := bl710UpdatesDir(progDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pendingName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func bl710WriteResult(t *testing.T, dir string, r bl710Result) {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, bl710ResultName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func bl710ReadResult(t *testing.T, dir string) (bl710Result, bool) {
	t.Helper()
	var r bl710Result
	b, err := os.ReadFile(filepath.Join(dir, bl710ResultName)) // #nosec G304 -- dir is this test's own temporary folder and bl710ResultName is a constant
	if err != nil {
		return r, false
	}
	if json.Unmarshal(b, &r) != nil {
		t.Fatalf("%s is not the documented shape: %s", bl710ResultName, b)
	}
	return r, true
}

// bl710Marker writes a marker through the real path and returns it.
func bl710Marker(t *testing.T, r *suRig, clock time.Time) pending {
	t.Helper()
	r.u.Now = func() time.Time { return clock }
	r.u.CheckOnce(context.Background())
	p, ok := r.marker(t)
	if !ok {
		t.Fatal("no marker written")
	}
	return p
}

// A rollback that is noticed long after the fact (the server was off for hours) must not be offered again. By age alone it looked like
// "the helper never finished", so today it is retried.
func TestBL710RolledBackResultSkipsEvenAnOldMarker(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	p := bl710Marker(t, r, clock)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: p.From, To: p.To, Marker: markerToken(p), Outcome: "rolled-back", At: p.At.Add(time.Minute)})
	clock = clock.Add(3 * time.Hour)
	r.u.Now = func() time.Time { return clock }
	r.u.Reconcile(context.Background())
	if !r.u.tracker().Skipped("1.2.0") {
		t.Fatal("a rolled-back update must not be offered again, however old the marker is")
	}
}

// A helper that was killed before the swap and a restart that comes quickly must not skip the version. By age alone it looked like a
// failed swap, so today it is skipped for good.
func TestBL710NeverStartedResultRetriesEvenAFreshMarker(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	p := bl710Marker(t, r, clock)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: p.From, To: p.To, Marker: markerToken(p), Outcome: "never-started", At: p.At.Add(time.Second)})
	clock = clock.Add(2 * time.Minute) // well inside the 30-minute stand-in
	r.u.Now = func() time.Time { return clock }
	r.u.Reconcile(context.Background())
	if r.u.tracker().Skipped("1.2.0") {
		t.Fatal("a helper that never reached the swap must not skip the version")
	}
	if _, err := os.Stat(r.u.retryPath()); err != nil {
		t.Fatal("the one extra try was not noted")
	}
	// The second try ends the same way: now it is skipped.
	r.stages, r.applies = 0, 0
	p = bl710Marker(t, r, clock)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: p.From, To: p.To, Marker: markerToken(p), Outcome: "never-started", At: p.At.Add(time.Second)})
	clock = clock.Add(2 * time.Minute)
	r.u.Now = func() time.Time { return clock }
	r.u.Reconcile(context.Background())
	if !r.u.tracker().Skipped("1.2.0") {
		t.Fatal("a second helper that never reached the swap must skip the version")
	}
}

// A result that says the update is done while this program is not the one the marker names is contradictory: it is never a retry.
func TestBL710DoneResultOnTheOldVersionSkips(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	p := bl710Marker(t, r, clock)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: p.From, To: p.To, Marker: markerToken(p), Outcome: "done", At: p.At.Add(time.Minute)})
	clock = clock.Add(3 * time.Hour)
	r.u.Now = func() time.Time { return clock }
	r.u.Reconcile(context.Background())
	if !r.u.tracker().Skipped("1.2.0") {
		t.Fatal("a result that contradicts the running program must not give the version another try")
	}
}

// A result for another version, or one written before the marker it would belong to, is not this attempt's result: the age rule applies.
func TestBL710AResultForAnotherVersionOrOlderThanTheMarkerIsIgnored(t *testing.T) {
	for name, res := range map[string]bl710Result{
		"another version":   {From: "1.1.0", To: "1.3.0", Outcome: "rolled-back", At: time.Date(2026, 11, 26, 10, 1, 0, 0, time.UTC)},
		"another start":     {From: "1.0.9", To: "1.2.0", Outcome: "rolled-back", At: time.Date(2026, 11, 26, 10, 1, 0, 0, time.UTC)},
		"older than marker": {From: "1.1.0", To: "1.2.0", Outcome: "rolled-back", At: time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC)},
	} {
		t.Run(name, func(t *testing.T) {
			// An old marker: by age alone the version is offered once more, and that must not change.
			r := newSURig(t, UpdateInstall)
			clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
			res.Marker = markerToken(bl710Marker(t, r, clock)) // the marker's own word, so only the field under test differs
			bl710WriteResult(t, r.u.Dir, res)
			clock = clock.Add(3 * time.Hour)
			r.u.Now = func() time.Time { return clock }
			r.u.Reconcile(context.Background())
			if r.u.tracker().Skipped("1.2.0") {
				t.Fatal("a result that is not this attempt's must not skip the version")
			}
		})
	}
}

// A damaged result is not a result. None of these may be read as a rollback.
func TestBL710ADamagedResultIsIgnored(t *testing.T) {
	for name, content := range map[string]string{
		"garbage":        "not json",
		"unknown word":   `{"from":"1.1.0","to":"1.2.0","outcome":"finished","at":"2026-11-26T10:01:00Z"}`,
		"unknown key":    `{"from":"1.1.0","to":"1.2.0","outcome":"rolled-back","at":"2026-11-26T10:01:00Z","x":1}`,
		"no outcome":     `{"from":"1.1.0","to":"1.2.0","at":"2026-11-26T10:01:00Z"}`,
		"no time":        `{"from":"1.1.0","to":"1.2.0","outcome":"rolled-back"}`,
		"oversized":      `{"from":"1.1.0","to":"1.2.0","outcome":"rolled-back","at":"2026-11-26T10:01:00Z","pad":"` + strings.Repeat("a", 2000) + `"}`,
		"trailing bytes": `{"from":"1.1.0","to":"1.2.0","outcome":"rolled-back","at":"2026-11-26T10:01:00Z"} {}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := newSURig(t, UpdateInstall)
			clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
			// The marker's own word goes in, so each case is refused for its own damage and not for a missing word.
			content = strings.Replace(content, `{"from"`, `{"marker":"`+markerToken(bl710Marker(t, r, clock))+`","from"`, 1)
			if err := os.WriteFile(filepath.Join(r.u.Dir, bl710ResultName), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			clock = clock.Add(3 * time.Hour)
			r.u.Now = func() time.Time { return clock }
			r.u.Reconcile(context.Background())
			if r.u.tracker().Skipped("1.2.0") {
				t.Fatal("a damaged result must not be read as a rollback")
			}
		})
	}
}

// The helper writes the word before it changes anything, so a helper killed before the swap leaves never-started behind.
func TestBL710HelperWritesNeverStartedBeforeAnythingChanges(t *testing.T) {
	g := updateRig(t)
	bl710StartFor(t, g, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
	g.env.admin = false // it refuses before it stops or copies anything
	if _, err := g.m.Update(); err == nil {
		t.Fatal("an update without administrator rights must refuse")
	}
	res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog))
	if !ok {
		t.Fatal("the helper wrote no result")
	}
	if res.Outcome != "never-started" || res.From != "1.1.0" || res.To != "1.2.0" || res.At.IsZero() {
		t.Fatalf("result %+v", res)
	}
	if updText(t, g.installedExe()) != "MZ program" {
		t.Fatal("the program changed")
	}
}

// Nothing was swapped because the staged copy did not match: still never-started, never rolled-back.
func TestBL710HelperWritesNeverStartedWhenNothingWasSwapped(t *testing.T) {
	g := updateRig(t)
	bl710StartFor(t, g, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
	g.env.hashFor = func(p string) (string, bool) {
		if strings.Contains(filepath.Base(p), ".new-") {
			return strings.Repeat("0", 64), true
		}
		return "", false
	}
	if _, err := g.m.Update(); err == nil {
		t.Fatal("a copy that does not match must fail the update")
	}
	res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog))
	if !ok || res.Outcome != "never-started" {
		t.Fatalf("result %+v (present %v)", res, ok)
	}
}

func TestBL710HelperWritesRolledBack(t *testing.T) {
	g := updateRig(t)
	bl710StartFor(t, g, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
	g.svc.failStarts = 1 // the new program does not start; the old one is put back
	_, err := g.m.Update()
	var ue *UpdateError
	if !errors.As(err, &ue) || !ue.RolledBack {
		t.Fatalf("%#v", err)
	}
	res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog))
	if !ok || res.Outcome != "rolled-back" {
		t.Fatalf("result %+v (present %v)", res, ok)
	}
	if res.Marker != g.m.ForMarker {
		t.Fatalf("the result carries the word %q; it must carry the word of the marker it was started for, %q", res.Marker, g.m.ForMarker)
	}
}

func TestBL710HelperWritesDone(t *testing.T) {
	for name, stopped := range map[string]bool{"running": false, "stopped": true} {
		t.Run(name, func(t *testing.T) {
			g := updateRig(t)
			bl710StartFor(t, g, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
			if stopped {
				g.svc.state = SvcStopped
			}
			if _, err := g.m.Update(); err != nil {
				t.Fatal(err)
			}
			res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog))
			if !ok || res.Outcome != "done" {
				t.Fatalf("result %+v (present %v)", res, ok)
			}
		})
	}
}

// An update started from the app's own button has no marker: the helper must not leave a result that a later marker could read.
func TestBL710HelperWritesNoResultWithoutAMarker(t *testing.T) {
	g := updateRig(t)
	if _, err := g.m.Update(); err != nil {
		t.Fatal(err)
	}
	if res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog)); ok {
		t.Fatalf("a result without a marker: %+v", res)
	}
}

// A new marker must not be judged by the result of an earlier attempt.
func TestBL710ANewMarkerClearsAnEarlierResult(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	p := bl710Marker(t, r, clock)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: p.From, To: p.To, Marker: markerToken(p), Outcome: "rolled-back", At: p.At.Add(time.Minute)})
	r.u.Reconcile(context.Background()) // the version is skipped after this rollback
	if _, ok := bl710ReadResult(t, r.u.Dir); ok {
		t.Fatal("a judged result must not stay for the next attempt")
	}
}

// The word has to be on disk before the previous program is started again: the program that starts reads the update folder at once,
// and a "never-started" still lying there would have it offer a version that has just been rolled back.
func TestBL710TheRolledBackWordIsWrittenBeforeTheOldProgramStartsAgain(t *testing.T) {
	g := updateRig(t)
	bl710StartFor(t, g, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
	g.svc.failStarts = 1 // the new program does not start; the old one is put back and started again
	var seen []string
	g.svc.onStart = func() {
		if res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog)); ok {
			seen = append(seen, res.Outcome)
			return
		}
		seen = append(seen, "none")
	}
	if _, err := g.m.Update(); err == nil {
		t.Fatal("an update whose new program does not start must fail")
	}
	if len(seen) < 2 {
		t.Fatalf("programs started: %v", seen)
	}
	if last := seen[len(seen)-1]; last != "rolled-back" {
		t.Fatalf("the restarted program read %q; it must read rolled-back", last)
	}
}

// Nothing was swapped, so nothing was rolled back: the version keeps the one extra try the guard allows.
func TestBL710ASwapThatNeverHappenedStaysNeverStarted(t *testing.T) {
	g := updateRig(t)
	bl710StartFor(t, g, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
	g.m.rename = func(from, to string) error {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("Access is denied.")}
	}
	if _, err := g.m.Update(); err == nil {
		t.Fatal("a swap that is refused must fail the update")
	}
	res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog))
	if !ok || res.Outcome != "never-started" {
		t.Fatalf("result %+v (present %v): nothing was swapped, so this is not a rollback", res, ok)
	}
	if updText(t, g.installedExe()) != "MZ program" {
		t.Fatal("the program changed")
	}
}

// An update started from the app's own button is not started for a marker, and writes no result even when a marker from an earlier
// attempt is still lying in the update folder.
func TestBL710AnUpdateNotStartedForAMarkerWritesNoResult(t *testing.T) {
	g := updateRig(t)
	bl710WriteMarker(t, g.prog, pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()})
	if _, err := g.m.Update(); err != nil {
		t.Fatal(err)
	}
	if res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog)); ok {
		t.Fatalf("a result for a marker this update was not started for: %+v", res)
	}
}

// The same, for an update started for another attempt of the same version than the marker on disk.
func TestBL710AnUpdateStartedForAnotherAttemptWritesNoResult(t *testing.T) {
	g := updateRig(t)
	onDisk := pending{From: "1.1.0", To: "1.2.0", At: time.Now().Add(-time.Minute).UTC()}
	bl710WriteMarker(t, g.prog, onDisk)
	g.m.ForMarker = markerToken(pending{From: onDisk.From, To: onDisk.To, At: onDisk.At.Add(time.Second)})
	if _, err := g.m.Update(); err != nil {
		t.Fatal(err)
	}
	if res, ok := bl710ReadResult(t, bl710UpdatesDir(g.prog)); ok {
		t.Fatalf("a result for another attempt than the one on disk: %+v", res)
	}
}

// An earlier attempt's result goes before the new marker can exist, so a crash between the two cannot leave a result that judges the
// next attempt.
func TestBL710AnEarlierResultGoesBeforeTheNewMarker(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: "1.1.0", To: "1.2.0", Outcome: "rolled-back", At: time.Now().UTC()})
	if err := os.MkdirAll(filepath.Join(r.u.Dir, pendingName), 0o700); err != nil { // the marker cannot be written
		t.Fatal(err)
	}
	r.u.CheckOnce(context.Background())
	if res, ok := bl710ReadResult(t, r.u.Dir); ok {
		t.Fatalf("an earlier attempt's result survived a marker that could not be written: %+v", res)
	}
}

// Review round 2: a helper checks the marker's word and then writes, so a new marker for the same from and to can land in between.
// The late result then names the same versions and carries a time after the new marker; it belongs to the earlier attempt and must
// not judge the new one. The result carries the marker's word, and the reader compares it with the marker on disk.
func TestBL710AResultForAnEarlierMarkerOfTheSameVersionIsIgnored(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	earlier := bl710Marker(t, r, clock)
	// The service writes a new marker for the same versions while the earlier helper is between its check and its write.
	later := pending{From: earlier.From, To: earlier.To, At: earlier.At.Add(5 * time.Minute)}
	b, err := json.Marshal(later)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.u.Dir, pendingName), b, 0o600); err != nil {
		t.Fatal(err)
	}
	// The earlier helper's write, through the real writer, after the new marker.
	if err := writeUpdateResult(r.u.Dir, earlier, UpdateRolledBack, later.At.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if outcome, ok := readUpdateResult(r.u.Dir, later); ok {
		t.Fatalf("the earlier attempt's %q judged the new marker", outcome)
	}
	// Through Reconcile: the new marker is old by the time the service restarts, so the age rule gives it its one extra try.
	clock = later.At.Add(3 * time.Hour)
	r.u.Now = func() time.Time { return clock }
	r.u.Reconcile(context.Background())
	if r.u.tracker().Skipped("1.2.0") {
		t.Fatal("an earlier attempt's rollback skipped the version for a later attempt")
	}
}

// A result.json in the shape of the first build of BL-710 has no marker word. It cannot say which attempt it belongs to, so it is not
// a result: the age rule decides, and an old marker keeps its one extra try.
func TestBL710AResultWithoutTheMarkerWordIsIgnored(t *testing.T) {
	r := newSURig(t, UpdateInstall)
	clock := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	p := bl710Marker(t, r, clock)
	bl710WriteResult(t, r.u.Dir, bl710Result{From: p.From, To: p.To, Outcome: "rolled-back", At: p.At.Add(time.Minute)})
	if b, err := os.ReadFile(filepath.Join(r.u.Dir, bl710ResultName)); err != nil || strings.Contains(string(b), `"marker"`) { // #nosec G304 -- the test's own folder and a constant name
		t.Fatalf("the file under test must have no marker key: %s (%v)", b, err)
	}
	if outcome, ok := readUpdateResult(r.u.Dir, p); ok {
		t.Fatalf("a result without the marker word was read as %q", outcome)
	}
	clock = clock.Add(3 * time.Hour)
	r.u.Now = func() time.Time { return clock }
	r.u.Reconcile(context.Background())
	if r.u.tracker().Skipped("1.2.0") {
		t.Fatal("a result without the marker word skipped the version; the age rule gives an old marker one more try")
	}
	if _, err := os.Stat(r.u.retryPath()); err != nil {
		t.Fatal("the age rule's one extra try was not noted")
	}
}
