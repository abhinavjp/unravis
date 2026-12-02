package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/bbredis"
)

const (
	markUser = "mkuser-ZX91"
	markPass = "mkpass-QW73" //nolint:gosec // test value, not a real credential
)

func credJSON(user, pw string) string {
	b, _ := json.Marshal(map[string]string{"user": user, "password": pw})
	return string(b)
}

func keeperDoc(v int, kind, user, pw string) []byte {
	b, _ := json.Marshal(map[string]any{"v": v, "kind": kind, "user": user, "password": pw})
	return b
}

type checkCall struct {
	n          int
	user, pass string
	err        error
}

func (c *checkCall) fn(_ int, user, pw string) error {
	c.n++
	c.user, c.pass = user, pw
	return c.err
}

const secretHandoverFlags = "--secret-handover"

func TestSetRedisPasswordUserPlainStdinUnchanged(t *testing.T) {
	r, path, dir := redisRig(t, "plain-pw\n")
	cc := &checkCall{}
	r.d.redisCheck = cc.fn
	if c, out, errs := r.do("set-redis-password", "--config", path, "--json"); c != 0 || !strings.Contains(out, `"saved":true`) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if cc.user != "" || cc.pass != "plain-pw" {
		t.Errorf("check got a user or a wrong password")
	}
	user, pw, found, err := bbredis.LoadCredential(dir, testSealer{})
	if err != nil || !found || user != "" || pw != "plain-pw" {
		t.Fatalf("load: %v %v", found, err)
	}
}

