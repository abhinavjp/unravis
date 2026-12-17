package main

// handover_apppipe.go: how set-mongo-credentials and set-redis-password get a typed login on a PC with no key keeper (BL-998).
//
// Unravis (the app) serves one private pipe and starts this program with --app-pipe <name> --handover-nonce <word>. This program connects
// to it, checks that the pipe is served by the very process that started it (its parent) in its own Windows session, says the nonce on
// the first line, and then reads ONE JSON message of at most 4096 bytes. The nonce is not a secret: it only lets the app know that the
// program that connected is the one it started. The login is never printed, logged or echoed, and every failure is the one fixed reason
// (reasonLoginHandover). This is NOT the keeper dialer: keeperwire.NewPipeDialer insists on the keeper's service and is left as it is.

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

const (
	appPipePrefix   = `\\.\pipe\unravis-bb-`
	appPipeHexLen   = 32
	appPipeMaxBytes = 4096
)

// appPipeDeadline bounds the whole exchange from the moment the pipe is open. A test seam; no flag or variable of the environment sets it.
var appPipeDeadline = handoverTimeout

// appPipeConn is the opened pipe with what Windows says about the program that serves it.
type appPipeConn struct {
	Conn          appPipeIO
	ServerPID     uint32
	ServerSession uint32
}

// appPipeIO is the opened pipe: bytes in and out, with a deadline.
type appPipeIO interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
}

// appPipeHooks are the parts that need Windows: opening the pipe, and who this program's parent and own session are. Tests replace them.
var (
	dialAppPipe = realDialAppPipe
	ownParent   = realOwnParent
)

// validAppPipe accepts only \\.\pipe\unravis-bb- and 32 lower case hex digits, so a bad command line cannot point this elevated program
// at any other pipe (or at another machine).
func validAppPipe(pipe string) bool {
	if len(pipe) != len(appPipePrefix)+appPipeHexLen || !strings.HasPrefix(pipe, appPipePrefix) {
		return false
	}
	return allLowerHex(pipe[len(appPipePrefix):])
}

// validNonce is 32 lower case hex digits.
func validNonce(n string) bool { return len(n) == appPipeHexLen && allLowerHex(n) }

func allLowerHex(s string) bool {
	for _, c := range s {
		if !isLowerHex(c) {
			return false
		}
	}
	return true
}

// fetchAppPipe takes the login from the app over its private pipe and returns it as the keeper's document ({"v":1,"kind","user",
// "password"}), which the existing parsers read. kind is "mongo" or "redis". The caller wipes the result.
func fetchAppPipe(ctx context.Context, pipe, nonce, kind string) ([]byte, error) {
	if !validAppPipe(pipe) || !validNonce(nonce) || (kind != "mongo" && kind != "redis") {
		return nil, errHandover
	}
	ctx, cancel := context.WithTimeout(ctx, appPipeDeadline)
	defer cancel()
	parent, session, err := ownParent()
	if err != nil || parent == 0 {
		return nil, errHandover
	}
	end, err := dialAppPipe(ctx, pipe)
	if err != nil {
		return nil, errHandover
	}
	defer func() { _ = end.Conn.Close() }()
	// Who serves the pipe is checked before anything is said or read: it must be the program that started this one, in this session.
	if end.ServerPID != parent || end.ServerSession != session {
		return nil, errHandover
	}
	_ = end.Conn.SetDeadline(time.Now().Add(appPipeDeadline))
	if _, err := io.WriteString(end.Conn, nonce+"\n"); err != nil {
		return nil, errHandover
	}
	raw, err := io.ReadAll(io.LimitReader(end.Conn, appPipeMaxBytes+1))
	defer wipe(raw)
	if err != nil || len(raw) == 0 || len(raw) > appPipeMaxBytes {
		return nil, errHandover
	}
	return decodeAppPipe(raw, nonce, kind)
}

// decodeAppPipe reads the one message strictly: no unknown field, nothing after the object, the nonce, version and kind as expected.
func decodeAppPipe(raw []byte, nonce, kind string) ([]byte, error) {
	var doc struct {
		Nonce    string `json:"nonce"`
		V        int    `json:"v"`
		Kind     string `json:"kind"`
		User     string `json:"user"`
		Password string `json:"password"`
		Address  string `json:"address"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&doc) != nil {
		return nil, errHandover
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errHandover
	}
	if subtle.ConstantTimeCompare([]byte(doc.Nonce), []byte(nonce)) != 1 || doc.V != 1 || doc.Kind != kind {
		return nil, errHandover
	}
	out, err := json.Marshal(struct { //nolint:gosec // G117: the typed login, handed on to the keeper-format reader in this process only; never logged or saved
		V        int    `json:"v"`
		Kind     string `json:"kind"`
		User     string `json:"user"`
		Password string `json:"password"`
		Address  string `json:"address,omitempty"`
	}{doc.V, doc.Kind, doc.User, doc.Password, doc.Address})
	if err != nil {
		return nil, errHandover
	}
	return out, nil
}

// appPipeUsage is the usage error for a command line that misuses --app-pipe or --handover-nonce, or "" when it is fine. It never repeats
// a value that was given.
func appPipeUsage(cmd, appPipe, nonce, keeperPipe, secretHandover string, credStdin bool) string {
	if appPipe == "" && nonce == "" {
		return ""
	}
	switch {
	case cmd != "set-mongo-credentials" && cmd != "set-redis-password":
		return "--app-pipe and --handover-nonce belong only to set-mongo-credentials and set-redis-password"
	case appPipe == "" || nonce == "":
		return "--app-pipe and --handover-nonce are used together"
	case keeperPipe != "" || secretHandover != "" || credStdin:
		return "--app-pipe cannot be used with --keeper-pipe, --secret-handover or --credential-stdin"
	}
	return ""
}
