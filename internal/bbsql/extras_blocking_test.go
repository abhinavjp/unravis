package bbsql

import (
	"encoding/json"
	"strings"
	"testing"
)

// extras_blocking_test.go covers bb:blocking (BL-1172) on its own: registration, the row-cap contract, decode of a good and a bad
// reply, and that no forbidden column ever reaches the output. Nothing here connects to anything; every row is a fake.

func blkRow(spid, blocker int64, waitType string, waitMs int64, class string, qhash, blockerQHash any) Row {
	return Row{
		"bk_spid": spid, "bk_blocker": blocker, "bk_wait_type": waitType, "bk_wait_ms": waitMs,
		"bk_class": class, "bk_qhash": qhash, "bk_blocker_qhash": blockerQHash,
	}
}

func blkGoodRow() Row {
	return blkRow(55, 42, "LCK_M_X", 9000, "KEY", "0xAAAAAAAAAAAAAAAA", "0xBBBBBBBBBBBBBBBB")
}

func blkSampler(t *testing.T) Sampler {
	t.Helper()
	ss := Extras([]string{"blocking"})
	if len(ss) != 1 {
		t.Fatalf("bb:blocking is not registered, got %d samplers", len(ss))
	}
	return ss[0]
}

func TestBlockingRegistered(t *testing.T) {
	s := blkSampler(t)
	if s.ID() != "bb:blocking" || s.Kind() != "blocking" {
		t.Fatalf("ID/Kind = %q/%q, want bb:blocking/blocking", s.ID(), s.Kind())
	}
	if s.Interval() != BaseInterval {
		t.Errorf("Interval = %v, want %v (the same cadence as bb:waiting)", s.Interval(), BaseInterval)
	}
	found := false
	for _, k := range ExtrasForProfile(ProfileEverything) {
		found = found || k == "blocking"
	}
	if !found {
		t.Error("blocking missing from the everything profile")
	}
	for _, k := range ExtrasForProfile(ProfileStandard) {
		if k == "blocking" {
			t.Error("blocking is included in the standard profile")
		}
	}
	for _, s := range Samplers() {
		if s.Kind() == "blocking" {
			t.Error("blocking is in the Standard Samplers() list")
		}
	}
	if _, ok := extraStatements["bb:blocking"]; !ok {
		t.Error("bb:blocking statement not registered as an extra")
	}
	if _, ok := Statements["bb:blocking"]; ok {
		t.Error("bb:blocking leaked into the exported Standard view")
	}
}

func TestBlockingStatementContract(t *testing.T) {
	text, ok := Statement("bb:blocking")
	if !ok {
		t.Fatal("bb:blocking is not allowlisted")
	}
	if !strings.HasSuffix(text, "/* unravis:bb:blocking */") {
		t.Error("statement does not end with its tag")
	}
	if !IsAllowed(text) {
		t.Error("bb:blocking text is not allowlisted")
	}
	if err := lintStatement("bb:blocking", text); err != nil {
		t.Errorf("lintStatement: %v", err)
	}
	if got := statementCap(text); got != CapBlocking {
		t.Errorf("statementCap = %d, want %d", got, CapBlocking)
	}
	if !strings.Contains(text, "TOP 65") {
		t.Error("bb:blocking must fetch TOP 65 (cap 64 plus one truncation witness)")
	}
	// The output never carries a name, handle or statement text, whatever SQL needed to compute bk_class.
	lower := strings.ToLower(text)
	for _, banned := range []string{"sql_text", "query_plan", "input_buffer", "host_name", "login", "program_name",
		"physical_name", "event_data", "file_name", ".xel", "object_id"} {
		if strings.Contains(lower, banned) {
			t.Errorf("bb:blocking statement contains %q", banned)
		}
	}
	// The resource description column is not touched at all: only wait_resource's documented prefix is matched.
	if strings.Contains(lower, "resource_description") {
		t.Error("bb:blocking must not name resource_description")
	}
}

func TestBlockingColumnKeyMappings(t *testing.T) {
	want := map[string]string{
		"bk_spid": "bkSpid", "bk_blocker": "bkBlocker", "bk_wait_type": "bkWaitType", "bk_wait_ms": "bkWaitMs",
		"bk_class": "bkClass", "bk_qhash": "bkQHash", "bk_blocker_qhash": "bkBlockerQHash",
	}
	for col, key := range want {
		got, ok := extraColumnKeys[col]
		if !ok {
			t.Fatalf("column %q is not mapped", col)
		}
		if got != key {
			t.Errorf("column %q maps to %q, want %q", col, got, key)
		}
	}
}

