package clisrv

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/hosts"
	"api-audit-explorer/internal/remote/audit"
)

// The case writes (BL-954): the owner side of 'unravis cases create|close|reopen' and 'unravis import check|run'.
//
// They are the command line of a person and nothing else: the matrix denies them to MCP, Code Mode and automation, which only get a plan
// (the MCP tool cases_plan writes nothing). Each runs on the dashboard handler in this process through InternalCase, which reaches exactly
// the create, close, reopen, import check, import and import job routes and the computer list, so the checks, the gates and the locks are the screen's. No key
// is ever taken, sent or printed: a case that needs its own key is refused and opened in the app.
//
// Every write needs "apply": true (the command line sends it only with --yes) and writes two lines to the hash-chained cases audit log,
// one before the change and one with the outcome, both naming the actor "cli". Without a log, or when the first line cannot be written,
// nothing is changed. A line holds the case id and counts only: never a title, a file name or a path.

// CaseAudit is the audit log of the case writes (an audit.Log).
type CaseAudit interface{ Append(audit.Record) error }

// InternalCase runs one case request on the dashboard handler in this process. expect is the X-Expect-State header, or the If-Match tag
// of the computer list on /api/hosts ("" for none).
type InternalCase func(ctx context.Context, method, path, expect, contentType string, body io.Reader) (status int, respBody []byte, err error)

const (
	caseIDPart = `[a-z2-7]{26}`
	// ImportDeadline is how long an import check or run may take when the command names no deadline.
	ImportDeadline = 30 * time.Minute

	hostsPath      = "/api/hosts"
	newComputerWhy = "adds this computer to the app's computer list"
	maxImportFiles = 200
	caseAuditName  = "cases"
)

var (
	caseMovePath   = regexp.MustCompile(`^/api/cases/` + caseIDPart + `/(close|reopen)$`)
	caseCheckPath  = regexp.MustCompile(`^/api/cases/` + caseIDPart + `/imports/check$`)
	caseImportPath = regexp.MustCompile(`^/api/cases/` + caseIDPart + `/imports$`)
	caseJobPath    = regexp.MustCompile(`^/api/cases/` + caseIDPart + `/imports/jobs/[0-9a-f]{32}$`)
)

// allowedCaseCall says whether method and path are one of the shapes of InternalCase. Not allowed: archive, erase, keys, stopping a job,
// a preview, or any query but the ones of a background import.
func allowedCaseCall(method, path string) bool {
	u, err := url.ParseRequestURI(path)
	if err != nil || u.Host != "" || u.Fragment != "" || u.EscapedPath() != u.Path {
		return false
	}
	if u.RawQuery == "" && !u.ForceQuery && allowedParityCall(method, u.Path) {
		return true
	}
	switch {
	case method == http.MethodGet:
		return u.RawQuery == "" && !u.ForceQuery && (caseJobPath.MatchString(u.Path) || u.Path == hostsPath)
	case method == http.MethodPut:
		return u.RawQuery == "" && !u.ForceQuery && u.Path == hostsPath
	case method != http.MethodPost:
		return false
	case caseImportPath.MatchString(u.Path):
		q, qerr := url.ParseQuery(u.RawQuery)
		if qerr != nil || q.Get("async") != "1" {
			return false
		}
		for k, v := range q {
			if len(v) != 1 || (k != "async" && k != "importer" && k != "host" && k != "s.year") {
				return false
			}
		}
		return true
	}
	return u.RawQuery == "" && !u.ForceQuery && (u.Path == "/api/cases" || caseMovePath.MatchString(u.Path) || caseCheckPath.MatchString(u.Path))
}

