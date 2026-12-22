package clisrv

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/remote/audit"
)

// The Servers pull door (BL-955, GAP-28): the owner side of 'unravis servers pull', 'pulls', 'pull-status' and 'pull-discard'.
//
// A pull copies files from a server onto this PC, so it is the one Servers step that writes. It is never an MCP tool and never a Code Mode
// function (the matrix denies both): the four operations run on the dashboard handler in this process through InternalCall, which reaches
// exactly four route shapes, and which carries the actor "cli" in the Go context of the request (audit.WithActor), so the route writes a
// "cli" audit line for the start, for every file read, for the finish and for a stop. A client header is never read for the actor.
//
// The pull itself is the Servers screen's: the same route starts the same job, with the screen's limits (512 MiB a file, 4 GiB and 2000
// files a job), resume from the last complete chunk, the hash check of every file and the scrub of secrets before a byte reaches disk. The
// job runs on the dashboard in the background, so these operations return at once and the person follows it with pull-status.

// The four route shapes of InternalCall. The server id and the job id are the real formats (internal/remote/registry, internal/server).
const (
	srvIDPart  = `srv-[0-9a-f]{24}`
	srvJobPart = `job-[0-9a-f]{16}`
)

var (
	srvPullsPath   = regexp.MustCompile(`^/api/servers/` + srvIDPart + `/pulls$`)
	srvPullPath    = regexp.MustCompile(`^/api/servers/` + srvIDPart + `/pulls/` + srvJobPart + `$`)
	srvIDRE        = regexp.MustCompile(`^` + srvIDPart + `$`)
	srvJobRE       = regexp.MustCompile(`^` + srvJobPart + `$`)
	srvMachineRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	srvPullKindSet = map[string]bool{"blackbox": true, "iis": true, "redis": true, "sqlserver": true, "applog": true}
)

const (
	srvMaxSinceHours = 24 * 366
	srvMaxDirText    = 500
	srvMaxPattern    = 200
	srvMaxFileRows   = 200
	srvMaxSkipRows   = 100
	srvMaxText       = 260
)

// InternalCall runs one request on the dashboard handler in this process and returns the status and the body (at most MaxResponseBytes).
// It runs only the shapes of allowedServersCall, and it sets the actor "cli" on the request's context.
type InternalCall func(ctx context.Context, method, path string, body []byte) (status int, respBody []byte, err error)

// allowedServersCall says whether method and path are one of the four shapes (and the MongoDB version accept, BL-AUD-061): start a pull, list the pulls, read one, and stop one. (The
// dry run asks for the plan through the read-only 'servers.plan' operation, not through this door.) Nothing else reaches the handler: not another Servers route, not a query, not a file download.
func allowedServersCall(method, path string) bool {
	switch method {
	case http.MethodPost:
		return srvPullsPath.MatchString(path) || path == mongoVersionsAcceptPath
	case http.MethodGet:
		return srvPullsPath.MatchString(path) || srvPullPath.MatchString(path)
	case http.MethodDelete:
		return srvPullPath.MatchString(path)
	}
	return false
}

// NewInternalCall builds an InternalCall over the dashboard handler. token is the dashboard's own session token, which never leaves this
// process. A path outside the four shapes is refused before the handler runs (TestInternalCallAllowlist).
func NewInternalCall(h http.Handler, token string) InternalCall {
	return func(ctx context.Context, method, path string, body []byte) (status int, respBody []byte, err error) {
		if !allowedServersCall(method, path) {
			return 0, nil, errNotAllowed
		}
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
		defer func() {
			if p := recover(); p != nil { // a handler that panics must not take the owner down
				status, respBody, err = 0, nil, errHandler
			}
		}()
		// The actor rides in the context: only code in this process can put it there. It is set here, once, for every request of this door.
		req, rerr := http.NewRequestWithContext(audit.WithActor(ctx, audit.ActorCLI), method, "http://127.0.0.1"+path, bytes.NewReader(body))
		if rerr != nil {
			return 0, nil, errNotAllowed
		}
		req.Header.Set("X-Audit-Token", token)
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("User-Agent", "unravis-mcp") // an update waits for a command that is running
		req.RemoteAddr = "127.0.0.1:0"
		req.RequestURI = req.URL.RequestURI()
		rec := &capture{header: http.Header{}, status: http.StatusOK}
		h.ServeHTTP(rec, req)
		if err := ctx.Err(); err != nil {
			return 0, nil, err
		}
		if rec.over {
			return 0, nil, errTooLarge
		}
		return rec.status, rec.body.Bytes(), nil
	}
}

