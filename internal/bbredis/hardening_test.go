package bbredis

import (
	"bytes"
	"errors"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// hostConn is a fake connection: it serves the reply bytes, records every byte written and counts bytes read.
type hostConn struct {
	in     io.Reader
	wrote  bytes.Buffer
	read   int
	closed bool
}

func (h *hostConn) Read(p []byte) (int, error) {
	n, err := h.in.Read(p)
	h.read += n
	return n, err
}
func (h *hostConn) Write(p []byte) (int, error)      { return h.wrote.Write(p) }
func (h *hostConn) Close() error                     { h.closed = true; return nil }
func (h *hostConn) LocalAddr() net.Addr              { return nil }
func (h *hostConn) RemoteAddr() net.Addr             { return nil }
func (h *hostConn) SetDeadline(time.Time) error      { return nil }
func (h *hostConn) SetReadDeadline(time.Time) error  { return nil }
func (h *hostConn) SetWriteDeadline(time.Time) error { return nil }

// endless returns the pattern again and again and never reports EOF.
type endless struct{ pat string }

func (e endless) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		n += copy(p[n:], e.pat)
	}
	return n, nil
}

func hostile(reply string) (*Client, *hostConn) {
	h := &hostConn{in: strings.NewReader(reply)}
	return NewClient(h, time.Second), h
}

// Guards against: a command outside the allow-list reaching the wire, in any spelling.
func TestHardeningDisallowedNeverWritten(t *testing.T) {
	cmds := [][]string{
		{"CONFIG", "SET", "dir", "x"}, {"config", "set", "dir", "x"}, {"FLUSHALL"}, {"flushall"}, {"FlushDb"},
		{"DEBUG", "SLEEP", "1"}, {"dEbUg", "segfault"}, {"SCRIPT", "FLUSH"}, {"EVAL", "return 1", "0"}, {"eval", "x", "0"},
		{"KEYS", "*"}, {"keys", "*"}, {"MONITOR"}, {"Monitor"}, {"SUBSCRIBE", "c"}, {"subscribe", "c"}, {"PSUBSCRIBE", "*"},
		{"SHUTDOWN"}, {"SLAVEOF", "1.1.1.1", "1"}, {"AUTH", "pw"}, {"auth", "u", "pw"}, {"SLOWLOG", "RESET"}, {"slowlog", "reset"},
		{"CLIENT", "KILL", "ID", "1"}, {"client", "kill"}, {"LATENCY", "RESET"}, {"INFO", "all"}, {"INFO", "ALL"}, {"info", "everything"},
		{"PING", "x"}, {"SLOWLOG", "GET", "129"}, {"SLOWLOG", "GET", "0"}, {"SLOWLOG", "GET", "-1"}, {"SLOWLOG", "GET", "1", "2"},
		{"GET", "k"}, {"SET", "k", "v"}, {"DEL", "k"}, {""}, {" PING"}, {"PING "}, {"PING\r\nFLUSHALL\r\n"}, {"INFO", "server\nx"},
		{},
	}
	for _, args := range cmds {
		c, h := hostile("+PONG\r\n")
		if _, err := c.Do(args...); !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%q: err = %v, want ErrNotAllowed", args, err)
		}
		if h.wrote.Len() != 0 {
			t.Errorf("%q: %d bytes were written", args, h.wrote.Len())
		}
	}
}

// Guards against: the allow-list refusing everything (the refusal test passing for the wrong reason).
func TestHardeningAllowedMixedCaseIsSent(t *testing.T) {
	for _, args := range [][]string{{"ping"}, {"PiNg"}, {"info", "SERVER"}, {"Slowlog", "get", "128"}, {"latency", "latest"}, {"client", "list"}} {
		c, h := hostile("+OK\r\n")
		if _, err := c.Do(args...); err != nil {
			t.Errorf("%q: %v", args, err)
		}
		if h.wrote.Len() == 0 {
			t.Errorf("%q: nothing written", args)
		}
	}
}

