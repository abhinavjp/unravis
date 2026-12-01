package bbmongo

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// The Mongo wire (message header, length, framing) is read by the official driver, not by this package, so the
// "message length" attacks are tested here as hostile BSON bytes handed to the parsers and to Client.send, which is
// the first code of this package that sees a reply. The command allow-list is the closed Cmd enum: there is no command
// name string to spell in another case, so the cases tested are out-of-range values and the documents each Cmd builds.

func le32(n int) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(int32(n))) //nolint:gosec // wrap is the point: hostile lengths
	return b
}

// rawDoc frames body as a BSON document with a correct length and terminator.
func rawDoc(body ...byte) bson.Raw {
	out := append(le32(len(body)+5), body...)
	return append(out, 0)
}

func mustMarshal(t *testing.T, v any) bson.Raw {
	t.Helper()
	raw, err := bson.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// parseAll runs every parser on raw; it fails the test on a panic and returns what the status parse produced.
func parseAll(t *testing.T, name string, raw bson.Raw) (Status, Cache, Repl, []Op, Profile) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s: parser panicked: %v", name, r)
		}
	}()
	st, ca, _ := ParseStatus(raw, nil, 1)
	return st, ca, ParseRepl(raw), ParseOps(raw), ParseProfile(raw)
}

func nestedDoc(depth int) bson.Raw {
	inner := []byte{5, 0, 0, 0, 0}
	for i := 0; i < depth; i++ {
		body := append([]byte{0x03, 'a', 0}, inner...)
		inner = append(append(le32(len(body)+5), body...), 0)
	}
	return inner
}

// Guards against: a reply with a bad length, no terminator or a truncated body crashing a parser or producing figures.
func TestHardeningBrokenFraming(t *testing.T) {
	good := mustMarshal(t, bson.D{{Key: "uptime", Value: 5}, {Key: "ok", Value: 1}})
	cases := map[string]bson.Raw{
		"nil":                   nil,
		"three bytes":           {1, 2, 3},
		"length below header":   {2, 0, 0, 0, 0},
		"length zero":           {0, 0, 0, 0, 0},
		"negative length":       {0xff, 0xff, 0xff, 0xff, 0},
		"length over buffer":    append(le32(1<<30), good[4:]...),
		"max int32 length":      append(le32(math.MaxInt32), good[4:]...),
		"no terminator":         append(append(bson.Raw{}, good[:len(good)-1]...), 0x7f),
		"truncated mid element": good[:len(good)-4],
		"only header":           good[:4],
		"random bytes":          {0x10, 0, 0, 0, 0x01, 'u', 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 0},
	}
	for name, raw := range cases {
		if raw.Validate() == nil && name != "nil" {
			t.Errorf("%s: test input is unexpectedly valid BSON", name)
		}
		st, ca, rp, ops, pr := parseAll(t, name, raw)
		if st.NoAccess || ca.NoAccess || rp.NoAccess || pr.NoAccess || len(ops) != 0 || len(rp.Members) != 0 {
			t.Errorf("%s: broken reply produced output: %+v %+v %+v %v", name, st, ca, rp, ops)
		}
	}
}

// Guards against: a string with no NUL terminator or a wrong length running a parser past its buffer.
func TestHardeningUnterminatedString(t *testing.T) {
	// element x: string, declared length 4 (3 characters and a NUL) but the fourth byte is 'd'
	bad := rawDoc(0x02, 'x', 0, 4, 0, 0, 0, 'a', 'b', 'c', 'd')
	// element x: declared length far beyond the buffer
	long := rawDoc(0x02, 'x', 0, 0xff, 0xff, 0xff, 0x7f, 'a', 'b', 0)
	// element x: declared length 0 (a string must hold at least the NUL)
	zero := rawDoc(0x02, 'x', 0, 0, 0, 0, 0)
	for name, raw := range map[string]bson.Raw{"no terminator": bad, "huge length": long, "zero length": zero} {
		parseAll(t, name, raw)
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: str panicked: %v", name, r)
				}
			}()
			if s := str(raw, "x"); !utf8.ValidString(s) || len(s) > 4 {
				t.Errorf("%s: str = %q", name, s)
			}
		}()
	}
}

