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
	// ExpectFingerprint and ExpectGeneration, when given, are what the person saw before approving: the content of the saved link and the
	// policy generation. A link saved again, deleted or imported anew, or a policy changed by someone else meanwhile, is refused.
	ExpectFingerprint string  `json:"expectFingerprint,omitempty"`
	ExpectGeneration  *uint64 `json:"expectGeneration,omitempty"`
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
	Change     uint64    `json:"change,omitempty"` // the policy generation this mark was written at; 0 when not recorded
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
	case errors.Is(err, ErrPolicyMoved):
		return errOpsMoved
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
	if a.ExpectFingerprint != "" && a.ExpectFingerprint != LinkFingerprint(rec) {
		c.Reason = "the saved link changed since it was shown"
		return nil, errOpsMoved
	}
	mark := canonicalDatabases(OpsMark{LinkID: rec.ID, Fingerprint: LinkFingerprint(rec), Database: a.Database, Databases: a.Databases, Collection: a.Collection, Ops: a.Ops, MarkedBy: c.Caller.SID})
	// The one line written after the mark is cut when long and may be lost: every name is on disk before the mark is saved, or there is no mark.
	for _, line := range opsMarkListLines(mark.DatabaseNames()) {
		if c.begin == nil || c.begin(line) != nil {
			c.Reason = "the keeper log cannot be written"
			return nil, errOpsMarkUnlogged
		}
	}
	gen, err := b.Policy.MarkExpecting(mark, a.ExpectGeneration)
	if err != nil {
		return nil, opsPolicyWireError(err)
	}
	c.Reason = opsMarkReason(mark, gen)
	return OpsMarkReply{Generation: gen}, nil
}

var errOpsMoved = &WireError{Code: CodeMismatch, Message: "The saved connection or the AI-readable marks changed meanwhile, so nothing was changed."}

// opsMarkReason is the line of the keeper's log for a mark: how many databases, a digest of the whole list and then the names. The log cuts a
// long line, so the count and the digest come first.
func opsMarkReason(m OpsMark, gen uint64) string {
	names := m.DatabaseNames()
	sum := sha256.Sum256([]byte(strings.Join(names, "\x00")))
	return fmt.Sprintf("policy generation %d, %d database(s), list sha256 %x: %s", gen, len(names), sum[:8], strings.Join(names, ", "))
}

var errOpsMarkUnlogged = &WireError{Code: CodeUnavailable, Message: "The key keeper cannot write its log, so it did not change what AI may read."}

// opsMarkListLines spreads every name, each followed by "|" (which no name holds), over as many log reasons as they need, none long
// enough to be cut. A name too long for one line continues on the next.
func opsMarkListLines(names []string) []string {
	const room = maxAuditReason - 100 // what the heading of a line leaves, with a margin
	var parts []string
	cur := ""
	for _, name := range names {
		item := name + "|"
		if cur != "" && len(cur)+len(item) > room {
			parts, cur = append(parts, cur), ""
		}
		for len(item) > room {
			n := room
			for !utf8.RuneStart(item[n]) {
				n--
			}
			parts, item = append(parts, item[:n]), item[n:]
		}
		cur += item
	}
	parts = append(parts, cur)
	sum := sha256.Sum256([]byte(strings.Join(names, "\x00")))
	for i, p := range parts {
		parts[i] = fmt.Sprintf("marking %d databases, list sha256 %x, part %d/%d: %s", len(names), sum[:8], i+1, len(parts), p)
	}
	return parts
}

// okMarkNames checks every name of a new mark, whatever the client checked: exactly one of database and databases, and no name that is an
// address or a pattern, holds a path or operator character, or could hide or reorder text in a list or a log.
func okMarkNames(a OpsMarkArgs) bool {
	names := a.Databases
	if a.Databases == nil {
		names = []string{a.Database}
	} else if a.Database != "" || len(names) == 0 || len(names) > MaxOpsDatabases {
		return false
	}
	for _, d := range names {
		if !OpsDatabaseNameOK(d) {
			return false
		}
	}
	return OpsCollectionNameOK(a.Collection)
}

// OpsDatabaseNameOK reports whether the keeper accepts a database name in a mark. The command line and the MCP tools ask the same
// function, so they refuse exactly the names the keeper refuses.
func OpsDatabaseNameOK(d string) bool {
	return okOpsName(d) && !hidesInName(d) && strings.IndexFunc(d, unicode.IsSpace) < 0 && !systemDatabase(d) && !strings.ContainsAny(d, "/\\.\"$*<>:|?@")
}

// OpsCollectionNameOK is the same for the collection of a mark.
func OpsCollectionNameOK(c string) bool {
	otherSpace := func(r rune) bool { return r != ' ' && unicode.IsSpace(r) }
	return okOpsName(c) && !hidesInName(c) && strings.IndexFunc(c, otherSpace) < 0 && !strings.ContainsAny(c, `/\$`) && c == strings.TrimSpace(c) && !strings.Contains(c, "  ") && !strings.HasPrefix(strings.ToLower(c), "system.")
}

// hidesInName reports a character that shows as nothing or as a blank and is not a space or a format character (okOpsName refuses
// those).
func hidesInName(s string) bool { return strings.IndexFunc(s, Blank) >= 0 }

// Blank reports a character that draws nothing or a blank although it is neither a space nor a control or format character: fillers such
// as U+3164, variation selectors, the empty braille pattern, the musical null notehead, the blank Egyptian hieroglyphs, the Khitan filler,
// any code point with no picture at all (unassigned or private use), and the object and replacement characters U+FFFC and U+FFFD,
// which stand in for something that is not there.
func Blank(r rune) bool {
	switch r {
	case 0xFFFC, 0xFFFD, 0x2800, 0x1D159, 0x13441, 0x13442, 0x16FE4:
		return true
	}
	if unicode.In(r, unicode.Other_Default_Ignorable_Code_Point, unicode.Variation_Selector) {
		return true
	}
	return !unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.IsControl(r) && !unicode.In(r, unicode.Cf)
}

// systemDatabase is one of MongoDB's own databases, which hold its users and its settings: never marked and never read for AI.
func systemDatabase(name string) bool {
	return strings.EqualFold(name, "admin") || strings.EqualFold(name, "local") || strings.EqualFold(name, "config")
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
	changes := b.Policy.Changes(marks)
	out := make([]OpsMarkInfo, 0, len(marks))
	for _, m := range marks {
		info := OpsMarkInfo{ID: m.LinkID, Database: m.Database, Databases: m.Databases, Collection: m.Collection, Ops: m.Ops, MarkedAt: m.MarkedAt, Change: changes[m.LinkID]}
		if i, ok := byID[m.LinkID]; ok {
			info.Label = items[i].Label
			info.Current = LinkFingerprint(items[i]) == m.Fingerprint
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return OpsMarksReply{Generation: gen, Marks: out}, nil
}
