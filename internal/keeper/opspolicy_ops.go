package keeper

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Operations that manage the AI-readable policy (OPS-R4b-1). They are NOT on the SYSTEM allow-list: a SYSTEM or session 0 caller is refused
// before they run (server.go) and again here.

// OpsMarkArgs is the request of ops.mark: which saved MongoDB link, and what the reader may read from it. Exactly one of Database and
// Databases is given. The new mark replaces the earlier one of that link, so the list is exactly what was sent.
type OpsMarkArgs struct {
	ID         string   `json:"id"`
	Database   string   `json:"database,omitempty"`
	Databases  []string `json:"databases,omitempty"`
	Collection string   `json:"collection"`
	Ops        []string `json:"ops"`
}

// OpsMarkReply is the answer of ops.mark and ops.unmark.
type OpsMarkReply struct {
	Generation uint64 `json:"generation"`
}

// OpsMarkInfo is one line of the answer of ops.marks. Current is false when the saved link was rewritten, or deleted, since it was marked:
// the reader then treats the source as unmarked.
type OpsMarkInfo struct {
	ID         string    `json:"id"`
	Label      string    `json:"label"`
	Database   string    `json:"database"`            // empty when the mark lists several databases
	Databases  []string  `json:"databases,omitempty"` // only when the mark lists several
	Collection string    `json:"collection"`
	Ops        []string  `json:"ops"`
	MarkedAt   time.Time `json:"markedAt"`
	Current    bool      `json:"current"`
}

// OpsMarksReply is the answer of ops.marks.
type OpsMarksReply struct {
	Generation uint64        `json:"generation"`
	Marks      []OpsMarkInfo `json:"marks"`
}

// registerOpsPolicy adds the policy operations when the backend has a policy.
func (b *Backend) registerOpsPolicy(s *Server) {
	if b.Policy == nil {
		return
	}
	s.Handle(OpOpsMark, classWrite, storeTimeout, b.opsMark)
	s.Handle(OpOpsUnmark, classWrite, storeTimeout, b.opsUnmark)
	s.Handle(OpOpsMarks, classRead, storeTimeout, b.opsMarks)
}

func opsPolicyWireError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrPolicyFull):
		return &WireError{Code: CodeFull, Message: "Too many sources or databases are marked AI-readable."}
	case errors.Is(err, ErrPolicyInvalid):
		return &WireError{Code: CodeInvalid, Message: "The AI-readable mark was not understood."}
	default:
		return &WireError{Code: CodeUnavailable, Message: "The AI-readable policy cannot be read, so nothing is marked or served."}
	}
}

// opsMarkCaller is who may change the policy: a person with an elevated (administrator) token in an interactive session. SYSTEM and session 0
// are never allowed, whatever their token says.
func opsMarkCaller(c *Call) error {
	if systemCaller(c.Caller) || !c.Caller.Elevated {
		return &WireError{Code: CodeRefused, Message: "Only an administrator in a signed-in session can change which sources are AI-readable."}
	}
	return nil
}

func (b *Backend) opsMark(_ context.Context, c *Call) (any, error) {
	var a OpsMarkArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = a.ID
	if err := opsMarkCaller(c); err != nil {
		return nil, err
	}
	if !okMarkNames(a) {
		return nil, opsPolicyWireError(ErrPolicyInvalid)
	}
	rec, err := describeMongo(b.Mongo, a.ID)
	if err != nil {
		return nil, classify(err)
	}
	mark := canonicalDatabases(OpsMark{LinkID: rec.ID, Fingerprint: LinkFingerprint(rec), Database: a.Database, Databases: a.Databases, Collection: a.Collection, Ops: a.Ops, MarkedBy: c.Caller.SID})
	gen, err := b.Policy.Mark(mark)
	if err != nil {
		return nil, opsPolicyWireError(err)
	}
	c.Reason = opsMarkReason(mark, gen)
	return OpsMarkReply{Generation: gen}, nil
}

// opsMarkReason is the line of the keeper's log for a mark: how many databases, a digest of the whole list and then the names. The log cuts a
// long line, so the count and the digest come first.
func opsMarkReason(m OpsMark, gen uint64) string {
	names := m.DatabaseNames()
	sum := sha256.Sum256([]byte(strings.Join(names, "\x00")))
	return fmt.Sprintf("policy generation %d, %d database(s), list sha256 %x: %s", gen, len(names), sum[:8], strings.Join(names, ", "))
}

// okMarkNames checks every name of a new mark, whatever the client checked: exactly one of database and databases, and no name that is an
// address or a pattern, holds a path or operator character, or could hide or reorder text in a list or a log.
func okMarkNames(a OpsMarkArgs) bool {
	names := a.Databases
	if a.Databases == nil {
		names = []string{a.Database}
	} else if a.Database != "" || len(names) == 0 || len(names) > maxOpsDatabases {
		return false
	}
	for _, d := range names {
		if !okOpsName(d) || strings.ContainsAny(d, "/\\.\"$*<>:|?@ ") {
			return false
		}
	}
	c := a.Collection
	return okOpsName(c) && !strings.ContainsAny(c, `/\$`) && c == strings.TrimSpace(c) && !strings.HasPrefix(strings.ToLower(c), "system.")
}

func okOpsName(s string) bool {
	if s == "" || utf8.RuneCountInString(s) > 120 || len(s) > maxOpsFieldLen {
		return false
	}
	for _, r := range s {
		if r == utf8.RuneError || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}

func (b *Backend) opsUnmark(_ context.Context, c *Call) (any, error) {
	var a IDArgs
	if err := c.Decode(&a); err != nil {
		return nil, err
	}
	c.Record = a.ID
	if err := opsMarkCaller(c); err != nil {
		return nil, err
	}
	gen, err := b.Policy.Unmark(a.ID)
	if err != nil {
		return nil, opsPolicyWireError(err)
	}
	return OpsMarkReply{Generation: gen}, nil
}

func (b *Backend) opsMarks(_ context.Context, c *Call) (any, error) {
	if systemCaller(c.Caller) {
		return nil, &WireError{Code: CodeRefused, Message: "The key keeper does not serve that caller."}
	}
	marks, gen, err := b.Policy.Marks()
	if err != nil {
		return nil, opsPolicyWireError(err)
	}
	items, lerr := b.Mongo.List()
	byID := map[string]int{}
	if lerr == nil {
		for i, it := range items {
			byID[it.ID] = i
		}
	}
	out := make([]OpsMarkInfo, 0, len(marks))
	for _, m := range marks {
		info := OpsMarkInfo{ID: m.LinkID, Database: m.Database, Databases: m.Databases, Collection: m.Collection, Ops: m.Ops, MarkedAt: m.MarkedAt}
		if i, ok := byID[m.LinkID]; ok {
			info.Label = items[i].Label
			info.Current = LinkFingerprint(items[i]) == m.Fingerprint
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return OpsMarksReply{Generation: gen, Marks: out}, nil
}