// Guards against: a deeply nested document exhausting the stack or time in a lookup.
func TestHardeningDeepNestedDocument(t *testing.T) {
	deep := nestedDoc(2000)
	wrap := func(key string) bson.Raw {
		body := append(append([]byte{0x03}, []byte(key+"\x00")...), deep...)
		return rawDoc(body...)
	}
	for _, key := range []string{"connections", "opcounters", "members", "inprog", "cursor", "wiredTiger", "mem", "electionMetrics"} {
		st, _, rp, ops, _ := parseAll(t, key, wrap(key))
		if st.ConnCurrent != nil || len(rp.Members) != 0 || len(ops) != 0 {
			t.Errorf("%s: nested junk produced output", key)
		}
	}
}

// Guards against: an array that declares a million elements in a tiny buffer being allocated or walked.
func TestHardeningDeclaredHugeArray(t *testing.T) {
	// "inprog" is an array whose own length header says 100 MB, but only 12 bytes follow
	body := []byte{0x04, 'i', 'n', 'p', 'r', 'o', 'g', 0}
	body = append(body, le32(100<<20)...)
	body = append(body, 0x03, '0', 0, 5, 0, 0, 0, 0)
	raw := rawDoc(body...)
	if ops := ParseOps(raw); len(ops) != 0 {
		t.Fatalf("ops = %v", ops)
	}
	// the same for members and the profile batch
	for _, k := range []string{"members", "cursor"} {
		parseAll(t, k, rawDoc(append([]byte{0x04}, append([]byte(k+"\x00"), append(le32(1<<30), 0, 0)...)...)...))
	}
	// a real array with many entries is capped, and fast
	ops := make(bson.A, 5000)
	for i := range ops {
		ops[i] = bson.D{{Key: "opid", Value: i}, {Key: "secs_running", Value: i % 90}, {Key: "op", Value: "query"}}
	}
	got := ParseOps(mustMarshal(t, bson.D{{Key: "inprog", Value: ops}}))
	if len(got) != MaxOps || got[0].Secs < got[len(got)-1].Secs {
		t.Fatalf("ops kept %d, first %d last %d", len(got), got[0].Secs, got[len(got)-1].Secs)
	}
	members := make(bson.A, 5000)
	for i := range members {
		members[i] = bson.D{{Key: "name", Value: "h" + strconv.Itoa(i)}, {Key: "state", Value: 2}}
	}
	if rp := ParseRepl(mustMarshal(t, bson.D{{Key: "ok", Value: 1}, {Key: "members", Value: members}})); len(rp.Members) != MaxMembers {
		t.Fatalf("members kept %d", len(rp.Members))
	}
}

// Guards against: "ok" arriving as a string (or another type) being read as success or as a denial.
func TestHardeningOkAsString(t *testing.T) {
	for _, ok := range []any{"0", "1", "ok", true, nil, bson.A{0}, bson.D{{Key: "x", Value: 0}}} {
		raw := mustMarshal(t, bson.D{{Key: "ok", Value: ok}, {Key: "code", Value: "13"}, {Key: "uptime", Value: "77"}, {Key: "myState", Value: "1"}})
		st, ca, rp, _, pr := parseAll(t, "ok", raw)
		if st.NoAccess || ca.NoAccess || rp.NoAccess || pr.NoAccess {
			t.Errorf("ok=%v: read as a denial", ok)
		}
		if st.UptimeSec != nil || rp.MyState != nil {
			t.Errorf("ok=%v: a string was read as a number", ok)
		}
	}
	// a string "Unauthorized" with ok 0 is still the one accepted denial
	if _, _, rp, _, _ := parseAll(t, "denied", mustMarshal(t, bson.D{{Key: "ok", Value: 0}, {Key: "codeName", Value: "Unauthorized"}})); !rp.NoAccess {
		t.Error("real denial not recognised")
	}
}

