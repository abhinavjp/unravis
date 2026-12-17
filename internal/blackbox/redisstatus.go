package blackbox

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// P4: the Redis group's small public status file. <folder>\redis is locked to SYSTEM and Administrators, so an
// unelevated `redis-status` cannot read anything in it. The group therefore writes this file NEXT TO that folder. It holds
// closed-set words and numbers only: never the user name, the password, a path, an address or an error text.

// RedisStatusFile is the name of the public status file, inside the Blackbox folder (not inside the locked redis folder).
const RedisStatusFile = "redis-status.json"

const (
	// RedisWordUnknown is what the reader answers for a missing, stale or doubtful file. It is never written.
	RedisWordUnknown = "unknown"

	redisStatusMaxBytes = 4096
	redisStatusMaxAge   = 3 * redisStatusRewrite // a running group rewrites the file hourly; three missed rewrites is stale
	redisStatusRewrite  = time.Hour              // the file is rewritten at least this often while the group runs
	redisCredCheckEvery = time.Minute            // how often the saved-credential flag is looked at (one Lstat)
	redisStatusSkew     = 5 * time.Minute        // a writtenAt this far ahead of the clock is not trusted
	redisVersionDigits  = 3                      // a major version longer than this is not a version
	redisMaxMajor       = 999
)

// RedisStatus is the public status of the Redis group.
type RedisStatus struct {
	State         string     `json:"state"`
	LastOK        *time.Time `json:"lastOK,omitempty"`
	VersionMajor  int        `json:"redisVersionMajor"`
	HasCredential bool       `json:"hasCredential"`
	WrittenAt     time.Time  `json:"writtenAt"`
	// RemoteAddress and Encryption are written only for a Redis on another server.
	RemoteAddress string `json:"remoteAddress,omitempty"`
	Encryption    string `json:"encryption,omitempty"`
}

func validRedisState(s string) bool {
	switch s {
	case RedisOK, RedisPasswordNeeded, RedisPasswordRefused, RedisDown, RedisNotTrusted, RedisDenied:
		return true
	}
	return false
}

// redisPublished is what the last write said, small enough to compare without allocating.
type redisPublished struct {
	state string
	major int
	cred  bool

	remote, encryption string
}

// redisMajorOf reads the major number of a "redis_version" value such as "3.0.504". 0 means it could not be read.
func redisMajorOf(v string) int {
	n, digits := 0, 0
	for digits < len(v) && v[digits] >= '0' && v[digits] <= '9' {
		if digits == redisVersionDigits {
			return 0
		}
		n = n*10 + int(v[digits]-'0')
		digits++
	}
	return n
}

// publish records the state of this sample and rewrites the status file only when the state, the major version or the
// saved-credential flag changed, or the last write is over an hour old. The unchanged path compares a few values and
// allocates nothing. A failed write is silent and is tried again on the next sample.
func (g *redisGroup) publish(now time.Time, out *RedisGroup) {
	if out.State != g.diagState {
		g.diagState = out.State
		g.diag.Line("redis", "state", out.State)
	}
	if out.State == RedisOK {
		g.lastOK = now
		if m := redisMajorOf(out.Words["redis_version"]); m > 0 {
			g.major = m
		}
	}
	addr, enc := "", ""
	if g.remote != nil {
		addr, enc = g.remote.Address(), redisEncryption(g.remote.TLS.Mode)
	}
	changed := out.State != g.pub.state || g.major != g.pub.major || addr != g.pub.remote || enc != g.pub.encryption
	if changed || g.credAt.IsZero() || now.Sub(g.credAt) >= redisCredCheckEvery || now.Before(g.credAt) {
		g.cred, g.credAt = bbredis.HasCredential(g.dir), now
		if g.remote != nil && g.cred {
			if prot, err := redisProtector(); err == nil {
				s, _, err := bbredis.LoadSaved(g.dir, prot)
				g.cred = err == nil && s.Password != "" // a remote Redis may be saved with no password
			}
		}
	}
	if !changed && g.cred == g.pub.cred && !g.pubAt.IsZero() && now.Sub(g.pubAt) < redisStatusRewrite && !now.Before(g.pubAt) {
		return
	}
	st := RedisStatus{State: out.State, VersionMajor: g.major, HasCredential: g.cred, WrittenAt: now.UTC(), RemoteAddress: addr, Encryption: enc}
	if !g.lastOK.IsZero() {
		t := g.lastOK.UTC()
		st.LastOK = &t
	}
	// Only a write that worked counts as published, so a failed one is tried again on the next sample.
	if writeRedisStatus(g.cfg.Folder, st) == nil {
		g.pub = redisPublished{state: out.State, major: g.major, cred: g.cred, remote: addr, encryption: enc}
		g.pubAt = now
	}
}

