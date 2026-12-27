package bbmongo

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/sealedfile"
)

// mongoProtector is the test seal: a reversible scramble, so a plain password can never be in the file bytes.
var mongoProtector sealedfile.Protector = xorProtector{}

type xorProtector struct{}

func (xorProtector) Protect(b []byte) ([]byte, error)   { return xor(b), nil }
func (xorProtector) Unprotect(b []byte) ([]byte, error) { return xor(b), nil }

func xor(b []byte) []byte {
	out := make([]byte, len(b))
	for i, c := range b {
		out[i] = c ^ 0x5a
	}
	return out
}

func goodCredential() Credential {
	return Credential{User: "unravis-ro", Password: "s3cr3t-planted-pw", Host: "db.example.test", Port: 27017, AuthDB: "admin", TLS: true, Mech: "SCRAM-SHA-256", AcceptWide: true}
}

func TestCredentialRoundTripNeverPlain(t *testing.T) {
	dir := t.TempDir()
	if _, found, err := LoadCredential(dir, mongoProtector); found || err != nil {
		t.Fatalf("empty store: found=%v err=%v", found, err)
	}
	if HasCredential(dir) || !CredentialMark(dir).ModTime().IsZero() {
		t.Fatal("an empty folder reports a credential")
	}
	want := goodCredential()
	if err := SaveCredential(dir, want, mongoProtector); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, CredentialFile)) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{want.Password, want.User, want.Host} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Error("a secret or address fact is stored in plain text")
		}
	}
	got, found, err := LoadCredential(dir, mongoProtector)
	if err != nil || !found || got != want {
		t.Fatalf("round trip: found=%v err=%v equal=%v", found, err, got == want)
	}
	if !HasCredential(dir) || CredentialMark(dir).ModTime().IsZero() {
		t.Error("HasCredential or CredentialMark")
	}
	if err := RemoveCredential(dir); err != nil || HasCredential(dir) {
		t.Fatalf("remove: %v", err)
	}
	if err := RemoveCredential(dir); err != nil {
		t.Fatalf("removing a missing file must be fine: %v", err)
	}
}

func TestCredentialAuthDBDefaultsToAdmin(t *testing.T) {
	dir := t.TempDir()
	c := goodCredential()
	c.AuthDB = ""
	if err := SaveCredential(dir, c, mongoProtector); err != nil {
		t.Fatal(err)
	}
	got, _, err := LoadCredential(dir, mongoProtector)
	if err != nil || got.AuthDB != "admin" {
		t.Fatalf("authDb=%q err=%v", got.AuthDB, err)
	}
}