// Guards against: duplicate keys making the answer depend on something other than a fixed, first-wins rule.
func TestHardeningDuplicateKeys(t *testing.T) {
	raw := mustMarshal(t, bson.D{
		{Key: "ok", Value: 1}, {Key: "ok", Value: 0}, {Key: "code", Value: 13},
		{Key: "uptime", Value: 10}, {Key: "uptime", Value: 99999},
		{Key: "connections", Value: bson.D{{Key: "current", Value: 1}, {Key: "current", Value: 2}}},
	})
	st, _, _, _, _ := parseAll(t, "dup", raw)
	if st.NoAccess || st.UptimeSec == nil || *st.UptimeSec != 10 || st.ConnCurrent == nil || *st.ConnCurrent != 1 {
		t.Fatalf("duplicates not first-wins: %+v", st)
	}
	// the same member repeated gives at most MaxMembers rows
	m := bson.D{{Key: "name", Value: "a"}, {Key: "name", Value: "b"}}
	members := make(bson.A, 40)
	for i := range members {
		members[i] = m
	}
	rp := ParseRepl(mustMarshal(t, bson.D{{Key: "members", Value: members}}))
	if len(rp.Members) != MaxMembers || rp.Members[0].Name != "a" {
		t.Fatalf("members: %d %q", len(rp.Members), rp.Members[0].Name)
	}
}

// Guards against: NaN or Inf from the server being kept as a figure (JSON cannot hold it, so one bad reply would make
// the whole sample fail to store).
func TestHardeningNaNAndInfFigures(t *testing.T) {
	raw := mustMarshal(t, bson.D{{Key: "uptime", Value: math.NaN()}, {Key: "mem", Value: bson.D{{Key: "resident", Value: math.Inf(1)}}}})
	st, _, _, _, _ := parseAll(t, "nan", raw)
	if _, err := json.Marshal(st); err != nil {
		t.Fatalf("status cannot be stored: %v", err)
	}
	if st.UptimeSec != nil {
		t.Errorf("uptime = %v, want absent", *st.UptimeSec)
	}
}

// Guards against: huge integers and out-of-range states producing negative or wrapped figures.
func TestHardeningHugeNumbers(t *testing.T) {
	raw := mustMarshal(t, bson.D{
		{Key: "uptime", Value: int64(math.MaxInt64)},
		{Key: "connections", Value: bson.D{{Key: "current", Value: int64(math.MinInt64)}}},
		{Key: "opcounters", Value: bson.D{{Key: "query", Value: int64(math.MaxInt64)}}},
	})
	st, _, cur := ParseStatus(raw, nil, 1)
	if st.UptimeSec == nil || *st.UptimeSec <= 0 {
		t.Fatalf("uptime = %v", st.UptimeSec)
	}
	prev := cur
	// a counter that goes backwards, or a zero or negative time gap, gives no rate at all
	for _, dt := range []float64{0, -5} {
		if s, _, _ := ParseStatus(raw, &prev, dt); s.QueryPerSec != nil {
			t.Errorf("rate over dt=%v: %v", dt, *s.QueryPerSec)
		}
	}
	rp := ParseRepl(mustMarshal(t, bson.D{{Key: "members", Value: bson.A{
		bson.D{{Key: "state", Value: int64(math.MaxInt64)}}, bson.D{{Key: "state", Value: -3}}, bson.D{{Key: "state", Value: 11}},
	}}}))
	for _, m := range rp.Members {
		if m.State == nil || *m.State != stateUnknown {
			t.Errorf("state %v not mapped to unknown", m.State)
		}
	}
	ops := ParseOps(mustMarshal(t, bson.D{{Key: "inprog", Value: bson.A{bson.D{{Key: "opid", Value: math.Inf(1)}, {Key: "secs_running", Value: math.NaN()}}}}}))
	if len(ops) != 1 {
		t.Fatalf("ops = %v", ops)
	}
}