// ---- the four operations ----

type pullStartIn struct {
	ID         string `json:"id"`
	Machine    string `json:"machine"`
	Kind       string `json:"kind"`
	Dir        string `json:"dir"`
	Pattern    string `json:"pattern"`
	SinceHours int    `json:"sinceHours"`
	From       string `json:"from"`
	To         string `json:"to"`
	Resume     string `json:"resume"`
	Fresh      bool   `json:"fresh"`
}

type pullJobIn struct {
	ID  string `json:"id"`
	Job string `json:"job"`
}

type pullListIn struct {
	ID string `json:"id"`
}

// RunServersWrite runs one of the four operations without the matrix gate, so a test can call it directly. op is servers.pull,
// servers.pulls, servers.pull.status or servers.pull.discard. It never uses the MCP backend: a pull cannot reach an MCP tool.
func RunServersWrite(ctx context.Context, call InternalCall, op string, args json.RawMessage) (any, *clicore.Error) {
	if call == nil {
		return nil, clicore.NewError(clicore.CodeEndpointUnavailable, "Pulling from a server is not available in this app.", "")
	}
	switch op {
	case "servers.pull":
		return pullStart(ctx, call, args)
	case "servers.pulls":
		return pullList(ctx, call, args)
	case "servers.pull.status":
		return pullStatus(ctx, call, args)
	case "servers.pull.discard":
		return pullDiscard(ctx, call, args)
	}
	return nil, clicore.NewError(clicore.CodeUnknownOperation, "That is not a Servers pull operation.", "")
}

func (s *server) serversWrite(ctx context.Context, op string, args json.RawMessage) (any, *clicore.Error) {
	return RunServersWrite(ctx, s.d.InternalCall, op, args)
}

func badServerID() *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, "The server id is a saved server's id: srv- and 24 hexadecimal characters ('unravis servers list' shows it).", "")
}

func badJobID() *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, "The pull id is job- and 16 hexadecimal characters ('unravis servers pulls' shows it).", "")
}

// plainText says a typed value is short and has no control character.
func plainText(name, v string, max int, required bool) *clicore.Error {
	if required && strings.TrimSpace(v) == "" {
		return clicore.NewError(clicore.CodeInvalidArgument, name+" is required.", "")
	}
	if utf8.RuneCountInString(v) > max || strings.IndexFunc(v, unicode.IsControl) >= 0 || !utf8.ValidString(v) {
		return clicore.NewError(clicore.CodeInvalidArgument, name+" must be plain text of at most "+itoa(max)+" characters.", "")
	}
	return nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func pullStart(ctx context.Context, call InternalCall, args json.RawMessage) (any, *clicore.Error) {
	var in pullStartIn
	if e := decodeStrict(args, &in); e != nil {
		return nil, e
	}
	if !srvIDRE.MatchString(in.ID) {
		return nil, badServerID()
	}
	if !srvPullKindSet[in.Kind] {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "kind must be one of: blackbox, iis, redis, sqlserver, applog.", "")
	}
	for _, c := range []*clicore.Error{
		plainText("dir", in.Dir, srvMaxDirText, true), plainText("pattern", in.Pattern, srvMaxPattern, false),
	} {
		if c != nil {
			return nil, c
		}
	}
	if in.Machine != "" && !srvMachineRE.MatchString(in.Machine) {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "machine must be a Salt machine id from 'unravis servers list'.", "")
	}
	if in.SinceHours < 0 || in.SinceHours > srvMaxSinceHours {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "sinceHours must be 0 (no limit) to 8784 (366 days).", "")
	}
	if in.Resume != "" && !srvJobRE.MatchString(in.Resume) {
		return nil, badJobID()
	}
	if (in.From != "") != (in.To != "") || (in.From != "" && in.SinceHours != 0) {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "Give both from and to (UTC, like 2026-12-06T10:00:00Z) and no sinceHours, or only sinceHours.", "")
	}
	for _, c := range []*clicore.Error{plainText("from", in.From, 40, false), plainText("to", in.To, 40, false)} {
		if c != nil {
			return nil, c
		}
	}
	// The body is built here from the fields above: nothing the caller sent goes on as it is.
	body, err := json.Marshal(map[string]any{"machine": in.Machine, "kind": in.Kind, "dir": in.Dir, "pattern": in.Pattern, "sinceHours": in.SinceHours,
		"from": in.From, "to": in.To, "resume": in.Resume, "fresh": in.Fresh})
	if err != nil {
		return nil, clicore.NewError(clicore.CodeInternal, "The request could not be built.", "")
	}
	st, resp, e := doServersCall(ctx, call, http.MethodPost, "/api/servers/"+in.ID+"/pulls", body)
	if e != nil {
		return nil, e
	}
	if st != http.StatusAccepted {
		return nil, pullFailure(st, resp)
	}
	return readJob(resp)
}

