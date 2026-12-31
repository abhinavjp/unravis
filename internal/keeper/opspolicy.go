package keeper

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/sealedfile"
)

// The AI-readable mark (OPS-R4b-1, docs/ops/OPS-READER-SPEC.md section 6). A saved MongoDB link may be read by the one-shot ops reader only
// when an administrator marked it. The mark binds to the CONTENT of the saved link (a fingerprint of its address, user and auth source), the
// database or databases, the collection and a list of typed operations, not to an id alone: a link that is later rewritten reads as unmarked.
// The databases are an exact list of names (BL-1007): no pattern, no "all", and a database made later is not in it. A mark of one database is
// written as before (field database), so marks made before the list existed keep working, unchanged and not widened; only a mark of two or
// more writes the field databases. A keeper that does not know that field reads the whole policy as unavailable and serves nothing.
//
// The policy lives in a sealed file of the keeper's own folder. It is read whole on every call and fails closed: a file that cannot be read
// or does not parse is "unavailable" and nothing is served. It carries a generation number that goes up on every change. An administrator
// can still roll the file back to an older copy; the sealing stops a copy from another machine and an unaudited edit, not a rollback.

// OpsReadOps are the typed read operations a mark may allow. They are the audit package's own typed reads; the keeper never takes query text.
var OpsReadOps = []string{"analyze", "requests", "activity", "breakdown", "coverage", "stats", "slowest", "rollup"}

const (
	maxOpsMarks    = 64
	maxOpsPolicy   = 256 << 10
	maxOpsFieldLen = 256
	// MaxOpsDatabases is the most databases one mark may list. The 64 marks count saved links, not databases.
	MaxOpsDatabases = 100
)

// Policy errors. ErrPolicyUnavailable is the closed state: nothing is served while it holds.
var (
	ErrPolicyUnavailable = errors.New("the AI-readable policy cannot be read")
	ErrPolicyFull        = errors.New("too many AI-readable sources")
	ErrPolicyInvalid     = errors.New("the AI-readable mark is not valid")
	ErrPolicyMoved       = errors.New("the AI-readable policy changed since it was read")
)

// OpsMark is one AI-readable source.
type OpsMark struct {
	LinkID      string    `json:"linkId"`
	Fingerprint string    `json:"fingerprint"`
	Database    string    `json:"database,omitempty"`  // the one database; empty when Databases is used
	Databases   []string  `json:"databases,omitempty"` // two or more databases, sorted; nil for one
	Collection  string    `json:"collection"`
	Ops         []string  `json:"ops"`
	MarkedAt    time.Time `json:"markedAt"`
	MarkedBy    string    `json:"markedBy"` // the SID of the administrator, from the pipe token
}

type opsPolicyDoc struct {
	Version    int       `json:"version"`
	Generation uint64    `json:"generation"`
	Marks      []OpsMark `json:"marks"`
}

// DatabaseNames is the exact list of databases the mark allows.
func (m OpsMark) DatabaseNames() []string {
	if m.Databases != nil {
		return append([]string(nil), m.Databases...)
	}
	return []string{m.Database}
}

// canonicalDatabases brings a mark to its stored form: a list of one is the field Database, a longer list is a sorted copy.
func canonicalDatabases(m OpsMark) OpsMark {
	if len(m.Databases) == 1 && m.Database == "" {
		m.Database, m.Databases = m.Databases[0], nil
	} else if m.Databases != nil {
		m.Databases = append([]string{}, m.Databases...)
		sort.Strings(m.Databases)
	}
	return m
}

// validDatabases checks the stored form: exactly one of Database and Databases, and a list that is sorted, has 2 to MaxOpsDatabases names and
// no name twice (also not in another letter case, which MongoDB treats as the same database).
func validDatabases(m OpsMark) bool {
	if m.Databases == nil {
		return m.Database != "" && len(m.Database) <= maxOpsFieldLen
	}
	if m.Database != "" || len(m.Databases) < 2 || len(m.Databases) > MaxOpsDatabases || !sort.StringsAreSorted(m.Databases) {
		return false
	}
	seen := map[string]bool{}
	for _, d := range m.Databases {
		k := strings.ToLower(d)
		if d == "" || len(d) > maxOpsFieldLen || seen[k] {
			return false
		}
		seen[k] = true
	}
	return true
}

