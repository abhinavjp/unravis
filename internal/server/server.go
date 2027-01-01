package server

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/ledger"
	"api-audit-explorer/internal/mongoversion"
	"api-audit-explorer/internal/power"
	"api-audit-explorer/internal/sessionproof"
	"api-audit-explorer/internal/sourcelinks"
)

const (
	maxRequestBytes  = 1 << 20
	maxResponseBytes = 16 << 20
	maxExportRows    = 10000
	requestTimeout   = audit.OperationTimeout
)

type handler struct {
	repo   audit.Repository
	assets fs.FS
	index  []byte
	token  string
	demo   bool
	// captureCases is set only by the demo's capture-only cases (see WithCaptureCases).
	captureCases bool
	history      savedHistory
	// mongoSaved overrides the saved Mongo list the Blackbox credential route reads (tests); nil uses history.
	mongoSaved bbMongoSavedStore
	sqlConns   savedSQL
	redisConns savedRedis
	// aiReadable is the "Let the AI agent read this" screen (nil without a key keeper, see WithAIReadable).
	aiReadable *aiReadableHub
	// aiTurnOn is "Turn on for this PC" (nil unless this is a just-for-me install, see WithAITurnOn).
	aiTurnOn *aiTurnOnHub
	ledger   ledger.Store
	tests    connectionTestLimiter
	adds     connectionTestLimiter
	proofs   connectionTestLimiter
	// aiPrompts limits the Windows boxes of the AI-readable screen.
	aiPrompts connectionTestLimiter
	// returns limits POST /api/ui/returned (the page that pressed Update asking whether the app is back).
	returns connectionTestLimiter
	// launchTries is the one-time /launch link's own limiter, apart from proofs,
	// so a flood on one route cannot lock out the other.
	launchTries connectionTestLimiter
	// clientLogs caps POST /api/client-log per minute (see clientlog.go).
	clientLogs connectionTestLimiter
	// logger and logDir are the journey log wiring (see httplog.go); logger nil
	// means silent, logDir "" means /api/logs/info has no file to name.
	logger *slog.Logger
	logDir string
	// textAudit takes the audit line of a statement text read; nil withholds the text (see WithStatementAudit).
	textAudit slog.Handler
	repeats   analyzeRepeats
	launch    launchState
	rollups   rollupCache
	// mongoTests holds the database names of recent connection tests (names
	// only) so a classification can be checked against them.
	mongoTests mongoTests
	// mk is the master-key session (nil when the feature is not wired).
	mk *MasterKeySession
	// evidence resolves the evidence references of MCP hosts (BL-349, mcp_evidence.go); nil until the owner wires it.
	evidence evidenceHolder
	// bb is the Blackbox pages (nil when not wired, see WithBlackbox).
	bb *blackboxHub
	// servers is the Servers wiring: saved servers, host key checks and pulls (nil when not wired, see WithServers).
	servers *serversHub
	// keeper is the key keeper wiring for the shared layout (nil in the per-user layout, see WithKeeper).
	keeper *KeeperHub
	// oldCasesLeft, when set, counts the earlier cases that are NOT shown in the list (it replaces KeeperHub.OldCases, see WithOldCasesLeft).
	oldCasesLeft func() int
	// redisKeeper, when set, stands in for keeper.Client in the Redis password route (tests only).
	redisKeeper secretHandover
	// links remembers which saved audit sources were open so they are reopened after a restart (nil when not wired, see WithSourceLinks).
	links sourceLinkStore
	// mongoVersions is the MongoDB version memory (WithMongoVersions); nil keeps none.
	mongoVersions *mongoversion.Book
	// importMu serialises "sources import-list", so two lists cannot count the same free room (see sources_import.go).
	importMu sync.Mutex
	// reconn is the state of the reopening pass (see reconnect.go).
	reconn reconnectState
	// updateState is this server's update checker and its settings (see update_check.go).
	updateState updateCheckState
	// mcp is where the AI access screen's handler hangs once the grant store is open (nil: grants do not apply, see mcp_admin.go).
	mcp *MCPMount
	// coverageScreen runs the coverage tool for the dashboard screen (coverage_screen.go).
	coverageScreen *CoverageScreenMount
	// code is where internal/codeapi hangs the code-mode handler (nil: the code routes answer 503, see code_mount.go).
	code  *CodeMount
	power *power.Policy
	// pageReturned is told when a page that was open before an update restart reaches this copy (POST /api/ui/returned); nil when nobody listens.
	pageReturned func()
	// trim limits the forced memory return after a slow request (see power_trim.go).
	trim memoryTrimmer

	casesState

	exportOnce  sync.Once
	exportStore *exportStore
}

type savedHistory interface {
	List() ([]history.Recent, error)
	Remember(string, audit.ConnectionInput, string, bool) (history.Recent, error)
	Resolve(audit.ConnectionInput) (audit.ConnectionInput, error)
	Delete(string) error
}

type Option func(*handler)

// WithCaptureCases tells the page that this demo has seeded cases, so it shows
// Home and Case home as it does in live mode. Only the capture-only demo cases
// set it; plain --demo never does.
func WithCaptureCases() Option { return func(h *handler) { h.captureCases = true } }

// WithPageReturned sets what runs when a page that was open before an update restart reaches this copy again, so the app does not open a
// second page for it (docs/ui/update-restart-flow.md). It runs on the request's goroutine and must not block.
func WithPageReturned(fn func()) Option { return func(h *handler) { h.pageReturned = fn } }

func WithPower(p *power.Policy) Option {
	return func(h *handler) {
		h.power = p
		if p != nil {
			p.AddBusy(h.jobs.anyRunning)
			p.AddBusy(func() bool {
				cf := h.caseFiles()
				return cf.busy.Load() || cf.jobs.anyRunning(jobArchive) || cf.jobs.anyRunning(jobVerify)
			})
		}
	}
}