// writeRedisStatus writes the file atomically (temp file in the same folder, then rename), like the SQL status.
func writeRedisStatus(folder string, st RedisStatus) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, "redis-status-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, filepath.Join(folder, RedisStatusFile)); err != nil {
		return err
	}
	done = true
	return nil
}

// ReadRedisStatus reads the public status of the Blackbox at folder. A missing, oversize (over 4 KB), non-regular or
// symlinked file, bad JSON, an unknown state word, a lastOK in the future or a writtenAt over three rewrite intervals (3 hours) old gives the
// zero status with state "unknown": a word the file holds is never passed through unless it is one of the fixed ones.
func ReadRedisStatus(folder string, now time.Time) RedisStatus {
	unknown := RedisStatus{State: RedisWordUnknown}
	path := filepath.Join(folder, RedisStatusFile)
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return unknown
	}
	f, err := os.Open(path) //nolint:gosec // a fixed name inside the recorder's own folder
	if err != nil {
		return unknown
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > redisStatusMaxBytes {
		return unknown
	}
	data, err := io.ReadAll(io.LimitReader(f, redisStatusMaxBytes+1))
	if err != nil || len(data) > redisStatusMaxBytes {
		return unknown
	}
	var p struct {
		State         *string    `json:"state"`
		LastOK        *time.Time `json:"lastOK"`
		VersionMajor  *int       `json:"redisVersionMajor"`
		HasCredential *bool      `json:"hasCredential"`
		WrittenAt     *time.Time `json:"writtenAt"`
		RemoteAddress string     `json:"remoteAddress"`
		Encryption    string     `json:"encryption"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		return unknown
	}
	if p.State == nil || p.VersionMajor == nil || p.HasCredential == nil || p.WrittenAt == nil || !validRedisState(*p.State) {
		return unknown
	}
	if *p.VersionMajor < 0 || *p.VersionMajor > redisMaxMajor {
		return unknown
	}
	if age := now.Sub(*p.WrittenAt); age > redisStatusMaxAge || age < -redisStatusSkew {
		return unknown
	}
	if p.LastOK != nil && (p.LastOK.IsZero() || p.LastOK.After(now)) {
		return unknown
	}
	if (p.RemoteAddress == "") != (p.Encryption == "") || p.RemoteAddress != "" && (!validRedisRemote(p.RemoteAddress) || redisEncryption(p.Encryption) != p.Encryption) {
		return unknown
	}
	return RedisStatus{State: *p.State, LastOK: p.LastOK, VersionMajor: *p.VersionMajor, HasCredential: *p.HasCredential, WrittenAt: *p.WrittenAt,
		RemoteAddress: p.RemoteAddress, Encryption: p.Encryption}
}

// redisEncryption is the published word of a TLS mode: off, system, custom or insecure.
func redisEncryption(mode string) string {
	switch mode {
	case bbredis.TLSModeSystem, bbredis.TLSModeCustom, bbredis.TLSModeInsecure:
		return mode
	}
	return bbredis.TLSModeOff
}

// validRedisRemote accepts only a canonical host:port, so the status file cannot put other text into an answer.
func validRedisRemote(s string) bool {
	host, port, err := net.SplitHostPort(s)
	n, nerr := strconv.Atoi(port)
	return err == nil && nerr == nil && bbredis.Endpoint{Host: host, Port: n}.Address() == s && bbredis.ValidRemoteHost(host) && n >= 1 && n <= 65535
}

// PublishedRedisRemote is the address and encryption word a program printed, or two empty strings when they are not the
// fixed shape.
func PublishedRedisRemote(address, encryption string) (string, string) {
	if validRedisRemote(address) && redisEncryption(encryption) == encryption {
		return address, encryption
	}
	return "", ""
}