// OpsPolicy is the sealed policy file.
type OpsPolicy struct {
	path      string
	protector sealedfile.Protector
	now       func() time.Time
	mu        sync.Mutex
}

// NewOpsPolicy opens the policy at path (the file need not exist yet: that is an empty policy at generation 0).
func NewOpsPolicy(path string, p sealedfile.Protector) *OpsPolicy {
	return &OpsPolicy{path: path, protector: p, now: time.Now}
}

// LinkFingerprint is the content a mark binds to: the saved link's address, user, auth source and TLS settings. A change to any of them
// changes the fingerprint. The password is not part of it (it is never read here) and the label is not (a rename keeps the mark).
func LinkFingerprint(r history.Recent) string {
	h := sha256.New()
	for _, part := range []string{"v1", r.URI, r.Username, r.AuthSource, r.TLSMode, r.CACertificate} {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (p *OpsPolicy) readLocked() (opsPolicyDoc, error) {
	f, err := os.Open(p.path)
	if errors.Is(err, os.ErrNotExist) {
		return opsPolicyDoc{Version: 1, Marks: []OpsMark{}}, nil
	}
	if err != nil {
		return opsPolicyDoc{}, ErrPolicyUnavailable
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxOpsPolicy+1))
	if err != nil || len(data) == 0 || len(data) > maxOpsPolicy {
		return opsPolicyDoc{}, ErrPolicyUnavailable
	}
	plain, err := p.protector.Unprotect(data)
	if err != nil || len(plain) == 0 {
		return opsPolicyDoc{}, ErrPolicyUnavailable
	}
	var d opsPolicyDoc
	dec := json.NewDecoder(bytes.NewReader(plain))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || d.Version != 1 || d.Marks == nil || len(d.Marks) > maxOpsMarks {
		return opsPolicyDoc{}, ErrPolicyUnavailable
	}
	seen := map[string]bool{}
	for _, m := range d.Marks {
		if validateMark(m) != nil || seen[m.LinkID] {
			return opsPolicyDoc{}, ErrPolicyUnavailable
		}
		seen[m.LinkID] = true
	}
	return d, nil
}

func (p *OpsPolicy) writeLocked(d opsPolicyDoc) error {
	raw, err := json.Marshal(d)
	if err != nil {
		return ErrPolicyUnavailable
	}
	sealed, err := p.protector.Protect(raw)
	if err != nil {
		return ErrPolicyUnavailable
	}
	// A file over the read limit would make the whole policy unreadable, so it is never written.
	if len(sealed) > maxOpsPolicy {
		return ErrPolicyFull
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return ErrPolicyUnavailable
	}
	if err := sealedfile.WriteAtomic(p.path, ".opspolicy-*.tmp", sealed); err != nil {
		return ErrPolicyUnavailable
	}
	return nil
}

func validateMark(m OpsMark) error {
	for _, s := range []string{m.LinkID, m.Fingerprint, m.Collection} {
		if s == "" || len(s) > maxOpsFieldLen {
			return ErrPolicyInvalid
		}
	}
	if !validDatabases(m) {
		return ErrPolicyInvalid
	}
	if len(m.Ops) == 0 || len(m.Ops) > len(OpsReadOps) {
		return ErrPolicyInvalid
	}
	seen := map[string]bool{}
	for _, o := range m.Ops {
		if !validOpsReadOp(o) || seen[o] {
			return ErrPolicyInvalid
		}
		seen[o] = true
	}
	return nil
}

func validOpsReadOp(o string) bool {
	for _, k := range OpsReadOps {
		if o == k {
			return true
		}
	}
	return false
}

// Marks returns the marks and the generation. A policy that cannot be read is ErrPolicyUnavailable.
func (p *OpsPolicy) Marks() ([]OpsMark, uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.readLocked()
	if err != nil {
		return nil, 0, err
	}
	return append([]OpsMark(nil), d.Marks...), d.Generation, nil
}

// Mark adds or replaces the mark of m.LinkID and returns the new generation. MarkedAt is set here.
func (p *OpsPolicy) Mark(m OpsMark) (uint64, error) { return p.MarkExpecting(m, nil) }

// MarkExpecting is Mark that writes nothing (ErrPolicyMoved) when expect is given and is not the generation of the policy now. The check and
// the write are under one lock.
func (p *OpsPolicy) MarkExpecting(m OpsMark, expect *uint64) (uint64, error) {
	m = canonicalDatabases(m)
	if err := validateMark(m); err != nil {
		return 0, err
	}
	sort.Strings(m.Ops)
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.readLocked()
	if err != nil {
		return 0, err
	}
	if expect != nil && d.Generation != *expect {
		return 0, ErrPolicyMoved
	}
	m.MarkedAt = p.now().UTC()
	replaced := false
	for i := range d.Marks {
		if d.Marks[i].LinkID == m.LinkID {
			d.Marks[i], replaced = m, true
		}
	}
	if !replaced {
		if len(d.Marks) >= maxOpsMarks {
			return 0, ErrPolicyFull
		}
		d.Marks = append(d.Marks, m)
	}
	d.Generation++
	if err := p.writeLocked(d); err != nil {
		return 0, err
	}
	p.noteChangeLocked(d, m)
	return d.Generation, nil
}

// opsChange is the number shown for one allowance: the policy generation its mark was written at. It is for the screen only and lives in its
// own file beside the policy, so the policy keeps its form (an older keeper still reads it). Nothing is decided from it.
type opsChange struct {
	Change   uint64    `json:"change"`
	MarkedAt time.Time `json:"markedAt"`
}

func (p *OpsPolicy) changesPath() string { return p.path + ".changes" }

func (p *OpsPolicy) readChangesLocked() map[string]opsChange {
	out := map[string]opsChange{}
	f, err := os.Open(p.changesPath())
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()
	if json.NewDecoder(io.LimitReader(f, maxOpsPolicy)).Decode(&out) != nil || out == nil {
		return map[string]opsChange{}
	}
	return out
}

// noteChangeLocked records the change number of a mark just written and drops the numbers of links that have no mark. A failure is not an
// error: the screen then shows no number for it.
func (p *OpsPolicy) noteChangeLocked(d opsPolicyDoc, m OpsMark) {
	old, kept := p.readChangesLocked(), map[string]opsChange{}
	for _, x := range d.Marks {
		if c, ok := old[x.LinkID]; ok {
			kept[x.LinkID] = c
		}
	}
	kept[m.LinkID] = opsChange{Change: d.Generation, MarkedAt: m.MarkedAt}
	if raw, err := json.Marshal(kept); err == nil {
		_ = sealedfile.WriteAtomic(p.changesPath(), ".opschanges-*.tmp", raw)
	}
}

// Changes is the change number of each mark that has one, by link id. A number written for an earlier mark of a link is not returned.
func (p *OpsPolicy) Changes(marks []OpsMark) map[string]uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	stored, out := p.readChangesLocked(), map[string]uint64{}
	for _, m := range marks {
		if c, ok := stored[m.LinkID]; ok && c.MarkedAt.Equal(m.MarkedAt) {
			out[m.LinkID] = c.Change
		}
	}
	return out
}