func pullList(ctx context.Context, call InternalCall, args json.RawMessage) (any, *clicore.Error) {
	var in pullListIn
	if e := decodeStrict(args, &in); e != nil {
		return nil, e
	}
	if !srvIDRE.MatchString(in.ID) {
		return nil, badServerID()
	}
	st, resp, e := doServersCall(ctx, call, http.MethodGet, "/api/servers/"+in.ID+"/pulls", nil)
	if e != nil {
		return nil, e
	}
	if st != http.StatusOK {
		return nil, pullFailure(st, resp)
	}
	var wire struct {
		Items []json.RawMessage `json:"items"`
	}
	if json.Unmarshal(resp, &wire) != nil || wire.Items == nil {
		return nil, notUnderstood()
	}
	out := struct {
		ID        string    `json:"id"`
		Items     []PullJob `json:"items"`
		Total     int       `json:"total"`
		Truncated bool      `json:"truncated"`
		Note      string    `json:"note"`
	}{ID: in.ID, Items: []PullJob{}, Total: len(wire.Items), Note: pullsNote}
	for _, raw := range wire.Items {
		if len(out.Items) == 30 {
			out.Truncated = true
			break
		}
		job, e := readJob(raw)
		if e != nil {
			return nil, e
		}
		j := job.(PullJob)
		j.Result = nil // a list is a summary (FileCount stays): the files of a pull are in pull-status
		out.Items = append(out.Items, j)
	}
	return out, nil
}

func pullStatus(ctx context.Context, call InternalCall, args json.RawMessage) (any, *clicore.Error) {
	in, e := decodeJobIn(args)
	if e != nil {
		return nil, e
	}
	st, resp, e := doServersCall(ctx, call, http.MethodGet, "/api/servers/"+in.ID+"/pulls/"+in.Job, nil)
	if e != nil {
		return nil, e
	}
	if st != http.StatusOK {
		return nil, pullFailure(st, resp)
	}
	return readJob(resp)
}

// pullDiscard stops a running pull. The files already copied stay where they are: the pull can be resumed (servers pull --resume JOB) or
// its files used as they are. Nothing is deleted.
func pullDiscard(ctx context.Context, call InternalCall, args json.RawMessage) (any, *clicore.Error) {
	in, e := decodeJobIn(args)
	if e != nil {
		return nil, e
	}
	st, resp, e := doServersCall(ctx, call, http.MethodDelete, "/api/servers/"+in.ID+"/pulls/"+in.Job, nil)
	if e != nil {
		return nil, e
	}
	if st != http.StatusNoContent && st != http.StatusOK {
		return nil, pullFailure(st, resp)
	}
	return struct {
		ID      string `json:"id"`
		Job     string `json:"job"`
		Stopped bool   `json:"stopRequested"`
		Note    string `json:"note"`
	}{in.ID, in.Job, true, "The stop was asked for. Files already copied stay on this PC and nothing was deleted; the pull can be carried on with 'unravis servers pull --resume'. Run 'unravis servers pull-status' to see it stopped."}, nil
}

func decodeJobIn(args json.RawMessage) (pullJobIn, *clicore.Error) {
	var in pullJobIn
	if e := decodeStrict(args, &in); e != nil {
		return in, e
	}
	if !srvIDRE.MatchString(in.ID) {
		return in, badServerID()
	}
	if !srvJobRE.MatchString(in.Job) {
		return in, badJobID()
	}
	return in, nil
}

func doServersCall(ctx context.Context, call InternalCall, method, path string, body []byte) (int, []byte, *clicore.Error) {
	status, resp, err := call(ctx, method, path, body)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return 0, nil, ctxError(ctx)
		case err == errTooLarge:
			return 0, nil, clicore.NewErrorAfterWork(clicore.CodeResultTooLarge, "The result is larger than 16 MiB.", "")
		}
		return 0, nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The Servers call failed.", "")
	}
	return status, resp, nil
}

func notUnderstood() *clicore.Error {
	return clicore.NewErrorAfterWork(clicore.CodeInternal, "The app gave an answer this command line does not understand.", "")
}

