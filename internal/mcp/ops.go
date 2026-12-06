package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OPS-R5 (BL-990, docs/ops/OPS-READER-SPEC.md section 10): four read-only tools that are the MCP door of the one-shot reader
// `unravis ops`: ops_blackbox, ops_coverage, ops_case and ops_audit. They read what this PC's own Unravis recorded (the Blackbox recording
// files, the case files, the recorded case events), exactly as the command line does.
//
// The tools do NOT re-implement the reader. Each call starts the signed command line `unravis.exe ops <verb> ... --json` as a child
// process (the file in the `bin` folder next to this program, never a path from the caller, never PATH) and returns its answer. So every rule
// of the reader holds by construction: the caps (rows, bytes, groups, wall time), the reader slots and the load guard, the audit line (a
// failed audit write fails the call), the marking and scrubbing of text, the refusal of a sealed case. The child gets a fixed argument list
// built from typed, validated input (never a shell, never a string made of the caller's text), a scrubbed environment and no input.
//
// What these tools never do: print the text of a case file or a recording (there is no include-text input; an answer that comes back marked
// "untrusted text" is refused), take a path, a key or a password, or change anything. They exist on the unscoped bridge only (the stdio
// server, the command line and Code Mode): a bridge built with WithSources refuses them. They are limited to one call at a time and
// twelve a minute per process, so a script cannot get a fresh limit by starting another run.

// opScopeRefused is the answer of a scoped bridge. It never repeats what was asked for.
const opScopeRefused = "The ops reader tools are not available to this host. They work only for an AI tool the person runs on this PC."

const (
	opCallsPerMin = 12
	// opMaxOut is the most bytes read from the child. The reader prints at most 2 MiB; the tools lower it (opMaxBytesOut) far below that.
	opMaxOut = 4 << 20
	// opMaxErrOut is the most of the error envelope read from stderr.
	opMaxErrOut = 64 << 10
	// opMaxBytesOut is passed as --max-bytes-out: an answer must fit the frame budget (FrameBudget counts the structured and the text copy).
	opMaxBytesOut = 96 << 10
	opMaxText     = 40
)

// opLimit is the limit state of the ops tools: one call in flight and twelve calls a minute. mu is taken before Bridge.mu, never after.
type opLimit struct {
	mu    sync.Mutex
	busy  bool
	calls []time.Time
}

// opShared is the state of every NewLocal bridge in this process.
var opShared = &opLimit{}

