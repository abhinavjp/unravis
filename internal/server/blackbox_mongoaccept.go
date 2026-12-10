package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const mongoAcceptLife = 10 * time.Minute

// The process keeps the key in memory, so every restart invalidates outstanding warnings.
var mongoAcceptKey = newMongoAcceptKey()

type mongoWarningKey [32]byte

type mongoWarningScope struct {
	address, mode, caFile, authDB, savedID string
	testOnly                               bool
}

func newMongoAcceptKey() (key mongoWarningKey) {
	_, _ = rand.Read(key[:]) // crypto/rand either supplies the entire key or terminates the process
	return key
}

func (k mongoWarningKey) issue(scope mongoWarningScope, now time.Time) string {
	expiry := strconv.FormatInt(now.Add(mongoAcceptLife).UnixMilli(), 10)
	return expiry + "." + k.signature(scope, expiry)
}

func (k mongoWarningKey) valid(token string, scope mongoWarningScope, now time.Time) bool {
	expiry, sig, ok := strings.Cut(token, ".")
	deadline, err := strconv.ParseInt(expiry, 10, 64)
	return ok && err == nil && now.UnixMilli() < deadline &&
		hmac.Equal([]byte(sig), []byte(k.signature(scope, expiry)))
}

func (k mongoWarningKey) signature(scope mongoWarningScope, expiry string) string {
	mac := hmac.New(sha256.New, k[:])
	_, _ = fmt.Fprintf(mac, "%q %q %q %q %q %t %q", scope.address, scope.mode, scope.caFile, scope.authDB, scope.savedID, scope.testOnly, expiry)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
