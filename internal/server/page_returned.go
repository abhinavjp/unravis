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

// returnAsk is one well-formed question on POST /api/ui/returned: the port it arrived on, the page's nonce and its proof.
type returnAsk struct {
	port         int
	nonce, proof string
}

// readReturnAsk reads the question, or answers the request itself. It takes POST with a JSON body only and refuses a request that a browser
// says came from another site. The caller has checked host and origin.
func (h *handler) readReturnAsk(w http.ResponseWriter, r *http.Request) (returnAsk, bool) {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		h.refuseReturn(w, http.StatusForbidden, "Not for other sites.")
		return returnAsk{}, false
	}
	if mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		h.refuseReturn(w, http.StatusUnsupportedMediaType, "Expected JSON.")
		return returnAsk{}, false
	}
	local, _ := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr)
	var body struct {
		Nonce string `json:"nonce"`
		Proof string `json:"proof"`
	}
	if local == nil || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil || !sessionproof.ValidNonce(body.Nonce) {
		h.refuseReturn(w, http.StatusBadRequest, "Invalid request.")
		return returnAsk{}, false
	}
	return returnAsk{port: local.Port, nonce: body.Nonce, proof: body.Proof}, true
}

// refuseReturn answers a question that failed. Only these count against the limiter, and a valid proof never does: otherwise a local program
// flooding junk could make the real page's probes answer 429, which the page reads as "down". Checking a proof is one HMAC over a body of at
// most 4 KB, so every request can afford it; the limiter only turns a flood of failures into cheap 429 answers.
func (h *handler) refuseReturn(w http.ResponseWriter, status int, msg string) {
	if !h.returns.allow() {
		status, msg = http.StatusTooManyRequests, "Too many requests."
	}
	writeError(w, status, msg)
}

func answerReturn(w http.ResponseWriter, secret string, ask returnAsk, salt string, next int) {
	writeJSON(w, http.StatusOK, struct {
		Proof string `json:"proof"`
		Salt  string `json:"salt,omitempty"`
		Port  int    `json:"port,omitempty"`
	}{sessionproof.ReturnServerProof(secret, ask.port, ask.nonce, salt, next), salt, next}, 512)
}

// pageReturnedAfterUpdate answers POST /api/ui/returned on the app's own address: a page that saw this copy launch an update asks whether it
// is still here (the setup is still running or was cancelled, and the page's session is still good). The page sends a proof that it holds the
// return secret, never a token or the secret, because another program may hold the address now. The route is public (no header).
func (h *handler) pageReturnedAfterUpdate(w http.ResponseWriter, r *http.Request) {
	ask, ok := h.readReturnAsk(w, r)
	if !ok {
		return
	}
	if !sessionproof.VerifyReturnClient(h.returnSecret, ask.port, ask.nonce, ask.proof) {
		h.refuseReturn(w, http.StatusUnauthorized, "Invalid or missing session proof.")
		return
	}
	answerReturn(w, h.returnSecret, ask, "", 0)
}

// OldAddressHandler is all that the copy which started after an update serves on the address of the one before it. That address was free for
// a moment, so a browser may hold another program's service worker, cached files or open connections for it: nothing of the app is served
// there. It answers POST /api/ui/returned for a page that holds the handed secret, with a salt and the port the app is on now (next), and arms
// the launch code for it there. Every answer asks the browser to drop what it stored for the old address.
func OldAddressHandler(app http.Handler, next int) http.Handler {
	h, _ := app.(*handler)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setSecurityHeaders(w)
		w.Header().Set("Cache-Control", "no-store")
		if h == nil || r.URL.Path != "/api/ui/returned" || r.Method != http.MethodPost {
			w.Header().Set("Clear-Site-Data", `"cache", "storage"`)
			http.NotFound(w, r)
			return
		}
		// Not the cache here: a browser can take seconds to clear it, and the page waits for this answer.
		w.Header().Set("Clear-Site-Data", `"storage"`)
		if !allowedHost(r.Host) || !allowedOrigin(r.Header.Get("Origin"), r.Host) {
			writeError(w, http.StatusForbidden, "Local request origin is not allowed.")
			return
		}
		ask, ok := h.readReturnAsk(w, r)
		if !ok {
			return
		}
		now, secret := time.Now(), h.returning.secret
		if !now.Before(h.returning.until) || !sessionproof.VerifyReturnClient(secret, ask.port, ask.nonce, ask.proof) {
			h.refuseReturn(w, http.StatusUnauthorized, "Invalid or missing session proof.")
			return
		}
		salt, err := sessionproof.NewNonce()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "Internal server error.")
			return
		}
		code := sessionproof.ReturnLaunchCode(secret, ask.port, ask.nonce, salt)
		applog.RegisterEphemeralSecret(code)
		if !h.returning.arm(ask.nonce, code, now.Add(returnCodeLife)) {
			h.refuseReturn(w, http.StatusUnauthorized, "Invalid or missing session proof.")
			return
		}
		answerReturn(w, secret, ask, salt, next)
	})
}