// NewInternalCase builds an InternalCase over the dashboard handler. token is the dashboard's own session token, which never leaves this
// process. A request outside allowedCaseCall is refused before the handler runs.
func NewInternalCase(h http.Handler, token string) InternalCase {
	return func(ctx context.Context, method, path, expect, contentType string, body io.Reader) (status int, respBody []byte, err error) {
		if !allowedCaseCall(method, path) {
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
		req, rerr := http.NewRequestWithContext(audit.WithActor(ctx, audit.ActorCLI), method, "http://127.0.0.1"+path, body)
		if rerr != nil {
			return 0, nil, errNotAllowed
		}
		req.Header.Set("X-Audit-Token", token)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if expect != "" {
			header := "X-Expect-State"
			if path == hostsPath {
				header = "If-Match"
			}
			req.Header.Set(header, expect)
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

// ---- shared ----

// CaseChange is the answer of create, close and reopen. Applied false is a dry run: nothing was changed.
type CaseChange struct {
	Action  string `json:"action"`
	Applied bool   `json:"applied"`
	ID      string `json:"id,omitempty"`
	Title   string `json:"title"`
	// State is the case's state now: before the change on a dry run, after it when applied.
	State string `json:"state,omitempty"`
}

func (s *server) caseDo(ctx context.Context, method, path, expect, contentType string, body io.Reader) (int, []byte, *clicore.Error) {
	if s.d.InternalCase == nil {
		return 0, nil, clicore.NewError(clicore.CodeEndpointUnavailable, "Changing cases is not available in this app.", "")
	}
	status, resp, err := s.d.InternalCase(ctx, method, path, expect, contentType, body)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctxError(ctx)
		}
		return 0, nil, clicore.NewErrorAfterWork(clicore.CodeInternal, "The case store failed.", "Run 'unravis cases list' to see what happened.")
	}
	return status, resp, nil
}

func reasonOf(body []byte) string {
	var f struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(body, &f)
	return f.Reason
}

// caseRefusal maps a refusal of a case write to fixed text. Only the reason is read, against a closed list; the body is never copied.
func caseRefusal(status int, body []byte) *clicore.Error {
	reason := reasonOf(body)
	switch {
	case reason == "locked":
		return clicore.NewErrorAfterWork(clicore.CodeCaseLocked, "Unravis is locked. Nothing was changed.", "Unlock Unravis in the app, then run the command again.")
	case status == http.StatusLocked || status == http.StatusUnauthorized:
		return clicore.NewErrorAfterWork(clicore.CodeCaseLocked, "The case is locked with its own key. Nothing was changed.", "Open the case in the app to unlock it. The command line never takes a key.")
	case reason == "bad-title":
		return clicore.NewErrorAfterWork(clicore.CodeInvalidArgument, "The title must be 2 to 80 characters and hold no control characters.", "")
	case reason == "case-closed":
		return clicore.NewErrorAfterWork(clicore.CodeInvalidArgument, "The case is closed. Nothing was changed.", "Reopen it with 'unravis cases reopen ID --yes'.")
	case reason == "case-archived":
		return clicore.NewErrorAfterWork(clicore.CodeInvalidArgument, "The case is archived. Nothing was changed.", "Restore it in the app first.")
	case reason == "case-changed":
		return clicore.NewErrorAfterWork(clicore.CodeOwnerBusy, "The case changed while the command ran. Nothing was changed.", "Run the command again.")
	case reason == "reopened-not-opened":
		return clicore.NewErrorAfterWork(clicore.CodeInternal, "The case was reopened, but it could not be opened afterwards.", "Open the case in the app.")
	}
	return failFromStatus(status, body)
}

// logCase appends one audit line of a case write.
func (s *server) logCase(verb, path, outcome, reason string) error {
	if s.d.CaseAudit == nil {
		return audit.ErrNoAudit
	}
	return s.d.CaseAudit.Append(audit.Record{Time: s.d.Now().UTC().Format(time.RFC3339Nano), Server: caseAuditName, Transport: audit.ActorCLI,
		Verb: verb, Path: path, Outcome: outcome, Reason: reason, Actor: audit.ActorCLI})
}

func auditRefused() *clicore.Error {
	return clicore.NewError(clicore.CodeEndpointUnavailable, "The audit log could not be written, so nothing was changed.", "Restart Unravis; if it stays, check the cases-audit.jsonl file.")
}

func auditLost(what string) *clicore.Error {
	return clicore.NewErrorAfterWork(clicore.CodeInternal, what+", but the closing audit line could not be written.", "Check the cases-audit.jsonl file.")
}

func outcomeOf(e *clicore.Error) string {
	if e.Code == clicore.CodeInternal || e.Code == clicore.CodeTimeout || e.Code == clicore.CodeCanceled {
		return audit.Failed
	}
	return audit.Refused
}

// ---- create, close, reopen ----

// finishWrite runs a write and its closing audit line to the end, even when the command stops waiting (Ctrl+C, deadline): a change
// that was saved must not be logged as failed. goesOn tells the person how to see what happened.
func finishWrite(ctx context.Context, goesOn string, write func(context.Context) (any, *clicore.Error)) (any, *clicore.Error) {
	if ctx.Err() != nil {
		return nil, ctxError(ctx)
	}
	type end struct {
		v any
		e *clicore.Error
	}
	done := make(chan end, 1)
	go func() {
		run, cancel := context.WithTimeout(context.WithoutCancel(ctx), MaxDeadline)
		defer cancel()
		v, e := write(run)
		done <- end{v, e}
	}()
	select {
	case <-ctx.Done():
		ce := ctxError(ctx)
		ce.Message += " The change may still be made; " + goesOn
		return nil, ce
	case r := <-done:
		return r.v, r.e
	}
}

func (s *server) casesCreate(ctx context.Context, args json.RawMessage) (any, *clicore.Error) {
	var in struct {
		Title string `json:"title"`
		Apply bool   `json:"apply"`
	}
	if e := decodeStrict(args, &in); e != nil {
		return nil, e
	}
	title := strings.TrimSpace(in.Title)
	if !casestore.ValidNewTitle(title) {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "The title must be 2 to 80 characters and hold no control characters.", "")
	}
	out := CaseChange{Action: "create", Title: title}
	if !in.Apply {
		return out, nil
	}
	return finishWrite(ctx, "run 'unravis cases list' before you try again.", func(run context.Context) (any, *clicore.Error) {
		return s.createCase(run, out)
	})
}

// createCase makes the case and writes both audit lines.
func (s *server) createCase(ctx context.Context, out CaseChange) (any, *clicore.Error) {
	title := out.Title
	var rnd [16]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return nil, clicore.NewError(clicore.CodeInternal, "A request id could not be made.", "")
	}
	requestID := hex.EncodeToString(rnd[:])
	body, err := json.Marshal(map[string]string{"title": title, "requestId": requestID})
	if err != nil {
		return nil, clicore.NewError(clicore.CodeInternal, "The request could not be encoded.", "")
	}
	if s.logCase("case-create-start", requestID, audit.OK, "") != nil {
		return nil, auditRefused()
	}
	status, resp, e := s.caseDo(ctx, http.MethodPost, "/api/cases", "", "application/json", strings.NewReader(string(body)))
	var made struct {
		ID    string `json:"id"`
		State string `json:"state"`
	}
	if e == nil && status != http.StatusCreated && status != http.StatusOK {
		e = caseRefusal(status, resp)
	}
	if e == nil && (json.Unmarshal(resp, &made) != nil || made.ID == "") {
		e = clicore.NewErrorAfterWork(clicore.CodeInternal, "The app gave an answer this command line does not understand.", "Run 'unravis cases list' to see if the case was made.")
	}
	if e != nil {
		_ = s.logCase("case-create-finish", requestID, outcomeOf(e), string(e.Code))
		return nil, e
	}
	if s.logCase("case-create-finish", made.ID, audit.OK, "request="+requestID) != nil {
		return nil, auditLost("The case was created (" + made.ID + ")")
	}
	out.Applied, out.ID, out.State = true, made.ID, made.State
	return out, nil
}

