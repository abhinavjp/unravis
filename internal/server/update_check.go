package server

import (
	"encoding/json"
	"errors"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"

	"api-audit-explorer/internal/sessionproof"
)

// "Check for updates" and the background check (docs/auto-updater/SPEC.md section 6).
//
//	POST /api/update-check     runs a check now (the button); never by a page load
//	GET  /api/update/status    the last known answer and the settings; makes no network call
//	PUT  /api/update/settings  {auto, intervalMinutes}; saved on this PC
//
// Every check answer is HTTP 200: the status field says latest, available, unreachable, unverified, dev or none. Neither the
// error text nor any response body leaves the process. The check itself lives in internal/update; the timer in updater.go.

const updateManualMinGap = 5 * time.Second

// updateCheckReply is the JSON body of the three endpoints.
type updateCheckReply = UpdateStatus

// updateCheckState holds one Updater per server. It is a field of the handler (handler.updateState), so it goes away with the
// server instead of staying in a package-wide map.
type updateCheckState struct {
	mu      sync.Mutex
	updater *Updater
	demo    bool      // demo build: ?preview= answers a canned reply (screenshots only)
	lastRun time.Time // a double click costs one check
}

func updateCheckStateFor(h *handler) *updateCheckState {
	return &h.updateState
}

// WithUpdater attaches the update checker. Without it the update endpoints answer "dev" and check nothing.
func WithUpdater(u *Updater) Option {
	return func(h *handler) {
		state := updateCheckStateFor(h)
		state.mu.Lock()
		state.updater = u
		state.mu.Unlock()
		if u != nil {
			// Work that goes on after its request returned is work an update must wait for: an import or a check, an archive or a test
			// restore, and an export or restore that streams a whole database.
			u.AddBusy(h.jobs.anyRunning)
			u.AddBusy(func() bool {
				cf := h.caseFiles()
				return cf.busy.Load() || cf.jobs.anyRunning(jobArchive) || cf.jobs.anyRunning(jobVerify)
			})
		}
	}
}

// WithUpdateCheckDemo lets a demo build answer POST /api/update-check?preview=
// latest|available|offline with a canned reply and no outgoing call, so
// screenshots can show every state. A real build never sets it.
func WithUpdateCheckDemo() Option {
	return func(h *handler) {
		state := updateCheckStateFor(h)
		state.mu.Lock()
		state.demo = true
		state.mu.Unlock()
	}
}

// updateCheckDemoReply returns the canned reply for a preview value.
func updateCheckDemoReply(preview string) (updateCheckReply, bool) {
	base := updateCheckReply{Current: "1.2.0", Channel: "stable", Auto: true, IntervalMinutes: 30, CheckedAt: "2026-11-20T08:00:00Z"}
	switch preview {
	case "latest":
		base.Status = "latest"
		return base, true
	case "available", "downloading", "ready", "failed", "launched":
		base.Status, base.Latest = "available", "1.3.0"
		base.URL = "https://github.com/abhinavjp/unravis/releases/tag/v1.3.0"
		base.CanInstall = true
		switch preview {
		case "downloading":
			base.Install = &InstallInfo{State: "downloading", Version: "1.3.0", Done: 42 << 20, Total: 100 << 20}
		case "ready":
			base.Install = &InstallInfo{State: "ready", Version: "1.3.0", Done: 100 << 20, Total: 100 << 20}
		case "failed":
			base.Install = &InstallInfo{State: "failed", Version: "1.3.0", Error: "The download does not match the signed release (hash differs); it was deleted."}
		case "launched":
			base.Install = &InstallInfo{State: "launched", Version: "1.3.0", Done: 100 << 20, Total: 100 << 20}
		}
		return base, true
	case "offline":
		base.Status = "unreachable"
		return base, true
	case "unverified":
		base.Status = "unverified"
		return base, true
	}
	return updateCheckReply{}, false
}

func (h *handler) updaterAndDemo() (*Updater, bool) {
	state := updateCheckStateFor(h)
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.updater, state.demo
}

func noUpdater() updateCheckReply {
	return updateCheckReply{Status: "dev", IntervalMinutes: updateDefaultMinutesRC}
}

// updateCheck answers POST /api/update-check. It always answers 200; a failed check is status "unreachable" or "unverified".
func (h *handler) updateCheck(w http.ResponseWriter, r *http.Request) {
	u, demo := h.updaterAndDemo()
	if demo {
		if reply, ok := updateCheckDemoReply(r.URL.Query().Get("preview")); ok {
			h.event(r, "update_check", "status", reply.Status)
			writeJSON(w, http.StatusOK, reply, 4096)
			return
		}
	}
	if u == nil {
		writeJSON(w, http.StatusOK, noUpdater(), 4096)
		return
	}
	state := updateCheckStateFor(h)
	state.mu.Lock()
	recent := time.Since(state.lastRun) < updateManualMinGap
	if !recent {
		state.lastRun = time.Now()
	}
	state.mu.Unlock()
	var reply updateCheckReply
	if recent {
		reply = u.Status()
	} else {
		reply = u.CheckNow(r.Context())
	}
	h.event(r, "update_check", "status", reply.Status)
	writeJSON(w, http.StatusOK, reply, 4096)
}