func TestBlockingDecodeGoodRow(t *testing.T) {
	got, truncated, err := blkSampler(t).Decode([]Row{blkGoodRow()})
	if err != nil || truncated {
		t.Fatalf("truncated=%v err=%v", truncated, err)
	}
	want := `[{"bkSpid":55,"bkBlocker":42,"bkWaitType":"LCK_M_X","bkWaitMs":9000,"bkClass":"KEY","bkQHash":"0xAAAAAAAAAAAAAAAA","bkBlockerQHash":"0xBBBBBBBBBBBBBBBB"}]`
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Errorf("payload = %s, want %s", data, want)
	}
}

func TestBlockingDecodeNoHashesAreOmitted(t *testing.T) {
	row := blkRow(55, 42, "LCK_M_X", 1, "KEY", nil, nil)
	got, _, err := blkSampler(t).Decode([]Row{row})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	data, _ := json.Marshal(got)
	if strings.Contains(string(data), "bkQHash") || strings.Contains(string(data), "bkBlockerQHash") {
		t.Errorf("a NULL hash must be omitted, not written as null: %s", data)
	}
}

func TestBlockingDecodeNormalizesZeroHashToNil(t *testing.T) {
	row := blkRow(55, 42, "LCK_M_X", 1, "KEY", "0x0000000000000000", "0x0000000000000000")
	got, _, err := blkSampler(t).Decode([]Row{row})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	data, _ := json.Marshal(got)
	if strings.Contains(string(data), "bkQHash") || strings.Contains(string(data), "bkBlockerQHash") {
		t.Errorf("the all-zero hash must be stored as unknown (omitted), got %s", data)
	}
}

func TestBlockingDecodeRejectsBadRows(t *testing.T) {
	cases := map[string]Row{
		"session 0 out of range":        blkRow(0, 42, "LCK_M_X", 1, "KEY", nil, nil),
		"session too big":               blkRow(55, 70000, "LCK_M_X", 1, "KEY", nil, nil),
		"self block":                    blkRow(55, 55, "LCK_M_X", 1, "KEY", nil, nil),
		"malformed wait type":           blkRow(55, 42, "lck m x; DROP", 1, "KEY", nil, nil),
		"class outside the closed list": blkRow(55, 42, "LCK_M_X", 1, "TABLESPACE", nil, nil),
		"hash wrong shape":              blkRow(55, 42, "LCK_M_X", 1, "KEY", "not-a-hash", nil),
	}
	for name, row := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := blkSampler(t).Decode([]Row{row}); err == nil {
				t.Errorf("accepted: %v", row)
			}
		})
	}
}

func TestBlockingDecodeRejectsMissingOrNullOrUnknownColumns(t *testing.T) {
	good := blkGoodRow()
	for col := range good {
		t.Run("missing "+col, func(t *testing.T) {
			row := Row{}
			for c, v := range good {
				if c != col {
					row[c] = v
				}
			}
			if _, _, err := blkSampler(t).Decode([]Row{row}); err == nil {
				t.Errorf("missing %s accepted", col)
			}
		})
	}
	for _, col := range []string{"bk_spid", "bk_blocker", "bk_wait_type", "bk_wait_ms", "bk_class"} {
		t.Run("null "+col, func(t *testing.T) {
			row := Row{}
			for c, v := range good {
				row[c] = v
			}
			row[col] = nil
			if _, _, err := blkSampler(t).Decode([]Row{row}); err == nil {
				t.Errorf("null %s accepted", col)
			}
		})
	}
	t.Run("unknown column leaks nothing", func(t *testing.T) {
		row := Row{"host_name": "SECRETHOST"}
		for c, v := range good {
			row[c] = v
		}
		_, _, err := blkSampler(t).Decode([]Row{row})
		if err == nil {
			t.Fatal("an unknown column was accepted")
		}
		if strings.Contains(err.Error(), "host_name") || strings.Contains(err.Error(), "SECRETHOST") {
			t.Errorf("error leaks the column or value: %v", err)
		}
	})
}

func TestBlockingOverCapTruncates(t *testing.T) {
	over := make([]Row, CapBlocking+1)
	for i := range over {
		over[i] = blkGoodRow()
	}
	got, truncated, err := blkSampler(t).Decode(over)
	if err != nil || !truncated {
		t.Fatalf("truncated=%v err=%v, want true,nil", truncated, err)
	}
	if n := len(got.([]Blocking)); n != CapBlocking {
		t.Errorf("kept %d rows, want %d", n, CapBlocking)
	}
}

func TestBlockingEmptyReplyIsNilNoError(t *testing.T) {
	for name, rows := range map[string][]Row{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			payload, truncated, err := blkSampler(t).Decode(rows)
			if payload != nil || truncated || err != nil {
				t.Errorf("payload=%v truncated=%v err=%v, want nil,false,nil", payload, truncated, err)
			}
		})
	}
}