type caseNow struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	State     string `json:"state"`
	KeyLocked bool   `json:"keyLocked"`
}

// caseForWrite reads the case and refuses one that is not in the wanted state or that needs its own key.
func (s *server) caseForWrite(ctx context.Context, id, want string) (caseNow, *clicore.Error) {
	var c caseNow
	if _, err := casestore.ParseID(id); err != nil {
		return c, clicore.NewError(clicore.CodeInvalidArgument, "That is not a case id (26 characters).", "Run 'unravis cases list' to see the ids.")
	}
	body, e := s.get(ctx, "/api/cases/"+id)
	if e != nil {
		return c, e
	}
	if json.Unmarshal(body, &c) != nil {
		return c, clicore.NewErrorAfterWork(clicore.CodeInternal, "The case store gave an answer this command line does not understand.", "")
	}
	if c.KeyLocked {
		return c, clicore.NewError(clicore.CodeCaseLocked, "The case is locked with its own key. Nothing was changed.", "Open the case in the app to unlock it. The command line never takes a key.")
	}
	if c.State != want {
		state := "not " + want
		if c.State == "open" || c.State == "closed" || c.State == "archived" || c.State == "archiving" || c.State == "untrusted" {
			state = c.State
		}
		return c, clicore.NewError(clicore.CodeInvalidArgument, "The case is "+state+", not "+want+". Nothing was changed.", "Run 'unravis cases show "+id+"'.")
	}
	return c, nil
}