// pullFailure turns a failing answer of the route into fixed text. The text and the body of the answer are never copied: only the reason
// (a word the route chooses from a fixed list) is read, and only a reason in the table counts.
func pullFailure(status int, body []byte) *clicore.Error {
	var f struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(body, &f)
	r, ok := pullReasons[f.Reason]
	if !ok {
		switch status {
		case http.StatusNotFound:
			r = pullReasons["not-listed"]
		case http.StatusTooManyRequests:
			r = pullReasons["rate"]
		case http.StatusServiceUnavailable:
			r = pullReasons["unavailable"]
		default:
			r = pullReasons["failed"]
		}
	}
	e := clicore.NewErrorAfterWork(r.code, r.text, r.action)
	if r.code == clicore.CodeOwnerBusy {
		e.Retryable = true
	}
	return e
}

type pullReason struct {
	code         clicore.Code
	text, action string
}

// pullReasons are the reasons the Servers routes give, in our own words. Nothing a server or a driver wrote is repeated.
var pullReasons = map[string]pullReason{
	"unavailable":        {clicore.CodeEndpointUnavailable, "Servers are not available here: this Unravis has no server list, or it could not be opened.", "Open Servers in the Unravis app."},
	"list-unavailable":   {clicore.CodeEndpointUnavailable, "The saved server list could not be opened.", "Open Servers in the Unravis app to see why."},
	"list-damaged":       {clicore.CodeEndpointUnavailable, "The saved server list is damaged and was left as it is.", "Open Servers in the Unravis app to restore it."},
	"not-listed":         {clicore.CodeNotFound, "No saved server or pull has that id. Nothing was started.", "Run 'unravis servers list' for the servers and 'unravis servers pulls' for the pulls (the app lists the pulls it has run since it started)."},
	"busy":               {clicore.CodeOwnerBusy, "A pull is already running on this server. Nothing was started.", "Wait for it to finish ('unravis servers pull-status'), or stop it with 'unravis servers pull-discard'."},
	"need-host-key":      {clicore.CodeUpstreamUnavailable, "This server's host key has not been checked yet, so nothing was copied.", "Open Servers in the Unravis app, compare the key and pin it."},
	"host-key-changed":   {clicore.CodeUpstreamUnavailable, "The server now shows a different host key than the one pinned, so nothing was copied.", "Open Servers in the Unravis app and compare the new key with whoever runs the server."},
	"need-machine":       {clicore.CodeInvalidArgument, "This server is reached through a Salt master and lists more than one machine. Say which one with --machine.", ""},
	"machine-not-listed": {clicore.CodeInvalidArgument, "That machine is not on this server's list.", "Use one of the machines 'unravis servers list' shows."},
	"machine-offline":    {clicore.CodeUpstreamUnavailable, "That machine did not answer through the Salt master. Nothing was copied.", "Check that it is on and connected, then run the pull again."},
	"no-salt":            {clicore.CodeInvalidArgument, "This server is not set up to be read through a Salt master, so --machine cannot be used.", ""},
	"no-ssh":             {clicore.CodeInvalidArgument, "This server has no SSH or Salt connection saved, so there is nothing to pull.", "Add one in the Servers screen."},
	"folder-not-allowed": {clicore.CodeInvalidArgument, "That folder is not on this server's list for that kind of log. Nothing was started.", "Use a folder 'unravis servers list' shows under FOLDER, for the same kind."},
	"not-allowed":        {clicore.CodeInvalidArgument, "That path is not allowed: it is outside the folders saved for this server. Nothing was started.", ""},
	"too-large":          {clicore.CodeInvalidArgument, "That is more than one pull may take (512 MiB a file, 4 GiB and 2000 files a job). Nothing was started.", "Narrow it with --since-hours or --pattern."},
	"invalid":            {clicore.CodeInvalidArgument, "That request is not valid. Check --dir, --kind, --pattern, --since-hours and --resume.", ""},
	"rate":               {clicore.CodeOwnerBusy, "Too many tries in a minute. Nothing was started.", "Wait a minute and run it again."},
	"sign-in":            {clicore.CodeUpstreamUnavailable, "The server did not accept the saved sign-in. Nothing was copied.", "Open Servers in the Unravis app and check the user and the key or password."},
	"unreachable":        {clicore.CodeUpstreamUnavailable, "Could not reach the server. Nothing was copied.", "Check the address, and connect to the VPN or office network first if it needs one."},
	"timeout":            {clicore.CodeTimeout, "The server took too long to answer.", ""},
	"not-running":        {clicore.CodeInvalidArgument, "That pull is not running any more, so there was nothing to stop. Nothing was changed.", "Run 'unravis servers pull-status' to see how it ended."},
	"failed":             {clicore.CodeInternal, "Something went wrong. Nothing was changed on the server.", ""},
}

