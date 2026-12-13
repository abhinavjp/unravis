package bbsql

import (
	"testing"
	"time"
)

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

// BL-1130: every perfDefs key the writer can store has a figure for the reader, and the
// figure table names no key the writer cannot store.
func TestEveryPerfKeyHasAFigure(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range perfDefs {
		if d.kind == pcBase {
			if d.key != "" {
				t.Errorf("base counter %q has a key", d.counter)
			}
			continue
		}
		seen[d.key] = true
		f, perDB, ok := PerfFigureOf(d.key)
		if !ok || f.Name == "" || f.Scale <= 0 {
			t.Errorf("key %s has no figure", d.key)
		}
		if perDB != (d.inst == instDB) {
			t.Errorf("key %s: per-database %v, table says %v", d.key, perDB, d.inst == instDB)
		}
		if !ValidPerfCounter(PerfCounter{K: d.key, V: 1}) {
			t.Errorf("key %s: the reader refuses a server-wide row", d.key)
		}
	}
	for k := range perfFigures {
		if !seen[k] {
			t.Errorf("figure table names %q, which the writer never stores", k)
		}
	}
	names := map[string]string{}
	for k, f := range perfFigures {
		if other, dup := names[f.Name]; dup {
			t.Errorf("keys %s and %s share the figure name %s", k, other, f.Name)
		}
		names[f.Name] = k
	}
}

// BL-1130: what the perfctr writer emits, the reader accepts; shapes it never emits are refused.
func TestPerfCounterReaderAgreesWithTheWriter(t *testing.T) {
	s := &perfctrSampler{}
	rows := []Row{}
	for _, d := range perfDefs {
		typ := pcTypeValue
		switch d.kind {
		case pcRate:
			typ = pcTypeRate
		case pcRatio:
			typ = pcTypeRatio
		case pcBase:
			typ = pcTypeBase
		}
		inst := ""
		if d.inst == instTotal || d.inst == instDB {
			inst = "_Total"
		}
		rows = append(rows, Row{"pc_object": d.object, "pc_counter": d.counter, "pc_inst": inst, "pc_db": nil, "pc_value": int64(100), "pc_type": typ})
		if d.inst == instDB {
			rows = append(rows, Row{"pc_object": d.object, "pc_counter": d.counter, "pc_inst": "db", "pc_db": int64(7), "pc_value": int64(100), "pc_type": typ})
		}
	}
	t0 := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	s.Observe(Observation{Time: t0, Epoch: 1})
	if _, _, err := s.Decode(rows); err != nil {
		t.Fatal(err)
	}
	for i := range rows {
		rows[i]["pc_value"] = int64(250)
	}
	s.Observe(Observation{Time: t0.Add(30 * time.Second), Epoch: 1})
	p, _, err := s.Decode(rows)
	if err != nil || p == nil {
		t.Fatalf("decode: %v %v", p, err)
	}
	got := p.([]PerfCounter)
	if len(got) < len(perfFigures) {
		t.Fatalf("only %d counters written", len(got))
	}
	for _, pc := range got {
		if !ValidPerfCounter(pc) {
			t.Errorf("writer row %+v refused by the reader", pc)
		}
	}
	one := uint32(1)
	bad := []PerfCounter{{K: "nope", V: 1}, {K: "bm.ple", V: 1, DB: &one}, {K: "bm.hit", V: 10001}, {K: "ss.batches", V: -1}, {K: "", V: 0}}
	for _, pc := range bad {
		if ValidPerfCounter(pc) {
			t.Errorf("reader accepts %+v", pc)
		}
	}
}

// BL-1130/1131: every kind the writer can put on a line is listed, the text kind is among
// them, and it is the one kind the reader names as never served.
func TestWrittenKindsCoverEveryRegistry(t *testing.T) {
	got := map[string]bool{}
	for _, k := range WrittenKinds() {
		got[k] = true
	}
	for _, k := range append(ExtraKinds(), qtextKind, "requests", "waits", "schedulers") {
		if !got[k] {
			t.Errorf("WrittenKinds lacks %q", k)
		}
	}
	if len(NotServedKinds) != 1 || NotServedKinds[qtextKind] == "" {
		t.Errorf("NotServedKinds = %v, want only %s", NotServedKinds, qtextKind)
	}
	if _, readable := SampleKinds[qtextKind]; readable {
		t.Errorf("%s must never be a readable kind", qtextKind)
	}
}