// casesMove is close (move "close") and reopen (move "reopen").
func (s *server) casesMove(ctx context.Context, move string, args json.RawMessage) (any, *clicore.Error) {
	var in struct {
		ID    string `json:"id"`
		Apply bool   `json:"apply"`
	}
	if e := decodeStrict(args, &in); e != nil {
		return nil, e
	}
	want, after := "open", "closed"
	if move == "reopen" {
		want, after = "closed", "open"
	}
	c, e := s.caseForWrite(ctx, in.ID, want)
	if e != nil {
		return nil, e
	}
	out := CaseChange{Action: move, ID: in.ID, Title: c.Title, State: c.State}
	if !in.Apply {
		return out, nil
	}
	return finishWrite(ctx, "run 'unravis cases show "+in.ID+"' to see its state.", func(run context.Context) (any, *clicore.Error) {
		return s.moveCase(run, move, after, out)
	})
}

// moveCase closes or reopens the case (out.State is its state now) and writes both audit lines.
func (s *server) moveCase(ctx context.Context, move, after string, out CaseChange) (any, *clicore.Error) {
	if s.logCase("case-"+move+"-start", out.ID, audit.OK, "") != nil {
		return nil, auditRefused()
	}
	status, resp, e := s.caseDo(ctx, http.MethodPost, "/api/cases/"+out.ID+"/"+move, out.State, "", nil)
	if e == nil && status != http.StatusOK && reasonOf(resp) == "reopened-not-opened" {
		// The reopen is saved; only loading the case afterwards failed. The log records the change as made.
		if s.logCase("case-"+move+"-finish", out.ID, audit.OK, "reopened-not-opened") != nil {
			return nil, auditLost("The case was reopened")
		}
		return nil, caseRefusal(status, resp)
	}
	if e == nil && status != http.StatusOK {
		e = caseRefusal(status, resp)
	}
	if e != nil {
		_ = s.logCase("case-"+move+"-finish", out.ID, outcomeOf(e), string(e.Code))
		return nil, e
	}
	if s.logCase("case-"+move+"-finish", out.ID, audit.OK, "") != nil {
		return nil, auditLost("The case was changed")
	}
	out.Applied, out.State = true, after
	return out, nil
}

// ---- import ----

type importArgs struct {
	Case     string `json:"case"`
	Path     string `json:"path"`
	Apply    bool   `json:"apply"`
	Computer string `json:"computer"`
	Year     int    `json:"year"`
	Type     string `json:"type"`
}

// ImportFile is one file of an import check or run. Result is "ready", "skipped" or "duplicate" on a dry run; "imported", "duplicate", "skipped" or
// "failed" after a run.
type ImportFile struct {
	Name       string   `json:"name"`
	Bytes      int64    `json:"bytes"`
	Result     string   `json:"result"`
	Verdict    string   `json:"verdict"`
	Importer   string   `json:"importer,omitempty"`
	Tied       []string `json:"tied,omitempty"`
	ServerName string   `json:"serverName,omitempty"`
	Why        string   `json:"why,omitempty"`
	Rows       int64    `json:"rows"`
	Rejected   int64    `json:"rejected"`

	path      string
	needsYear bool
}