// ---- what the operations return: a field allow-list ----

const pullsNote = "These are the pulls the app has run since it was started: the app keeps this list in memory, so a pull from before the last start is not listed here (its files are still on this PC). The list shows the newest 30."

// PullJob is one pull as the command line shows it. A field the dashboard adds later does not reach the command line until it is named
// here. No path on this PC is shown, and no server-supplied text other than file names and the failure words of the route, cleaned.
type PullJob struct {
	ID         string        `json:"id"`
	Server     string        `json:"server"`
	Machine    string        `json:"machine,omitempty"`
	Kind       string        `json:"kind"`
	Dir        string        `json:"dir"`
	State      string        `json:"state"`
	StopReason string        `json:"stopReason,omitempty"`
	Started    *time.Time    `json:"started,omitempty"`
	Finished   *time.Time    `json:"finished,omitempty"`
	Progress   *PullProgress `json:"progress,omitempty"`
	Result     *PullResult   `json:"result,omitempty"`
	Failure    *PullFailure  `json:"failure,omitempty"`
	// FileCount is the number of files of a finished pull; it is the only part of the result a list keeps.
	FileCount    int    `json:"fileCount,omitempty"`
	BlackboxName string `json:"blackboxName,omitempty"`
	BlackboxNote string `json:"blackboxNote,omitempty"`
}

// PullProgress is how far a running pull has come.
type PullProgress struct {
	File         string       `json:"file,omitempty"`
	FilesTotal   int          `json:"filesTotal"`
	FilesDone    int          `json:"filesDone"`
	FilesFailed  int          `json:"filesFailed"`
	PlanBytes    int64        `json:"planBytes"`
	BytesDone    int64        `json:"bytesDone"`
	BytesPerSec  float64      `json:"bytesPerSec"`
	QuietSeconds int          `json:"quietSeconds"`
	Active       []PullActive `json:"active"`
}

// PullActive is one file being copied now.
type PullActive struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	Size  int64  `json:"size"`
}

// PullResult is what a finished or stopped pull copied.
type PullResult struct {
	BytesCopied  int64      `json:"bytesCopied"`
	ReusedFiles  int        `json:"reusedFiles,omitempty"`
	ReusedBytes  int64      `json:"reusedBytes,omitempty"`
	Interrupted  bool       `json:"interrupted"`
	FileCount    int        `json:"fileCount"`
	Files        []PullFile `json:"files"`
	SkippedCount int        `json:"skippedCount"`
	Skipped      []PullSkip `json:"skipped"`
	Truncated    bool       `json:"truncated"`
}

