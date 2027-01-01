package clicore

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"

	"api-audit-explorer/internal/audit"
)

// SchemaVersion is the version of the output contract. It is a string on purpose (spec D9).
const SchemaVersion = "1"

// Error is a failure the command line reports. Message and Action are plain words for a person and carry no secret, path of a
// secret, token or connection text: the caller builds them from fixed text.
type Error struct {
	Code      Code   `json:"code"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
	Action    string `json:"action,omitempty"`
	// Plan is the source groups of an audit command that named more sources than one read takes (BL-1009 D-5): the same object the MCP
	// tools answer in error.plan. nil for every other failure.
	Plan *audit.BatchPlan `json:"plan,omitempty"`

	local bool // made by this program before it sent anything (NewError); an error read back from the owner never has it
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Message }

// NewError makes an error for a failure on this side before the request was sent (the app is not running, the pipe is not there). Its
// retry rule is the default for the code. An error that the owner sent back, or one after the owner may have started the work (it died
// mid-call), must come from NewErrorAfterWork: a repeat of a live query would run it again.
func NewError(c Code, message, action string) *Error {
	return &Error{Code: c, Message: message, Retryable: Retryable(c, false), Action: action, local: true}
}

// NewErrorAfterWork makes an error for a failure after the request was sent. It is never retryable.
func NewErrorAfterWork(c Code, message, action string) *Error {
	return &Error{Code: c, Message: message, Action: action}
}

// liveOps run a live query on the source: a repeat after the request was sent would run it again (spec D27).
var liveOps = map[string]bool{"blackbox.hostreading": true, "blackbox.happened": true, "audit.compare": true, "audit.requests": true, "audit.slowest": true, "audit.breakdown": true, "audit.activity": true, "audit.patterns": true, "audit.daily": true, "audit.hourgrid": true, "audit.endpointdaily": true, "audit.stallminutes": true, "call.trace": true, "blackbox.status": true, "blackbox.series": true, "blackbox.events": true, "blackbox.facts": true, "blackbox.suspects": true, "blackbox.iisroutes": true, "blackbox.history": true, "blackbox.coverage": true, "blackbox.doctor": true, "servers.list": true, "servers.browse": true, "servers.plan": true, "servers.test": true, "update.status": true, "update.check": true, "update.history": true, "servers.audit.verify": true, "servers.pull": true, "servers.pulls": true, "servers.pull.status": true, "servers.pull.discard": true, "blackbox.items": true, "blackbox.record.get": true, "blackbox.record.plan": true, "blackbox.fixscript": true, "blackbox.check.saved": true, "connections.list": true, "connections.forget.plan": true, "connections.grantscript": true, "connections.access": true, "sources.import": true, "sources.show": true, "sources.coverage": true, "cases.lanes": true, "cases.health": true, "cases.verify": true, "cases.tracing": true, "cases.suspects": true, "cases.timeline": true, "blackbox.disks.get": true, "blackbox.disks.plan": true, "blackbox.diagnostics": true, "cases.resource": true, "hosts.list": true, "sources.scan": true, "cases.sampler.get": true, "cases.sampler.set": true, "cases.sampler.clear": true, "cases.environments.get": true, "cases.environments.set": true, "cases.checklist.list": true, "cases.checklist.add": true, "cases.checklist.set": true, "cases.checklist.remove": true, "cases.theories.list": true, "ledger.add": true, "ledger.set": true, "ledger.remove": true, "cases.create": true, "cases.close": true, "cases.reopen": true, "import.check": true, "import.run": true}

// Meta is what travels next to the data of a success.
type Meta struct {
	Coverage    string   `json:"coverage"`    // complete or partial
	Identifiers string   `json:"identifiers"` // hidden or shown
	Truncated   any      `json:"truncated"`   // null, or what was cut
	Warnings    []string `json:"warnings"`    // never null

	// UntrustedText says some strings in data come from outside Unravis (a log line, a title) and sit in objects marked
	// "untrusted": true; the data of a command that prints an MCP tool's answer is marked here only. It is left out when false, so every other success envelope is byte for byte what it was.
	UntrustedText bool `json:"untrustedText,omitempty"`
}

type successEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	Operation     string `json:"operation"`
	RequestID     string `json:"requestId"`
	Data          any    `json:"data"`
	Meta          Meta   `json:"meta"`
}

type errorEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	Operation     string `json:"operation"`
	RequestID     string `json:"requestId"`
	Error         *Error `json:"error"`
}

// NewRequestID returns "req_" and 16 hex characters from the system random source. It is also the correlation text of an internal
// error, so a person can quote it.
func NewRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("clicore: no random source: " + err.Error()) // a program that cannot get random bytes must not go on
	}
	return "req_" + hex.EncodeToString(b[:])
}

// MarshalSuccess is the one line (with its newline) a successful command writes to stdout in JSON mode.
func MarshalSuccess(operation, requestID string, data any, meta Meta) ([]byte, error) {
	if meta.Warnings == nil {
		meta.Warnings = []string{}
	}
	return ASCIIJSON(successEnvelope{SchemaVersion, operation, requestID, data, meta})
}

// MarshalError is the one line (with its newline) a failed command writes to stderr in JSON mode.
func MarshalError(operation, requestID string, e *Error) ([]byte, error) {
	if e == nil {
		return nil, errors.New("clicore: no error to write")
	}
	return ASCIIJSON(errorEnvelope{SchemaVersion, safeOperation(operation), safeRequestID(requestID), contract(e, operation)})
}

var (
	requestIDRE = regexp.MustCompile(`^req_[0-9a-f]{16}$`)
	operationRE = regexp.MustCompile(`^[a-z][a-z0-9.]{0,63}$`)
)

// safeRequestID returns id when it has the form of a request id, else a new one: the text reaches a terminal in table mode.
func safeRequestID(id string) string {
	if requestIDRE.MatchString(id) {
		return id
	}
	return NewRequestID()
}

// safeOperation returns op when it looks like an operation id, else "unknown".
func safeOperation(op string) string {
	if operationRE.MatchString(op) {
		return op
	}
	return "unknown"
}

// contract returns a copy of e that obeys the output contract: a code that is not in the table becomes INTERNAL, and retryable is
// true only when the code can be retried and, for a live query, only when the failure was made here before the request was sent.
// Whatever the owner said about retrying never makes it true.
func contract(e *Error, operation string) *Error {
	c := *e
	if _, ok := codeExit[c.Code]; !ok {
		c.Code = CodeInternal
	}
	c.Retryable = c.Retryable && Retryable(c.Code, false) && (c.local || !liveOps[operation])
	return &c
}

// ASCIIJSON encodes v as one JSON line made of 7-bit characters only: every character above U+007F is written as \uXXXX (a surrogate
// pair above U+FFFF), so the text survives any console code page, a UTF-16 redirect of Windows PowerShell 5.1 and a copy through a
// tool that guesses the encoding (spec D9). There is no byte order mark. "<", ">" and "&" are not escaped.
func ASCIIJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	in := buf.Bytes() // ends with "\n"
	out := make([]byte, 0, len(in)+16)
	for _, r := range string(bytes.TrimSuffix(in, []byte("\n"))) {
		switch {
		case r < 0x80:
			out = append(out, byte(r&0x7F)) // r is below 0x80 here
		case r < 0x10000:
			out = append(out, fmt.Sprintf(`\u%04x`, r)...)
		default:
			r -= 0x10000
			out = append(out, fmt.Sprintf(`\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))...)
		}
	}
	return append(out, '\n'), nil
}