var (
	opGroupPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,31}$`)
	opFilterPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	opCaseIDPattern = regexp.MustCompile(`^[a-z2-7]{26}$`)
)

var opBuckets = map[string]bool{"1m": true, "5m": true, "15m": true, "1h": true}

// opCallTimeout is the longest a call waits for the child: the reader's own wall cap (60 s) and the longest slot wait, with a margin.
// A test shortens it. The seams below are replaced by tests too; none is reachable from a tool argument or the environment.
var opCallTimeout = 90 * time.Second

var (
	// opReaderExe returns the path of the command line to run.
	opReaderExe = defaultOpReaderExe
	// opExec runs the command line with the argument list and returns what it printed (at most opMaxOut bytes) and its exit code.
	opExec = runOpReader
)

// defaultOpReaderExe is <folder of this program>\bin\unravis.exe, and nothing else. Links and junctions are resolved first: the file must be a
// plain file whose real folder is the real "bin" folder next to the real program, so a link on the way cannot lead somewhere else. It does not
// check a signature; the person's install is trusted as far as its folder is (a per-user install can be rewritten by that user's own programs).
func defaultOpReaderExe() (string, error) {
	notFound := coded(CodeBackendUnavailable, "The ops reader (bin\\unravis.exe of this Unravis install) was not found. Install or repair Unravis.")
	self, err := os.Executable()
	if err != nil {
		return "", notFound
	}
	self, err = opResolve(self)
	if err != nil {
		return "", notFound
	}
	dir := filepath.Dir(self)
	candidate := filepath.Join(dir, "bin", "unravis.exe")
	if strings.EqualFold(filepath.Base(dir), "bin") && strings.EqualFold(filepath.Base(self), "unravis.exe") {
		candidate = self // this program is the command line itself
	}
	real, err := opResolve(candidate)
	if err != nil || !strings.EqualFold(real, candidate) {
		return "", notFound // a link or junction on the way
	}
	fi, err := os.Lstat(real)
	if err != nil || !fi.Mode().IsRegular() {
		return "", notFound
	}
	return real, nil
}

// opEnv is the whole environment of the child: the folders Windows itself names and nothing the person or a parent put there.
func opEnv() ([]string, string) { return opTrustedEnv() }

// limitedBuffer keeps at most max bytes and says when it was cut.
type limitedBuffer struct {
	buf []byte
	max int
	cut bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	room := l.max - len(l.buf)
	if room <= 0 {
		l.cut = true
		return len(p), nil
	}
	if len(p) > room {
		l.buf = append(l.buf, p[:room]...)
		l.cut = true
		return len(p), nil
	}
	l.buf = append(l.buf, p...)
	return len(p), nil
}

// runOpReader starts the reader and waits for it. The child has no input, a scrubbed environment, no window and a deadline; its error
// stream is read and thrown away (the answer is the JSON on the output stream, and nothing of stderr is ever returned).
func runOpReader(ctx context.Context, exe string, args []string) ([]byte, int, error) {
	cctx, cancel := context.WithTimeout(ctx, opCallTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, exe, args...) //nolint:gosec // G204: exe is the fixed file next to this program; args are built from validated input
	cmd.Env, cmd.Dir = opEnv()
	cmd.Stdin = nil
	out := &limitedBuffer{max: opMaxOut}
	cmd.Stdout = out
	// The reader prints an answer on stdout and an error envelope (same shape, with "error") on stderr, so both are kept, each capped.
	errOut := &limitedBuffer{max: opMaxErrOut}
	cmd.Stderr = errOut
	cmd.WaitDelay = 2 * time.Second
	opHide(cmd)
	err := cmd.Run()
	if out.cut {
		return nil, 0, coded(CodeResultTooLarge, "The ops reader printed more than this tool accepts. Narrow the window.")
	}
	answer := out.buf
	if len(bytes.TrimSpace(answer)) == 0 && !errOut.cut {
		if e := bytes.TrimSpace(errOut.buf); len(e) > 0 && e[0] == '{' {
			answer = e
		}
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
		return answer, 0, nil
	case ctx.Err() != nil: // the caller gave up; the child was killed, whatever Wait reports
		return nil, 0, ctx.Err()
	case cctx.Err() != nil:
		return nil, 0, coded(CodeDeadlineExceeded, "The ops reader took too long. Narrow the window.")
	case errors.As(err, &exit):
		return answer, exit.ExitCode(), nil
	}
	return nil, 0, coded(CodeBackendUnavailable, "The ops reader could not be started.")
}

// opAcquire takes the one in-flight slot and one of the twelve calls a minute. The returned function gives the slot back.
func (b *Bridge) opAcquire() (func(), error) {
	s := b.op
	s.mu.Lock()
	defer s.mu.Unlock()
	now := b.now()
	kept := s.calls[:0]
	for _, t := range s.calls {
		if now.Sub(t) < time.Minute {
			kept = append(kept, t)
		}
	}
	s.calls = kept
	if s.busy {
		return nil, coded(CodeBusy, "An ops reader call is already running in this MCP session; wait for it to finish.")
	}
	if len(s.calls) >= opCallsPerMin {
		return nil, coded(CodeBusy, "Too many ops reader calls this minute (at most 12); wait and retry.")
	}
	s.busy = true
	s.calls = append(s.calls, now)
	return func() { s.mu.Lock(); s.busy = false; s.mu.Unlock() }, nil
}

func (b *Bridge) opScopeCheck() error {
	if b.scoped {
		return codedWire(CodeInvalidArguments, WirePermissionRequired, opScopeRefused)
	}
	return nil
}

// opArgs is strictArgs, after the scope check: a scoped bridge answers the fixed refusal whatever the arguments are.
func (b *Bridge) opArgs(raw json.RawMessage, target any) error {
	if err := b.opScopeCheck(); err != nil {
		return err
	}
	return strictArgs(raw, target)
}

func opBadArg(words string) error { return coded(CodeInvalidArguments, words) }

// opTime checks one end of a window and returns it as UTC text. The text that was given is never echoed.
func opTime(name, v string) (string, error) {
	if v == "" || len(v) > opMaxText {
		return "", opBadArg(name + " is required: a UTC time like 2026-12-06T10:00:00Z.")
	}
	t, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		return "", opBadArg(name + " must be a UTC time like 2026-12-06T10:00:00Z (RFC 3339 with Z or an offset).")
	}
	return t.UTC().Format(time.RFC3339Nano), nil
}

func opWindow(from, to string) ([]string, error) {
	f, err := opTime("from", from)
	if err != nil {
		return nil, err
	}
	t, err := opTime("to", to)
	if err != nil {
		return nil, err
	}
	return []string{"--from", f, "--to", t}, nil
}

func opFilters(source, kind string) ([]string, error) {
	var out []string
	if source != "" {
		if !opFilterPattern.MatchString(source) {
			return nil, opBadArg("source is at most 64 characters: letters, digits, dot, underscore and dash.")
		}
		out = append(out, "--source", source)
	}
	if kind != "" {
		if !opFilterPattern.MatchString(kind) {
			return nil, opBadArg("kind is at most 64 characters: letters, digits, dot, underscore and dash.")
		}
		out = append(out, "--kind", kind)
	}
	return out, nil
}

// ---- the four tools ----

func (b *Bridge) opsBlackbox(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		From    string   `json:"from"`
		To      string   `json:"to"`
		Groups  []string `json:"groups"`
		Events  bool     `json:"events"`
		Summary bool     `json:"summary"`
	}
	if err := b.opArgs(raw, &in); err != nil {
		return nil, err
	}
	win, err := opWindow(in.From, in.To)
	if err != nil {
		return nil, err
	}
	args := append([]string{"ops", "blackbox"}, win...)
	if len(in.Groups) > 4 {
		return nil, opBadArg("groups: at most 4.")
	}
	seen := map[string]bool{}
	for _, g := range in.Groups {
		if !opGroupPattern.MatchString(g) {
			return nil, opBadArg("groups: each name is letters and digits only, at most 32 characters, as the reader lists them.")
		}
		if seen[g] {
			continue
		}
		seen[g] = true
		args = append(args, "--group", g)
	}
	if in.Events {
		args = append(args, "--events")
	}
	if in.Summary {
		args = append(args, "--summary")
	}
	return b.opRun(ctx, args, false)
}

func (b *Bridge) opsCoverage(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := b.opArgs(raw, &in); err != nil {
		return nil, err
	}
	win, err := opWindow(in.From, in.To)
	if err != nil {
		return nil, err
	}
	return b.opRun(ctx, append([]string{"ops", "coverage"}, win...), false)
}

func (b *Bridge) opsAudit(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		From   string `json:"from"`
		To     string `json:"to"`
		Source string `json:"source"`
		Kind   string `json:"kind"`
	}
	if err := b.opArgs(raw, &in); err != nil {
		return nil, err
	}
	win, err := opWindow(in.From, in.To)
	if err != nil {
		return nil, err
	}
	flt, err := opFilters(in.Source, in.Kind)
	if err != nil {
		return nil, err
	}
	return b.opRun(ctx, append(append([]string{"ops", "audit"}, win...), flt...), false)
}

func (b *Bridge) opsCase(ctx context.Context, raw json.RawMessage) (any, error) {
	var in struct {
		Action string `json:"action"`
		ID     string `json:"id"`
		From   string `json:"from"`
		To     string `json:"to"`
		Bucket string `json:"bucket"`
		Source string `json:"source"`
		Kind   string `json:"kind"`
	}
	if err := b.opArgs(raw, &in); err != nil {
		return nil, err
	}
	// Which inputs each action takes. An input that the action does not take is refused, so a call says what it means.
	given := map[string]bool{"id": in.ID != "", "from": in.From != "", "to": in.To != "", "bucket": in.Bucket != "", "source": in.Source != "", "kind": in.Kind != ""}
	allowed := map[string][]string{
		"list":   {},
		"show":   {"id"},
		"series": {"id", "from", "to", "bucket", "source", "kind"},
		"events": {"id", "from", "to", "source", "kind"},
	}
	ok, known := allowed[in.Action]
	if !known {
		return nil, opBadArg("action must be list, show, series or events.")
	}
	for name, has := range given {
		if has && !containsString(ok, name) {
			return nil, opBadArg("action " + in.Action + " does not take " + name + ".")
		}
	}
	args := []string{"ops", "case", in.Action}
	if in.Action != "list" {
		if !opCaseIDPattern.MatchString(in.ID) {
			return nil, opBadArg("id must be a case id from ops_case with action list: 26 lowercase letters a to z and digits 2 to 7.")
		}
		args = append(args, in.ID)
	}
	if in.Action == "series" || in.Action == "events" {
		win, err := opWindow(in.From, in.To)
		if err != nil {
			return nil, err
		}
		args = append(args, win...)
		flt, err := opFilters(in.Source, in.Kind)
		if err != nil {
			return nil, err
		}
		args = append(args, flt...)
	}
	if in.Action == "series" && in.Bucket != "" {
		if !opBuckets[in.Bucket] {
			return nil, opBadArg("bucket must be 1m, 5m, 15m or 1h.")
		}
		args = append(args, "--bucket", in.Bucket)
	}
	return b.opRun(ctx, args, in.Action == "list" || in.Action == "show")
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ---- running the reader and reading its answer ----

// opEnvelope is what the reader prints with --json. Only these members are read.
type opEnvelope struct {
	Operation string          `json:"operation"`
	Data      json.RawMessage `json:"data"`
	Meta      *struct {
		Coverage      string          `json:"coverage"`
		Truncated     json.RawMessage `json:"truncated"`
		UntrustedText bool            `json:"untrustedText"`
	} `json:"meta"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Action  string `json:"action"`
	} `json:"error"`
}

