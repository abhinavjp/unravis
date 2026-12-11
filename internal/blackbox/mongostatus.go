package blackbox

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/bbmongo"
)

// M7: the Mongo group's small public status file. <folder>\mongo is locked to SYSTEM and Administrators, so an unelevated
// `mongo-status` cannot read anything in it. The group therefore writes this file NEXT TO that folder. It holds closed-set
// words, flags, a number and the accepted remote endpoint, if any. It contains no login or CA details.

// MongoStatusFile is the name of the public status file, inside the Blackbox folder (not inside the locked mongo folder).
const MongoStatusFile = "mongo-status.json"

const (
	// MongoWordUnknown is what the reader answers for a missing, stale or doubtful file. It is never written.
	MongoWordUnknown = "unknown"

	mongoStatusMaxBytes = 4096
	mongoStatusMaxAge   = 24 * time.Hour
	mongoStatusRewrite  = time.Hour       // the file is rewritten at least this often while the group runs
	mongoCredCheckEvery = time.Minute     // how often a local or absent credential is checked
	mongoStatusSkew     = 5 * time.Minute // a writtenAt this far ahead of the clock is not trusted
	mongoVersionDigits  = 3               // a major version longer than this is not a version
	mongoMaxMajor       = 999
)

// MongoStatus is the public status of the Mongo group.
type MongoStatus struct {
	State                 string     `json:"state"`
	LastOK                *time.Time `json:"lastOK,omitempty"`
	VersionMajor          int        `json:"versionMajor"`
	HasCredential         bool       `json:"hasCredential"`
	ReplicaSet            bool       `json:"replicaSet"`
	Wide                  bool       `json:"wide"` // the owner accepted an account with more rights than read-only
	AcceptedRemote        bool       `json:"acceptedRemote"`
	AcceptedRemoteAddress string     `json:"acceptedRemoteAddress,omitempty"`
	// Note is the fixed rights warning (never a name) while one holds, including "could not check"; Wide stays true only for too-wide.
	Note string `json:"note,omitempty"`
	// CredentialSavedAt is when the sealed login was last written (UTC, whole seconds), only with HasCredential. It is a time, never
	// a name: an app that kept the user name when it saved the login shows it only while this time still matches its own record.
	CredentialSavedAt *time.Time `json:"credentialSavedAt,omitempty"`
	WrittenAt         time.Time  `json:"writtenAt"`
}

func validMongoState(s string) bool {
	switch s {
	case MongoOK, MongoCredentialNeeded, MongoAuthRefused, MongoWide, MongoDown, MongoNotTrusted, MongoDenied:
		return true
	}
	return false
}

// mongoPublished is what the last write said, small enough to compare without allocating.
type mongoPublished struct {
	state   string
	major   int
	cred    bool
	replica bool
	wide    bool
	pin     string
	note    string
	saved   time.Time // when the sealed login was written; zero with no login
}

// mongoMajorOf reads the major number of a server "version" value such as "7.0.14". 0 means it could not be read.
func mongoMajorOf(v string) int {
	n, digits := 0, 0
	for digits < len(v) && v[digits] >= '0' && v[digits] <= '9' {
		if digits == mongoVersionDigits {
			return 0
		}
		n = n*10 + int(v[digits]-'0')
		digits++
	}
	return n
}

// Read the seal only when the credential changes. Watch a pinned credential
// every round so a clear or replacement closes any session to the old endpoint.
func (g *mongoGroup) refreshMongoCredential(now time.Time) {
	if g.acceptedRemote == "" && !g.credAt.IsZero() && !now.Before(g.credAt) && now.Sub(g.credAt) < mongoCredCheckEvery {
		return
	}
	g.credAt = now
	mod := bbmongo.CredentialModTime(g.dir)
	has := !mod.IsZero() || bbmongo.HasCredential(g.dir)
	if mod.Equal(g.credMod) && has == g.cred {
		return
	}
	oldPin := g.acceptedRemote
	g.cred, g.credMod, g.acceptedRemote = has, mod, ""
	if has {
		g.acceptedRemote = g.readMongoStatusPin()
	}
	if oldPin != "" || g.acceptedRemote != "" {
		g.drop()
		g.holdState, g.backoff = "", 0
	}
}

func (g *mongoGroup) readMongoStatusPin() string {
	if prot, err := mongoProtector(); err == nil {
		if cred, found, err := bbmongo.LoadCredential(g.dir, prot); err == nil && found {
			return cred.RemotePin()
		}
	}
	// Retry a seal that could not be read at the next credential check.
	g.credMod = time.Time{}
	return ""
}

// publish records the state of this sample and rewrites the status file only when the state, the major version, the
// replica-set flag, the accepted-wide flag or the saved-credential flag changed, or the last write is over an hour old.
// The unchanged path compares a few values and allocates nothing. A failed write is silent and is tried again on the
// next sample.
func (g *mongoGroup) publish(now time.Time, out *MongoGroup) {
	if out.State != g.diagState {
		g.diagState = out.State
		g.diag.Line("mongo", "state", out.State)
	}
	if out.State == MongoOK {
		g.lastOK = now
	}
	saved := g.credMod.UTC().Truncate(time.Second)
	cur := mongoPublished{state: out.State, major: g.major, replica: g.replica, wide: g.wide, note: out.Note, cred: g.cred, saved: saved, pin: g.acceptedRemote}
	if cur == g.pub && !g.pubAt.IsZero() && now.Sub(g.pubAt) < mongoStatusRewrite && !now.Before(g.pubAt) {
		return
	}
	st := MongoStatus{State: cur.state, VersionMajor: cur.major, HasCredential: cur.cred, ReplicaSet: cur.replica, Wide: cur.wide, Note: cur.note, WrittenAt: now.UTC(),
		AcceptedRemote: cur.pin != "", AcceptedRemoteAddress: cur.pin}
	if !saved.IsZero() {
		st.CredentialSavedAt = &saved
	}
	if !g.lastOK.IsZero() {
		t := g.lastOK.UTC()
		st.LastOK = &t
	}
	// Only a write that worked counts as published, so a failed one is tried again on the next sample.
	if writeMongoStatus(g.cfg.Folder, st) == nil {
		g.pub = cur
		g.pubAt = now
	}
}