// ImportRun is the answer of import check and import run.
type ImportRun struct {
	Case    string       `json:"case"`
	Title   string       `json:"title"`
	Applied bool         `json:"applied"`
	Files   []ImportFile `json:"files"`
	// NotFiles counts the folders and links inside the folder that were left out.
	NotFiles int `json:"notFiles"`
	// Notice is the condition of the Add files popup; a run with --yes confirms it.
	Notice string `json:"notice"`
}

// importFiles lists the files of path: the file itself, or the regular files directly inside a folder. Links are never followed inside a
// folder.
func importFiles(path string) ([]ImportFile, int, *clicore.Error) {
	bad := func(msg string) *clicore.Error { return clicore.NewError(clicore.CodeInvalidArgument, msg, "") }
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\.\`) || strings.HasPrefix(path, `\\?\`) {
		return nil, 0, bad("The path must be a normal, full file or folder path.")
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, 0, bad("The app cannot read that file or folder.")
	}
	if info.Mode().IsRegular() {
		return []ImportFile{{Name: filepath.Base(path), Bytes: info.Size(), path: path}}, 0, nil
	}
	if !info.IsDir() {
		return nil, 0, bad("That is not a file or a folder.")
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, 0, bad("The app cannot read that folder.")
	}
	files, other := []ImportFile{}, 0
	for _, e := range entries {
		fi, ierr := e.Info()
		if ierr != nil || !fi.Mode().IsRegular() {
			other++
			continue
		}
		files = append(files, ImportFile{Name: e.Name(), Bytes: fi.Size(), path: filepath.Join(path, e.Name())})
	}
	switch {
	case len(files) == 0:
		return nil, 0, bad("That folder holds no files. Folders inside it are not read.")
	case len(files) > maxImportFiles:
		return nil, 0, bad("That folder holds more than 200 files. Import a smaller folder.")
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, other, nil
}

// multipartBody streams the fields and files of an upload, so no file is held in memory. A read error of a file fails the upload.
func multipartBody(fields [][2]string, files []ImportFile, keyed bool) (io.ReadCloser, string) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := func() error {
			for _, f := range fields {
				if err := mw.WriteField(f[0], f[1]); err != nil {
					return err
				}
			}
			for i, f := range files {
				if keyed {
					if err := mw.WriteField("key", strconv.Itoa(i)); err != nil {
						return err
					}
				}
				w, err := mw.CreateFormFile("file", f.Name)
				if err != nil {
					return err
				}
				src, err := os.Open(f.path) // the file the person named on their own command line
				if err != nil {
					return err
				}
				_, err = io.Copy(w, src)
				_ = src.Close()
				if err != nil {
					return err
				}
			}
			return mw.Close()
		}()
		_ = pw.CloseWithError(err)
	}()
	return pr, mw.FormDataContentType()
}

type jobWire struct {
	ID      string          `json:"id"`
	State   string          `json:"state"`
	Status  int             `json:"status"`
	Result  json.RawMessage `json:"result"`
	Failure *struct {
		Reason string `json:"reason"`
	} `json:"failure"`
}

// importBusy waits out "import-busy" (another import holds the slot).
const importBusyTries = 30

// upload posts an upload and follows its background job to the end. It returns the job's last answer.
func (s *server) upload(ctx context.Context, path string, fields [][2]string, files []ImportFile, keyed bool) (jobWire, *clicore.Error) {
	var job jobWire
	var status int
	var resp []byte
	for try := 1; ; try++ {
		body, contentType := multipartBody(fields, files, keyed)
		var e *clicore.Error
		status, resp, e = s.caseDo(ctx, http.MethodPost, path, "", contentType, body)
		_ = body.Close()
		if e != nil {
			return job, e
		}
		if status != http.StatusTooManyRequests || try >= importBusyTries {
			break
		}
		select {
		case <-ctx.Done():
			return job, ctxError(ctx)
		case <-time.After(2 * time.Second):
		}
	}
	if status != http.StatusAccepted {
		if reasonOf(resp) == "duplicate" {
			job.State, job.Status = "failed", status
			job.Failure = &struct {
				Reason string `json:"reason"`
			}{"duplicate"}
			return job, nil
		}
		return job, caseRefusal(status, resp)
	}
	if json.Unmarshal(resp, &job) != nil || job.ID == "" {
		return job, clicore.NewErrorAfterWork(clicore.CodeInternal, "The app gave an answer this command line does not understand.", "")
	}
	jobPath := strings.SplitN(path, "?", 2)[0]
	jobPath = strings.TrimSuffix(jobPath, "/check") + "/jobs/" + job.ID
	for wait := 50 * time.Millisecond; job.State != "done" && job.State != "failed"; wait = min(wait*2, time.Second) {
		select {
		case <-ctx.Done():
			return job, ctxError(ctx)
		case <-time.After(wait):
		}
		status, resp, e := s.caseDo(ctx, http.MethodGet, jobPath, "", "", nil)
		if e != nil {
			return job, e
		}
		job = jobWire{}
		if status != http.StatusOK || json.Unmarshal(resp, &job) != nil {
			return job, clicore.NewErrorAfterWork(clicore.CodeInternal, "The import's progress could not be read.", "Run 'unravis cases show' to see what arrived.")
		}
		job.ID = filepath.Base(jobPath)
	}
	return job, nil
}

// checkFiles runs the Add files popup's own check over the files and fills each one's verdict, importer and result.
func (s *server) checkFiles(ctx context.Context, in importArgs, files []ImportFile) *clicore.Error {
	job, e := s.upload(ctx, "/api/cases/"+in.Case+"/imports/check", nil, files, true)
	if e != nil {
		return e
	}
	var rep struct {
		Files []struct {
			Key        string   `json:"key"`
			Verdict    string   `json:"verdict"`
			Importer   string   `json:"importer"`
			Tied       []string `json:"tied"`
			ServerName string   `json:"serverName"`
			Reason     string   `json:"reason"`
			NeedsZone  bool     `json:"needsZone"`
			NeedsYear  bool     `json:"needsYear"`
			Rows       int64    `json:"rows"`
			Rejected   int64    `json:"rejected"`
		} `json:"files"`
	}
	if job.State != "done" || json.Unmarshal(job.Result, &rep) != nil || len(rep.Files) != len(files) {
		return clicore.NewErrorAfterWork(clicore.CodeInternal, "The files could not be checked. Nothing was imported.", "")
	}
	for _, r := range rep.Files {
		i, err := strconv.Atoi(r.Key)
		if err != nil || i < 0 || i >= len(files) {
			return clicore.NewErrorAfterWork(clicore.CodeInternal, "The files could not be checked. Nothing was imported.", "")
		}
		f := &files[i]
		f.Verdict, f.Importer, f.Tied, f.ServerName, f.Rows, f.Rejected, f.needsYear = r.Verdict, r.Importer, r.Tied, r.ServerName, r.Rows, r.Rejected, r.NeedsYear
		classify(f, in, r.NeedsZone)
		if r.Reason == "duplicate" {
			f.Result, f.Why = "duplicate", "already in the case"
		}
	}
	return s.noteNewComputer(ctx, in.Computer, files)
}

// needsNewComputer says whether f is to be filed under the computer given with --computer.
func needsNewComputer(f ImportFile) bool {
	return f.Result == "ready" && (f.Verdict == "needs-computer" || f.Verdict == "no-computer")
}

// computerList reads the app's computer list: the document, its ETag (the hash the server gives it) and whether name is on it.
func (s *server) computerList(ctx context.Context, name string) (doc []byte, tag string, listed bool, e *clicore.Error) {
	status, doc, e := s.caseDo(ctx, http.MethodGet, hostsPath, "", "", nil)
	if e != nil {
		return nil, "", false, e
	}
	if status != http.StatusOK {
		return nil, "", false, caseRefusal(status, doc)
	}
	m, err := hosts.Load(bytes.NewReader(doc))
	if err != nil {
		return nil, "", false, clicore.NewErrorAfterWork(clicore.CodeInternal, "The computer list could not be read.", "")
	}
	sum := sha256.Sum256(doc)
	_, listed = m.Lookup(name)
	return doc, `"` + hex.EncodeToString(sum[:]) + `"`, listed, nil
}

// noteNewComputer says on each file that needs --computer that the run would add that computer to the list, when it is not on it.
func (s *server) noteNewComputer(ctx context.Context, name string, files []ImportFile) *clicore.Error {
	if name == "" || !slices.ContainsFunc(files, needsNewComputer) {
		return nil
	}
	_, _, listed, e := s.computerList(ctx, name)
	if e != nil || listed {
		return e
	}
	for i := range files {
		if needsNewComputer(files[i]) {
			files[i].Why = newComputerWhy
		}
	}
	return nil
}

// addComputer adds name to the computer list, as "add a computer" in the Add files popup does: the whole list is read and saved back
// under its ETag, so a list that changed in between is not overwritten.
func (s *server) addComputer(ctx context.Context, name string) *clicore.Error {
	doc, tag, listed, e := s.computerList(ctx, name)
	if e != nil || listed {
		return e
	}
	var list map[string]json.RawMessage
	var entries []json.RawMessage
	if json.Unmarshal(doc, &list) != nil || json.Unmarshal(list["hosts"], &entries) != nil {
		return clicore.NewErrorAfterWork(clicore.CodeInternal, "The computer list could not be read.", "")
	}
	entry, err := json.Marshal(map[string]any{"label": name})
	if err == nil {
		list["hosts"], err = json.Marshal(append(entries, entry))
	}
	var body []byte
	if err == nil {
		body, err = json.Marshal(list)
	}
	if err != nil {
		return clicore.NewError(clicore.CodeInternal, "The request could not be encoded.", "")
	}
	status, _, e := s.caseDo(ctx, http.MethodPut, hostsPath, tag, "application/json", bytes.NewReader(body))
	if e == nil && status != http.StatusOK {
		e = clicore.NewErrorAfterWork(clicore.CodeInternal, "The computer could not be added to the list.", "Add it with Add files in the app.")
	}
	return e
}

// classify decides whether a checked file can be imported with what the command line gave.
func classify(f *ImportFile, in importArgs, needsZone bool) {
	var why []string
	switch {
	case len(f.Tied) > 0:
		f.Importer = ""
		for _, t := range f.Tied {
			if t == in.Type {
				f.Importer = t
			}
		}
		if f.Importer == "" {
			why = append(why, "several file types fit; name one with --type")
		}
	case f.Verdict == "not-supported":
		why = append(why, "not a supported file")
	case in.Type != "" && f.Importer != "" && f.Importer != in.Type:
		why = append(why, "the file is not of the type given with --type")
	}
	if (f.Verdict == "needs-computer" || f.Verdict == "no-computer") && in.Computer == "" {
		why = append(why, "name its computer with --computer")
	}
	if needsZone || f.Verdict == "needs-zone" {
		why = append(why, "needs a time zone; add it with Add files in the app")
	}
	if f.needsYear && in.Year == 0 {
		why = append(why, "name its year with --year")
	}
	f.Result, f.Why = "ready", ""
	if len(why) > 0 {
		f.Result, f.Why = "skipped", strings.Join(why, "; ")
	}
}

// importOne imports one checked file and sets its result.
func (s *server) importOne(ctx context.Context, in importArgs, f *ImportFile) {
	q := url.Values{"async": {"1"}, "importer": {f.Importer}}
	if in.Computer != "" && (f.Verdict == "needs-computer" || f.Verdict == "no-computer") {
		q.Set("host", in.Computer)
	}
	if f.needsYear {
		q.Set("s.year", strconv.Itoa(in.Year))
	}
	banner := evidence.GatingBanner()
	job, e := s.upload(ctx, "/api/cases/"+in.Case+"/imports?"+q.Encode(), [][2]string{{"ackGating", "true"}, {"ackText", banner}}, []ImportFile{*f}, false)
	f.Rows, f.Rejected = 0, 0
	switch {
	case e != nil:
		f.Result, f.Why = "failed", e.Message
	case job.State == "done":
		var res struct {
			Record struct {
				Rows     int64 `json:"rows"`
				Rejected int64 `json:"rejected"`
			} `json:"record"`
		}
		_ = json.Unmarshal(job.Result, &res)
		f.Result, f.Why, f.Rows, f.Rejected = "imported", "", res.Record.Rows, res.Record.Rejected
	case job.Failure != nil && job.Failure.Reason == "duplicate":
		f.Result, f.Why = "duplicate", "already in the case"
	default:
		f.Result, f.Why = "failed", "the app could not import it; add it with Add files in the app to see why"
	}
}

var (
	importComputerRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	importTypeRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// importCase is import.check (apply is false and may not be set) and import.run.
func (s *server) importCase(ctx context.Context, op string, args json.RawMessage) (any, *clicore.Error) {
	var in importArgs
	if e := decodeStrict(args, &in); e != nil {
		return nil, e
	}
	if (op == "import.check" && in.Apply) || (in.Computer != "" && !importComputerRE.MatchString(in.Computer)) ||
		(in.Type != "" && !importTypeRE.MatchString(in.Type)) || (in.Year != 0 && (in.Year < 1970 || in.Year > 9999)) {
		return nil, clicore.NewError(clicore.CodeInvalidArgument, "Check --computer, --type and --year.", "")
	}
	c, e := s.caseForWrite(ctx, in.Case, "open")
	if e != nil {
		return nil, e
	}
	files, other, e := importFiles(in.Path)
	if e != nil {
		return nil, e
	}
	out := ImportRun{Case: in.Case, Title: c.Title, Files: files, NotFiles: other, Notice: evidence.GatingBanner()}
	if !in.Apply {
		if e := s.checkFiles(ctx, in, files); e != nil {
			return nil, e
		}
		return out, nil
	}
	if s.logCase("case-import-start", in.Case, audit.OK, "files="+strconv.Itoa(len(files))) != nil {
		return nil, auditRefused()
	}
	// The run goes on when the command stops waiting (the app's job would anyway), so that the closing audit line is always written.
	type end struct {
		e *clicore.Error
	}
	done := make(chan end, 1)
	go func() {
		run, cancel := context.WithTimeout(context.WithoutCancel(ctx), MaxDeadline)
		defer cancel()
		e := s.checkFiles(run, in, files)
		n := map[string]int{}
		added := ""
		if e == nil {
			if slices.ContainsFunc(files, func(f ImportFile) bool { return needsNewComputer(f) && f.Why == newComputerWhy }) {
				if ce := s.addComputer(run, in.Computer); ce != nil {
					for i := range files {
						if needsNewComputer(files[i]) {
							files[i].Result, files[i].Why = "failed", ce.Message
						}
					}
				} else {
					added = " computer-added=1"
				}
			}
			for i := range files {
				if files[i].Result == "ready" {
					s.importOne(run, in, &files[i])
				}
				n[files[i].Result]++
			}
		}
		outcome := audit.OK
		reason := "imported=" + strconv.Itoa(n["imported"]) + " duplicate=" + strconv.Itoa(n["duplicate"]) + " skipped=" + strconv.Itoa(n["skipped"]) + " failed=" + strconv.Itoa(n["failed"]) + added
		switch {
		case e != nil:
			outcome, reason = outcomeOf(e), string(e.Code)
		case n["failed"] > 0:
			outcome = audit.Failed
		case n["skipped"] > 0:
			outcome = audit.Refused
		}
		if s.logCase("case-import-finish", in.Case, outcome, reason) != nil && e == nil {
			e = auditLost("The import ran")
		}
		done <- end{e}
	}()
	select {
	case <-ctx.Done():
		ce := ctxError(ctx)
		ce.Message += " The import goes on in the app; run 'unravis cases show " + in.Case + "' to see what arrived."
		return nil, ce
	case r := <-done:
		if r.e != nil {
			return nil, r.e
		}
	}
	out.Applied = true
	return out, nil
}
