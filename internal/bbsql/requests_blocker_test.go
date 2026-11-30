package bbsql

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// requests_blocker_test.go pins BL-815, the head-blocker identity added to
// bb:requests: the session number and query_hash of the head blocker of the
// longest-waiting head-blocked request in each wait-type group. All fixtures are
// fake rows keyed by the SQL column names the statement selects.

// blockerRow is requestsSampleRow plus the two BL-815 columns. spid and hash are
// passed as the driver would deliver them: an int64 and a string, or nil for SQL NULL.
func blockerRow(waitType string, spid, hash any) Row {
	r := requestsSampleRow(waitType, 3, 9000, 2, 1, 8500)
	r["head_spid"] = spid
	r["head_qhash"] = hash
	return r
}

func decodeBlocker(t *testing.T, rows ...Row) ([]Requests, error) {
	t.Helper()
	var s requestsSampler
	payload, _, err := s.Decode(rows)
	if err != nil {
		if payload != nil {
			t.Fatalf("an error must come with no payload, got %v", payload)
		}
		return nil, err
	}
	return requestsPayload(t, payload, len(rows)), nil
}

func TestRequestsHeadBlockerDecode(t *testing.T) {
	got, err := decodeBlocker(t, blockerRow("LCK_M_X", int64(57), "0x1A2B3C4D5E6F7A8B"))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	r := got[0]
	if r.HeadSessionID == nil || *r.HeadSessionID != 57 {
		t.Errorf("HeadSessionID = %v, want 57", r.HeadSessionID)
	}
	if r.HeadQueryHash == nil || *r.HeadQueryHash != "0x1A2B3C4D5E6F7A8B" {
		t.Errorf("HeadQueryHash = %v, want 0x1A2B3C4D5E6F7A8B", r.HeadQueryHash)
	}
	// The six original fields are untouched by the two new columns.
	if r.WaitType != "LCK_M_X" || r.Tasks != 3 || r.MaxWaitMs != 9000 || r.Blocked != 2 || r.HeadBlockers != 1 || r.MaxBlockMs != 8500 {
		t.Errorf("original columns changed: %+v", r)
	}
	data, _ := json.Marshal(r)
	var keys map[string]any
	_ = json.Unmarshal(data, &keys)
	if len(keys) != 8 || keys["headSessionId"] != float64(57) || keys["headQueryHash"] != "0x1A2B3C4D5E6F7A8B" {
		t.Errorf("marshalled row = %s, want the six original keys plus headSessionId and headQueryHash", data)
	}
}

// A driver may hand the varchar back as bytes; the shared row mapper turns it into
// text before validation, and a lowercase hex hash is the same hash.
func TestRequestsHeadBlockerByteHash(t *testing.T) {
	got, err := decodeBlocker(t, blockerRow("LCK_M_S", int64(12), []byte("0xabcdef0123456789")))
	if err != nil || got[0].HeadQueryHash == nil || *got[0].HeadQueryHash != "0xabcdef0123456789" {
		t.Fatalf("byte hash: got %+v err=%v", got, err)
	}
}

// SQL NULL is what every group without a head-blocked request returns, which is
// most groups on a healthy server. It must decode, to nil, never to zero, and a
// mixed reply must keep the blocker group and the plain group apart.
func TestRequestsHeadBlockerNullAndMixed(t *testing.T) {
	plain := requestsSampleRow("RUNNING", 5, 0, 0, 0, 0)
	plain["head_spid"], plain["head_qhash"] = nil, nil
	got, err := decodeBlocker(t, blockerRow("LCK_M_X", int64(57), "0x1A2B3C4D5E6F7A8B"), plain)
	if err != nil {
		t.Fatalf("mixed reply: %v", err)
	}
	if got[0].HeadSessionID == nil || got[1].HeadSessionID != nil || got[1].HeadQueryHash != nil {
		t.Errorf("mixed reply mixed up the identity: %+v", got)
	}
	data, _ := json.Marshal(got[1])
	if strings.Contains(string(data), "headSessionId") || strings.Contains(string(data), "headQueryHash") {
		t.Errorf("a group without a blocker must omit the identity keys, got %s", data)
	}
}

