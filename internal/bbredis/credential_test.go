package bbredis

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestAuthUserSendsTwoArgsAndNeverEchoes(t *testing.T) {
	const user, pw = "unravis-ro", "s3cr3t-pass"
	s := newFakeServer(t, func(a []string) string {
		if len(a) == 3 && a[1] == user && a[2] == pw {
			return "+OK\r\n"
		}
		return "-WRONGPASS invalid username-password pair " + a[1] + "\r\n"
	})
	c := dial(t, s)
	err := c.AuthUser(user, "bad-"+pw)
	if !IsNoAuth(err) {
		t.Fatalf("want a refused login, got %v", err)
	}
	if strings.Contains(err.Error(), user) || strings.Contains(err.Error(), pw) {
		t.Errorf("the error carries a secret: %v", err)
	}
	if got := <-s.got; len(got) != 3 || got[0] != "AUTH" || got[1] != user || got[2] != "bad-"+pw {
		t.Fatalf("server saw %d arguments", len(got))
	}
	if err := c.AuthUser(user, pw); err != nil {
		t.Fatalf("good login: %v", err)
	}
	if got := <-s.got; len(got) != 3 {
		t.Fatalf("server saw %d arguments", len(got))
	}
}

func TestAuthPasswordOnlyFormUnchanged(t *testing.T) {
	s := newFakeServer(t, func([]string) string { return "+OK\r\n" })
	c := dial(t, s)
	if err := c.Auth("pw"); err != nil {
		t.Fatal(err)
	}
	if got := <-s.got; len(got) != 2 || got[0] != "AUTH" || got[1] != "pw" {
		t.Fatalf("server saw %d arguments", len(got))
	}
}

func TestCredentialV1FileStillLoads(t *testing.T) {
	dir := t.TempDir()
	raw, err := json.Marshal(map[string]any{"v": 1, "password": "hunter2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(passwordPath(dir), xor(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	user, pw, found, err := LoadCredential(dir, xorProtector{})
	if err != nil || !found || user != "" || pw != "hunter2" {
		t.Fatalf("found=%v err=%v userEmpty=%v", found, err, user == "")
	}
	if !HasCredential(dir) {
		t.Error("HasCredential false")
	}
}

func TestCredentialRejectsBadUser(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"a b", "a\nb", "a\tb", "a\x7fb", strings.Repeat("u", 65)} {
		if err := SaveCredential(dir, bad, "pw", xorProtector{}); !errors.Is(err, ErrPassword) {
			t.Errorf("user of %d bytes was accepted", len(bad))
		}
	}
	if ValidUser("") {
		t.Error("an empty name is not a valid user (the default user is stored as no user)")
	}
	if ValidUser("a\u0085b") || ValidUser("a\xffb") {
		t.Error("a C1 control character or invalid UTF-8 must be refused (the keeper refuses them too)")
	}
	if !ValidUser(strings.Repeat("u", 64)) {
		t.Error("64 bytes must be valid")
	}
	if HasCredential(dir) {
		t.Error("a refused credential wrote a file")
	}
}

func TestCredentialRoundTripNeverPlain(t *testing.T) {
	dir := t.TempDir()
	const user, pw = "unravis-ro", "hunter2-pass"
	if err := SaveCredential(dir, user, pw, xorProtector{}); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(passwordPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(disk), user) || strings.Contains(string(disk), pw) {
		t.Error("the file holds a secret in plain text")
	}
	u, p, found, err := LoadCredential(dir, xorProtector{})
	if err != nil || !found || u != user || p != pw {
		t.Fatalf("round trip failed: found=%v err=%v", found, err)
	}
	if lp, _, err := LoadPassword(dir, xorProtector{}); err != nil || lp != pw {
		t.Fatalf("LoadPassword wrapper: %v", err)
	}
}
