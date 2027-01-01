// Package sessionproof lets a client check that a loopback server holds the
// session token before the client sends it. The client sends a fresh random
// nonce; the server answers HMAC-SHA256(token, label, address, nonce), where
// address is the server's own listening address. A process that does not hold
// the token cannot answer, and a process that relays the nonce to the real
// dashboard on another port gets an answer bound to the wrong address.
package sessionproof

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
)

// Path is the unauthenticated proof endpoint. It takes the nonce as ?n=.
const Path = "/api/session-proof"

// nonceBytes is the nonce length; it travels as lowercase hex.
const nonceBytes = 32

const label = "unravis-session-proof-v1"

// NewNonce returns a fresh random nonce in lowercase hex.
func NewNonce() (string, error) {
	b := make([]byte, nonceBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidNonce reports whether n has the shape NewNonce produces.
func ValidNonce(n string) bool {
	if len(n) != 2*nonceBytes {
		return false
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Compute is the proof for token, the server's listening address (host:port as
// net.Addr.String prints it) and nonce, in lowercase hex.
func Compute(token, address, nonce string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte(label))
	mac.Write([]byte{0})
	mac.Write([]byte(address))
	mac.Write([]byte{0})
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

// Verify reports, in constant time, whether proof is Compute(token, address, nonce).
func Verify(token, address, nonce, proof string) bool {
	got, err := hex.DecodeString(proof)
	if err != nil || len(got) != sha256.Size || !ValidNonce(nonce) || token == "" {
		return false
	}
	want, _ := hex.DecodeString(Compute(token, address, nonce))
	return hmac.Equal(got, want)
}

// The update-restart proofs (docs/ui/update-restart-flow.md). The page that saw an update launched asks whatever answers at its address
// whether it is the app. Both sides key the proofs with the return secret, which the old copy gave the page in its "launched" reply and the
// new copy in the restart record; it never travels again, and it is not the session token. Each proof names the port the copy accepted the
// connection on and the page's fresh nonce. The labels differ so one value can never stand in for another.
const (
	returnClientLabel = "unravis-return-client-v1"
	returnServerLabel = "unravis-return-server-v1"
	returnCodeLabel   = "unravis-return-code-v1"
)

func returnProof(label, secret string, port int, parts ...string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(label))
	mac.Write([]byte{0})
	mac.Write([]byte(strconv.Itoa(port)))
	for _, part := range parts {
		mac.Write([]byte{0})
		mac.Write([]byte(part))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// ReturnClientProof is what the page sends to show it holds the return secret.
func ReturnClientProof(secret string, port int, nonce string) string {
	return returnProof(returnClientLabel, secret, port, nonce)
}

// ReturnServerProof is what the copy answers. salt is the copy's own fresh nonce when it has armed a launch code for this page, and ""
// when the copy is the one that launched the update and is still running. next is the port the app is served on now (0 with no salt): the
// page opens it only because this proof names it.
func ReturnServerProof(secret string, port int, nonce, salt string, next int) string {
	to := ""
	if next != 0 {
		to = strconv.Itoa(next)
	}
	return returnProof(returnServerLabel, secret, port, nonce, salt, to)
}

// ReturnLaunchCode is the single-use /launch code of one answered exchange. Both sides compute it and it is never sent in the answer, so a
// program that relays or replays a page's proof gets an answer it can do nothing with.
func ReturnLaunchCode(secret string, port int, nonce, salt string) string {
	return returnProof(returnCodeLabel, secret, port, nonce, salt)
}

// VerifyReturnClient reports, in constant time, whether proof is ReturnClientProof(secret, port, nonce).
func VerifyReturnClient(secret string, port int, nonce, proof string) bool {
	got, err := hex.DecodeString(proof)
	if err != nil || len(got) != sha256.Size || !ValidNonce(nonce) || secret == "" {
		return false
	}
	want, _ := hex.DecodeString(ReturnClientProof(secret, port, nonce))
	return hmac.Equal(got, want)
}