// PullFile is the outcome of one file: the hash check and the scrub are in it.
type PullFile struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	RawBytes int64  `json:"rawBytes"`
	OutBytes int64  `json:"outBytes"`
	SHA256   string `json:"sha256,omitempty"`
	Verified bool   `json:"verified"`
	Changed  bool   `json:"changedWhileCopying,omitempty"`
	Scrubbed int    `json:"linesScrubbed"`
	Dropped  int    `json:"linesDropped"`
	Reused   bool   `json:"reused,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Note     string `json:"note,omitempty"`
}

// PullSkip is a file a pull left out, with the plain reason.
type PullSkip struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// PullFailure is why a pull failed, in the route's own fixed words.
type PullFailure struct {
	Reason string `json:"reason"`
	Text   string `json:"text"`
}

// readJob reads the job view of the route into the allow-list.
func readJob(raw []byte) (any, *clicore.Error) {
	var w struct {
		ID         string     `json:"id"`
		Server     string     `json:"server"`
		Machine    string     `json:"machine"`
		Kind       string     `json:"kind"`
		Dir        string     `json:"dir"`
		State      string     `json:"state"`
		StopReason string     `json:"stopReason"`
		Started    *time.Time `json:"started"`
		Finished   *time.Time `json:"finished"`
		Progress   *struct {
			File         string       `json:"file"`
			FilesTotal   int          `json:"filesTotal"`
			FilesDone    int          `json:"filesDone"`
			FilesFailed  int          `json:"filesFailed"`
			PlanBytes    int64        `json:"planBytes"`
			BytesDone    int64        `json:"bytesDone"`
			BytesPerSec  float64      `json:"bytesPerSec"`
			QuietSeconds int          `json:"quietSeconds"`
			Active       []PullActive `json:"active"`
		} `json:"progress"`
		Result *struct {
			Bytes       int64 `json:"bytesCopied"`
			ReusedFiles int   `json:"reusedFiles"`
			ReusedBytes int64 `json:"reusedBytes"`
			Interrupted bool  `json:"interrupted"`
			Files       []struct {
				Name     string `json:"name"`
				Status   string `json:"status"`
				RawBytes int64  `json:"rawBytes"`
				OutBytes int64  `json:"outBytes"`
				SHA256   string `json:"sha256"`
				Verified bool   `json:"verified"`
				Changed  bool   `json:"changedWhileCopying"`
				Scrubbed int    `json:"linesScrubbed"`
				Dropped  int    `json:"linesDropped"`
				Reused   bool   `json:"reused"`
				Reason   string `json:"reason"`
				Note     string `json:"note"`
			} `json:"files"`
			Skipped []PullSkip `json:"skipped"`
		} `json:"result"`
		Failure *struct {
			Reason string `json:"reason"`
		} `json:"failure"`
		BlackboxName string `json:"blackboxName"`
		BlackboxNote string `json:"blackboxNote"`
	}
	if json.Unmarshal(raw, &w) != nil || !srvJobRE.MatchString(w.ID) || w.State == "" {
		return nil, notUnderstood()
	}
	j := PullJob{ID: w.ID, Server: w.Server, Machine: plain(w.Machine), Kind: plain(w.Kind), Dir: plain(w.Dir), State: plain(w.State), StopReason: plain(w.StopReason),
		Started: utcTime(w.Started), Finished: utcTime(w.Finished), BlackboxName: plain(w.BlackboxName), BlackboxNote: plain(w.BlackboxNote)}
	if p := w.Progress; p != nil {
		pp := &PullProgress{File: plain(p.File), FilesTotal: p.FilesTotal, FilesDone: p.FilesDone, FilesFailed: p.FilesFailed, PlanBytes: p.PlanBytes,
			BytesDone: p.BytesDone, BytesPerSec: p.BytesPerSec, QuietSeconds: p.QuietSeconds, Active: []PullActive{}}
		for _, a := range p.Active {
			if len(pp.Active) == 3 {
				break
			}
			pp.Active = append(pp.Active, PullActive{Name: plain(a.Name), Bytes: a.Bytes, Size: a.Size})
		}
		j.Progress = pp
	}
	if r := w.Result; r != nil {
		res := &PullResult{BytesCopied: r.Bytes, ReusedFiles: r.ReusedFiles, ReusedBytes: r.ReusedBytes, Interrupted: r.Interrupted, FileCount: len(r.Files),
			Files: []PullFile{}, SkippedCount: len(r.Skipped), Skipped: []PullSkip{}}
		for _, f := range r.Files {
			if len(res.Files) == srvMaxFileRows {
				res.Truncated = true
				break
			}
			res.Files = append(res.Files, PullFile{Name: plain(f.Name), Status: plain(f.Status), RawBytes: f.RawBytes, OutBytes: f.OutBytes, SHA256: plain(f.SHA256),
				Verified: f.Verified, Changed: f.Changed, Scrubbed: f.Scrubbed, Dropped: f.Dropped, Reused: f.Reused, Reason: plain(f.Reason), Note: plain(f.Note)})
		}
		for _, s := range r.Skipped {
			if len(res.Skipped) == srvMaxSkipRows {
				res.Truncated = true
				break
			}
			res.Skipped = append(res.Skipped, PullSkip{Name: plain(s.Name), Reason: plain(s.Reason)})
		}
		j.Result = res
		j.FileCount = res.FileCount
	}
	if f := w.Failure; f != nil {
		r, ok := pullReasons[f.Reason]
		if !ok {
			r = pullReasons["failed"]
		}
		j.Failure = &PullFailure{Reason: plain(f.Reason), Text: r.text}
		if r.action != "" {
			j.Failure.Text += " " + r.action
		}
	}
	return j, nil
}

func utcTime(t *time.Time) *time.Time {
	if t == nil || t.IsZero() {
		return nil
	}
	u := t.UTC()
	return &u
}

// plain removes what must not reach a terminal or a reader as text: control characters and format characters, and cuts a long name.
func plain(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > srvMaxText {
		s = string([]rune(s)[:srvMaxText])
	}
	return s
}
