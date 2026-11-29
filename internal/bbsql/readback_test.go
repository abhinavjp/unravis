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
		if want := extraCaps[text]; cap != want {
			t.Errorf("kind %s: SampleKinds cap %d, writer cap %d", kind, cap, want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no extra kind was compared")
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
