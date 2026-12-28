package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

func bl1205Env(t *testing.T, remote string) *redisEnv {
	t.Helper()
	enc := ""
	if remote != "" {
		enc = "system"
	}
	words := blackbox.DescribeRedis(blackbox.RedisStatus{State: blackbox.RedisOK, HasCredential: true, RemoteAddress: remote, Encryption: enc}, time.Now())
	raw, err := json.Marshal(map[string]any{"ok": true, "redis": words})
	if err != nil {
		t.Fatal(err)
	}
	cfg := blackbox.Default()
	r := &redisEnv{keeper: &fakeSecretKeeper{}, elev: &recElev{answer: `{"ok":true}`}, log: &bytes.Buffer{}}
	r.bbEnv = newBBEnvWith(t, func(d *BlackboxDeps) {
		d.ThisPC = &blackbox.ThisPC{Elev: r.elev, Program: filepath.Join(os.TempDir(), "unravis-blackbox.exe")}
		d.RedisStatus = func(context.Context) ([]byte, error) { return raw, nil }
		d.Scan = func() (blackbox.LocalFound, error) {
			return blackbox.LocalFound{Installed: true, Running: true, Settings: &cfg}, nil
		}
	}, WithLogger(bufLogger(r.log)), func(h *handler) { h.redisKeeper = r.keeper })
	return r
}

// BL-1205: a password typed with no address while the recorder reads another server is refused before it is handed to anything.
func TestBL1205PasswordWithoutAddressIsRefusedWhileARemoteRedisIsRead(t *testing.T) {
	r := bl1205Env(t, "cache.example:6379")
	res := r.post(redisCredPath, bl1040RedisBody(``))
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), `"reason":"redis-saved-remote"`) {
		t.Errorf("%d %s", res.Code, res.Body)
	}
	if r.keeper.handoverCount() != 0 || len(r.elev.calls()) != 0 {
		t.Error("the password reached the keeper or the helper")
	}
	if strings.Contains(res.Body.String()+r.log.String(), plantedSecret) {
		t.Error("the password is in the answer or the log")
	}
}

// Choosing this PC on purpose (the whole form sends an Encryption choice, or a local address) still switches back, and says so to the helper.
func TestBL1205ThisPCChosenOnPurposeIsNamedToTheHelper(t *testing.T) {
	for _, extra := range []string{`,"tlsMode":"off"`, `,"address":"localhost:6379"`} {
		r := bl1205Env(t, "cache.example:6379")
		res := r.post(redisCredPath, bl1040RedisBody(extra))
		argv := fmt.Sprint(r.elev.calls())
		if res.Code != http.StatusOK || !strings.Contains(argv, "--redis-address 127.0.0.1:6379") || strings.Contains(argv, "--accept-remote") {
			t.Errorf("%s: %d %s %s", extra, res.Code, res.Body, argv)
		}
		if len(r.keeper.redisAddress) != 0 {
			t.Errorf("%s: handed over for %q, want this PC", extra, r.keeper.redisAddress)
		}
	}
	r := bl1205Env(t, "")
	if res := r.post(redisCredPath, bl1040RedisBody(``)); res.Code != http.StatusOK || strings.Contains(fmt.Sprint(r.elev.calls()), "--redis-address") {
		t.Errorf("this PC's own Redis: %d %s %v", res.Code, res.Body, r.elev.calls())
	}
}