// opFailure turns the error of the reader into a fixed one. The reader's own messages are fixed words (it never echoes input), but only
// the code is trusted here: the text is ours, with the reader's action sentence added when it is short and plain.
func opFailure(e *struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Action  string `json:"action"`
}) error {
	code, words := CodeInternal, "The ops reader could not answer. Nothing was changed."
	switch e.Code {
	case "INVALID_ARGUMENT":
		code, words = CodeInvalidArguments, "The ops reader refused the request (a window, an id or a filter). "
	case "NOT_FOUND":
		code, words = CodeNotFound, "The ops reader found nothing to read here (no recording, no shared install or no such case). "
	case "PERMISSION_DENIED", "CASE_LOCKED":
		code, words = CodeLocked, "The ops reader may not read this (a sealed case, an untrusted folder or no right to the audit folder). "
	case "INCOMPLETE":
		code, words = CodeBusy, "The ops reader is busy with another read. Try again in a moment. "
	}
	if code != CodeInternal {
		words += opPlain(e.Message)
	}
	return coded(code, strings.TrimSpace(words))
}

// opDropTitles removes every member called title, at any depth.
func opDropTitles(v any) any {
	switch x := v.(type) {
	case map[string]any:
		delete(x, "title")
		for k, e := range x {
			x[k] = opDropTitles(e)
		}
	case []any:
		for i, e := range x {
			x[i] = opDropTitles(e)
		}
	}
	return v
}

