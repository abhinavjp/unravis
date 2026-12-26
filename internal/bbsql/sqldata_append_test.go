package bbsql

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// W10-10: a partial line must never be glued to the next record, and a filesystem
// fault must be a fixed write code tracked apart from SQL authorization/instance
// state — never a "permission" classification that denies a healthy instance.

func TestAppendRepairsTornTail(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, ConnConfig{})
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	complete := `{"v":1,"t":"2026-03-04T12:00:00Z","kind":"waits","rows":null}`

	// A complete line followed by a torn partial line (no final newline).
	if err := os.WriteFile(path, []byte(complete+"\n"+`{"v":1,"part`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.appendSample(path, SampleDoc{V: 1, T: now, Kind: "waits"}); err != nil {
		t.Fatalf("append after torn tail: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d (%q), want 2 (the torn partial removed, the new record added)", len(lines), data)
	}
	if lines[0] != complete {
		t.Errorf("the previously complete line was altered: %q", lines[0])
	}
	for i, ln := range lines {
		if !json.Valid([]byte(ln)) {
			t.Errorf("line %d is not valid JSON (partial glued?): %q", i, ln)
		}
	}
}

func TestAppendRepairsInvalidLastLine(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, ConnConfig{})
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	complete := `{"v":1,"t":"2026-03-04T12:00:00Z","kind":"waits","rows":null}`
	// A last line that ends in a newline but is not valid JSON.
	if err := os.WriteFile(path, []byte(complete+"\n"+"not json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.appendSample(path, SampleDoc{V: 1, T: now, Kind: "waits"}); err != nil {
		t.Fatalf("append: %v", err)
	}
	data, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 2 || lines[0] != complete {
		t.Fatalf("lines = %q, want the complete line preserved and the invalid line removed", lines)
	}
	for _, ln := range lines {
		if !json.Valid([]byte(ln)) {
			t.Errorf("invalid line survived: %q", ln)
		}
	}
}

// BL-1564: a half line that could not be cut when the write failed (the drive went away) must not swallow the next record, also
// when the file already had its one repair.
func TestBL1564AppendRepairsAgainAfterAFailedRollback(t *testing.T) {
	dir := t.TempDir()
	r := NewRunner(dir, ConnConfig{})
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	if err := r.appendSample(path, SampleDoc{V: 1, T: now, Kind: "waits"}); err != nil {
		t.Fatal(err)
	}
	whole, err := os.ReadFile(path) // #nosec G304 -- a file in the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	// What a write cut short leaves, and a cut that fails.
	if err := os.WriteFile(path, append(whole, `{"v":1,"part`...), 0o600); err != nil { // #nosec G703 -- a file in the test's own temp folder
		t.Fatal(err)
	}
	truncateSample = func(string, int64) error { return errors.New("the device is not ready") }
	t.Cleanup(func() { truncateSample = os.Truncate })
	r.rollbackSample(path, int64(len(whole)))
	truncateSample = os.Truncate

	if err := r.appendSample(path, SampleDoc{V: 1, T: now.Add(time.Minute), Kind: "waits"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path) // #nosec G304 -- a file in the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("%d lines, want 2: %q", len(lines), data)
	}
	for _, ln := range lines {
		if !json.Valid([]byte(ln)) {
			t.Errorf("a half line was glued to the next record: %q", ln)
		}
	}
}

func TestAppendRepairIsBoundedAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	if err := os.WriteFile(path, []byte(`{"v":1,"t":"2026-03-04T12:00:00Z","kind":"waits","rows":null}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A clean file is left byte-for-byte unchanged by repair.
	before, _ := os.ReadFile(path)
	if err := repairTornTail(path); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Errorf("repair altered a clean file: %q -> %q", before, after)
	}
	// A missing file is fine.
	if err := repairTornTail(SamplePath(dir, now.Add(time.Hour))); err != nil {
		t.Errorf("repair of a missing file: %v", err)
	}
}

// TestFilesystemFailureIsNotSQLFailure: a write fault on the sample file returns
// the fixed write code, leaves State (instance failures) untouched, keeps the
// healthy connection, and is counted separately (W10-10).
func TestFilesystemFailureIsNotSQLFailure(t *testing.T) {
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{baseSampler("bb:waits", "waits")}})
	// A directory where the sample file belongs makes the append fail.
	if err := os.MkdirAll(SamplePath(r.Dir, now), 0o700); err != nil {
		t.Fatal(err)
	}
	err := r.Tick(now)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeWriteFailed {
		t.Fatalf("tick error = %v, want fixed code %q", err, CodeWriteFailed)
	}
	if strings.Contains(strings.ToLower(err.Error()), "permission") {
		t.Errorf("the write error carries permission wording that could be misclassified: %v", err)
	}
	if r.CurrentState().Failures != 0 {
		t.Errorf("instance failures = %d, want 0 (a disk fault is not a SQL failure)", r.CurrentState().Failures)
	}
	if r.CurrentState().AutoOff {
		t.Error("a disk fault latched auto-off, permanently denying a healthy instance")
	}
	if r.FSWriteFailures() != 1 {
		t.Errorf("fs write failures = %d, want 1 (tracked separately)", r.FSWriteFailures())
	}
	if !r.connected {
		t.Error("the healthy SQL connection was dropped by a filesystem fault")
	}
}

// WO03-F01: one sample line can be larger than the 64 KiB repair chunk (512
// databases of bb:factsdb, or 40 query texts of up to 4000 characters). Repair
// must keep such a valid last line whole, and must still cut a torn tail that is
// longer than the chunk instead of leaving it to be glued to the next record.
func TestRepairKeepsLastLineLongerThanWindow(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	complete := `{"v":1,"t":"2026-03-04T12:00:00Z","kind":"waits","rows":null}`
	big := `{"v":1,"t":"2026-03-04T12:00:00Z","kind":"factsdb","rows":"` + strings.Repeat("x", 3*repairWindow) + `"}`
	want := complete + "\n" + big + "\n"
	if err := os.WriteFile(path, []byte(want), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := repairTornTail(path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path) //nolint:gosec // test reads its own temp file
	if string(got) != want {
		t.Fatalf("repair changed a file whose long last line is valid: %d bytes -> %d bytes", len(want), len(got))
	}
}

func TestRepairCutsTornTailLongerThanWindow(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	complete := `{"v":1,"t":"2026-03-04T12:00:00Z","kind":"waits","rows":null}`
	torn := `{"v":1,"kind":"factsdb","rows":"` + strings.Repeat("x", 2*repairWindow)
	if err := os.WriteFile(path, []byte(complete+"\n"+torn), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := repairTornTail(path); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path) //nolint:gosec // test reads its own temp file
	if string(got) != complete+"\n" {
		t.Fatalf("a torn tail longer than the repair chunk was not cut: %d bytes left, want %d", len(got), len(complete)+1)
	}
	// A torn long line that ends in a newline is cut whole, at its own start.
	if err := os.WriteFile(path, []byte(complete+"\n"+torn+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := repairTornTail(path); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path) //nolint:gosec // test reads its own temp file
	if string(got) != complete+"\n" {
		t.Fatalf("an invalid long last line was not cut at its start: %d bytes left, want %d", len(got), len(complete)+1)
	}
}

func TestRepairLeavesLineBeyondScanBound(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	path := SamplePath(dir, now)
	// Without a final newline, and with one: an invalid line longer than the scan bound is left whole, never cut mid-record
	// (develop cut the newline-ended case at its 64 KiB window).
	for _, data := range [][]byte{
		[]byte("{}\n" + strings.Repeat("x", repairScanMax+10)),
		[]byte("{}\n" + strings.Repeat("x", repairScanMax+10) + "\n"),
	} {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := repairTornTail(path); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != int64(len(data)) {
			t.Fatalf("repair guessed a boundary past its scan bound: size %d, want %d", info.Size(), len(data))
		}
	}
}