// Guards against: a bad length header causing a huge allocation, a hang or a wrong accept.
func TestHardeningBadHeaders(t *testing.T) {
	cases := []struct {
		name, reply string
		want        error
	}{
		{"huge bulk", "$99999999999\r\n", ErrTooLarge},
		{"bulk just over cap", "$" + strconv.Itoa(maxBulk+1) + "\r\n", ErrTooLarge},
		{"overflowing bulk", "$99999999999999999999999\r\n", ErrProtocol},
		{"negative bulk", "$-2\r\n", ErrProtocol},
		{"very negative bulk", "$-9999999999\r\n", ErrProtocol},
		{"non numeric bulk", "$abc\r\n", ErrProtocol},
		{"empty bulk length", "$\r\n", ErrProtocol},
		{"float bulk", "$1.5\r\n", ErrProtocol},
		{"huge array", "*1000000\r\n", ErrTooLarge},
		{"negative array", "*-5\r\n", ErrProtocol},
		{"non numeric array", "*x\r\n", ErrProtocol},
		{"bad integer", ":12abc\r\n", ErrProtocol},
		{"integer overflow", ":99999999999999999999\r\n", ErrProtocol},
		{"unknown kind", "?what\r\n", ErrProtocol},
		{"empty line", "\r\n", ErrProtocol},
		{"bulk without terminator", "$3\r\nabcXY", ErrProtocol},
	}
	for _, tc := range cases {
		c, _ := hostile(tc.reply)
		if _, err := c.Do("PING"); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
}

// Guards against: a nested array deeper than any real reply (stack or memory abuse).
func TestHardeningDeepNesting(t *testing.T) {
	c, _ := hostile(strings.Repeat("*1\r\n", 200) + ":1\r\n")
	if _, err := c.Do("PING"); !errors.Is(err, ErrProtocol) {
		t.Fatalf("err = %v, want ErrProtocol", err)
	}
	// An endless nest is cut at the depth limit, not read to the end.
	h := &hostConn{in: endless{"*1\r\n"}}
	c = NewClient(h, time.Second)
	if _, err := c.Do("PING"); !errors.Is(err, ErrProtocol) {
		t.Fatalf("endless nest: err = %v", err)
	}
	if h.read > 1<<20 {
		t.Fatalf("read %d bytes of an endless nest", h.read)
	}
}

// Guards against: a reply that never ends being read without limit.
func TestHardeningEndlessReplies(t *testing.T) {
	for name, tc := range map[string]struct {
		pat  string
		want error
	}{
		"line without end":   {"+aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ErrTooLarge},
		"endless crlf":       {"\r\n", ErrProtocol},
		"endless bulk reply": {"$5\r\nabcde\r\n", nil},
	} {
		h := &hostConn{in: endless{tc.pat}}
		c := NewClient(h, time.Second)
		_, err := c.Do("PING")
		if h.read > maxTotalBytes+(1<<20) {
			t.Errorf("%s: read %d bytes, cap is %d", name, h.read, maxTotalBytes)
		}
		if tc.want != nil && !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tc.want)
		}
	}
}

// Guards against: an array of many tiny items passing the per-item caps and eating memory.
func TestHardeningManyItemsCapped(t *testing.T) {
	h := &hostConn{in: io.MultiReader(strings.NewReader("*10000\r\n"), endless{"*0\r\n"})}
	c := NewClient(h, time.Second)
	_, err := c.Do("PING")
	if err != nil && !errors.Is(err, ErrTooLarge) && !errors.Is(err, ErrProtocol) {
		t.Fatalf("unexpected err %v", err)
	}
	if h.read > maxTotalBytes+(1<<20) {
		t.Fatalf("read %d bytes", h.read)
	}
}

// Guards against: a truncated reply being returned as if whole, or hanging.
func TestHardeningTruncated(t *testing.T) {
	for _, r := range []string{"$10\r\nabc", "$10\r\n", "*3\r\n:1\r\n", "*3\r\n:1\r\n:2\r\n", "$5\r\nabcde", "*1\r\n$4\r\nab", ""} {
		c, _ := hostile(r)
		if _, err := c.Do("PING"); err == nil {
			t.Errorf("%q: no error for a truncated reply", r)
		}
	}
}

// Guards against: a reply cut in the middle of a line being taken as complete (a shortened number is a wrong figure).
func TestHardeningTruncatedLine(t *testing.T) {
	c, _ := hostile(":12")
	if _, err := c.Do("PING"); err == nil {
		t.Fatal("a line without CRLF at end of stream was accepted")
	}
}