// opHasUntrusted says whether any object still carries "untrusted": true.
func opHasUntrusted(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		if t, ok := x["untrusted"].(bool); ok && t {
			return true
		}
		for _, e := range x {
			if opHasUntrusted(e) {
				return true
			}
		}
	case []any:
		for _, e := range x {
			if opHasUntrusted(e) {
				return true
			}
		}
	}
	return false
}

// opPlain keeps a short, plain sentence of the reader (letters, digits and ordinary punctuation, at most 200 bytes) and drops anything else.
func opPlain(s string) string {
	if len(s) > 200 {
		return ""
	}
	for _, r := range s {
		if r < 0x20 || r > 0x7e {
			return ""
		}
	}
	return s
}

// opRun adds the options every call carries, runs the reader and shapes the answer.
func (b *Bridge) opRun(ctx context.Context, args []string, dropTitles bool) (any, error) {
	exe, err := opReaderExe()
	if err != nil {
		return nil, err
	}
	release, err := b.opAcquire()
	if err != nil {
		return nil, err
	}
	defer release()
	args = append(args, "--max-bytes-out", strconv.Itoa(opMaxBytesOut), "--json")
	out, exit, err := opExec(ctx, exe, args)
	if err != nil {
		return nil, err
	}
	var env opEnvelope
	dec := json.NewDecoder(bytes.NewReader(out))
	dec.UseNumber()
	if dec.Decode(&env) != nil || env.Operation == "" {
		return nil, coded(CodeInternal, "The ops reader did not answer in the expected form. Nothing was changed.")
	}
	if env.Error != nil {
		return nil, opFailure(env.Error)
	}
	if exit != 0 && exit != 7 {
		return nil, coded(CodeInternal, "The ops reader could not answer. Nothing was changed.")
	}
	if env.Meta == nil || (env.Meta.UntrustedText && !dropTitles) {
		// These tools never ask for text, so an answer that carries untrusted text is not one they can pass on.
		return nil, coded(CodeInternal, "The ops reader answered with text from a case or a recording, which these tools do not pass on.")
	}
	var data any
	d2 := json.NewDecoder(bytes.NewReader(env.Data))
	d2.UseNumber()
	if len(env.Data) == 0 || d2.Decode(&data) != nil {
		return nil, coded(CodeInternal, "The ops reader did not answer in the expected form. Nothing was changed.")
	}
	if env.Meta.UntrustedText {
		// The reader marks every case list and show untrusted because of the case title, typed by a person. The title is dropped here; if any
		// other text marked untrusted is left, the answer is not passed on.
		data = opDropTitles(data)
		if opHasUntrusted(data) {
			return nil, coded(CodeInternal, "The ops reader answered with text from a case or a recording, which these tools do not pass on.")
		}
	}
	var truncated any
	if len(env.Meta.Truncated) > 0 && string(env.Meta.Truncated) != "null" {
		t2 := json.NewDecoder(bytes.NewReader(env.Meta.Truncated))
		t2.UseNumber()
		_ = t2.Decode(&truncated)
	}
	coverage := env.Meta.Coverage
	if coverage != "complete" && coverage != "partial" {
		coverage = "partial"
	}
	note := "The answer of the one-shot read-only reader `unravis ops` on this PC (data is exactly what the command line prints). coverage partial means a cap cut it: narrow the window or read the caps in truncated; it is not a failure."
	return map[string]any{"operation": env.Operation, "coverage": coverage, "truncated": truncated, "data": data, "note": note}, nil
}