func WithHistory(value savedHistory) Option { return func(h *handler) { h.history = value } }

func WithSQLConnections(value savedSQL) Option { return func(h *handler) { h.sqlConns = value } }

func WithRedisConnections(value savedRedis) Option { return func(h *handler) { h.redisConns = value } }

// mcpUserAgent is what unravis --mcp sends (internal/mcp), so the dashboard can tell an assistant is at work.
const mcpUserAgent = "unravis-mcp"

func New(repo audit.Repository, assets fs.FS, token string, demo bool, options ...Option) http.Handler {
	h := &handler{repo: repo, assets: assets, token: token, demo: demo}
	h.tests.limit = connectionTestsPerWindow
	h.adds.limit = sourceAddsPerWindow
	h.aiPrompts.limit = connectionTestsPerWindow
	h.proofs.limit = sessionProofsPerWindow
	h.returns.limit = returnProofsPerWindow
	h.launchTries.limit = launchTriesPerWindow
	h.clientLogs.limit = clientLogPerMinute
	for _, option := range options {
		if option != nil {
			option(h)
		}
	}
	if h.bb != nil && h.servers != nil {
		h.bb.stagingRoot = h.servers.deps.StagingRoot
	}
	if h.servers != nil && h.servers.deps.Prune {
		time.AfterFunc(pruneStartDelay, h.srvPruneKick)
	}
	if demo {
		// The demo keeps its saved connections in memory and reads from canned rows, so the SQL Server and MongoDB screens work without a server.
		now := time.Now().UTC()
		if clock, ok := repo.(interface{ DemoTime() time.Time }); ok {
			now = clock.DemoTime().UTC()
		}
		if h.sqlConns == nil {
			h.sqlConns = newDemoSQLStore(now)
		}
		if h.redisConns == nil {
			h.redisConns = newDemoRedisStore(now)
		}
		if h.history == nil {
			h.history = newDemoHistory(now)
		}
	}
	if assets != nil {
		// The page is served as built. The session token is never written into it:
		// GET / is unauthenticated and loopback is shared by every local user, so
		// the browser receives the token only in the launch URL's fragment (#t=),
		// which browsers never send to a server.
		if data, err := fs.ReadFile(assets, "index.html"); err == nil {
			h.index = data
		}
	}
	return h
}

// connectionTestsPerWindow caps connection tests per connectionTestWindow. A
// test reports distinct network outcomes (refused, timeout, DNS, handshake), so
// an unlimited test endpoint would map hosts and ports reachable from this
// machine. A person testing connections by hand stays well under the cap.
//
// Adding a source dials the server the same way, and its response time still
// tells refused from filtered ports, so it has its own cap; eight sources (the
// most one investigation holds) fit in one window with room for retries.
//
// The session proof is unauthenticated. It only returns an HMAC of a caller's
// nonce, which reveals nothing about the token, but each answer costs a hash,
// so it is capped too, far above what one MCP bridge needs.
const (
	connectionTestsPerWindow = 10
	sourceAddsPerWindow      = 20
	sessionProofsPerWindow   = 600
	returnProofsPerWindow    = 120
	launchTriesPerWindow     = 600
	connectionTestWindow     = time.Minute
)

// connectionTestLimiter is a sliding-window count of recent calls, at most
// limit per connectionTestWindow.
type connectionTestLimiter struct {
	mu    sync.Mutex
	limit int
	times []time.Time
	now   func() time.Time
}

// allow records one test and reports whether it fits in the window.
func (l *connectionTestLimiter) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if l.now != nil {
		now = l.now()
	}
	kept := l.times[:0]
	for _, at := range l.times {
		if now.Sub(at) < connectionTestWindow {
			kept = append(kept, at)
		}
	}
	l.times = kept
	if len(l.times) >= l.limit {
		return false
	}
	l.times = append(l.times, now)
	return true
}

// ServeHTTP is the logging middleware (httplog.go) around serve.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.serveHTTP(w, r)
}

func (h *handler) serve(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == launchPath {
		// No API reply is cached, whatever its status: a 204 or 404 carries no
		// case data, but a shared proxy or the back button never needs one.
		// Handlers that set their own Cache-Control later keep theirs.
		w.Header().Set("Cache-Control", "no-store")
	}
	if !allowedHost(r.Host) || !allowedOrigin(r.Header.Get("Origin"), r.Host) {
		writeError(w, http.StatusForbidden, "Local request origin is not allowed.")
		return
	}
	h.dispatch(w, r)
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
}

func (h *handler) authorized(r *http.Request) bool {
	got := r.Header.Get("X-Audit-Token")
	if h.token == "" || len(got) != len(h.token) || len(got) > 4096 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(h.token)) == 1
}

// sessionProof answers GET /api/session-proof?n=<nonce> without a token. The
// MCP bridge calls it on every new connection and sends X-Audit-Token only when
// the answer proves this process holds the token. The proof is bound to the
// address this server accepted the connection on, so a process squatting a
// stale port cannot relay the nonce to the real dashboard on another port.
func (h *handler) sessionProof(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	nonce := r.URL.Query().Get("n")
	local, _ := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if h.token == "" || local == nil || !sessionproof.ValidNonce(nonce) {
		writeError(w, http.StatusBadRequest, "Invalid session proof request.")
		return
	}
	// The bridge is not a browser and sends no Sec-Fetch-* headers. A request that carries one came from a web page, which has no
	// use for the proof: refuse it before it counts against the limit, so a page cannot lock the bridge out (sweep WEB-2).
	if r.Header.Get("Sec-Fetch-Site") != "" || r.Header.Get("Sec-Fetch-Mode") == "no-cors" {
		writeError(w, http.StatusForbidden, "Not for web pages.")
		return
	}
	if !h.proofs.allow() {
		writeError(w, http.StatusTooManyRequests, "Too many session proof requests.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, struct {
		Proof string `json:"proof"`
	}{sessionproof.Compute(h.token, local.String(), nonce)}, 4096)
}

