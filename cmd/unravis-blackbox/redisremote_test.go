package main

import (
	"context"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbredis"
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