func TestSetRedisCredentialStdinSavesUserAndPassword(t *testing.T) {
	r, path, dir := redisRig(t, credJSON("alice", "s3cret pass"))
	cc := &checkCall{}
	r.d.redisCheck = cc.fn
	c, out, errs := r.do("set-redis-password", "--config", path, "--credential-stdin", "--json")
	if c != 0 || !strings.Contains(out, `"saved":true`) {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if cc.user != "alice" || cc.pass != "s3cret pass" {
		t.Error("check did not get the user and password")
	}
	user, pw, found, err := bbredis.LoadCredential(dir, testSealer{})
	if err != nil || !found || user != "alice" || pw != "s3cret pass" {
		t.Fatalf("load: %v %v", found, err)
	}
}

func TestSetRedisCredentialRejectsBadUser(t *testing.T) {
	for name, user := range map[string]string{"space": "a b", "newline": "a\nb", "65 bytes": strings.Repeat("u", 65)} {
		r, path, dir := redisRig(t, credJSON(user, "pw"))
		cc := &checkCall{}
		r.d.redisCheck = cc.fn
		c, out, _ := r.do("set-redis-password", "--config", path, "--credential-stdin", "--json")
		if c != exitFail || !strings.Contains(out, reasonRedisUserInvalid) {
			t.Errorf("%s: %d %s", name, c, out)
		}
		if cc.n != 0 || bbredis.HasPassword(dir) {
			t.Errorf("%s: the check ran or something was saved", name)
		}
	}
}

func TestSetRedisSecretHandoverReadsFromKeeper(t *testing.T) {
	r, path, dir := redisRig(t, "")
	cc := &checkCall{}
	r.d.redisCheck = cc.fn
	h := &handoverCall{answer: keeperDoc(1, "redis", "bob", "bobs-pw")}
	r.d.secretHandover = h.fetch
	c, out, errs := r.do("set-redis-password", "--config", path, secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
	if c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if h.n != 1 || h.id != testHandoverID || h.pipe != testHandoverPipe {
		t.Errorf("fetch calls=%d", h.n)
	}
	if cc.user != "bob" || cc.pass != "bobs-pw" {
		t.Error("check did not get the fetched user and password")
	}
	if user, pw, found, err := bbredis.LoadCredential(dir, testSealer{}); err != nil || !found || user != "bob" || pw != "bobs-pw" {
		t.Fatalf("load: %v %v", found, err)
	}
}

func TestSetRedisSecretHandoverOnlyOneSource(t *testing.T) {
	cases := map[string][]string{
		"credential-stdin plus handover": {"--credential-stdin", secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe},
		"handover without pipe":          {secretHandoverFlags, testHandoverID},
		"pipe without handover":          {"--keeper-pipe", testHandoverPipe},
		"bad id":                         {secretHandoverFlags, "short", "--keeper-pipe", testHandoverPipe},
		"bad pipe":                       {secretHandoverFlags, testHandoverID, "--keeper-pipe", `\\other\pipe\x`},
	}
	for name, flags := range cases {
		r, path, dir := redisRig(t, credJSON("alice", "pw"))
		cc := &checkCall{}
		r.d.redisCheck = cc.fn
		h := &handoverCall{answer: keeperDoc(1, "redis", "bob", "pw")}
		r.d.secretHandover = h.fetch
		c, out, _ := r.do(append([]string{"set-redis-password", "--config", path, "--json"}, flags...)...)
		if c != exitFail || !strings.Contains(out, reasonRedisInvalid) {
			t.Errorf("%s: %d %s", name, c, out)
		}
		if h.n != 0 || cc.n != 0 || bbredis.HasPassword(dir) {
			t.Errorf("%s: the keeper was asked, the check ran or something was saved", name)
		}
	}
}

func TestSetRedisSecretHandoverBadDocRefused(t *testing.T) {
	cases := map[string][]byte{
		"wrong v":        keeperDoc(2, "redis", "bob", "pw"),
		"wrong kind":     keeperDoc(1, "sql", "bob", "pw"),
		"bad user":       keeperDoc(1, "redis", "b b", "pw"),
		"empty password": keeperDoc(1, "redis", "bob", ""),
		"not JSON":       []byte("this is not json"),
	}
	for name, doc := range cases {
		r, path, dir := redisRig(t, "")
		cc := &checkCall{}
		r.d.redisCheck = cc.fn
		r.d.secretHandover = (&handoverCall{answer: doc}).fetch
		c, out, _ := r.do("set-redis-password", "--config", path, secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
		if c != exitFail || !strings.Contains(out, reasonRedisInvalid) {
			t.Errorf("%s: %d %s", name, c, out)
		}
		if cc.n != 0 || bbredis.HasPassword(dir) {
			t.Errorf("%s: the check ran or something was saved", name)
		}
	}
}

func TestSetRedisSecretHandoverFailureIsFixedReason(t *testing.T) {
	r, path, dir := redisRig(t, "")
	cc := &checkCall{}
	r.d.redisCheck = cc.fn
	r.d.secretHandover = (&handoverCall{answerFail: errors.New("failed for " + markUser + " " + markPass)}).fetch
	c, out, errs := r.do("set-redis-password", "--config", path, secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe, "--json")
	if c != exitFail || !strings.Contains(out, reasonLoginHandover) || !strings.Contains(out, redisReasonSentences[reasonLoginHandover]) {
		t.Fatalf("%d %s", c, out)
	}
	if strings.Contains(out+errs, markUser) || strings.Contains(out+errs, markPass) {
		t.Error("the answer carries the secret")
	}
	if cc.n != 0 || bbredis.HasPassword(dir) {
		t.Error("the check ran or something was saved")
	}
}

func TestSetRedisNeverEchoesTheSecret(t *testing.T) {
	handover := []string{secretHandoverFlags, testHandoverID, "--keeper-pipe", testHandoverPipe}
	credFlag := []string{"--credential-stdin"}
	type tc struct {
		stdin    string
		flags    []string
		doc      []byte
		fetchErr error
		check    error
	}
	cases := map[string]tc{
		"plain ok":            {stdin: markPass + "\n"},
		"plain refused":       {stdin: markPass + "\n", check: errRedisRefused},
		"plain bad":           {stdin: markPass + "\nx\n"},
		"cred ok":             {stdin: credJSON(markUser, markPass), flags: credFlag},
		"cred refused":        {stdin: credJSON(markUser, markPass), flags: credFlag, check: errRedisRefused},
		"cred bad user":       {stdin: credJSON(markUser+" x", markPass), flags: credFlag},
		"cred no acl":         {stdin: credJSON(markUser, markPass), flags: credFlag, check: errRedisNoACL},
		"cred cannot read":    {stdin: credJSON(markUser, markPass), flags: credFlag, check: errRedisCannotRead},
		"cred not json":       {stdin: markUser + markPass, flags: credFlag},
		"cred with handover":  {stdin: credJSON(markUser, markPass), flags: append(append([]string(nil), credFlag...), handover...)},
		"handover ok":         {flags: handover, doc: keeperDoc(1, "redis", markUser, markPass)},
		"handover refused":    {flags: handover, doc: keeperDoc(1, "redis", markUser, markPass), check: errRedisRefused},
		"handover bad kind":   {flags: handover, doc: keeperDoc(1, "sql", markUser, markPass)},
		"handover bad user":   {flags: handover, doc: keeperDoc(1, "redis", markUser+" x", markPass)},
		"handover fetch fail": {flags: handover, fetchErr: errors.New(markUser + markPass)},
	}
	for name, c := range cases {
		for _, asJSON := range []bool{true, false} {
			r, path, _ := redisRig(t, c.stdin)
			r.d.redisCheck = (&checkCall{err: c.check}).fn
			r.d.secretHandover = (&handoverCall{answer: c.doc, answerFail: c.fetchErr}).fetch
			args := append([]string{"set-redis-password", "--config", path}, c.flags...)
			if asJSON {
				args = append(args, "--json")
			}
			_, out, errs := r.do(args...)
			if strings.Contains(out, markUser) || strings.Contains(out, markPass) || strings.Contains(errs, markUser) || strings.Contains(errs, markPass) {
				t.Errorf("%s (json=%v): the secret was printed", name, asJSON)
			}
		}
	}
}

// scriptRedis is a listener that answers every command with what reply returns for its words, and records the commands.
func scriptRedis(t *testing.T, reply func(words []string) string) (port int, sent func() [][]string) {
	t.Helper()
	oldCheck := bbredis.ListenerCheck
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { return nil }
	t.Cleanup(func() { bbredis.ListenerCheck = oldCheck })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	var mu sync.Mutex
	var seen [][]string
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil || !strings.HasPrefix(line, "*") {
						return
					}
					n, _ := strconv.Atoi(strings.TrimSpace(line[1:]))
					words := make([]string, 0, n)
					for i := 0; i < n; i++ {
						l, _ := r.ReadString('\n')
						sz, _ := strconv.Atoi(strings.TrimSpace(l[1:]))
						buf := make([]byte, sz+2)
						if _, err := io.ReadFull(r, buf); err != nil {
							return
						}
						words = append(words, string(buf[:sz]))
					}
					words[0] = strings.ToUpper(words[0])
					mu.Lock()
					seen = append(seen, words)
					mu.Unlock()
					_, _ = io.WriteString(c, reply(words))
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, func() [][]string {
		mu.Lock()
		defer mu.Unlock()
		return append([][]string(nil), seen...)
	}
}

// aclRedis asks for auth; authReply is the answer to AUTH ("+OK" lets it through); infoReply is the answer to INFO.
func aclRedis(t *testing.T, authReply, infoReply string) (int, func() [][]string) {
	var mu sync.Mutex
	authed := false
	return scriptRedis(t, func(w []string) string {
		mu.Lock()
		defer mu.Unlock()
		switch w[0] {
		case "AUTH":
			authed = authReply == "+OK\r\n"
			return authReply
		case "PING":
			if !authed {
				return "-NOAUTH Authentication required.\r\n"
			}
			return "+PONG\r\n"
		case "INFO":
			return infoReply
		}
		return "+OK\r\n"
	})
}

func bulk(s string) string { return "$" + strconv.Itoa(len(s)) + "\r\n" + s + "\r\n" }

func TestRedisCheckUserUsesTwoArgumentAuth(t *testing.T) {
	port, sent := aclRedis(t, "+OK\r\n", bulk("# Server\r\nredis_version:7.2.4\r\n"))
	if err := redisCheck(port, "alice", "pw"); err != nil {
		t.Fatal(err)
	}
	var auth []string
	infos := 0
	for _, w := range sent() {
		if w[0] == "AUTH" {
			auth = w
		}
		if w[0] == "INFO" {
			infos++
		}
	}
	if len(auth) != 3 || auth[1] != "alice" || auth[2] != "pw" || infos != 1 {
		t.Fatalf("auth words=%d infos=%d", len(auth), infos)
	}
	// No user: the one-argument form, as before.
	port, sent = aclRedis(t, "+OK\r\n", bulk("redis_version:7.2.4\r\n"))
	if err := redisCheck(port, "", "pw"); err != nil {
		t.Fatal(err)
	}
	for _, w := range sent() {
		if w[0] == "AUTH" && len(w) != 2 {
			t.Fatalf("default user sent %d words", len(w))
		}
	}
}

func TestRedisCheckOldRedisIsNoACL(t *testing.T) {
	port, _ := aclRedis(t, "-ERR wrong number of arguments for 'auth' command\r\n", bulk("redis_version:5.0.14\r\n"))
	if err := redisCheck(port, "alice", "pw"); !errors.Is(err, errRedisNoACL) {
		t.Fatalf("two-argument AUTH refused with ERR: %v", err)
	}
	// A Redis that took the AUTH but reports version 5 is also without users.
	port, _ = aclRedis(t, "+OK\r\n", bulk("redis_version:5.0.14\r\n"))
	if err := redisCheck(port, "alice", "pw"); !errors.Is(err, errRedisNoACL) {
		t.Fatalf("version 5 with a user: %v", err)
	}
	// Without a user an old Redis is fine, and an unreadable version is not a failure.
	port, _ = aclRedis(t, "+OK\r\n", bulk("redis_version:5.0.14\r\n"))
	if err := redisCheck(port, "", "pw"); err != nil {
		t.Fatalf("old Redis, no user: %v", err)
	}
	port, _ = aclRedis(t, "+OK\r\n", bulk("no version here\r\n"))
	if err := redisCheck(port, "alice", "pw"); err != nil {
		t.Fatalf("unreadable version: %v", err)
	}
	// WRONGPASS is still a refusal.
	port, _ = aclRedis(t, "-WRONGPASS invalid username-password pair\r\n", "")
	if err := redisCheck(port, "alice", "pw"); !errors.Is(err, errRedisRefused) {
		t.Fatalf("wrong password: %v", err)
	}
}

func TestRedisCheckNeedsInfoPermission(t *testing.T) {
	port, _ := aclRedis(t, "+OK\r\n", "-NOPERM this user has no permissions to run the 'info' command\r\n")
	if err := redisCheck(port, "alice", "pw"); !errors.Is(err, errRedisCannotRead) {
		t.Fatalf("INFO NOPERM: %v", err)
	}
}

func TestRedisCheckNoAuthWithUserSendsNothing(t *testing.T) {
	port, sent := scriptRedis(t, func([]string) string { return "+PONG\r\n" })
	if err := redisCheck(port, "alice", "pw"); !errors.Is(err, errRedisNoPassword) {
		t.Fatalf("%v", err)
	}
	for _, w := range sent() {
		if w[0] != "PING" {
			t.Fatalf("sent %s to a Redis that asked for nothing", w[0])
		}
	}
}

func TestRedisMajorVersion(t *testing.T) {
	for in, want := range map[string]int{"redis_version:7.2.4\r\n": 7, "x\r\nredis_version:10.0.1": 10, "redis_version:5": 5} {
		if got, ok := redisMajorVersion(in); !ok || got != want {
			t.Errorf("%q: %d %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "redis_version:\r\n", "redis_version:x"} {
		if _, ok := redisMajorVersion(in); ok {
			t.Errorf("%q read", in)
		}
	}
}
