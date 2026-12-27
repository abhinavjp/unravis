package bbsql

import "testing"

// Every kind the reader accepts takes its row cap from the writer's own table: the cap the
// writer registered for that kind's statement is the one SampleKinds carries, so a cap
// edited on one side only fails here (BL-792).
func TestSampleKindCapsMatchTheWriter(t *testing.T) {
	checked := 0
	for _, kind := range ExtraKinds() {
		cap, readable := SampleKinds[kind]
		if !readable {
			continue // not read back yet; the reader registry test names these
		}
		ss := Extras([]string{kind})
		if len(ss) != 1 {
			t.Fatalf("kind %s: %d samplers", kind, len(ss))
		}
		text, ok := extraStatements[ss[0].ID()]
		if !ok {
			t.Fatalf("kind %s: no registered statement %s", kind, ss[0].ID())
		}
		want := extraCaps[text]
		if kind == "memclerks" {
			want -= CapMoreClerks // read for the second line (more.go); an older reader takes 10 on the first
		}
		if cap != want {
			t.Errorf("kind %s: SampleKinds cap %d, writer cap %d", kind, cap, want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no extra kind was compared")
	}
}

// ValidQHash (BL-1172) accepts a recording from before the longest-execution fields existed, and refuses a qNewRecord with no
// qMaxElapsedUs to back it or a qPlanCreated before the unix epoch, without otherwise tightening the existing hash checks.
func TestValidQHash(t *testing.T) {
	base := QHash{Hash: xqH(1), PlanHash: xqH(2)}
	if !ValidQHash(base) {
		t.Errorf("an old-style row with none of the BL-1172 fields was refused: %+v", base)
	}
	withRecord := base
	withRecord.MaxElapsedUs, withRecord.PlanCreated, withRecord.NewRecord = 41_000_000, 1700000000, true
	if !ValidQHash(withRecord) {
		t.Errorf("a record backed by a positive qMaxElapsedUs was refused: %+v", withRecord)
	}
	noMax := withRecord
	noMax.MaxElapsedUs = 0
	if ValidQHash(noMax) {
		t.Errorf("a record with no qMaxElapsedUs was accepted: %+v", noMax)
	}
	negative := withRecord
	negative.PlanCreated = -1
	if ValidQHash(negative) {
		t.Errorf("a negative qPlanCreated was accepted: %+v", negative)
	}
	if !ValidQHash(QHash{Hash: xqH(1), MaxCPUUs: 7}) {
		t.Error("a positive qMaxCpuUs with no qNewRecord was refused")
	}
}

// ValidQHash (BL-1172 item 11) refuses a plan change with no plan hash and a Plans of 1, a negative or above 200.
func TestValidQHashPlanFields(t *testing.T) {
	base := QHash{Hash: xqH(1), PlanHash: xqH(2)}
	for _, tc := range []struct {
		name string
		mod  func(q *QHash)
		want bool
	}{
		{"plan change", func(q *QHash) { q.PlanChange, q.PlanCreated = true, 1000 }, true},
		{"plan change with no plan hash", func(q *QHash) { q.PlanChange, q.PlanHash = true, "" }, false},
		{"plans 2", func(q *QHash) { q.Plans = 2 }, true},
		{"plans at the writer cap", func(q *QHash) { q.Plans = CapQHash }, true},
		{"plans 1", func(q *QHash) { q.Plans = 1 }, false},
		{"plans negative", func(q *QHash) { q.Plans = -2 }, false},
		{"plans above the writer cap", func(q *QHash) { q.Plans = CapQHash + 1 }, false},
	} {
		q := base
		tc.mod(&q)
		if got := ValidQHash(q); got != tc.want {
			t.Errorf("%s: ValidQHash(%+v) = %v, want %v", tc.name, q, got, tc.want)
		}
	}
}

// The reader's validators accept exactly what the writer's own Decode accepts.
func TestReadbackValidatorsAgreeWithTheWriter(t *testing.T) {
	waits := []string{"LCK_M_X", "PAGEIOLATCH_SH", "RUNNING", "", "lck_m_x", "LCK M X", "A;DROP", "X'--", string(make([]byte, 61))}
	for _, w := range waits {
		_, _, err := waitingSampler{}.Decode([]Row{{"wait_type": w, "wt_tasks": int64(1), "wt_max_ms": int64(1), "wt_blocked": int64(0), "wt_blockers": int64(0), "wt_max_block_ms": int64(0)}})
		if got := ValidWaiting(Waiting{WaitType: w}); got != (err == nil) {
			t.Errorf("waiting %q: reader %v, writer err %v", w, got, err)
		}
	}
	locks := []LockCount{
		{Type: "KEY", Mode: "X", Status: "GRANT"}, {Type: "OBJECT", Mode: "Sch-S", Status: "WAIT"}, {Type: "KEY", Mode: "RangeS_U", Status: "CONVERT"},
		{Type: "key", Mode: "X", Status: "GRANT"}, {Type: "", Mode: "X", Status: "GRANT"}, {Type: "KEY", Mode: "X Y", Status: "GRANT"},
		{Type: "KEY", Mode: "", Status: "GRANT"}, {Type: "KEY", Mode: "X", Status: "grant"}, {Type: "KEY", Mode: "X", Status: ""},
		{Type: "KEY'", Mode: "X", Status: "GRANT"}, {Type: "KEY", Mode: "ABCDEFGHIJKLMNOPQRSTU", Status: "GRANT"},
	}
	for _, l := range locks {
		_, _, err := locksSampler{}.Decode([]Row{{"lock_db": int64(5), "lock_type": l.Type, "lock_mode": l.Mode, "lock_status": l.Status, "lock_count": int64(1)}})
		if got := ValidLockCount(l); got != (err == nil) {
			t.Errorf("lock %+v: reader %v, writer err %v", l, got, err)
		}
	}
}

// TestValidQHashPlanChangeIsExactlyWhatDecodeEmits proves the reader accepts a plan-change row only in the shape Decode writes it
// (item 11): no interval figures, not a new record, a known plan creation time, Plans from 2 up to CapQHash.
func TestValidQHashPlanChangeIsExactlyWhatDecodeEmits(t *testing.T) {
	const h, p = "0x0011223344556677", "0x1111111111111111"
	flip := QHash{Hash: h, PlanHash: p, PlanChange: true, PlanCreated: 1000, ExecsCum: 5, Plans: 2}
	tests := []struct {
		name string
		mut  func(q *QHash)
		want bool
	}{
		{"as the writer emits it", func(q *QHash) {}, true},
		{"one plan hash seen", func(q *QHash) { q.Plans = 0 }, true},
		{"plans at the writer cap", func(q *QHash) { q.Plans = CapQHash }, true},
		{"plans above the writer cap", func(q *QHash) { q.Plans = CapQHash + 1 }, false},
		{"plans of 1", func(q *QHash) { q.Plans = 1 }, false},
		{"no plan hash", func(q *QHash) { q.PlanHash = "" }, false},
		{"no creation time", func(q *QHash) { q.PlanCreated = 0 }, false},
		{"interval executions", func(q *QHash) { q.Execs = 99 }, false},
		{"interval cpu", func(q *QHash) { q.CPUUs = 1 }, false},
		{"interval elapsed", func(q *QHash) { q.ElapsedUs = 1 }, false},
		{"interval reads", func(q *QHash) { q.Reads = 1 }, false},
		{"new record", func(q *QHash) { q.NewRecord = true; q.MaxElapsedUs = 5 }, false},
	}
	for _, tc := range tests {
		q := flip
		tc.mut(&q)
		if got := ValidQHash(q); got != tc.want {
			t.Errorf("%s: ValidQHash = %v, want %v (%+v)", tc.name, got, tc.want, q)
		}
	}
}
