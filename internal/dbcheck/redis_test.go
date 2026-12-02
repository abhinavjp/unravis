package dbcheck

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRedis is a listener that speaks just enough RESP to be checked. It records every command it receives, and the
// test fails if any is not PING, INFO, HELLO or AUTH: that is the "never writes" proof at the wire.
type fakeRedis struct {
	t      *testing.T
	ln     net.Listener
	mu     sync.Mutex
	cmds   [][]string
	answer func(cmd []string) string // raw reply; "" closes the connection
}

func newFakeRedis(t *testing.T, answer func(cmd []string) string) *fakeRedis {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRedis{t: t, ln: ln, answer: answer}
	t.Cleanup(func() { _ = ln.Close() })
	go f.serve()
	return f
}

func (f *fakeRedis) serve() {
	for {
		conn, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeRedis) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	for {
		cmd, err := readCommand(r)
		if err != nil {
			return
		}
		f.mu.Lock()
		f.cmds = append(f.cmds, cmd)
		f.mu.Unlock()
		reply := f.answer(cmd)
		if reply == "" {
			return
		}
		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

func readCommand(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("not an array: %q", line)
	}
	n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		head, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		size, _ := strconv.Atoi(strings.TrimSpace(head[1:]))
		buf := make([]byte, size+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		out = append(out, string(buf[:size]))
	}
	return out, nil
}

func (f *fakeRedis) target() RedisTarget {
	host, port, _ := net.SplitHostPort(f.ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return RedisTarget{Host: host, Port: p}
}

func (f *fakeRedis) commands() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.cmds...)
}

func plainDial(ctx context.Context, address string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", address)
}

const infoServer = "# Server\r\nredis_version:7.2.4\r\nredis_mode:standalone\r\nos:Linux 5.15\r\n"

func bulk(s string) string { return fmt.Sprintf("$%d\r\n%s\r\n", len(s), s) }

// healthy answers PING and INFO, and AUTH with the one password "right".
func healthy(password string) func([]string) string {
	return func(cmd []string) string {
		switch strings.ToUpper(cmd[0]) {
		case "AUTH":
			if password == "" {
				return "-ERR AUTH <password> called without any password configured for the default user.\r\n"
			}
			if cmd[len(cmd)-1] != password {
				return "-WRONGPASS invalid username-password pair or user is disabled.\r\n"
			}
			return "+OK\r\n"
		case "PING":
			return "+PONG\r\n"
		case "INFO":
			return bulk(infoServer)
		}
		return "-ERR unknown command\r\n"
	}
}

func assertOnlyReadCommands(t *testing.T, cmds [][]string) {
	t.Helper()
	for _, c := range cmds {
		switch strings.ToUpper(c[0]) {
		case "PING", "INFO", "HELLO", "AUTH":
		default:
			t.Fatalf("a command that is not PING, INFO, HELLO or AUTH reached the server: %q", c[0])
		}
		if strings.ToUpper(c[0]) == "INFO" && (len(c) != 2 || strings.ToLower(c[1]) != "server") {
			t.Fatalf("INFO asked for more than the server section: %q", c)
		}
	}
}

func TestRedisReasonCodes(t *testing.T) {
	cases := []struct {
		name   string
		answer func([]string) string
		target func(RedisTarget) RedisTarget
		dial   Dialer
		want   string
	}{
		{name: "works without a password", answer: healthy(""), want: ReasonOK},
		{name: "works with the right password", answer: healthy("right"), target: func(t RedisTarget) RedisTarget { t.Password = "right"; return t }, want: ReasonOK},
		{name: "works when a password is given but the server has none", answer: healthy(""), target: func(t RedisTarget) RedisTarget { t.Password = "extra"; return t }, want: ReasonOK},
		{name: "server wants a password and none was given", answer: func(cmd []string) string { return "-NOAUTH Authentication required.\r\n" }, want: ReasonLoginRefused},
		{name: "wrong password", answer: healthy("right"), target: func(t RedisTarget) RedisTarget { t.Password = "wrong"; return t }, want: ReasonLoginRefused},
		{name: "user may not run INFO", answer: func(cmd []string) string {
			if strings.EqualFold(cmd[0], "INFO") {
				return "-NOPERM this user has no permissions to run the 'info' command\r\n"
			}
			return "+PONG\r\n"
		}, want: ReasonPermissionMissing},
		{name: "not redis: other protocol", answer: func(cmd []string) string { return "HTTP/1.1 400 Bad Request\r\n\r\n" }, want: ReasonNotRedis},
		{name: "not redis: line closed on the greeting", answer: func(cmd []string) string { return "" }, want: ReasonNotRedis},
		{name: "not set up: no host", target: func(t RedisTarget) RedisTarget { t.Host = " "; return t }, want: ReasonNotSetUp},
		{name: "not set up: no port", target: func(t RedisTarget) RedisTarget { t.Port = 0; return t }, want: ReasonNotSetUp},
		{name: "host not found", dial: func(context.Context, string) (net.Conn, error) {
			return nil, &net.DNSError{Err: "no such host", Name: "x", IsNotFound: true}
		}, want: ReasonHostNotFound},
		{name: "cannot reach", dial: func(context.Context, string) (net.Conn, error) {
			return nil, errors.New("dial tcp 10.0.0.5:6379: connectex: No connection could be made because the target machine actively refused it.")
		}, want: ReasonCannotReach},
		{name: "blocked address", dial: func(context.Context, string) (net.Conn, error) { return nil, ErrBlocked }, want: ReasonBlockedAddress},
		{name: "dial times out", dial: func(context.Context, string) (net.Conn, error) { return nil, context.DeadlineExceeded }, want: ReasonTimeout},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			answer := c.answer
			if answer == nil {
				answer = healthy("")
			}
			f := newFakeRedis(t, answer)
			target := f.target()
			if c.target != nil {
				target = c.target(target)
			}
			dial := c.dial
			if dial == nil {
				dial = plainDial
			}
			res := CheckRedis(context.Background(), target, dial)
			if res.ReasonCode != c.want {
				t.Fatalf("reason = %q, want %q (%+v)", res.ReasonCode, c.want, res)
			}
			if res.OK != (c.want == ReasonOK) || res.Kind != KindRedis || res.Plain == "" || res.NextStep.Label == "" || res.NextStep.Action == "" {
				t.Fatalf("incomplete answer: %+v", res)
			}
			if c.want == ReasonOK && res.Version != "7.2.4" {
				t.Fatalf("version = %q", res.Version)
			}
			assertOnlyReadCommands(t, f.commands())
		})
	}
}