// Guards against: any stored string being longer than its documented cap, invalid UTF-8, or outside its fixed word list.
func TestHardeningStringCaps(t *testing.T) {
	huge := strings.Repeat("é", 1<<19) // 1 MB of two-byte characters: a cut at an odd byte would split one
	bad := "ab\xff\xfe" + strings.Repeat("x", 300) + "\xc3"
	rp := ParseRepl(mustMarshal(t, bson.D{{Key: "members", Value: bson.A{
		bson.D{{Key: "name", Value: huge}}, bson.D{{Key: "name", Value: bad}}, bson.D{{Key: "name", Value: strings.Repeat("a", maxNameLen+1)}},
	}}}))
	if len(rp.Members) != 3 {
		t.Fatalf("members = %d", len(rp.Members))
	}
	for _, m := range rp.Members {
		if len(m.Name) > maxNameLen || !utf8.ValidString(m.Name) {
			t.Errorf("member name %d bytes, valid=%v", len(m.Name), utf8.ValidString(m.Name))
		}
	}
	docs := bson.A{
		bson.D{{Key: "op", Value: huge}, {Key: "ns", Value: huge}, {Key: "planSummary", Value: huge}},
		bson.D{{Key: "op", Value: "INSERT"}, {Key: "ns", Value: bad}, {Key: "planSummary", Value: "IXSCAN { secret: 1 }"}},
		bson.D{{Key: "op", Value: "query"}, {Key: "ns", Value: "db.coll"}, {Key: "planSummary", Value: "COLLSCAN"}, {Key: "command", Value: bson.D{{Key: "find", Value: "pw-in-filter"}}}, {Key: "client", Value: "10.1.2.3:99"}},
	}
	ops := ParseOps(mustMarshal(t, bson.D{{Key: "inprog", Value: docs}}))
	if len(ops) != 3 {
		t.Fatalf("ops = %d", len(ops))
	}
	for _, o := range ops {
		if len(o.NS) > MaxNSBytes || !utf8.ValidString(o.NS) {
			t.Errorf("ns %d bytes valid=%v", len(o.NS), utf8.ValidString(o.NS))
		}
		if o.Op != "other" && !opWords[o.Op] {
			t.Errorf("op %q", o.Op)
		}
		if o.Plan != "" && o.Plan != "other" && !planWords[o.Plan] {
			t.Errorf("plan %q", o.Plan)
		}
	}
	out, _ := json.Marshal(ops)
	for _, leak := range []string{"pw-in-filter", "10.1.2.3", "secret"} {
		if strings.Contains(string(out), leak) {
			t.Errorf("ops output leaks %q", leak)
		}
	}
}

// Guards against: a Cmd value outside the closed set, or the profile command through Run, reaching the exec seam.
func TestHardeningCmdOutsideEnumRefused(t *testing.T) {
	for _, c := range []Cmd{0, -1, 10, 99, 255, math.MaxInt32, math.MinInt32, CmdProfileCount} {
		cl, sent := fakeClient(nil, nil)
		if _, err := cl.Run(context.Background(), c); !errors.Is(err, ErrNotAllowed) || len(*sent) != 0 {
			t.Errorf("Cmd(%d): err = %v, sent = %d", c, err, len(*sent))
		}
	}
}

func stagesOf(t *testing.T, d bson.D) []string {
	t.Helper()
	var out []string
	for _, e := range d {
		if e.Key != "pipeline" {
			continue
		}
		for _, st := range e.Value.(bson.A) {
			out = append(out, st.(bson.D)[0].Key)
		}
	}
	return out
}