func (h *handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	if len(h.index) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(h.index)
	}
}

func (h *handler) serveAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.")
		return
	}
	if h.assets == nil {
		http.NotFound(w, r)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	name := strings.TrimPrefix(clean, "/")
	if clean == "/" || clean != r.URL.Path || !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	// Only exact files are served: a directory path is a 404, never a listing.
	file, err := h.assets.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	content, ok := file.(io.ReadSeeker)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// The build names every file under assets/ by its content hash, so a name
	// never changes content and the browser may keep it for a year. Index, other
	// root files and every 404 keep their headers.
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), content)
}

func (h *handler) testConnection(w http.ResponseWriter, r *http.Request) {
	if !h.testsAllow(r) {
		writeError(w, http.StatusTooManyRequests, "Too many connection tests in the last minute. Wait a minute, then test again.")
		return
	}
	var input audit.ConnectionInput
	if !decodeJSON(w, r, &input) {
		return
	}
	if k, ok := h.heldMongo(w, input); !ok {
		return
	} else if k != nil {
		h.testHeldMongo(w, r, k, input)
		return
	}
	resolved, ok := h.resolveConnection(w, input)
	if !ok {
		return
	}
	input = resolved
	tester, ok := h.repo.(audit.ConnectionTester)
	if !ok {
		writeError(w, http.StatusBadRequest, "Connection testing is unavailable for this repository.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	result, err := tester.TestConnection(ctx, input)
	if err != nil {
		h.eventWarn(r, "source_connection_test", "kind", "mongo", "outcome", "failed")
		if writeConnectionError(w, err) {
			return
		}
		if errors.Is(err, audit.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "Could not connect or list databases. Check the URI, credentials, authentication database, and permissions.")
			return
		}
		writeRepoError(w, err)
		return
	}
	if result.Databases == nil {
		result.Databases = []string{}
	}
	h.mongoTests.record(result.Databases)
	h.event(r, "source_connection_test", "kind", "mongo", "outcome", "ok", "databases", len(result.Databases))
	writeJSON(w, http.StatusOK, result, maxResponseBytes)
}

func (h *handler) listRecent(w http.ResponseWriter) {
	if h.history == nil {
		writeError(w, http.StatusServiceUnavailable, "Saved connections are unavailable on this platform.")
		return
	}
	items, err := h.history.List()
	if err != nil {
		if h.writeSavedFileError(w, err) {
			return
		}
		if writeKeeperError(w, err) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "Saved connections could not be read. The saved file was left unchanged.")
		return
	}
	if items == nil {
		items = []history.Recent{}
	}
	writeJSON(w, http.StatusOK, items, maxResponseBytes)
}