func TestRedisTimesOutWhenTheServerNeverAnswers(t *testing.T) {
	old := budget
	budget = 300 * time.Millisecond
	t.Cleanup(func() { budget = old })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = c.Close() })
		}
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	p, _ := strconv.Atoi(port)
	started := time.Now()
	res := CheckRedis(context.Background(), RedisTarget{Host: host, Port: p}, plainDial)
	if res.ReasonCode != ReasonTimeout {
		t.Fatalf("reason = %q, want timeout (%+v)", res.ReasonCode, res)
	}
	if time.Since(started) > 3*time.Second {
		t.Fatalf("the check ran %v, past its budget", time.Since(started))
	}
}

// TestRedisNeverWritesAndNeverShowsThePassword runs every server behaviour with a password and checks two things at
// the wire and in the answer: only PING, INFO (server) and AUTH were sent, and the password is in no answer.
func TestRedisNeverWritesAndNeverShowsThePassword(t *testing.T) {
	const secret = "S3cret-pw-9f2" //nolint:gosec // planted secret for the leak test
	answers := map[string]func([]string) string{
		"healthy": healthy(secret),
		"wrong":   healthy("other"),
		"noauth":  func([]string) string { return "-NOAUTH x\r\n" },
		"noperm":  func([]string) string { return "-NOPERM x\r\n" },
		"junk":    func([]string) string { return "garbage\r\n" },
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			f := newFakeRedis(t, answer)
			target := f.target()
			target.Password = secret
			target.Username = "reader"
			res := CheckRedis(context.Background(), target, plainDial)
			raw, _ := json.Marshal(res)
			for _, leak := range []string{secret, "reader", "127.0.0.1", "os:Linux", "standalone"} {
				if strings.Contains(string(raw), leak) {
					t.Fatalf("answer leaks %q: %s", leak, raw)
				}
			}
			assertOnlyReadCommands(t, f.commands())
			if len(f.commands()) == 0 {
				t.Fatal("the fake saw no command")
			}
		})
	}
}

// TestRedisWriteCommandsAreRefusedBeforeTheyAreSent shows the guard itself: a write command through the same client is
// refused in code, so the fake would never see it.
func TestRedisWriteCommandsAreRefusedBeforeTheyAreSent(t *testing.T) {
	f := newFakeRedis(t, healthy(""))
	conn, err := plainDial(context.Background(), f.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	for _, cmd := range [][]string{{"SET", "k", "v"}, {"DEL", "k"}, {"FLUSHALL"}, {"CONFIG", "SET", "save", ""}, {"INFO", "all"}} {
		if err := tryClient(conn, cmd...); err == nil {
			t.Fatalf("%v was allowed", cmd)
		}
	}
	if n := len(f.commands()); n != 0 {
		t.Fatalf("the fake saw %d commands, want 0", n)
	}
}

func TestCleanVersion(t *testing.T) {
	for in, want := range map[string]string{"7.2.4": "7.2.4", "7.0.0-rc1": "7.0.0-rc1", "": "", "7.2.4\r\nos:x": "", "a b": "", strings.Repeat("1", 30): ""} {
		if got := cleanVersion(in); got != want {
			t.Fatalf("cleanVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
