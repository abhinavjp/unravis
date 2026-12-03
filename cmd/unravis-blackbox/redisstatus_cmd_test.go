package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

// writeRedisStatusFile puts a status file into the rig's Blackbox folder, written at `at`.
func writeRedisStatusFile(t *testing.T, r *rig, path string, state string, major int, cred bool, at time.Time) {
	t.Helper()
	cfg, err := blackbox.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"state":%q,"lastOK":%q,"redisVersionMajor":%d,"hasCredential":%v,"writtenAt":%q}`,
		state, at.Add(-time.Minute).UTC().Format(time.RFC3339), major, cred, at.UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(cfg.Folder, blackbox.RedisStatusFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRedisStatusVerbJSONShape(t *testing.T) {
	r, path, _ := redisRig(t, "")
	now := r.d.now()
	writeRedisStatusFile(t, r, path, "password-needed", 7, false, now)
	c, out, errs := r.do("redis-status", "--config", path, "--json")
	if c != 0 || errs != "" {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	var got struct {
		OK    bool `json:"ok"`
		Redis struct {
			State         string `json:"state"`
			Say           string `json:"say"`
			ShowScript    bool   `json:"showScript"`
			Version       int    `json:"version"`
			AclPossible   bool   `json:"aclPossible"`
			HasCredential bool   `json:"hasCredential"`
			LastOK        string `json:"lastOK"`
		} `json:"redis"`
		AclScript string `json:"aclScript"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !got.OK || got.Redis.State != "password-needed" || got.Redis.Say == "" || !got.Redis.ShowScript || got.Redis.Version != 7 ||
		!got.Redis.AclPossible || got.Redis.HasCredential || got.Redis.LastOK == "" {
		t.Fatalf("answer: %s", out)
	}
	if !strings.Contains(got.AclScript, "ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info +slowlog|get +latency|latest +client|list") ||
		!strings.Contains(got.AclScript, "ACL DELUSER unravis-bb") {
		t.Fatalf("script: %q", got.AclScript)
	}

	// With no next step there is no script key at all; the plain form prints the sentence.
	writeRedisStatusFile(t, r, path, "ok", 7, true, now)
	_, out, _ = r.do("redis-status", "--config", path, "--json")
	if strings.Contains(out, "aclScript") || !strings.Contains(out, `"showScript":false`) || !strings.Contains(out, `"state":"ok"`) {
		t.Fatalf("ok: %s", out)
	}
	writeRedisStatusFile(t, r, path, "ok", 3, false, now)
	if _, out, _ = r.do("redis-status", "--config", path, "--json"); !strings.Contains(out, `"state":"no-password-needed"`) {
		t.Fatalf("no password needed: %s", out)
	}
	writeRedisStatusFile(t, r, path, "denied", 3, true, now)
	if _, out, _ = r.do("redis-status", "--config", path, "--json"); !strings.Contains(out, `"state":"too-old-for-user"`) ||
		!strings.Contains(out, `"aclPossible":false`) || strings.Contains(out, "aclScript") {
		t.Fatalf("too old: %s", out)
	}
	if c, out, _ := r.do("redis-status", "--config", path); c != 0 || !strings.Contains(out, "older than version 6") {
		t.Fatalf("plain: %d %s", c, out)
	}
	if c, _, _ := r.do("redis-status", "--config", filepath.Join(r.dir, "none.json")); c != exitFail {
		t.Error("a missing settings file did not fail")
	}
}

// touchedSvc records every call of the service manager, State included.
type touchedSvc struct {
	*memSvc
	touched []string
}

func (s *touchedSvc) State(name string) (blackbox.SvcState, error) {
	s.touched = append(s.touched, "state")
	return s.memSvc.State(name)
}

func TestRedisStatusNeverElevatesOrTouchesService(t *testing.T) {
	r, path, dir := redisRig(t, "")
	now := r.d.now()
	writeRedisStatusFile(t, r, path, "password-refused", 7, true, now)
	svc := &touchedSvc{memSvc: &memSvc{}}
	elev := &fakeElev{}
	var touched []string
	r.d.sqlMgr = &blackbox.SQLManager{Svc: svc, Env: r.env}
	r.d.elev = elev
	r.d.redisCheck = func(int, string, string) error { touched = append(touched, "redisCheck"); return nil }
	r.d.sealer = func() (sealedfile.Protector, error) { touched = append(touched, "sealer"); return testSealer{}, nil }
	r.d.handover = func(context.Context, string, string) ([]byte, error) {
		touched = append(touched, "handover")
		return nil, nil
	}
	r.d.secretHandover = func(context.Context, string, string) ([]byte, error) {
		touched = append(touched, "secretHandover")
		return nil, nil
	}
	r.d.hostRun = func(context.Context, blackbox.HostOptions) error { touched = append(touched, "hostRun"); return nil }
	for _, args := range [][]string{{"redis-status", "--config", path}, {"redis-status", "--config", path, "--json"}} {
		if c, out, errs := r.do(args...); c != 0 {
			t.Fatalf("%d %s %s", c, out, errs)
		}
	}
	if len(elev.calls) != 0 || len(svc.calls) != 0 || len(svc.touched) != 0 || len(touched) != 0 {
		t.Fatalf("redis-status reached elevation or a service: elev=%v svc=%v/%v seams=%v", elev.calls, svc.calls, svc.touched, touched)
	}
	if _, err := os.Stat(dir); err == nil {
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("the locked redis folder was touched: %v", entries)
		}
	}
}

func TestRedisStatusOldFileIsUnknown(t *testing.T) {
	r, path, _ := redisRig(t, "")
	now := r.d.now()
	writeRedisStatusFile(t, r, path, "ok", 7, true, now.Add(-25*time.Hour))
	c, out, errs := r.do("redis-status", "--config", path, "--json")
	if c != 0 || errs != "" || !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, `"version":7`) || strings.Contains(out, "lastOK") {
		t.Fatalf("an old file: %d %s %s", c, out, errs)
	}
	cfg, _ := blackbox.LoadConfig(path)
	if err := os.Remove(filepath.Join(cfg.Folder, blackbox.RedisStatusFile)); err != nil {
		t.Fatal(err)
	}
	if _, out, _ = r.do("redis-status", "--config", path, "--json"); !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, "aclScript") {
		t.Fatalf("no file: %s", out)
	}
}