func (h *handler) rememberConnection(w http.ResponseWriter, r *http.Request) {
	if h.history == nil {
		writeError(w, http.StatusServiceUnavailable, "Saved connections are unavailable on this platform.")
		return
	}
	var input struct {
		Label            string                `json:"label"`
		Connection       audit.ConnectionInput `json:"connection"`
		Collection       string                `json:"collection"`
		RememberPassword bool                  `json:"rememberPassword"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if k, isKeeper := h.history.(keeperMongo); isKeeper {
		// The keeper resolves a saved id and validates the settings itself, so a stored password is never fetched here.
		h.rememberInKeeper(w, r, k, input.Label, input.Connection, input.Collection, input.RememberPassword)
		return
	}
	savedConnectionID := input.Connection.SavedConnectionID
	connection, ok := h.resolveConnection(w, input.Connection)
	if !ok {
		return
	}
	validator, available := h.repo.(audit.ConnectionValidator)
	if !available {
		writeError(w, http.StatusServiceUnavailable, "Offline connection settings validation is unavailable.")
		return
	}
	if err := validator.ValidateConnectionSettings(connection); err != nil {
		if writeConnectionError(w, err) {
			return
		}
		if errors.Is(err, audit.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "Connection settings are invalid. Check the URI, TLS settings, credentials, and authentication database.")
			return
		}
		writeRepoError(w, err)
		return
	}
	connection.SavedConnectionID = savedConnectionID
	item, err := h.history.Remember(input.Label, connection, input.Collection, input.RememberPassword)
	if err != nil {
		writeRememberError(w, err)
		return
	}
	h.promotePending()
	h.event(r, "source_saved", "kind", "mongo")
	writeJSON(w, http.StatusOK, item, maxResponseBytes)
}

func writeRememberError(w http.ResponseWriter, err error) {
	if errors.Is(err, history.ErrNewer) {
		writeError(w, http.StatusServiceUnavailable, savedFileNewerText)
		return
	}
	if writeKeeperError(w, err) || writeConnectionError(w, err) {
		return
	}
	if errors.Is(err, history.ErrFull) {
		writeError(w, http.StatusConflict, "You already have 40 saved MongoDB connections. Remove one first, then save this one. Nothing was removed for you.")
		return
	}
	if errors.Is(err, audit.ErrInvalidInput) || errors.Is(err, history.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "Saved connection details are invalid.")
		return
	}
	writeError(w, http.StatusServiceUnavailable, "Saved connection could not be written. The existing history was left unchanged.")
}

func writeConnectionError(w http.ResponseWriter, err error) bool {
	var connectionError *audit.ConnectionError
	if !errors.As(err, &connectionError) || connectionError == nil {
		return false
	}
	writeJSON(w, http.StatusBadRequest, struct {
		Error       string             `json:"error"`
		Code        string             `json:"code"`
		Stage       string             `json:"stage"`
		Collections []string           `json:"collections,omitempty"`
		MongoChange *audit.MongoChange `json:"mongoChange,omitempty"`
	}{Error: connectionError.Message, Code: connectionError.Code, Stage: connectionError.Stage, Collections: connectionError.Collections, MongoChange: connectionError.MongoChange}, 4096)
	return true
}

// sourceExistsText answers adding a source that is already there. The wizard treats it as done, not as a failure.
const sourceExistsText = "This database and collection are already added as a source."

// sourceNameTakenText answers adding a source under a chosen name another source holds (or held and was removed for a different source).
const sourceNameTakenText = "Name already used by another source. Choose a different name."

// writeSourceAddError answers a failed add of a source. A source that already exists is 409 "source-exists" (it is a conflict, not bad
// input); a failed check of the new source is 400 with its fixed code (collection_missing, permission_denied, credentials_rejected,
// unsupported_version, ...). Everything else is the generic repository answer.
func writeSourceAddError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, audit.ErrDuplicate):
		writeJSON(w, http.StatusConflict, struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}{sourceExistsText, "source-exists"}, 4096)
	case errors.Is(err, audit.ErrSourceIDTaken):
		writeJSON(w, http.StatusConflict, struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}{sourceNameTakenText, "source-name-taken"}, 4096)
	case errors.Is(err, audit.ErrSourceIDInvalid):
		writeJSON(w, http.StatusBadRequest, struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}{audit.SourceIDRules, "source-name-invalid"}, 4096)
	case writeConnectionError(w, err):
	default:
		writeRepoError(w, err)
	}
}

const (
	// savedFileDamagedCode is the code of a saved MongoDB connections file that cannot be read. The page offers "set aside" for it.
	savedFileDamagedCode   = "saved-file-damaged"
	setAsideNotDamagedText = "The saved connections file can be read, so nothing was set aside."
	setAsideFailedText     = "The saved connections file could not be set aside. It was left as it was."
	// savedFileNewerCode is a list written by a newer Unravis (BL-729). The page says to update and offers no set-aside.
	savedFileNewerCode = "saved-file-newer"
	savedFileNewerText = "The saved connections file was saved by a newer Unravis. Update this copy of Unravis to use it. The file was left unchanged."
)

func (h *handler) writeSavedNewer(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}{savedFileNewerText, savedFileNewerCode}, 4096)
}

// writeSavedFileError answers a failure that is about the saved file itself (unreadable, or from a newer Unravis) and says whether it
// did. The list and the removal share it, so a failed removal keeps its reason (BL-744).
func (h *handler) writeSavedFileError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, history.ErrCorrupt):
		// The file fails closed. The code lets the page offer the one way out (setAsideRecent) instead of a "Try again" that cannot work.
		folder, shared := h.savedWhere()
		// reason "shared" tells the page the list is the whole PC's, so its confirm step can say everyone is affected.
		reason := ""
		if shared {
			reason = "shared"
		}
		writeJSON(w, http.StatusServiceUnavailable, struct {
			Error  string `json:"error"`
			Code   string `json:"code"`
			Reason string `json:"reason,omitempty"`
		}{savedFileDamagedText(folder, shared), savedFileDamagedCode, reason}, 4096)
	case errors.Is(err, history.ErrNewer):
		h.writeSavedNewer(w)
	default:
		return false
	}
	return true
}

// savedFolder is the optional part of the saved list that can name the folder holding its file (set-aside copies land there).
type savedFolder interface {
	Folder() (dir string, shared bool)
}

// savedWhere is the folder of the saved MongoDB file and whether that list is the shared one (the key keeper's). "" when unknown.
func (h *handler) savedWhere() (string, bool) {
	if f, ok := h.history.(savedFolder); ok {
		return f.Folder()
	}
	return "", false
}

// savedFileDamagedText is plain words for an unreadable saved file. "Cannot be read" is all that is known: the same state is a damaged file,
// a file sealed by another account or PC, or a file written by a newer Unravis, so it does not say "damaged".
func savedFileDamagedText(folder string, shared bool) string {
	text := "The saved connections file cannot be read on this account or by this version of Unravis. You can set it aside and start a new list. The old file is kept, not deleted, and Unravis does not read it under its new name."
	if folder != "" {
		text += " It is kept in " + folder + "."
	}
	// BL-744: how to get the old file back.
	if shared {
		text += " This list is shared, so a new list replaces it for everyone who uses Unravis on this PC. To try the old file again later, an administrator closes Unravis, stops its key keeper and can then rename it back to connections.dat, which replaces the new list."
	} else {
		text += " To try the old file again later (for example after updating Unravis), close Unravis and rename it back to connections.dat, which replaces the new list."
	}
	return text
}

// setAsideFullText says how to make room when three set-aside copies are already kept. The shared list's folder is not open to everyone.
func setAsideFullText(folder string, shared bool) string {
	text := "Three unreadable files are already set aside, so this one cannot be set aside too. "
	where := "the folder that holds the saved connections file"
	if folder != "" {
		where = folder
	}
	if shared {
		return text + "An administrator of this PC must open " + where + ", move the old connections.dat.unreadable-… files somewhere else, then you can try again."
	}
	return text + "Open " + where + ", move the old connections.dat.unreadable-… files somewhere else, then try again."
}

// savedHistorySetAside is the part of the saved list that can set an unreadable file aside (the local file and the key keeper's store).
type savedHistorySetAside interface {
	SetAside() (string, error)
}

// setAsideRecent is the way out of an unreadable saved MongoDB connections file. It is reachable only after a read just now returned
// ErrCorrupt: a healthy list, or a read that failed for any other reason, answers 409 and nothing is touched. The store checks the same
// again under its file lock. The unreadable file is renamed and kept, never deleted.
func (h *handler) setAsideRecent(w http.ResponseWriter, r *http.Request) {
	if h.history == nil {
		writeError(w, http.StatusServiceUnavailable, "Saved connections are unavailable on this platform.")
		return
	}
	aside, ok := h.history.(savedHistorySetAside)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "Saved connections cannot be set aside here.")
		return
	}
	// Only a read that works says "not damaged" (409). A read that fails for any other reason (the key keeper stopped or not trusted, the file
	// busy or locked, a timeout) says nothing about the file, so it is answered as that failure and nothing is touched.
	if _, err := h.history.List(); !errors.Is(err, history.ErrCorrupt) {
		if err == nil {
			writeNotDamaged(w)
		} else if errors.Is(err, history.ErrNewer) {
			h.writeSavedNewer(w)
		} else if !writeKeeperError(w, err) {
			writeError(w, http.StatusServiceUnavailable, setAsideFailedText)
		}
		return
	}
	folder, shared := h.savedWhere()
	name, err := aside.SetAside()
	switch {
	case err == nil:
		h.event(r, "connections_set_aside", "kind", "mongo")
		writeJSON(w, http.StatusOK, struct {
			Name   string `json:"name"`
			Folder string `json:"folder,omitempty"`
		}{name, folder}, 4096)
	case errors.Is(err, history.ErrNotDamaged):
		writeNotDamaged(w)
	case errors.Is(err, history.ErrSetAsideFull):
		writeJSON(w, http.StatusConflict, struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}{setAsideFullText(folder, shared), "set-aside-full"}, 4096)
	case writeKeeperError(w, err):
	default:
		writeError(w, http.StatusServiceUnavailable, setAsideFailedText)
	}
}

func writeNotDamaged(w http.ResponseWriter) {
	writeJSON(w, http.StatusConflict, struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}{setAsideNotDamagedText, "saved-file-not-damaged"}, 4096)
}

func (h *handler) deleteRecent(w http.ResponseWriter, r *http.Request, id string) {
	decoded, err := url.PathUnescape(id)
	if err != nil || decoded == "" || strings.Contains(decoded, "/") {
		writeError(w, http.StatusBadRequest, "Invalid saved connection identifier.")
		return
	}
	if h.history == nil {
		writeError(w, http.StatusServiceUnavailable, "Saved connections are unavailable on this platform.")
		return
	}
	if err := h.history.Delete(decoded); err != nil {
		if errors.Is(err, history.ErrNotFound) {
			if h.links != nil {
				_ = h.links.Forget(decoded) // already gone: nothing may be reopened from it
			}
			writeError(w, http.StatusNotFound, "Saved connection was not found.")
			return
		}
		if h.writeSavedFileError(w, err) || writeKeeperError(w, err) {
			return
		}
		writeError(w, http.StatusServiceUnavailable, "Saved connection could not be removed.")
		return
	}
	if h.links != nil {
		_ = h.links.Forget(decoded)
	}
	h.event(r, "connection_forgotten", "kind", "mongo")
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) resolveConnection(w http.ResponseWriter, input audit.ConnectionInput) (audit.ConnectionInput, bool) {
	if input.SavedConnectionID == "" {
		return input, true
	}
	if h.history == nil {
		writeError(w, http.StatusServiceUnavailable, "Saved connections are unavailable on this platform.")
		return audit.ConnectionInput{}, false
	}
	resolved, err := h.history.Resolve(input)
	if err != nil {
		if !writeKeeperError(w, err) {
			writeSavedMongoError(w, err)
		}
		return audit.ConnectionInput{}, false
	}
	return resolved, true
}

func methodNotAllowed(w http.ResponseWriter) {
	writeError(w, http.StatusMethodNotAllowed, "Method not allowed.")
}

func (h *handler) info(w http.ResponseWriter) {
	now := time.Now().UTC()
	if h.demo {
		if clock, ok := h.repo.(interface{ DemoTime() time.Time }); ok {
			now = clock.DemoTime().UTC()
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Demo bool `json:"demo"`
		// CaptureCases is left out of the answer unless the demo has capture cases.
		CaptureCases bool `json:"captureCases,omitempty"`
		Limits       struct {
			MaxSources     int `json:"maxSources"`
			MaxPageSize    int `json:"maxPageSize"`
			MaxSummaryRows int `json:"maxSummaryRows"`
			MaxTimeBuckets int `json:"maxTimeBuckets"`
		} `json:"limits"`
		Now time.Time `json:"now"`
	}{Demo: h.demo, CaptureCases: h.demo && h.captureCases, Limits: struct {
		MaxSources     int `json:"maxSources"`
		MaxPageSize    int `json:"maxPageSize"`
		MaxSummaryRows int `json:"maxSummaryRows"`
		MaxTimeBuckets int `json:"maxTimeBuckets"`
	}{audit.MaxSources, audit.MaxPageSize, audit.MaxSummaryRows, audit.MaxTimeBuckets}, Now: now}, maxResponseBytes)
}

func (h *handler) sources(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	if ka, ok := h.repo.(keeperAudit); ok {
		h.sourcesWithKeeper(ctx, w, ka)
		return
	}
	items, err := h.repo.Sources(ctx)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	if items == nil {
		items = []audit.Source{}
	}
	if h.demo {
		if held, ok := demoHeldSources(items, r.URL.Query().Get("preview")); ok {
			writeJSON(w, http.StatusOK, held, maxResponseBytes)
			return
		}
	}
	writeJSON(w, http.StatusOK, items, maxResponseBytes)
}

func (h *handler) addSource(w http.ResponseWriter, r *http.Request) {
	if !h.adds.allow() {
		writeError(w, http.StatusTooManyRequests, "Too many sources added in the last minute. Wait a minute, then add again.")
		return
	}
	var input audit.SourceInput
	if !decodeJSON(w, r, &input) {
		return
	}
	conn := audit.ConnectionInput{URI: input.URI, Username: input.Username, Password: input.Password, AuthSource: input.AuthSource, TLSMode: input.TLSMode, CACertificate: input.CACertificate, SavedConnectionID: input.SavedConnectionID}
	if h.refuseNameSavedElsewhere(w, input) {
		return
	}
	if ka, isKeeper := h.repo.(keeperAudit); isKeeper {
		k, proceed := h.heldMongo(w, conn)
		if !proceed {
			return
		}
		if k != nil {
			// The keeper stores this link's password: it opens the source and answers every read of it (P14b).
			h.addHeldSource(w, r, ka, input)
			return
		}
	}
	resolved, ok := h.resolveConnection(w, conn)
	if !ok {
		return
	}
	input.URI, input.Username, input.Password, input.AuthSource = resolved.URI, resolved.Username, resolved.Password, resolved.AuthSource
	input.TLSMode, input.CACertificate, input.SavedConnectionID = resolved.TLSMode, resolved.CACertificate, ""
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	item, err := h.repo.AddSource(ctx, input)
	if err != nil {
		writeSourceAddError(w, err)
		return
	}
	if !h.keptChosenName(w, input.ID, item) {
		return
	}
	h.rollups.clear()
	h.noteOpenedNamedSource(item, input.ID, conn.SavedConnectionID, conn)
	h.event(r, "source_added", "source_id", item.ID)
	writeJSON(w, http.StatusCreated, item, maxResponseBytes)
}

// refuseNameSavedElsewhere answers 409 and returns true when the request asks for a source name that a saved link of a different source
// holds. That source may not be open now (the key keeper or Unravis may just have started), so the repository cannot know about it. The
// check runs before anything is opened, so a refusal leaves nothing behind.
func (h *handler) refuseNameSavedElsewhere(w http.ResponseWriter, input audit.SourceInput) bool {
	if input.ID == "" || audit.ValidateSourceID(input.ID) != nil {
		return false // no name, or a name the repository refuses with its own answer
	}
	holder, held := h.otherLinkHoldingName(input.ID, sourcelinks.Link{SavedConnectionID: input.SavedConnectionID, Database: input.Database, Collection: input.Collection})
	if !held {
		return false
	}
	writeJSON(w, http.StatusConflict, struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}{sourceNameSavedText(&nameSavedElsewhereError{name: input.ID, holder: holder}), "source-name-taken"}, 4096)
	return true
}

// keptChosenName checks that a source opened for a request that chose a name carries that name. When it does not (a repository that
// ignored the name), the source is closed again and the person is told plainly, rather than left with a source they cannot find under the
// name they chose. It returns true when the request may go on.
func (h *handler) keptChosenName(w http.ResponseWriter, chosen string, item audit.Source) bool {
	if chosen == "" || item.ID == chosen {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	if err := h.repo.DeleteSource(ctx, item.ID); err != nil {
		slog.Warn("a source opened under a different name than the one asked for could not be closed again; remove it from the sources list", "source", item.ID, "error", err)
	}
	writeError(w, http.StatusInternalServerError, "The source could not be opened under the name you chose, so it was not added. Try again, or choose a different name.")
	return false
}

func (h *handler) deleteSource(w http.ResponseWriter, r *http.Request, id string) {
	decoded, err := url.PathUnescape(id)
	if err != nil || decoded == "" || strings.Contains(decoded, "/") {
		writeError(w, http.StatusBadRequest, "Invalid source identifier.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	// The link goes first, so a reconnect pass that starts now cannot reopen the source being removed; it comes back if the delete fails.
	restoreLink := h.dropLinkOfSource(ctx, decoded)
	if err := h.repo.DeleteSource(ctx, decoded); err != nil {
		restoreLink()
		if errors.Is(err, audit.ErrInvalidInput) && strings.Contains(err.Error(), "demo sources are fixed") {
			writeError(w, http.StatusBadRequest, "Demo sources are built in and cannot be removed.")
			return
		}
		writeRepoError(w, err)
		return
	}
	h.rollups.clear()
	h.event(r, "source_removed", "source_id", decoded)
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) analyze(w http.ResponseWriter, r *http.Request) {
	var q audit.Query
	if !decodeJSON(w, r, &q) {
		return
	}
	applyQueryDefaults(&q)
	if err := audit.ValidateQuery(q); err != nil {
		writeQueryProblem(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	h.repeats.observe(q)
	analysis, err := h.repo.Analyze(ctx, q)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	normalizeAnalysis(&analysis)
	writeJSON(w, http.StatusOK, analysis, maxResponseBytes)
}

func applyQueryDefaults(q *audit.Query) {
	if q.Kind == "" {
		q.Kind = "synchronous"
	}
	if q.Outcome == "" {
		q.Outcome = "all"
	}
	if q.Metric == "" {
		q.Metric = "total"
	}
}

func normalizeAnalysis(value *audit.Analysis) {
	value.Query.Start, value.Query.End = value.Query.Start.UTC(), value.Query.End.UTC()
	value.Query.BaselineStart, value.Query.BaselineEnd = value.Query.BaselineStart.UTC(), value.Query.BaselineEnd.UTC()
	if value.APIs == nil {
		value.APIs = []audit.Comparison{}
	}
	if value.Timeline == nil {
		value.Timeline = []audit.Series{}
	}
	if value.Sources == nil {
		value.Sources = []audit.SourceResult{}
	}
	if value.Warnings == nil {
		value.Warnings = []string{}
	}
	for i := range value.Sources {
		normalizeSourceResult(&value.Sources[i])
	}
	for i := range value.APIs {
		if value.APIs[i].Current.Histogram == nil {
			value.APIs[i].Current.Histogram = []audit.BinCount{}
		}
		if value.APIs[i].Reference.Histogram == nil {
			value.APIs[i].Reference.Histogram = []audit.BinCount{}
		}
	}
	for i := range value.Timeline {
		if value.Timeline[i].Points == nil {
			value.Timeline[i].Points = []audit.Point{}
		}
	}
}

func (h *handler) requests(w http.ResponseWriter, r *http.Request) {
	var input audit.PageInput
	if !decodeJSON(w, r, &input) {
		return
	}
	applyQueryDefaults(&input.Query)
	if err := audit.ValidateQuery(input.Query); err != nil {
		writeQueryProblem(w, err)
		return
	}
	if input.Limit < 1 || input.Limit > audit.MaxPageSize {
		writeRepoError(w, audit.ErrLimit)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	page, err := h.repo.Requests(ctx, input)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	normalizePage(&page)
	writeJSON(w, http.StatusOK, page, maxResponseBytes)
}

func normalizeSourceResult(source *audit.SourceResult) {
	if source.OK {
		source.Error, source.ErrorCode = "", ""
		return
	}
	switch source.ErrorCode {
	case "capacity_timeout", "query_cancelled", "source_unavailable", "query_timeout", "permission_denied", "authentication_failed", "query_memory_limit", "connection_failed", "query_failed":
	default:
		source.ErrorCode = "query_failed"
	}
	source.Error = audit.SourceQueryErrorMessage(source.ErrorCode)
}

func normalizePage(value *audit.Page) {
	if value.Rows == nil {
		value.Rows = []audit.RequestRecord{}
	}
	if value.Sources == nil {
		value.Sources = []audit.SourceResult{}
	}
	for i := range value.Sources {
		normalizeSourceResult(&value.Sources[i])
	}
	for i := range value.Rows {
		normalizeRowTimes(&value.Rows[i])
	}
}

// normalizeRowTimes renders every timestamp on a row in UTC.
func normalizeRowTimes(row *audit.RequestRecord) {
	for _, field := range []**time.Time{&row.InitiatedAt, &row.CompletedAt, &row.CreatedOn, &row.UpdatedOn} {
		if *field != nil {
			utc := (*field).UTC()
			*field = &utc
		}
	}
}

func (h *handler) record(w http.ResponseWriter, r *http.Request) {
	var input audit.RecordInput
	if !decodeJSON(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	value, err := h.repo.Record(ctx, input)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	normalizeRowTimes(&value.RequestRecord)
	writeJSON(w, http.StatusOK, value, audit.MaxPayloadBytes+128*1024)
}

func (h *handler) payload(w http.ResponseWriter, r *http.Request) {
	var input audit.PayloadInput
	if !decodeJSON(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	value, err := h.repo.Payload(ctx, input)
	if err != nil {
		writeRepoError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value, audit.MaxPayloadBytes+1024)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body exceeds 1 MiB.")
		} else if strings.HasPrefix(err.Error(), "json: unknown field") {
			writeError(w, http.StatusBadRequest, "Request body has a field this server does not know.")
		} else {
			writeError(w, http.StatusBadRequest, "Request body is invalid JSON.")
		}
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "Request body must contain one JSON value.")
		return false
	}
	return true
}

func writeRepoError(w http.ResponseWriter, err error) {
	if writeKeeperError(w, err) {
		// An audit source opened by the key keeper (P14b): the keeper stopped, refused or was too busy.
		return
	}
	switch {
	case errors.Is(err, audit.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "Request validation failed.")
	case errors.Is(err, audit.ErrNotFound):
		writeError(w, http.StatusNotFound, "Source or request was not found.")
	case errors.Is(err, audit.ErrLegacyScanLimit):
		writeError(w, http.StatusRequestEntityTooLarge, "MongoDB 3.4 metadata scan exceeded its safety limit (100,000 records, 16 MiB, or a field size limit). Narrow the date range or API filters; oversized metadata fields may require a different range.")
	case errors.Is(err, audit.ErrAPIGroupLimit):
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("This comparison contains more than %d API groups. A group is one API action in one source, separated by request type and outcome. Your settings are kept. Choose fewer sources or add a controller or action filter.", audit.MaxCohorts))
	case errors.Is(err, audit.ErrSummaryRowLimit):
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("This comparison needs more than %d summary rows across all selected sources and both periods. These are grouped timing measurements, not individual requests. Your settings are kept. Increase the time interval in chart settings, or add a controller or action filter.", audit.MaxSummaryRows))
	case errors.Is(err, audit.ErrSummaryBytesLimit):
		writeError(w, http.StatusRequestEntityTooLarge, "The grouped timing measurements exceed the 16 MiB memory budget across all selected sources and both periods. Your settings are kept. Increase the time interval in chart settings, or add a controller or action filter.")
	case errors.Is(err, audit.ErrAnalysisBytesLimit):
		writeError(w, http.StatusRequestEntityTooLarge, "The comparison results exceed the 16 MiB display budget. Your settings are kept. Increase the time interval in chart settings, or add a controller or action filter.")
	case errors.Is(err, audit.ErrBreakdownGroupLimit):
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("This breakdown has more than %d distinct values in one source. Your settings are kept. Narrow the time range or add a filter.", audit.MaxBreakdownGroups))
	case errors.Is(err, audit.ErrDocsExaminedBudget):
		writeError(w, http.StatusRequestEntityTooLarge, "The collection holds more documents than the docs-examined budget allows, so the coverage check did not run. Raise --docs-examined-budget or run it on a restored copy.")
	case errors.Is(err, audit.ErrCollectionSizeCheck):
		writeError(w, http.StatusBadGateway, "The coverage check could not read the collection size, so it did not run. Check that the source is reachable and that this account can read collection statistics.")
	case errors.Is(err, audit.ErrLimit):
		writeError(w, http.StatusRequestEntityTooLarge, "Request exceeds a configured limit.")
	case errors.Is(err, audit.ErrBusy):
		writeError(w, http.StatusTooManyRequests, "Service is busy; retry shortly.")
	case errors.Is(err, context.DeadlineExceeded):
		writeError(w, http.StatusGatewayTimeout, "Request timed out.")
	default:
		writeError(w, http.StatusInternalServerError, "Internal server error.")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{message}, 4096)
}

func writeJSON(w http.ResponseWriter, status int, value any, maxBytes int) {
	var output boundedBuffer
	output.limit = maxBytes
	encoder := json.NewEncoder(&output)
	if err := encoder.Encode(value); err != nil {
		if errors.Is(err, errResponseTooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "Response exceeds a configured limit.")
			return
		}
		status = http.StatusInternalServerError
		output.Reset()
		_, _ = output.Write([]byte("{\"error\":\"Internal server error.\"}\n"))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(output.Bytes())
}

var errResponseTooLarge = errors.New("response exceeds configured byte limit")

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(value []byte) (int, error) {
	if len(value) > b.limit-b.Len() {
		return 0, errResponseTooLarge
	}
	return b.Buffer.Write(value)
}

func (h *handler) export(w http.ResponseWriter, r *http.Request) {
	var input audit.PageInput
	if !decodeJSON(w, r, &input) {
		return
	}
	applyQueryDefaults(&input.Query)
	if err := audit.ValidateQuery(input.Query); err != nil {
		writeQueryProblem(w, err)
		return
	}
	if input.Cursor != "" {
		writeError(w, http.StatusBadRequest, "Export starts from the first page; cursor must be empty.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	var output boundedBuffer
	output.limit = maxResponseBytes
	usedBytes := 0
	h.event(r, "export_started", "kind", "csv")
	if !writeCSVRow(&output, []string{"id", "sourceId", "controller", "action", "kind", "outcome", "status", "url", "initiatedAt", "completedAt", "durationMs", "apiTimeMs", "auditCreateTimeMs", "payloadRecordTimeMs", "requestKB", "responseKB", "userId", "userAgent", "uiVersion", "createdOn", "updatedOn", "pollingTypeRaw"}, &usedBytes) {
		return
	}
	rows := 0
	cursor := ""
	truncated := false
	for rows < maxExportRows {
		input.Cursor = cursor
		input.Limit = audit.MaxPageSize
		page, err := h.repo.Requests(ctx, input)
		if err != nil {
			writeRepoError(w, err)
			return
		}
		for _, source := range page.Sources {
			if !source.OK {
				writeError(w, http.StatusServiceUnavailable, "One or more selected sources could not be queried.")
				return
			}
		}
		csvTruncated := false
		for _, row := range page.Rows {
			if rows == maxExportRows {
				truncated = true
				csvTruncated = true
				break
			}
			cells := requestCSVRow(row)
			if !writeCSVRow(&output, cells, &usedBytes) {
				truncated = true
				csvTruncated = true
				break
			}
			rows++
		}
		if page.Truncated {
			truncated = true
		}
		if csvTruncated {
			break
		}
		if page.NextCursor == "" {
			break
		}
		if len(page.Rows) == 0 {
			// A source that says there is more but sends nothing would make this loop ask forever: stop, and say the file is not whole.
			truncated = true
			break
		}
		cursor = page.NextCursor
		if rows >= maxExportRows {
			truncated = true
			break
		}
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=unravis-requests.csv")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Export-Limit", strconv.Itoa(maxExportRows))
	if truncated {
		w.Header().Set("X-Export-Truncated", "true")
	}
	h.event(r, "export_finished", "kind", "csv", "size", output.Len(), "rows", rows)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(output.Bytes())
}

func writeCSVRow(w io.Writer, cells []string, used *int) bool {
	// Bound the per-row encoder buffer before CSV escaping can expand fields.
	estimate := 0
	for _, cell := range cells {
		if len(cell) > maxResponseBytes/2 || estimate > maxResponseBytes-2*len(cell)-2 {
			return false
		}
		estimate += 2*len(cell) + 2
	}
	if estimate > maxResponseBytes-*used {
		return false
	}
	var row bytes.Buffer
	writer := csv.NewWriter(&row)
	if err := writer.Write(cells); err != nil {
		return false
	}
	writer.Flush()
	if writer.Error() != nil || row.Len() > maxResponseBytes-*used {
		return false
	}
	n, err := w.Write(row.Bytes())
	if err != nil || n != row.Len() {
		return false
	}
	*used += n
	return true
}

func requestCSVRow(row audit.RequestRecord) []string {
	str := func(value string) string { return spreadsheetSafe(value) }
	timeValue := func(value *time.Time) string {
		if value == nil {
			return ""
		}
		return value.UTC().Format(time.RFC3339Nano)
	}
	number := func(value *float64) string {
		if value == nil {
			return ""
		}
		return strconv.FormatFloat(*value, 'f', -1, 64)
	}
	userID := ""
	if row.UserID != nil {
		userID = strconv.Itoa(*row.UserID)
	}
	return []string{str(row.ID), str(row.SourceID), str(row.Controller), str(row.Action), str(row.Kind), str(row.Outcome), str(row.Status), str(row.URL), str(timeValue(row.InitiatedAt)), str(timeValue(row.CompletedAt)), number(row.DurationMs), number(row.ApiTimeMs), number(row.AuditCreateTimeMs), number(row.PayloadRecordTimeMs), strconv.FormatFloat(row.RequestKB, 'f', -1, 64), strconv.FormatFloat(row.ResponseKB, 'f', -1, 64), userID, str(row.UserAgent), str(row.UIVersion), str(timeValue(row.CreatedOn)), str(timeValue(row.UpdatedOn)), str(row.PollingTypeRaw)}
}

func spreadsheetSafe(value string) string {
	return evidence.Cell(value)
}
