package redisconn

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"api-audit-explorer/internal/sealedfile"
)

type xorProtector struct{}

func (xorProtector) Protect(v []byte) ([]byte, error) {
	out := append([]byte("sealed:"), v...)
	for i := len("sealed:"); i < len(out); i++ {
		out[i] ^= 0x5a
	}
	return out, nil
}
func (xorProtector) Unprotect(v []byte) ([]byte, error) {
	if !bytes.HasPrefix(v, []byte("sealed:")) {
		return nil, sealedfile.ErrBadData
	}
	out := append([]byte(nil), v[len("sealed:"):]...)
	for i := range out {
		out[i] ^= 0x5a
	}
	return out, nil
}

const secret = "hunter2-redis-secret"

func service(t *testing.T) (*Service, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cfg", "redisconnections.dat")
	s, err := New(path, xorProtector{})
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

func cache() Input {
	return Input{Label: "Session cache", Host: "redis01.example.test", Port: 6380, Username: "auditor", Password: secret, RememberPassword: true}
}

// BBRS-1: a saved Redis entry round-trips in its own store, never in the SQL or Mongo ones.
func TestBBRS1SaveListResolveDeleteRoundTrip(t *testing.T) {
	s, path := service(t)
	if got, err := s.List(); err != nil || len(got) != 0 {
		t.Fatalf("empty list = %+v %v", got, err)
	}
	rec, err := s.Save(cache())
	if err != nil || rec.ID == "" || !rec.HasPassword || rec.Host != "redis01.example.test" || rec.Port != 6380 || rec.Username != "auditor" || rec.SavedAt.IsZero() {
		t.Fatalf("save = %+v %v", rec, err)
	}
	list, err := s.List()
	if err != nil || len(list) != 1 || list[0] != rec {
		t.Fatalf("list = %+v %v", list, err)
	}
	// The password is stored (so a check can use it) but the list never carries it, and the file holds only sealed bytes.
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "password") {
		t.Fatalf("the list carries the password: %s", raw)
	}
	in, err := s.Resolve(rec.ID)
	if err != nil || in.Password != secret || in.Host != rec.Host || in.Port != 6380 || in.Username != "auditor" {
		t.Fatalf("resolve = %+v %v", in, err)
	}
	disk, _ := os.ReadFile(path) //nolint:gosec // G304: path comes from t.TempDir()
	if bytes.Contains(disk, []byte(secret)) || bytes.Contains(disk, []byte("redis01")) {
		t.Fatal("the file holds readable details")
	}
	if err := s.Delete(rec.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(); len(got) != 0 {
		t.Fatalf("after delete = %+v", got)
	}
	if err := s.Delete(rec.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete = %v", err)
	}
	if _, err := s.Resolve(rec.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("resolve after delete = %v", err)
	}
}

// A Redis server may have no password (and no user): a save without one is accepted, and it is not claimed to be remembered.
// BBRS-2: the Redis password is optional in the saved store.
func TestBBRS2PasswordIsOptional(t *testing.T) {
	s, _ := service(t)
	rec, err := s.Save(Input{Host: "redis-open.example.test"})
	if err != nil || rec.HasPassword || rec.Port != DefaultPort || rec.Username != "" || rec.Label != "redis-open.example.test:6379" {
		t.Fatalf("no password: %+v %v", rec, err)
	}
	in, err := s.Resolve(rec.ID)
	if err != nil || in.Password != "" {
		t.Fatalf("resolve: %+v %v", in, err)
	}
	// A password typed but not asked to be remembered is dropped.
	rec, err = s.Save(Input{Host: "redis-typed.example.test", Password: secret})
	if err != nil || rec.HasPassword {
		t.Fatalf("typed, not remembered: %+v %v", rec, err)
	}
	if in, _ = s.Resolve(rec.ID); in.Password != "" {
		t.Fatal("a password that was not to be remembered was stored")
	}
	// "Remember" ticked with nothing typed stores nothing.
	rec, err = s.Save(Input{Host: "redis-blank.example.test", RememberPassword: true})
	if err != nil || rec.HasPassword {
		t.Fatalf("remember with no password: %+v %v", rec, err)
	}
}

func TestSameServerReplacesAndKeepsThePasswordWhenLeftBlank(t *testing.T) {
	s, _ := service(t)
	first, err := s.Save(cache())
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Save(Input{Host: "redis99.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	edit := cache()
	edit.Label, edit.Password = "Renamed", ""
	again, err := s.Save(edit)
	if err != nil || again.ID != first.ID || again.Label != "Renamed" || !again.HasPassword {
		t.Fatalf("edit = %+v %v", again, err)
	}
	list, _ := s.List()
	if len(list) != 2 || list[0].ID != first.ID || list[1].ID != other.ID {
		t.Fatalf("list = %+v", list)
	}
	if in, _ := s.Resolve(first.ID); in.Password != secret {
		t.Fatal("the saved password was lost on an edit")
	}
	// The host is compared without regard to case; another user on the same server is another entry.
	edit.Host = "REDIS01.example.test"
	if again, err = s.Save(edit); err != nil || again.ID != first.ID {
		t.Fatalf("case-insensitive host: %+v %v", again, err)
	}
	edit.Username = "someone-else"
	if again, err = s.Save(edit); err != nil || again.ID == first.ID {
		t.Fatalf("other user: %+v %v", again, err)
	}
}

func TestRefusesAWrongShape(t *testing.T) {
	s, _ := service(t)
	bad := []Input{
		{},
		{Host: "   "},
		{Host: "redis://host"},
		{Host: "host with space"},
		{Host: "user@host"},
		{Host: "host", Port: 70000},
		{Host: "host", Port: -1},
		{Host: "host", Username: "has space"},
		{Host: "host", Username: strings.Repeat("u", 65)},
		{Host: "host", Password: "line\nbreak"},
		{Host: "host", Password: strings.Repeat("p", 257)},
		{Host: "host", Label: strings.Repeat("l", 201)},
		{Host: strings.Repeat("h", 256)},
	}
	for i, in := range bad {
		if _, err := s.Save(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("case %d (%+v) = %v, want ErrInvalid", i, in, err)
		}
	}
	if got, _ := s.List(); len(got) != 0 {
		t.Fatalf("a refused save was kept: %+v", got)
	}
	// A bracketed IPv6 host is read as the address.
	if rec, err := s.Save(Input{Host: "[::1]"}); err != nil || rec.Host != "::1" || rec.Label != "[::1]:6379" {
		t.Fatalf("ipv6: %+v %v", rec, err)
	}
}

func TestTwentyIsFullAndNothingIsRemoved(t *testing.T) {
	s, _ := service(t)
	for i := 0; i < MaxRecords; i++ {
		if _, err := s.Save(Input{Host: "redis" + strconv.Itoa(i) + ".example.test"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Save(Input{Host: "extra.example.test"}); !errors.Is(err, ErrFull) {
		t.Fatalf("21st = %v", err)
	}
	// Editing one that is already there still works when the list is full.
	if _, err := s.Save(Input{Host: "redis3.example.test", Label: "edited"}); err != nil {
		t.Fatalf("edit when full = %v", err)
	}
	if got, _ := s.List(); len(got) != MaxRecords {
		t.Fatalf("count = %d", len(got))
	}
}

func TestDamagedFileIsReportedAndLeftAlone(t *testing.T) {
	s, path := service(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not sealed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("list = %v", err)
	}
	if _, err := s.Save(Input{Host: "redis01.example.test"}); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("save = %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "not sealed" { //nolint:gosec // G304: path comes from t.TempDir()
		t.Fatal("the damaged file was changed")
	}
	// A record whose "has a password" flag disagrees with the stored password is damage, not data.
	plain, _ := json.Marshal(vault{Version: 1, Records: []stored{{Recent: Recent{ID: "a", Host: "h", Port: 6379, HasPassword: true}}}})
	sealed, _ := xorProtector{}.Protect(plain)
	if err := os.WriteFile(path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.List(); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("flag mismatch = %v", err)
	}
}

func TestNormalizeFollowsTheSameRules(t *testing.T) {
	rec, err := Normalize(Input{Host: " Redis01 ", Password: secret, RememberPassword: true})
	if err != nil || rec.Host != "Redis01" || rec.Port != DefaultPort || !rec.HasPassword {
		t.Fatalf("normalize = %+v %v", rec, err)
	}
	if _, err := Normalize(Input{Host: "x", Port: 0, Username: "a b"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad user = %v", err)
	}
	if !Same(Recent{Host: "A", Port: 1}, Recent{Host: "a", Port: 1}) || Same(Recent{Host: "a", Port: 1}, Recent{Host: "a", Port: 2}) {
		t.Fatal("Same")
	}
}

func TestNewNeedsAPathAndAProtector(t *testing.T) {
	if _, err := New("", xorProtector{}); !errors.Is(err, ErrUnavailable) {
		t.Fatal("no path")
	}
	if _, err := New("x", nil); !errors.Is(err, ErrUnavailable) {
		t.Fatal("no protector")
	}
}
