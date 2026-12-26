package main

import (
	"context"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

// BL-1196: set-redis-password for a Redis on another server.
func remoteRig(t *testing.T, input string) (*rig, string, string, *[]bbredis.Endpoint) {
	t.Helper()
	r, path, dir := redisRig(t, input)
	var seen []bbredis.Endpoint
	r.d.redisEndpoint = func(h string) (bool, string, error) {
		if h == "localhost" {
			return true, "", nil
		}
		return false, "10.1.2.3", nil
	}
	r.d.redisCheckRemote = func(e bbredis.Endpoint, _, _ string) error { seen = append(seen, e); return nil }
	return r, path, dir, &seen
}

func TestSetRedisPasswordForAnotherServer(t *testing.T) {
	const pw = "remote-secret-1"
	r, path, dir, seen := remoteRig(t, pw+"\n")
	base := []string{"set-redis-password", "--config", path, "--redis-address", "Cache.example:6380"}
	for _, args := range [][]string{
		base,
		append(base[:len(base):len(base)], "--accept-remote"),
		append(base[:len(base):len(base)], "--redis-tls", "off"),
	} {
		if code, out, errs := r.do(args...); code != exitFail {
			t.Fatalf("%v was taken: %d %s %s", args, code, out, errs)
		}
	}
	if len(*seen) != 0 || bbredis.HasPassword(dir) {
		t.Fatal("a refused command tested or saved something")
	}
	code, out, errs := r.do(append(base[:len(base):len(base)], "--accept-remote", "--redis-tls", "off")...)
	if code != exitOK {
		t.Fatal(code, out, errs)
	}
	if !strings.Contains(errs, "NOT encrypted") || strings.Contains(out+errs, pw) {
		t.Fatal(out, errs)
	}
	s, _, err := bbredis.LoadSaved(dir, testSealer{})
	if err != nil || s.Remote == nil || s.Remote.Address() != "cache.example:6380" || s.Remote.IP != "10.1.2.3" || s.Password != pw {
		t.Fatal(err, s.Remote)
	}
	// The local reader never hands out a password sealed for another server.
	if _, _, _, err := bbredis.LoadCredential(dir, testSealer{}); err == nil {
		t.Fatal("LoadCredential gave a remote password")
	}
	// Encryption is part of the sealed server: it cannot be changed without the password.
	if code, _, _ := r.do("set-redis-tls", "--config", path, "--redis-tls", "off"); code != exitFail {
		t.Fatal("set-redis-tls changed a remote server")
	}
	// No password, no user: only for another server.
	r.d.stdin = strings.NewReader("")
	code, out, errs = r.do("set-redis-password", "--config", path, "-a", "other:6379", "--accept-remote", "--no-password", "--redis-tls", "system")
	if code != exitOK {
		t.Fatal(code, out, errs)
	}
	s, _, err = bbredis.LoadSaved(dir, testSealer{})
	if err != nil || s.Password != "" || s.Remote.TLS.ServerName != "other" || s.Remote.IP != "" {
		t.Fatal(err, s.Remote)
	}
	if code, _, _ := r.do("set-redis-password", "--config", path, "--no-password"); code != exitFail {
		t.Fatal("--no-password without a server was taken")
	}
}

// A password handed over for one place is refused for any other, whatever the command line says.
func TestHandedOverRedisPasswordIsBoundToItsAddress(t *testing.T) {
	doc := []byte(`{"v":1,"kind":"redis","user":"","password":"x","address":"a.example:6379"}`)
	if got := handoverAddress(doc); got != "a.example:6379" {
		t.Fatal(got)
	}
	for _, want := range []string{"", "b.example:6379", "a.example:6379"} {
		d := deps{appHandover: func(context.Context, string, string, string) ([]byte, error) { return append([]byte(nil), doc...), nil }}
		_, pw, reason := d.redisSecretFromApp(redisSource{Address: want, AppPipe: "p", Nonce: "n"})
		if ok := want == "a.example:6379"; ok != (reason == "" && pw == "x") {
			t.Fatalf("want %q: reason %q", want, reason)
		}
	}
}

// BL-1205: while the recorder reads a Redis on another server, a password given with no address is not tested against
// (sent to) the Redis on this machine and does not replace the saved server. Naming this machine is the choice to go back.
func TestSetRedisPasswordWithoutAddressKeepsTheRemoteServer(t *testing.T) {
	const pw = "typed-for-the-other-server" //nolint:gosec // G101: a made-up password in a test
	r, path, dir, _ := remoteRig(t, pw+"\n")
	if code, out, errs := r.do("set-redis-password", "--config", path, "-a", "cache.example:6380", "--accept-remote", "--redis-tls", "off"); code != exitOK {
		t.Fatal(code, out, errs)
	}
	sent := 0
	r.d.redisCheck = func(int, string, string) error { sent++; return nil }
	stdin := strings.NewReader(pw + "\n")
	r.d.stdin = stdin
	code, out, errs := r.do("set-redis-password", "--config", path, "--json")
	if code != exitFail || !strings.Contains(out, `"redis-saved-remote"`) || strings.Contains(out+errs, pw) {
		t.Errorf("%d %s %s", code, out, errs)
	}
	if sent != 0 || stdin.Len() != len(pw)+1 {
		t.Errorf("the password was read or sent to this machine's Redis (%d times)", sent)
	}
	s, _, err := bbredis.LoadSaved(dir, testSealer{})
	if err != nil || s.Remote == nil || s.Remote.Address() != "cache.example:6380" {
		t.Fatalf("the saved server was replaced: %v %+v", err, s.Remote)
	}
	r.d.stdin = strings.NewReader(pw + "\n")
	if code, out, errs = r.do("set-redis-password", "--config", path, "-a", "localhost:6379"); code != exitOK || sent != 1 {
		t.Fatalf("this machine named on purpose: %d %s %s", code, out, errs)
	}
	if s, _, err = bbredis.LoadSaved(dir, testSealer{}); err != nil || s.Remote != nil {
		t.Fatal(err, s.Remote)
	}
}

func TestRedisSavedRemoteWordsAreIdentical(t *testing.T) {
	app, ok := blackbox.RedisReasonWords("redis-saved-remote")
	if !ok || app != redisReasonSentences["redis-saved-remote"] {
		t.Errorf("helper %q, app %q", redisReasonSentences["redis-saved-remote"], app)
	}
}