// Unmark removes the mark of linkID (no mark is not an error) and returns the generation.
func (p *OpsPolicy) Unmark(linkID string) (uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	d, err := p.readLocked()
	if err != nil {
		return 0, err
	}
	kept := d.Marks[:0:0]
	for _, m := range d.Marks {
		if m.LinkID != linkID {
			kept = append(kept, m)
		}
	}
	if len(kept) == len(d.Marks) {
		return d.Generation, nil
	}
	d.Marks, d.Generation = kept, d.Generation+1
	if err := p.writeLocked(d); err != nil {
		return 0, err
	}
	return d.Generation, nil
}

// Lookup says whether the saved link rec is marked AI-readable right now: its id has a mark AND the fingerprint of its present content equals
// the marked one. A rewritten link, an unmarked one and an unreadable policy all give ok false (the last also gives the error).
func (p *OpsPolicy) Lookup(rec history.Recent) (OpsMark, uint64, bool, error) {
	marks, gen, err := p.Marks()
	if err != nil {
		return OpsMark{}, 0, false, err
	}
	fp := LinkFingerprint(rec)
	for _, m := range marks {
		if m.LinkID == rec.ID && m.Fingerprint == fp {
			return m, gen, true, nil
		}
	}
	return OpsMark{}, gen, false, nil
}
