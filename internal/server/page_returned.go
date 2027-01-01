package server

import (
	"encoding/json"
	"mime"
	"net"
	"net/http"
	"sync"
	"time"

	"api-audit-explorer/internal/applog"
	"api-audit-explorer/internal/sessionproof"
)

// How a page that was open before an update gets onto the copy that starts after it (docs/ui/update-restart-flow.md). The session token is
// never handed over: every copy makes its own, because the page may have sent the old one to a program that took the port while the app was
// gone. What is handed over is a return secret, which a page gets only in a reply that says the update was launched and never sends back.

// returnCodeLife is how long the launch code of a returning page stays good: the page opens it at once.
const returnCodeLife = 30 * time.Second

// returningPages is the secret the copy before the update left, and the launch codes armed for the pages that proved they hold it. They are
// apart from the start link's code (launchState), so neither can cancel the other, and several tabs can come back at once.
type returningPages struct {
	secret   string
	until    time.Time
	returned func() // told when a page has opened its launch code; nil when nobody listens

	mu    sync.Mutex
	codes map[string]*launchState // by the page's nonce; a spent entry stays, so a nonce is answered once
}

// WithReturnSecret sets the secret this copy gives a page together with the news that an update was launched.
func WithReturnSecret(secret string) Option { return func(h *handler) { h.returnSecret = secret } }

// WithReturningPages lets pages that hold the secret of the copy before the update come back until the given time. returned (nil: nobody
// listens) runs when one has really opened this copy's session, on the request's goroutine, and must not block.
func WithReturningPages(secret string, until time.Time, returned func()) Option {
	return func(h *handler) {
		h.returning.secret, h.returning.until, h.returning.returned = secret, until, returned
	}
}

// arm makes the code for nonce usable once. It answers false for a nonce that was answered before: a page never repeats one, so it is a replay.
func (p *returningPages) arm(nonce, code string, until time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.codes[nonce] != nil {
		return false
	}
	if p.codes == nil {
		p.codes = map[string]*launchState{}
	}
	p.codes[nonce] = &launchState{code: code, until: until}
	return true
}

// take consumes the code got if it belongs to a returning page, and says so to whoever waits for one.
func (p *returningPages) take(got string) bool {
	p.mu.Lock()
	found := false
	for _, code := range p.codes {
		if code.take(got) {
			found = true
			break
		}
	}
	p.mu.Unlock()
	if found && p.returned != nil {
		p.returned()
	}
	return found
}

// writeUpdate writes an update answer. One that says the setup program was launched also carries the return secret: the app may quit at any
// moment, and the secret is what the page recognises it by afterwards.
func (h *handler) writeUpdate(w http.ResponseWriter, reply updateCheckReply) {
	if reply.Install != nil && reply.Install.State == "launched" {
		reply.ReturnSecret = h.returnSecret
	}
	writeJSON(w, http.StatusOK, reply, 4096)
}

// pageReturnedAfterUpdate answers POST /api/ui/returned: a page that saw an update launched asks whether the app is at its address. It sends
// a fresh nonce and a proof that it holds the return secret, never a token or the secret, because another program may hold the address now.
// The copy that launched the update answers with its own proof (the setup is still running or was cancelled; the page's session is still
// good). The copy that started after the update also answers with a salt and arms a launch code that only a holder of the secret can work out.
// The route is public (no header) and keeps the host and origin checks; it takes POST with a JSON body only, and refuses a request that a
// browser says came from another site.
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
	if local == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || !sessionproof.ValidNonce(body.Nonce) {
		reject(http.StatusBadRequest, "Invalid request.")
		return
	}
	salt := ""
	secret := h.returnSecret
	if !sessionproof.VerifyReturnClient(secret, local.Port, body.Nonce, body.Proof) {
		secret = h.returning.secret
		now := time.Now()
		ok := now.Before(h.returning.until) && sessionproof.VerifyReturnClient(secret, local.Port, body.Nonce, body.Proof)
		if ok {
			var err error
			if salt, err = sessionproof.NewNonce(); err != nil {
				writeError(w, http.StatusInternalServerError, "Internal server error.")
				return
			}
			code := sessionproof.ReturnLaunchCode(secret, local.Port, body.Nonce, salt)
			applog.RegisterEphemeralSecret(code)
			ok = h.returning.arm(body.Nonce, code, now.Add(returnCodeLife))
		}
		if !ok {
			reject(http.StatusUnauthorized, "Invalid or missing session proof.")
			return
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Proof string `json:"proof"`
		Salt  string `json:"salt,omitempty"`
	}{sessionproof.ReturnServerProof(secret, local.Port, body.Nonce, salt), salt}, 512)
}
