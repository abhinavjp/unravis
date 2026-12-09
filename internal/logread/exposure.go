package logread

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
)

// The fields of the two admin-only logs that the reader returns. A line of these logs holds more than a caller of the ops reader (the
// RC Agent, through Salt) may have: the key keeper's refusal reason ("never reaches the caller", internal/keeper/auditlog.go), the
// caller's name, process and session, the saved record's id, and the arguments other callers gave the ops reader. This is the one
// place that decides it; every route uses it, and a test pins the exact key set of each answer.
//
//	keeper-audit  time, op, outcome, repeated, reqId, caller (a class of SID)
//	ops-audit     seq, time, verb, from, to, rows, bytesOut, bytesRead, caps, outcome, code, durationMs, guard,
//	              caller (a class of SID), parent (the base name of the parent program)
//
// Left out on purpose: reason, name, pid, session, record, sid, args, callerSid, parentImage (the full path), prev, hash.

type keeperLine struct {
	Time     string `json:"time"`
	SID      string `json:"sid"`
	Op       string `json:"op"`
	Outcome  string `json:"outcome"`
	Repeated int    `json:"repeated"`
	ReqID    string `json:"reqId"`
}

type keeperOut struct {
	Time     string `json:"time"`
	Op       string `json:"op"`
	Outcome  string `json:"outcome"`
	Repeated int    `json:"repeated,omitempty"`
	ReqID    string `json:"reqId,omitempty"`
	Caller   string `json:"caller"`
}

type opsLine struct {
	Seq         int      `json:"seq"`
	Time        string   `json:"time"`
	Verb        string   `json:"verb"`
	From        string   `json:"from"`
	To          string   `json:"to"`
	CallerSID   string   `json:"callerSid"`
	ParentImage string   `json:"parentImage"`
	Rows        int      `json:"rows"`
	BytesOut    int64    `json:"bytesOut"`
	BytesRead   int64    `json:"bytesRead"`
	Caps        []string `json:"caps"`
	Outcome     string   `json:"outcome"`
	Code        string   `json:"code"`
	DurationMs  int64    `json:"durationMs"`
	Guard       string   `json:"guard"`
}

type opsOut struct {
	Seq        int      `json:"seq"`
	Time       string   `json:"time"`
	Verb       string   `json:"verb"`
	From       string   `json:"from,omitempty"`
	To         string   `json:"to,omitempty"`
	Rows       int      `json:"rows"`
	BytesOut   int64    `json:"bytesOut"`
	BytesRead  int64    `json:"bytesRead"`
	Caps       []string `json:"caps,omitempty"`
	Outcome    string   `json:"outcome"`
	Code       string   `json:"code,omitempty"`
	DurationMs int64    `json:"durationMs"`
	Guard      string   `json:"guard,omitempty"`
	Caller     string   `json:"caller"`
	Parent     string   `json:"parent,omitempty"`
}

// exposeLine parses one raw line of an admin-only log and returns the compact JSON of the allowed fields. ok is false for a line that is
// not one JSON object (a torn or corrupt line): it is skipped, never shown raw.
func exposeLine(f format, raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	switch f {
	case fmtKeeperAudit:
		var in keeperLine
		if dec.Decode(&in) != nil {
			return "", false
		}
		b, err := json.Marshal(keeperOut{Time: in.Time, Op: in.Op, Outcome: in.Outcome, Repeated: in.Repeated, ReqID: in.ReqID, Caller: sidClass(in.SID)})
		return string(b), err == nil
	case fmtOpsAudit:
		var in opsLine
		if dec.Decode(&in) != nil {
			return "", false
		}
		b, err := json.Marshal(opsOut{Seq: in.Seq, Time: in.Time, Verb: in.Verb, From: in.From, To: in.To, Rows: in.Rows, BytesOut: in.BytesOut,
			BytesRead: in.BytesRead, Caps: in.Caps, Outcome: in.Outcome, Code: in.Code, DurationMs: in.DurationMs, Guard: in.Guard,
			Caller: sidClass(in.CallerSID), Parent: baseName(in.ParentImage)})
		return string(b), err == nil
	}
	return "", false
}

// sidClass reduces a SID to what kind of caller it is. A SID of a person's account is not shown (it names the account).
func sidClass(sid string) string {
	switch {
	case sid == "":
		return "unknown"
	case sid == "S-1-5-18":
		return "system"
	case sid == "S-1-5-32-544":
		return "administrators"
	case strings.HasPrefix(sid, "S-1-5-80-"):
		return "service"
	case strings.HasPrefix(sid, "S-1-5-21-"):
		return "account"
	}
	return "other"
}

// baseName is the file name of a Windows or Unix path. A folder (it can hold a user name) is never shown.
func baseName(p string) string {
	p = strings.ReplaceAll(p, `\`, "/")
	b := path.Base(p)
	if b == "." || b == "/" {
		return ""
	}
	return b
}
