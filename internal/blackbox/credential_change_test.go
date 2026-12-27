package blackbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
)

// sameTick runs save and gives the file the time it had before, as two saves within one tick of the file clock do.
func sameTick(t *testing.T, path string, save func() error) {
	t.Helper()
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
}

func TestRedisPasswordSavedWithinOneClockTickIsTriedAtOnce(t *testing.T) {
	f := newRedisFake(t)
	f.password = "s3cr3t"
	cfg := redisTestConfig(t, "")
	dir := RedisDataDir(cfg.Folder)
	if err := bbredis.SavePassword(dir, "wrong!", xorSealer{}); err != nil {
		t.Fatal(err)
	}
	g, _ := newRedisGroup(GroupDeps{Config: cfg})
	defer func() { _ = g.(*redisGroup).Close() }()
	if s := collectN(t, g, 1)[0]; s.State != RedisPasswordRefused {
		t.Fatalf("wrong password: %s", s.State)
	}
	sameTick(t, filepath.Join(dir, bbredis.PasswordFile), func() error { return bbredis.SavePassword(dir, "s3cr3t", xorSealer{}) })
	if s := collectN(t, g, 1)[0]; s.State != RedisOK {
		t.Fatalf("the new password was not noticed: %s", s.State)
	}
}

// The right password is saved while the sign-in with the old one is still going on.
func TestRedisPasswordSavedDuringTheRefusedSignInIsTriedAtOnce(t *testing.T) {
	f := newRedisFake(t)
	f.password = "s3cr3t"
	cfg := redisTestConfig(t, "")
	dir := RedisDataDir(cfg.Folder)
	if err := bbredis.SavePassword(dir, "wrong", xorSealer{}); err != nil {
		t.Fatal(err)
	}
	saved := false
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { // runs after the old password was read; newRedisFake puts it back
		if saved {
			return nil
		}
		saved = true
		return bbredis.SavePassword(dir, "s3cr3t", xorSealer{})
	}
	g, _ := newRedisGroup(GroupDeps{Config: cfg})
	defer func() { _ = g.(*redisGroup).Close() }()
	if s := collectN(t, g, 1)[0]; s.State != RedisPasswordRefused {
		t.Fatalf("first sign-in: %s", s.State)
	}
	if s := collectN(t, g, 1)[0]; s.State != RedisOK {
		t.Fatalf("the password saved during the sign-in was not noticed: %s", s.State)
	}
}

func TestMongoCredentialSavedWithinOneClockTickIsTriedAtOnce(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrAuthRefused
	g := r.group()
	if out := r.collect(g); out.State != MongoAuthRefused {
		t.Fatalf("state = %q", out.State)
	}
	dir := MongoDataDir(r.cfg.Folder)
	next := mongoTestCredential()
	next.Password = "another-password"
	sameTick(t, filepath.Join(dir, bbmongo.CredentialFile), func() error { return bbmongo.SaveCredential(dir, next, xorSealer{}) })
	delete(r.fake.errs, bbmongo.CmdConnectionStatus)
	if out := r.collect(g); out.State != MongoOK || r.connects != 2 {
		t.Fatalf("the new credential was not noticed: state = %q, connects = %d", out.State, r.connects)
	}
}

func TestMongoCredentialSavedDuringTheRefusedSignInIsTriedAtOnce(t *testing.T) {
	r := newMongoRig(t, true)
	r.fake.errs[bbmongo.CmdConnectionStatus] = bbmongo.ErrAuthRefused
	g := r.group()
	connect := mongoConnect // newMongoRig puts the original back
	mongoConnect = func(c bbmongo.Credential) (mongoSession, error) {
		if r.connects == 0 {
			r.saveCredential(mongoTestCredential())
		}
		return connect(c)
	}
	if out := r.collect(g); out.State != MongoAuthRefused {
		t.Fatalf("state = %q", out.State)
	}
	delete(r.fake.errs, bbmongo.CmdConnectionStatus)
	if out := r.collect(g); out.State != MongoOK {
		t.Fatalf("the credential saved during the sign-in was not noticed: %q", out.State)
	}
}

// set-redis-tls says "The Blackbox uses it at its next sample": an open plain connection must not go on being used.
func TestRedisEncryptionSavedWhileConnectedIsUsedAtTheNextSample(t *testing.T) {
	f := newRedisFake(t)
	cfg := redisTestConfig(t, "")
	dir := RedisDataDir(cfg.Folder)
	tlsDials := 0
	old := redisDialTLS
	redisDialTLS = func(_ int, timeout time.Duration, _ bbredis.TLSSettings) (*bbredis.Client, error) {
		tlsDials++
		return redisDial(0, timeout)
	}
	defer func() { redisDialTLS = old }()
	g, _ := newRedisGroup(GroupDeps{Config: cfg})
	defer func() { _ = g.(*redisGroup).Close() }()
	if s := collectN(t, g, 2)[1]; s.State != RedisOK || tlsDials != 0 {
		t.Fatalf("plain: %s, %d TLS connects", s.State, tlsDials)
	}
	if err := bbredis.SaveTLS(dir, bbredis.TLSSettings{Mode: bbredis.TLSModeInsecure}, xorSealer{}); err != nil {
		t.Fatal(err)
	}
	if s := collectN(t, g, 1)[0]; s.State != RedisOK || tlsDials != 1 {
		t.Fatalf("after encryption was switched on: %s, %d TLS connects, want 1", s.State, tlsDials)
	}
	if collectN(t, g, 2); tlsDials != 1 {
		t.Fatalf("an unchanged setting connected again: %d TLS connects", tlsDials)
	}
	if err := bbredis.RemoveTLS(dir); err != nil {
		t.Fatal(err)
	}
	sent := len(f.commands())
	if s := collectN(t, g, 1)[0]; s.State != RedisOK || tlsDials != 1 || len(f.commands()) == sent {
		t.Fatalf("after encryption was switched off: %s, %d TLS connects", s.State, tlsDials)
	}
}