// Guards against: server error text (which may echo the password or a path) reaching any output.
func TestHardeningErrorTextNeverSurfaces(t *testing.T) {
	const pw = "s3cretPassw0rd"
	for _, reply := range []string{
		"-ERR invalid password s3cretPassw0rd for C:\\Users\\x\\redis.conf\r\n",
		"-WRONGPASS invalid username-password pair s3cretPassw0rd\r\n",
		"-C:\\secret\\path s3cretPassw0rd\r\n",
		"-" + strings.Repeat("A", 500) + " s3cretPassw0rd\r\n",
		"-ERR\r\n",
		"-\r\n",
		"-ERR\tx s3cretPassw0rd\r\n",
	} {
		c, _ := hostile(reply)
		err := c.Auth(pw)
		if err == nil {
			t.Fatalf("%q: no error", reply)
		}
		msg := err.Error()
		if strings.Contains(msg, pw) || strings.Contains(msg, "redis.conf") || strings.Contains(msg, "secret\\path") {
			t.Errorf("%q: error text leaks: %v", reply, err)
		}
		var re *RedisError
		if errors.As(err, &re) && (len(re.Word) > 32 || strings.ContainsAny(re.Word, " \\:\t")) {
			t.Errorf("%q: word %q not clean", reply, re.Word)
		}
	}
}

// Guards against: the password being sent anywhere but in the AUTH frame, or being sent twice.
func TestHardeningPasswordOnlyInAuthFrame(t *testing.T) {
	c, h := hostile("-ERR nope\r\n")
	_ = c.Auth("pw-123")
	if got := strings.Count(h.wrote.String(), "pw-123"); got != 1 {
		t.Fatalf("password written %d times", got)
	}
	if !strings.HasPrefix(h.wrote.String(), "*2\r\n$4\r\nAUTH\r\n") {
		t.Fatalf("unexpected frame %q", h.wrote.String())
	}
}

// Guards against: duplicate INFO fields, section headers or very long lines confusing the parse.
func TestHardeningInfoDuplicatesAndLongLines(t *testing.T) {
	info := ParseInfo("# Server\r\nredis_version:1.0.0\r\n# Clients\r\n# Server\r\nredis_version:9.9.9\r\nconnected_clients:3\r\nconnected_clients:7\r\n")
	if info["redis_version"] != "9.9.9" || info["connected_clients"] != "7" {
		t.Fatalf("duplicates: %v", info)
	}
	long := strings.Repeat("x", 5<<20)
	info = ParseInfo("a:" + long + "\r\n:novalue\r\nnocolon\r\n\n\n")
	if len(info["a"]) != len(long) || len(info) != 1 {
		t.Fatalf("long line: %d fields", len(info))
	}
	if w := Words(map[string]string{"redis_version": long, "role": "master\x00", "master_link_status": "up down"}); len(w) != 0 {
		t.Fatalf("words let hostile values through: %v", w)
	}
}

// Guards against: an INFO with millions of lines being parsed in full.
func TestHardeningInfoLineCap(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxInfoLines+500; i++ {
		b.WriteString("f" + strconv.Itoa(i) + ":1\r\n")
	}
	if n := len(ParseInfo(b.String())); n != maxInfoLines {
		t.Fatalf("kept %d fields, want %d", n, maxInfoLines)
	}
}

// Guards against: huge or out-of-range numbers breaking the figures.
func TestHardeningHugeNumbers(t *testing.T) {
	n := Numbers(map[string]string{"used_memory": "1e999", "uptime_in_seconds": "99999999999999999999999999", "loading": "abc", "maxmemory": "  42  ", "maxclients": ""})
	if _, ok := n["used_memory"]; ok {
		t.Error("out-of-range number kept")
	}
	if n["uptime_in_seconds"] != 99999999999999999999999999 || n["maxmemory"] != 42 {
		t.Errorf("numbers: %v", n)
	}
	if _, ok := n["loading"]; ok {
		t.Error("text kept as number")
	}
	if _, ok := n["maxclients"]; ok {
		t.Error("empty kept as number")
	}
}

// Guards against: NaN or Inf from the server being stored (a number JSON cannot hold, which breaks the whole sample).
func TestHardeningNaNText(t *testing.T) {
	n := Numbers(map[string]string{"used_memory": "NaN", "maxmemory": "Inf", "used_cpu_sys": "-Infinity", "used_cpu_user": "+Inf", "loading": "1"})
	if len(n) != 1 || n["loading"] != 1 {
		t.Errorf("only the finite figure should stay, got %v", n)
	}
	for k, v := range n {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Errorf("%s = %v", k, v)
		}
	}
}