// BL-1040: absent pins in version 1 load empty. Saving requires an exact supplied pin.
func TestBL1040CredentialSealsExactPinAndReadsOldFile(t *testing.T) {
	dir := t.TempDir()
	doc := []byte(`{"v":1,"user":"reader","password":"old-secret","host":"db.example.test","port":27017,"authDb":"admin"}`)
	sealed, err := mongoProtector.Protect(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialPath(dir), sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	c, found, err := LoadCredential(dir, mongoProtector)
	if err != nil || !found || c.AcceptedRemote != "" {
		t.Fatal("old credential did not load with an empty pin")
	}
	c.AcceptedRemote = "db.example.test:27017"
	c.AcceptedRemoteIP = "203.0.113.9"
	for _, tc := range []struct {
		host string
		port int
		want string
	}{
		{"db.example.test", 27017, c.AcceptedRemote},
		{"other.example.test", 27017, ""},
		{"db.example.test", 27018, ""},
	} {
		c.Host, c.Port = tc.host, tc.port
		if tc.want == "" {
			if err := SaveCredential(dir, c, mongoProtector); !errors.Is(err, ErrCredential) {
				t.Errorf("saved a mismatched pin: %v", err)
			}
			continue
		}
		if err := SaveCredential(dir, c, mongoProtector); err != nil {
			t.Fatal(err)
		}
		file, err := os.ReadFile(credentialPath(dir))
		if err != nil || bytes.Contains(file, []byte(c.AcceptedRemote)) || bytes.Contains(file, []byte(c.Password)) {
			t.Fatal("the accepted endpoint or password is visible in the sealed file")
		}
		got, found, err := LoadCredential(dir, mongoProtector)
		if err != nil || !found || got.AcceptedRemote != tc.want || got.AcceptedRemoteIP != c.AcceptedRemoteIP {
			t.Errorf("pin = %q, want %q (found=%v, err=%v)", got.AcceptedRemote, tc.want, found, err)
		}
	}
}

func TestCredentialRejectsBadFields(t *testing.T) {
	dir := t.TempDir()
	mut := map[string]func(*Credential){
		"empty user":   func(c *Credential) { c.User = "" },
		"space user":   func(c *Credential) { c.User = "a b" },
		"long user":    func(c *Credential) { c.User = strings.Repeat("u", 129) },
		"empty pw":     func(c *Credential) { c.Password = "" },
		"control pw":   func(c *Credential) { c.Password = "a\nb" },
		"long pw":      func(c *Credential) { c.Password = strings.Repeat("p", 257) },
		"dotted db":    func(c *Credential) { c.AuthDB = "a.b" },
		"dollar db":    func(c *Credential) { c.AuthDB = "$external" },
		"bad mech":     func(c *Credential) { c.Mech = "PLAIN" },
		"port 0":       func(c *Credential) { c.Port = 0 },
		"port 70000":   func(c *Credential) { c.Port = 70000 },
		"empty host":   func(c *Credential) { c.Host = "" },
		"userinfo":     func(c *Credential) { c.Host = "u:p@host" },
		"host with /":  func(c *Credential) { c.Host = "host/x" },
		"host list":    func(c *Credential) { c.Host = "a,b" },
		"host as url":  func(c *Credential) { c.Host = "mongodb://host" },
		"host w/ port": func(c *Credential) { c.Host = "host:1" },
	}
	for name, f := range mut {
		c := goodCredential()
		f(&c)
		if err := SaveCredential(dir, c, mongoProtector); !errors.Is(err, ErrCredential) {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := SaveCredential(dir, goodCredential(), nil); !errors.Is(err, ErrCredential) {
		t.Error("a nil protector was accepted")
	}
	if HasCredential(dir) {
		t.Error("a refused save left a file")
	}
}

func TestValidators(t *testing.T) {
	if !ValidUser(strings.Repeat("u", 128)) || ValidUser("a\u0085b") || ValidUser("a\xffb") || ValidUser("a\x7fb") {
		t.Error("ValidUser")
	}
	if !ValidPassword("pa ss") || ValidPassword("a\x7fb") {
		t.Error("ValidPassword")
	}
	if !ValidAuthDB("admin") || ValidAuthDB("") || ValidAuthDB("a/b") || ValidAuthDB(`a\b`) || ValidAuthDB("a\x00b") || ValidAuthDB("a b") || ValidAuthDB(strings.Repeat("d", 65)) {
		t.Error("ValidAuthDB")
	}
}

func TestCredentialOversizeRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, CredentialFile), bytes.Repeat([]byte("x"), maxCredentialFile+1), 0o600); err != nil {
		t.Fatal(err)
	}
	_, found, err := LoadCredential(dir, mongoProtector)
	if !found || !errors.Is(err, ErrCredential) {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestCredentialGarbageRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, CredentialFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, found, err := LoadCredential(dir, mongoProtector); !found || !errors.Is(err, ErrCredential) {
		t.Fatalf("found=%v err=%v", found, err)
	}
}

func TestCredentialPlantedHostRefusedOnLoad(t *testing.T) {
	dir := t.TempDir()
	raw := `{"v":1,"user":"u","password":"pw","host":"u:p@evil","port":27017,"authDb":"admin"}`
	if err := os.WriteFile(filepath.Join(dir, CredentialFile), xor([]byte(raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadCredential(dir, mongoProtector); !errors.Is(err, ErrCredential) {
		t.Fatalf("err=%v", err)
	}
}

func TestCredentialMissingFolderRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if err := SaveCredential(missing, goodCredential(), mongoProtector); !errors.Is(err, ErrCredential) {
		t.Fatalf("err=%v", err)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("the folder was created")
	}
}

func TestCredentialSymlinkRefused(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Skip("symlinks need a privilege here: " + err.Error())
	}
	if err := SaveCredential(link, goodCredential(), mongoProtector); !errors.Is(err, ErrCredential) {
		t.Errorf("a symlinked folder was accepted: %v", err)
	}
	// a symlinked file inside a real folder
	target := filepath.Join(root, "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(real, CredentialFile)); err != nil {
		t.Skip("symlinks need a privilege here: " + err.Error())
	}
	if _, found, err := LoadCredential(real, mongoProtector); !found || !errors.Is(err, ErrCredential) {
		t.Errorf("a symlinked file was read: found=%v err=%v", found, err)
	}
}

func TestCredentialErrorNeverCarriesSecret(t *testing.T) {
	c := goodCredential()
	c.Password = "planted-pw-\x01"
	err := SaveCredential(t.TempDir(), c, mongoProtector)
	if err == nil {
		t.Fatal("expected a refusal")
	}
	c = goodCredential()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, CredentialFile), xor([]byte(`{"v":1,"user":"`+c.User+`","password":"`+c.Password+`","host":"","port":1}`)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err2 := LoadCredential(dir, mongoProtector)
	if err2 == nil {
		t.Fatal("expected a refusal")
	}
	for _, e := range []error{err, err2, ErrCredential, ErrAddress} {
		for _, s := range []string{c.User, c.Password, c.Host, dir} {
			if strings.Contains(e.Error(), s) {
				t.Errorf("error text carries %d secret bytes", len(s))
			}
		}
		if errors.Unwrap(e) != nil {
			t.Error("the error has a cause")
		}
	}
}
