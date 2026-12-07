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
	"sync"
	"time"

	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/sealedfile"
)

// The AI-readable mark (OPS-R4b-1, docs/ops/OPS-READER-SPEC.md section 6). A saved MongoDB link may be read by the one-shot ops reader only
// when an administrator marked it. The mark binds to the CONTENT of the saved link (a fingerprint of its address, user and auth source), the
// database, the collection and a list of typed operations, not to an id alone: a link that is later rewritten reads as unmarked.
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
)

// Policy errors. ErrPolicyUnavailable is the closed state: nothing is served while it holds.
var (
	ErrPolicyUnavailable = errors.New("the AI-readable policy cannot be read")
	ErrPolicyFull        = errors.New("too many AI-readable sources")
	ErrPolicyInvalid     = errors.New("the AI-readable mark is not valid")
)

// OpsMark is one AI-readable source.
type OpsMark struct {
	LinkID      string    `json:"linkId"`
	Fingerprint string    `json:"fingerprint"`
	Database    string    `json:"database"`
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
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return ErrPolicyUnavailable
	}
	if err := sealedfile.WriteAtomic(p.path, ".opspolicy-*.tmp", sealed); err != nil {
		return ErrPolicyUnavailable
	}
	return nil
}

func validateMark(m OpsMark) error {
	for _, s := range []string{m.LinkID, m.Fingerprint, m.Database, m.Collection} {
		if s == "" || len(s) > maxOpsFieldLen {
			return ErrPolicyInvalid
		}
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
func (p *OpsPolicy) Mark(m OpsMark) (uint64, error) {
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
	return d.Generation, nil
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