// Guards against: keyspace sums wrapping to a negative number.
func TestHardeningKeyspaceOverflow(t *testing.T) {
	keys, _ := Keyspace(map[string]string{"db0": "keys=9223372036854775807", "db1": "keys=1"})
	if keys != math.MaxInt64 {
		t.Fatalf("keys = %d, want the sum that did not wrap (%d)", keys, int64(math.MaxInt64))
	}
}

// Guards against: hostile keyspace and command-stat lines being mis-read or growing without limit.
func TestHardeningKeyspaceAndCommandStats(t *testing.T) {
	keys, exp := Keyspace(map[string]string{"dbx": "keys=5", "db": "keys=5", "db1": "keys=abc,expires=2,=,keys", "db2": "keys=99999999999999999999"})
	if keys != 0 || exp != 2 {
		t.Fatalf("keys=%d expires=%d", keys, exp)
	}
	info := map[string]string{}
	for i := 0; i < 500; i++ {
		info["cmdstat_c"+strconv.Itoa(i)] = "calls=1,usec=" + strconv.Itoa(i)
	}
	info["cmdstat_"+strings.Repeat("a", 40)] = "calls=1,usec=999999"
	info["cmdstat_bad name"] = "calls=1,usec=999999"
	info["cmdstat_C:\\path"] = "calls=1,usec=999999"
	info["cmdstat_x"] = "calls=notnum,usec=,=,calls"
	cs := CommandStats(info)
	if len(cs) != MaxCommandStats {
		t.Fatalf("kept %d command stats", len(cs))
	}
	for _, s := range cs {
		if len(s.Name) > 32 || !commandNameRe.MatchString(s.Name) {
			t.Errorf("bad name %q", s.Name)
		}
	}
}

func hSlowEntry(id int64, cmd, arg string) Reply {
	return Reply{Kind: '*', Arr: []Reply{
		{Kind: ':', Int: id}, {Kind: ':', Int: 1}, {Kind: ':', Int: 2},
		{Kind: '*', Arr: []Reply{{Kind: '$', Str: cmd}, {Kind: '$', Str: arg}}},
		{Kind: '$', Str: "10.0.0.5:5555"}, {Kind: '$', Str: "clientname"},
	}}
}

// Guards against: the 64-byte cut splitting a multi-byte character, which would store a broken character.
func TestHardeningSlowArgCutOnRuneBoundary(t *testing.T) {
	arg := "a" + strings.Repeat("é", 40) // byte 64 falls in the middle of a character
	got := SlowEntries(Reply{Kind: '*', Arr: []Reply{hSlowEntry(1, "get", arg)}}, 0, true)
	if len(got) != 1 || len(got[0].Arg) > 64 || !utf8.ValidString(got[0].Arg) || !strings.HasPrefix(got[0].Arg, "aé") {
		t.Fatalf("arg = %+v", got)
	}
}

// Guards against: any parsed string exceeding its documented cap (word 32, command 32, first argument 64).
func TestHardeningParsedStringsCapped(t *testing.T) {
	long := strings.Repeat("Z", 5000)
	words := Words(map[string]string{"redis_version": "7.0.5", "role": long, "rdb_last_bgsave_status": "ok", "aof_last_write_status": strings.Repeat("a", 33), "master_link_status": strings.Repeat("a", 32)})
	for k, v := range words {
		if len(v) > 32 {
			t.Errorf("word %s is %d long", k, len(v))
		}
	}
	if len(words) != 3 {
		t.Errorf("words = %v", words)
	}
	rep := Reply{Kind: '*', Arr: []Reply{
		hSlowEntry(1, "SET", long+"\r\n\x00"), hSlowEntry(2, strings.Repeat("a", 100), long), hSlowEntry(3, "AUTH", "hunter2"),
		hSlowEntry(4, "eval", "return 1"), hSlowEntry(5, "config", "set"), hSlowEntry(6, "GET", "a\r\nb\x1bc"),
	}}
	got := SlowEntries(rep, 0, true)
	if len(got) != 6 {
		t.Fatalf("entries = %d", len(got))
	}
	for _, e := range got {
		if len(e.Cmd) > 32 || len(e.Arg) > 64 || strings.ContainsAny(e.Arg, "\r\n\x00\x1b") {
			t.Errorf("entry %d not clean: cmd %d bytes, arg %q", e.ID, len(e.Cmd), e.Arg)
		}
		switch e.Cmd {
		case "auth", "eval", "config", "other":
			if e.Arg != "" {
				t.Errorf("%s kept an argument %q", e.Cmd, e.Arg)
			}
		}
	}
	if off := SlowEntries(rep, 0, false); off[0].Arg != "" || off[5].Arg != "" {
		t.Error("argument kept with the option off")
	}
	lat := LatencyEntries(Reply{Kind: '*', Arr: []Reply{
		{Kind: '*', Arr: []Reply{{Kind: '$', Str: long}, {Kind: ':'}, {Kind: ':'}, {Kind: ':'}}},
		{Kind: '*', Arr: []Reply{{Kind: '$', Str: "command"}, {Kind: ':'}, {Kind: ':'}, {Kind: ':'}}},
	}})
	if len(lat) != 1 || lat[0].Event != "command" {
		t.Errorf("latency = %v", lat)
	}
}