// Recordings and replies from before BL-815 have neither column. That is
// "unknown", not an error and not a zero.
func TestRequestsHeadBlockerAbsentColumnsAreUnknown(t *testing.T) {
	got, err := decodeBlocker(t, requestsSampleRow("WRITELOG", 2, 50, 1, 1, 40))
	if err != nil {
		t.Fatalf("old-shape row rejected: %v", err)
	}
	if got[0].HeadSessionID != nil || got[0].HeadQueryHash != nil {
		t.Errorf("absent columns decoded to %+v, want nil/nil", got[0])
	}
}

// A blocker with no running statement (a sleeping session holding a transaction)
// has the all-zero hash. That is "no hash known", stored as nil, while the session
// number stays.
func TestRequestsHeadBlockerZeroHashIsUnknown(t *testing.T) {
	for _, zero := range []string{"0x0000000000000000"} {
		got, err := decodeBlocker(t, blockerRow("LCK_M_X", int64(88), zero))
		if err != nil {
			t.Fatalf("zero hash rejected: %v", err)
		}
		if got[0].HeadSessionID == nil || *got[0].HeadSessionID != 88 || got[0].HeadQueryHash != nil {
			t.Errorf("zero hash: got spid=%v hash=%v, want 88 and nil", got[0].HeadSessionID, got[0].HeadQueryHash)
		}
	}
}

func TestRequestsHeadBlockerNullHashKeepsSession(t *testing.T) {
	got, err := decodeBlocker(t, blockerRow("LCK_M_X", int64(88), nil))
	if err != nil || got[0].HeadSessionID == nil || *got[0].HeadSessionID != 88 || got[0].HeadQueryHash != nil {
		t.Fatalf("NULL hash: got %+v err=%v, want session 88 and nil hash", got, err)
	}
}

func TestRequestsHeadBlockerRejectsBadIdentity(t *testing.T) {
	good := "0x1A2B3C4D5E6F7A8B"
	cases := []struct {
		name       string
		spid, hash any
		want       error
	}{
		{"hash without 0x", int64(5), "1A2B3C4D5E6F7A8B", errHeadBlocker},
		{"hash 15 digits", int64(5), "0x1A2B3C4D5E6F7A8", errHeadBlocker},
		{"hash 17 digits", int64(5), "0x1A2B3C4D5E6F7A8B9", errHeadBlocker},
		{"hash not hex", int64(5), "0x1A2B3C4D5E6F7A8G", errHeadBlocker},
		{"hash with a space", int64(5), "0x1A2B3C4D5E6F7A8 ", errHeadBlocker},
		{"hash is text", int64(5), "SELECT 1; DROP TABLE x --", errHeadBlocker},
		{"hash empty", int64(5), "", errHeadBlocker},
		{"hash is a number", int64(5), int64(12345), errDecode},
		{"session zero", int64(0), good, errHeadBlocker},
		{"session above smallint", int64(32768), good, errHeadBlocker},
		{"session negative", int64(-3), good, errDecode},
		{"session is text", "57; DROP", good, errDecode},
		{"hash with no session", nil, good, errHeadBlocker},
		{"zero hash with no session", nil, zeroQueryHash, errHeadBlocker},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := decodeBlocker(t, blockerRow("LCK_M_X", c.spid, c.hash))
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			// Fixed errors only: nothing from the row ever leaks into the message.
			for _, leak := range []string{"DROP", "0x1A2B", "SELECT"} {
				if err != nil && strings.Contains(err.Error(), leak) {
					t.Errorf("error %q leaks row content %q", err, leak)
				}
			}
		})
	}
	// All-or-nothing: one bad blocker identity anywhere refuses the whole sample.
	_, err := decodeBlocker(t, blockerRow("LCK_M_X", int64(57), good), blockerRow("LCK_M_S", int64(0), good))
	if !errors.Is(err, errHeadBlocker) {
		t.Errorf("a bad row after a good one: err = %v, want %v", err, errHeadBlocker)
	}
}