// WriteError writes a failure the way the output mode asks: one JSON object on stderr in JSON and JSONL mode, or three plain lines
// ("unravis: message", "Action: ...", "Code: ...") in table mode. It returns the exit code of the error. stdout is not touched.
func WriteError(stderr io.Writer, mode Mode, operation, requestID string, e *Error) int {
	if e == nil {
		e = NewError(CodeInternal, "An unknown error happened.", "")
	}
	operation, requestID = safeOperation(operation), safeRequestID(requestID)
	e = contract(e, operation)
	if mode == ModeJSON || mode == ModeJSONL {
		if b, err := MarshalError(operation, requestID, e); err == nil {
			_, _ = stderr.Write(b)
			return ExitCode(e.Code)
		}
	}
	var sb strings.Builder
	sb.WriteString("unravis: " + Printable(e.Message) + "\n")
	writePlan(&sb, e.Plan)
	if e.Action != "" {
		sb.WriteString("Action: " + Printable(e.Action) + "\n")
	}
	sb.WriteString("Code: " + string(e.Code) + "\n")
	if e.Code == CodeInternal {
		sb.WriteString("Request: " + requestID + "\n") // the support correlation id
	}
	_, _ = io.WriteString(stderr, sb.String())
	return ExitCode(e.Code)
}

// writePlan adds one line for each group of a source plan, as the flags to repeat, and one for each name that is in no group.
func writePlan(sb *strings.Builder, p *audit.BatchPlan) {
	if p == nil {
		return
	}
	for i, group := range p.Batches {
		fmt.Fprintf(sb, "Group %d:", i+1)
		for _, id := range group {
			sb.WriteString(" --source " + Printable(id))
		}
		sb.WriteString("\n")
	}
	for _, issue := range p.Issues {
		why := "no connected source has that id or label"
		if issue.Code == audit.BatchAmbiguousName {
			why = "two or more sources have that label; use the id"
		}
		fmt.Fprintf(sb, "Not in a group: source %d %q: %s\n", issue.Position+1, Printable(issue.Name), why)
	}
}

// Protocol version of the command line against the app (spec D28). A change of major breaks; the owner's minor must be at least ours.
const (
	ProtoMajor = 1
	ProtoMinor = 0
)
