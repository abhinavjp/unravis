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

// The update-restart proofs (docs/ui/update-restart-flow.md). The page that pressed Update asks the new copy whether it is back without
// ever sending the session token: it sends a fresh nonce and a client proof, and the copy answers with a server proof. Each proof is
// HMAC-SHA256(token, label, port, nonce), the port being the one the copy accepted the connection on, so a process squatting the old
// port cannot learn the token, cannot forge the server proof, and cannot relay the exchange to the real copy on another port. The two
// labels differ so one proof can never stand in for the other.
const (
	returnClientLabel = "unravis-return-client-v1"
	returnServerLabel = "unravis-return-server-v1"
)

func returnProof(label, token string, port int, nonce string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte(label))
	mac.Write([]byte{0})
	mac.Write([]byte(strconv.Itoa(port)))
	mac.Write([]byte{0})
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

// ReturnClientProof is what the page sends to show it holds the token.
func ReturnClientProof(token string, port int, nonce string) string {
	return returnProof(returnClientLabel, token, port, nonce)
}

// ReturnServerProof is what the copy answers to show it holds the token.
func ReturnServerProof(token string, port int, nonce string) string {
	return returnProof(returnServerLabel, token, port, nonce)
}

// VerifyReturnClient reports, in constant time, whether proof is ReturnClientProof(token, port, nonce).
func VerifyReturnClient(token string, port int, nonce, proof string) bool {
	got, err := hex.DecodeString(proof)
	if err != nil || len(got) != sha256.Size || !ValidNonce(nonce) || token == "" {
		return false
	}
	want, _ := hex.DecodeString(ReturnClientProof(token, port, nonce))
	return hmac.Equal(got, want)
}