// The raw session_id and query_hash columns, and every other identity column, are
// still refused: only the two aliased head columns exist, and the alias set is closed.
func TestRequestsHeadBlockerOnlyTheTwoAliasesAreAccepted(t *testing.T) {
	for _, col := range []string{"session_id", "blocking_session_id", "query_hash", "head_session_id", "head_sql_text", "head_login"} {
		row := blockerRow("LCK_M_X", int64(57), "0x1A2B3C4D5E6F7A8B")
		row[col] = "x"
		if _, err := decodeBlocker(t, row); !errors.Is(err, errUnknownColumn) {
			t.Errorf("column %q: err = %v, want %v", col, err, errUnknownColumn)
		}
	}
}

func TestValidRequests(t *testing.T) {
	good := "0x1A2B3C4D5E6F7A8B"
	var spidMax uint32 = maxSessionID
	cases := []struct {
		name string
		r    Requests
		want bool
	}{
		{"old shape", Requests{WaitType: "WRITELOG"}, true},
		{"running sentinel", Requests{WaitType: WaitTypeRunning}, true},
		{"session and hash", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(57), HeadQueryHash: strp(good)}, true},
		{"session, hash unknown", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(57)}, true},
		{"largest session", Requests{WaitType: "LCK_M_X", HeadSessionID: &spidMax}, true},
		{"lowercase hash", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(1), HeadQueryHash: strp("0xabcdef0123456789")}, true},
		{"bad wait type", Requests{WaitType: "lck m x"}, false},
		{"session zero", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(0)}, false},
		{"session too big", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(maxSessionID + 1)}, false},
		{"hash without session", Requests{WaitType: "LCK_M_X", HeadQueryHash: strp(good)}, false},
		{"zero hash is never stored", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(5), HeadQueryHash: strp("0x0000000000000000")}, false},
		{"short hash", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(5), HeadQueryHash: strp("0x12")}, false},
		{"hash text", Requests{WaitType: "LCK_M_X", HeadSessionID: u32p(5), HeadQueryHash: strp("SELECT * FROM t")}, false},
	}
	for _, c := range cases {
		if got := ValidRequests(c.r); got != c.want {
			t.Errorf("%s: ValidRequests = %v, want %v", c.name, got, c.want)
		}
	}
}

// The row cap is unchanged by the new columns: 257 rows in, 256 kept, truncated.
func TestRequestsHeadBlockerRowCap(t *testing.T) {
	rows := make([]Row, 0, CapRequests+1)
	for i := 0; i < CapRequests+1; i++ {
		rows = append(rows, blockerRow("LCK_M_X", int64(i%32000+1), "0x1A2B3C4D5E6F7A8B"))
	}
	var s requestsSampler
	payload, truncated, err := s.Decode(rows)
	if err != nil || !truncated {
		t.Fatalf("over-cap reply: truncated=%v err=%v, want true/nil", truncated, err)
	}
	requestsPayload(t, payload, CapRequests)
}

// The identity round-trips through the sample file shape and the reader's check
// accepts it, and a pre-BL-815 line decodes to nil/nil with the same reader.
func TestRequestsHeadBlockerFileRoundTrip(t *testing.T) {
	got, err := decodeBlocker(t, blockerRow("LCK_M_X", int64(57), "0x1A2B3C4D5E6F7A8B"), requestsSampleRow("RUNNING", 4, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var back []Requests
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&back); err != nil {
		t.Fatalf("strict decode of the written rows: %v", err)
	}
	for i, r := range back {
		if !ValidRequests(r) {
			t.Errorf("row %d: the reader's check refused what the writer stored: %+v", i, r)
		}
	}
	old := `[{"waitType":"WRITELOG","tasks":2,"maxWaitMs":50,"blocked":1,"headBlockers":1,"maxBlockMs":40}]`
	var oldRows []Requests
	dec = json.NewDecoder(strings.NewReader(old))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&oldRows); err != nil || len(oldRows) != 1 || !ValidRequests(oldRows[0]) ||
		oldRows[0].HeadSessionID != nil || oldRows[0].HeadQueryHash != nil {
		t.Errorf("an old-format row must decode to nil/nil and stay valid: %+v err=%v", oldRows, err)
	}
}