// Guards against: a command or pipeline stage that writes or runs code being added to a built document (insert, update,
// delete, drop, eval, find with $where, aggregate with $out or $merge, createUser).
func TestHardeningBuiltDocumentsAreReadOnly(t *testing.T) {
	readCmds := map[string]bool{"ping": true, "hello": true, "buildInfo": true, "connectionStatus": true, "listDatabases": true, "serverStatus": true, "replSetGetStatus": true, "aggregate": true}
	readStages := map[string]bool{"$currentOp": true, "$match": true, "$project": true, "$limit": true, "$group": true}
	forbidden := []string{"$out", "$merge", "$where", "$function", "$accumulator", "insert", "update", "delete", "drop", "eval", "createUser", "$set", "$unset", "findAndModify", "mapReduce"}
	check := func(name string, db string, d bson.D) {
		if len(d) == 0 || !readCmds[d[0].Key] {
			t.Errorf("%s: command %v is not a read command", name, d)
			return
		}
		for _, s := range stagesOf(t, d) {
			if !readStages[s] {
				t.Errorf("%s: stage %s is not on the list", name, s)
			}
		}
		if d[0].Key == "aggregate" && db == "" {
			t.Errorf("%s: no database", name)
		}
		j, _ := bson.MarshalExtJSON(d, true, false)
		for _, f := range forbidden {
			if strings.Contains(string(j), `"`+f+`"`) {
				t.Errorf("%s: document holds %s", name, f)
			}
		}
	}
	for c := Cmd(1); c <= CmdListDatabases; c++ {
		if c == CmdProfileCount {
			continue
		}
		db, d, ok := c.build()
		if !ok {
			t.Fatalf("Cmd(%d) does not build", c)
		}
		check("cmd "+strconv.Itoa(int(c)), db, d)
	}
	check("profileCount", "x", profileCount(time.Now()))
}

// Guards against: a hostile database name (path, operator, NUL, very long) reaching the wire through ProfileCount.
func TestHardeningProfileCountArguments(t *testing.T) {
	for _, db := range []string{"", "a.b", "$cmd", "a/b", "a\\b", "a b", "a\x00b", strings.Repeat("a", 5000), "..", "admin; drop", "{$where:1}", "a\nb"} {
		cl, sent := fakeClient(nil, nil)
		if _, err := cl.ProfileCount(context.Background(), db, time.Now()); err != nil && !errors.Is(err, ErrBadArgument) {
			t.Errorf("%q: err = %v", db, err)
		}
		if len(*sent) != 0 && !ValidAuthDB(db) {
			t.Errorf("%q: reached the wire", db)
		}
	}
	cl, sent := fakeClient(nil, nil)
	if _, err := cl.ProfileCount(context.Background(), "app", time.Time{}); !errors.Is(err, ErrBadArgument) || len(*sent) != 0 {
		t.Fatalf("zero time: err = %v sent = %d", err, len(*sent))
	}
}

// Guards against: driver or server error text (which can name the user, the host or the password) reaching any output.
func TestHardeningErrorsAreFixedSentences(t *testing.T) {
	secret := "hunter2-" + plantedPass
	errs := []error{
		errors.New("connection to " + secret + " at C:\\data\\mongod.cfg refused"),
		mongo.CommandError{Code: codeUnauthorized, Message: secret, Name: "Unauthorized"},
		mongo.CommandError{Code: codeAuthFailed, Message: secret},
		mongo.CommandError{Code: 1, Message: secret},
		context.DeadlineExceeded,
	}
	for _, e := range errs {
		cl, _ := fakeClient(nil, e)
		_, err := cl.Run(context.Background(), CmdPing)
		if err == nil {
			t.Fatalf("%v: no error", e)
		}
		for _, bad := range []string{secret, "mongod.cfg", plantedPass} {
			if strings.Contains(err.Error(), bad) {
				t.Errorf("error text leaks %q: %v", bad, err)
			}
		}
		if !strings.HasPrefix(err.Error(), "bbmongo:") {
			t.Errorf("not a fixed sentence: %v", err)
		}
	}
}

// Guards against: the reply ceiling being off by one or skipped when the exec seam also returns an error value.
func TestHardeningReplyCeilingBoundary(t *testing.T) {
	raw := mustMarshal(t, bson.D{{Key: "ok", Value: 1}})
	cl, _ := fakeClient(raw, nil)
	cl.ceiling = len(raw)
	if _, err := cl.Run(context.Background(), CmdPing); err != nil {
		t.Fatalf("exactly at the ceiling: %v", err)
	}
	cl.ceiling = len(raw) - 1
	if _, err := cl.Run(context.Background(), CmdPing); !errors.Is(err, ErrReplyTooLarge) {
		t.Fatalf("one over the ceiling: %v", err)
	}
}