// Guards against: a malformed SLOWLOG / LATENCY shape (short entries, wrong kinds, nil) causing a panic.
func TestHardeningMalformedShapesDoNotPanic(t *testing.T) {
	bad := Reply{Kind: '*', Arr: []Reply{
		{}, {Kind: '*'}, {Kind: '*', Arr: []Reply{{}, {}, {}}},
		{Kind: '*', Arr: []Reply{{Kind: ':', Int: 9}, {}, {}, {Kind: '$'}}},
		{Kind: '*', Arr: []Reply{{Kind: ':', Int: 9}, {}, {}, {Kind: '*'}}},
		{Kind: '*', Arr: []Reply{{Kind: ':', Int: 9}, {}, {}, {Kind: '*', Arr: []Reply{{Kind: '*'}}}}},
		{Kind: '*', Arr: []Reply{{}, {}, {}, {}}},
	}}
	_ = SlowEntries(bad, 0, true)
	_ = SlowEntries(Reply{Nil: true}, 0, true)
	_ = LatencyEntries(bad)
	_ = CountClients(strings.Repeat("flags=\x00 idle=99999999999999999999 idle=\n", 100))
}

// Guards against: a hostile CLIENT LIST running unbounded or being mis-counted.
func TestHardeningCountClients(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxClientLines+1000; i++ {
		b.WriteString("id=1 addr=10.1.1.1:1 flags=N idle=0\n")
	}
	if c := CountClients(b.String()); c.Total != maxClientLines {
		t.Fatalf("total = %d, want %d", c.Total, maxClientLines)
	}
	c := CountClients("id=1 flags=bS idle=-5\nid=2 flags= idle=abc\nid=3 idle=300\n")
	if c.Total != 3 || c.Blocked != 1 || c.Replicas != 1 || c.IdleMore != 1 || c.Idle10s != 0 {
		t.Fatalf("counts = %+v", c)
	}
}

// Guards against: a negative count making the keyspace sum depend on map order.
func TestHardeningKeyspaceIgnoresNegativeCounts(t *testing.T) {
	for i := 0; i < 20; i++ {
		keys, exp := Keyspace(map[string]string{"db0": "keys=9223372036854775807,expires=-5", "db1": "keys=1", "db2": "keys=-1"})
		if keys != math.MaxInt64 || exp != 0 {
			t.Fatalf("keys = %d, expires = %d, want the cap and 0", keys, exp)
		}
	}
}

// Guards against: the line reader breaking on a line longer than its buffer, or on a line cut right after the CR.
func TestHardeningLongLineAndSplitCRLF(t *testing.T) {
	long := strings.Repeat("a", 10000) // longer than bufio's 4096-byte buffer, shorter than maxLineLen
	c, _ := hostile("+" + long + "\r\n")
	r, err := c.Do("PING")
	if err != nil || r.Str != long {
		t.Fatalf("long line: err = %v, len = %d, want %d", err, len(r.Str), len(long))
	}
	c, _ = hostile("+PONG\r")
	if _, err := c.Do("PING"); err == nil {
		t.Fatal("a line cut after the CR was accepted as a whole reply")
	}
}

// Guards against: a line over maxLineLen leaving the connection open with the rest of the line unread, so the next
// command on the same client would read that tail as its answer (WO02-F03). Every other ErrTooLarge closes it.
func TestHardeningOverlongLineClosesConnection(t *testing.T) {
	c, h := hostile("+" + strings.Repeat("a", maxLineLen+100) + "\r\n+PONG\r\n")
	if _, err := c.Do("PING"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	if !h.closed {
		t.Fatal("the connection was left open after an over-long line")
	}
}