// updateStatus answers GET /api/update/status.
func (h *handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	u, demo := h.updaterAndDemo()
	if demo {
		if reply, ok := updateCheckDemoReply(r.URL.Query().Get("preview")); ok {
			writeJSON(w, http.StatusOK, reply, 4096)
			return
		}
	}
	if u == nil {
		writeJSON(w, http.StatusOK, noUpdater(), 4096)
		return
	}
	writeJSON(w, http.StatusOK, u.Status(), 4096)
}

// updatePresence answers POST /api/ui/presence: the page says a person is using it. It changes nothing and returns nothing.
func (h *handler) updatePresence(w http.ResponseWriter, r *http.Request) {
	if u, _ := h.updaterAndDemo(); u != nil {
		u.Presence().Touch()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true}, 64)
}

// pageReturnedAfterUpdate answers POST /api/ui/returned: the page that pressed Update, back after the restart, asks whether the app is at
// its old address with its old session. The page never sends the session token here, because the address was free for a moment and
// another program may hold it now. It sends a fresh nonce and a proof that it holds the token; this copy checks the proof, answers with its
// own, and only then tells the starter that a page is here (so no second page opens). The page reloads only when the answer proves this
// copy holds the token. The route is public (no header) and keeps the host and origin checks; it takes POST with a JSON body only, and
// refuses a request that a browser says came from another site.
func (h *handler) pageReturnedAfterUpdate(w http.ResponseWriter, r *http.Request) {
	// Only a request that fails counts against the limiter, and a valid proof never does: otherwise a local program flooding junk could make
	// the real page's probes answer 429, which the page reads as "down". Checking the proof is one HMAC over a body capped at 4 KB, so
	// every request can afford it; the limiter only turns a flood of failures into cheap 429 answers.
	reject := func(status int, msg string) {
		if !h.returns.allow() {
			status, msg = http.StatusTooManyRequests, "Too many requests."
		}
		writeError(w, status, msg)
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		reject(http.StatusForbidden, "Not for other sites.")
		return
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		reject(http.StatusUnsupportedMediaType, "Expected JSON.")
		return
	}
	local, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	var body struct {
		Nonce string `json:"nonce"`
		Proof string `json:"proof"`
	}
	if h.token == "" || local == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || !sessionproof.ValidNonce(body.Nonce) {
		reject(http.StatusBadRequest, "Invalid request.")
		return
	}
	if !sessionproof.VerifyReturnClient(h.token, local.Port, body.Nonce, body.Proof) {
		reject(http.StatusUnauthorized, "Invalid or missing session proof.")
		return
	}
	if h.pageReturned != nil {
		h.pageReturned()
	}
	writeJSON(w, http.StatusOK, struct {
		Proof string `json:"proof"`
	}{sessionproof.ReturnServerProof(h.token, local.Port, body.Nonce)}, 256)
}

// updateResultDismiss answers POST /api/update/result/dismiss: the person has read what the last unattended update did.
func (h *handler) updateResultDismiss(w http.ResponseWriter, r *http.Request) {
	u, _ := h.updaterAndDemo()
	if u == nil {
		writeError(w, http.StatusConflict, "Update checks are not available in this build.")
		return
	}
	u.DismissResult()
	writeJSON(w, http.StatusOK, u.Status(), 4096)
}

// updateSettingsPut answers PUT /api/update/settings.
func (h *handler) updateSettingsPut(w http.ResponseWriter, r *http.Request) {
	u, _ := h.updaterAndDemo()
	if u == nil {
		writeError(w, http.StatusConflict, "Update checks are not available in this build.")
		return
	}
	// A body that leaves a field out keeps the current value. It is read before the lock is taken, so a slow client cannot hold it.
	var in SettingsPatch
	if !decodeJSON(w, r, &in) {
		return
	}
	saved, err := u.PatchSettings(in)
	if err != nil {
		var bad errSettingsInvalid
		if errors.As(err, &bad) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.event(r, "update_settings", "auto", saved.Auto, "interval_minutes", saved.IntervalMinutes)
	writeJSON(w, http.StatusOK, u.Status(), 4096)
}

// updateDownload answers POST /api/update/download: starts the download of the verified update. It returns at once; the status
// endpoint shows the progress. A person pressed the button; no page load calls this.
func (h *handler) updateDownload(w http.ResponseWriter, r *http.Request) {
	h.updateStep(w, r, "update_download", "ready", (*Updater).StartDownload)
}

// updateInstall answers POST /api/update/install: opens the installer for the downloaded, re-checked file.
func (h *handler) updateInstall(w http.ResponseWriter, r *http.Request) {
	h.updateStep(w, r, "update_install", "launched", (*Updater).Install)
}

func (h *handler) updateStep(w http.ResponseWriter, r *http.Request, event, demoState string, step func(*Updater) error) {
	u, demo := h.updaterAndDemo()
	if demo {
		if reply, ok := updateCheckDemoReply(r.URL.Query().Get("preview")); ok && reply.Status == "available" {
			reply.Install = &InstallInfo{State: demoState, Version: reply.Latest, Done: 100 << 20, Total: 100 << 20}
			writeJSON(w, http.StatusOK, reply, 4096)
			return
		}
	}
	if u == nil {
		writeError(w, http.StatusConflict, "Update checks are not available in this build.")
		return
	}
	if err := step(u); err != nil {
		h.event(r, event, "ok", false)
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	h.event(r, event, "ok", true)
	writeJSON(w, http.StatusOK, u.Status(), 4096)
}