// writeMongoStatus writes the file atomically (temp file in the same folder, then rename), like the Redis status.
func writeMongoStatus(folder string, st MongoStatus) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(folder, "mongo-status-*.tmp")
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
	if err := os.Rename(name, filepath.Join(folder, MongoStatusFile)); err != nil {
		return err
	}
	done = true
	return nil
}

// ReadMongoStatus reads the public status of the Mongo group at folder. A missing, oversize (over 4 KB), non-regular or
// symlinked file, bad JSON, an unknown state word, a lastOK in the future or a writtenAt over 24 hours old gives the
// zero status with state "unknown": a word the file holds is never passed through unless it is one of the fixed ones.
func ReadMongoStatus(folder string, now time.Time) MongoStatus {
	unknown := MongoStatus{State: MongoWordUnknown}
	path := filepath.Join(folder, MongoStatusFile)
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return unknown
	}
	f, err := os.Open(path) //nolint:gosec // a fixed name inside the recorder's own folder
	if err != nil {
		return unknown
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() || fi.Size() > mongoStatusMaxBytes {
		return unknown
	}
	data, err := io.ReadAll(io.LimitReader(f, mongoStatusMaxBytes+1))
	if err != nil || len(data) > mongoStatusMaxBytes {
		return unknown
	}
	var p struct {
		State         *string    `json:"state"`
		LastOK        *time.Time `json:"lastOK"`
		VersionMajor  *int       `json:"versionMajor"`
		HasCredential *bool      `json:"hasCredential"`
		ReplicaSet    *bool      `json:"replicaSet"`
		Wide          *bool      `json:"wide"`
		WrittenAt     *time.Time `json:"writtenAt"`
		// optional: an older file has none
		CredentialSavedAt     *time.Time `json:"credentialSavedAt"`
		AcceptedRemote        bool       `json:"acceptedRemote"`
		AcceptedRemoteAddress string     `json:"acceptedRemoteAddress"`
		Note                  string     `json:"note"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		return unknown
	}
	if p.State == nil || p.VersionMajor == nil || p.HasCredential == nil || p.ReplicaSet == nil || p.Wide == nil || p.WrittenAt == nil || !validMongoState(*p.State) {
		return unknown
	}
	if *p.VersionMajor < 0 || *p.VersionMajor > mongoMaxMajor {
		return unknown
	}
	if age := now.Sub(*p.WrittenAt); age > mongoStatusMaxAge || age < -mongoStatusSkew {
		return unknown
	}
	if p.LastOK != nil && (p.LastOK.IsZero() || p.LastOK.After(now)) {
		return unknown
	}
	st := MongoStatus{State: *p.State, LastOK: p.LastOK, VersionMajor: *p.VersionMajor, HasCredential: *p.HasCredential, ReplicaSet: *p.ReplicaSet, Wide: *p.Wide, WrittenAt: *p.WrittenAt}
	if st.HasCredential && p.AcceptedRemote && bbmongo.ValidPinnedAddress(p.AcceptedRemoteAddress) {
		st.AcceptedRemote, st.AcceptedRemoteAddress = true, p.AcceptedRemoteAddress
	}
	if ValidMongoNote(p.Note) {
		st.Note = p.Note
	}
	// The saved-at time is a courtesy: one that does not fit (no login, zero, in the future) is dropped and the rest is kept.
	// A dropped time can only hide a name in the app, never show a wrong one.
	if t := p.CredentialSavedAt; t != nil && *p.HasCredential && !t.IsZero() && !t.After(now.Add(mongoStatusSkew)) {
		st.CredentialSavedAt = t
	}
	return st
}

// The sentences bbmongo.RightsWarning can write. The note is a fixed opening, a sorted list of fixed capability phrases and a fixed
// ending, or the one "could not check" sentence. TestValidMongoNoteMatchesRightsWarning keeps this list in step with bbmongo.
const (
	mongoNoteUnchecked = "Unravis could not check what this user can do. Unravis still only reads."
	mongoNoteOpen      = "This MongoDB user can do more than read server figures. Extra capabilities include "
	mongoNoteClose     = ". Unravis still only reads."
)

var mongoNoteCapabilities = []string{
	"changing collections or indexes",
	"changing or stopping the server",
	"deleting collections, databases or indexes",
	"managing users or roles",
	"reading additional database metadata",
	"reading database documents",
	"running additional MongoDB commands",
	"stopping operations or cursors",
	"unrestricted database and server operations",
	"writing database documents",
}

// ValidMongoNote reports whether s is a sentence the Mongo runner can write. A reader of the status file keeps a note only when this is
// true, so no other text can travel from a file into an answer. An empty note is not valid (there is nothing to keep).
func ValidMongoNote(s string) bool {
	if s == mongoNoteUnchecked {
		return true
	}
	list, ok := strings.CutPrefix(s, mongoNoteOpen)
	if !ok {
		return false
	}
	list, ok = strings.CutSuffix(list, mongoNoteClose)
	if !ok || list == "" {
		return false
	}
	last := ""
	for _, item := range strings.Split(list, ", ") {
		// Sorted and without repeats, as RightsWarning writes it.
		if !slices.Contains(mongoNoteCapabilities, item) || item <= last {
			return false
		}
		last = item
	}
	return true
}