// ---- catalog ----

func opsTools() []map[string]any {
	win := func(what string) map[string]any {
		return map[string]any{"type": "string", "minLength": 20, "maxLength": opMaxText, "description": what}
	}
	from := win("Start of the window, UTC, RFC 3339 like 2026-12-06T10:00:00Z (a zone offset is accepted and converted). Required.")
	to := win("End of the window, UTC, RFC 3339 like 2026-12-06T11:00:00Z. Required. The window is at most 24 hours (7 days with summary) and may not end in the future.")
	filter := func(what string) map[string]any {
		return map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._-]{1,64}$", "description": what}
	}
	common := " Read-only: it reads the recording and case files of this PC and changes nothing. It starts the signed command line `unravis ops` and returns its answer, so the reader's caps, its audit line and its marking of text all apply. The answer holds numbers and fixed words only: no text of a case or a recording, no path, no address, no key. coverage partial means a cap cut the answer (narrow the window); busy means another read is running. At most one call at a time and twelve a minute."
	defs := []struct {
		name, description string
		schema            map[string]any
	}{
		{"ops_blackbox", "Live query. Reads the Blackbox recording of this PC for a window: one row per sample with values by group (cpu, memory, disk, network and more), the gaps in the recording, or with summary the count, min, max and average of each figure; with events the counts of Windows event ids." + common,
			object(map[string]any{
				"from": from, "to": to,
				"groups":  map[string]any{"type": "array", "maxItems": 4, "items": map[string]any{"type": "string", "pattern": "^[A-Za-z][A-Za-z0-9]{0,31}$"}, "description": "The groups of the sample to read, at most 4 (for example cpu, memory, disk, network, procs, sqlHost). Without it: cpu, memory, disk and network. An unknown name is refused."},
				"events":  map[string]any{"type": "boolean", "description": "true lists the events recorded in the window (counts of Windows event ids and recorder notes; no message text). Default false."},
				"summary": map[string]any{"type": "boolean", "description": "true gives count, min, max and average per figure over the window instead of rows; the window may then be up to 7 days. Default false."},
			}, "from", "to")},
		{"ops_coverage", "Live query. What this PC's Blackbox recorded in a window, per data type: whether it is recorded, first and last record, lag, gaps and whether it is stale. Use it before ops_blackbox to know what exists." + common,
			object(map[string]any{"from": from, "to": to}, "from", "to")},
		{"ops_case", "Live query. The case files of this PC's shared install, by action. list: every case with its state and kind; locked cases are listed as locked. show: one case (times, counts, history; titles typed by people are never sent; a sealed case answers locked and nothing else). series: the events of a case counted per time bucket and source over a window. events: the events of a case in a window, with fixed words and numbers only. Only a case sealed with the machine key can be read; a case that the app has open answers case-in-use as a partial answer." + common,
			object(map[string]any{
				"action": map[string]any{"type": "string", "enum": []string{"list", "show", "series", "events"}, "description": "What to read: list, show, series or events."},
				"id":     map[string]any{"type": "string", "pattern": "^[a-z2-7]{26}$", "description": "Case id from action list (26 lowercase letters a to z and digits 2 to 7). Required for show, series and events; not allowed for list."},
				"from":   from, "to": to,
				"bucket": map[string]any{"type": "string", "enum": []string{"1m", "5m", "15m", "1h"}, "description": "Bucket of action series: 1m, 5m (default), 15m or 1h. Only for series."},
				"source": filter("Keep only the events of that exact source (letters, digits, dot, underscore, dash; at most 64). Only for series and events."),
				"kind":   filter("Keep only the events of that exact kind (same characters). Only for series and events."),
			}, "action")},
		{"ops_audit", "Live query. The recorded audit: the events of all readable cases of this PC's shared install in a window, merged by time, with the outcome per case (read, locked, in-use, archived, unreadable). The newest 20 cases are looked at." + common,
			object(map[string]any{
				"from": from, "to": to,
				"source": filter("Keep only the events of that exact source (letters, digits, dot, underscore, dash; at most 64)."),
				"kind":   filter("Keep only the events of that exact kind (same characters)."),
			}, "from", "to")},
	}
	out := make([]map[string]any, 0, len(defs))
	for _, d := range defs {
		out = append(out, map[string]any{"name": d.name, "description": d.description, "inputSchema": d.schema, "annotations": map[string]any{"readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false}})
	}
	return out
}

// opsOutputTypes are the top-level fields of every ops tool's answer. data is the reader's own data object, exactly as the command line
// prints it (its fields are documented by `unravis ops <verb> --help` and the schemas of the command line).
var opsOutputTypes = map[string]any{
	"operation": jsonType("string"), "coverage": jsonType("string"), "truncated": jsonType("array", "null", "object"), "data": jsonType("object"), "note": jsonType("string"),
}

// opsShape is the envelope shape of an ops tool: nothing is dropped (the reader's own byte cap keeps an answer inside the frame budget) and
// no path holds text from audit data (the tools refuse an answer that carries untrusted text).
var opsShape = shape{stable: []string{"operation", "coverage", "truncated", "data", "note"}}
