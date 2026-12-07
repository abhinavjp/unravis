package keeper

import (
	"context"
	"errors"
	"sort"
	"time"
)

// Operations that manage the AI-readable policy (OPS-R4b-1). They are NOT on the SYSTEM allow-list: a SYSTEM or session 0 caller is refused
// before they run (server.go) and again here.

// OpsMarkArgs is the request of ops.mark: which saved MongoDB link, and what the reader may read from it.
type OpsMarkArgs struct {
	ID         string   `json:"id"`
	Database   string   `json:"database"`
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
	Database   string    `json:"database"`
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
		return &WireError{Code: CodeFull, Message: "Too many sources are marked AI-readable."}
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
	rec, err := describeMongo(b.Mongo, a.ID)
	if err != nil {
		return nil, classify(err)
	}
	gen, err := b.Policy.Mark(OpsMark{LinkID: rec.ID, Fingerprint: LinkFingerprint(rec), Database: a.Database, Collection: a.Collection, Ops: a.Ops, MarkedBy: c.Caller.SID})
	if err != nil {
		return nil, opsPolicyWireError(err)
	}
	return OpsMarkReply{Generation: gen}, nil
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
		info := OpsMarkInfo{ID: m.LinkID, Database: m.Database, Collection: m.Collection, Ops: m.Ops, MarkedAt: m.MarkedAt}
		if i, ok := byID[m.LinkID]; ok {
			info.Label = items[i].Label
			info.Current = LinkFingerprint(items[i]) == m.Fingerprint
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return OpsMarksReply{Generation: gen, Marks: out}, nil
}
