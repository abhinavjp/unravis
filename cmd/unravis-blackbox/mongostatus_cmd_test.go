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

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

// writeMongoStatusFile puts a status file into the rig's Blackbox folder, written at `at`.
func writeMongoStatusFile(t *testing.T, path, state string, major int, cred bool, at time.Time) {
	t.Helper()
	cfg, err := blackbox.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"state":%q,"lastOK":%q,"versionMajor":%d,"hasCredential":%v,"replicaSet":false,"wide":false,"writtenAt":%q}`,
		state, at.Add(-time.Minute).UTC().Format(time.RFC3339), major, cred, at.UTC().Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(cfg.Folder, blackbox.MongoStatusFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMongoStatusVerbJSONShape(t *testing.T) {
	r, path, _ := redisRig(t, "")
	now := r.d.now()
	writeMongoStatusFile(t, path, "credential-needed", 7, false, now)
	c, out, errs := r.do("mongo-status", "--config", path, "--json")
	if c != 0 || errs != "" {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	var got struct {
		OK    bool `json:"ok"`
		Mongo struct {
			State         string `json:"state"`
			Say           string `json:"say"`
			ShowScript    bool   `json:"showScript"`
			Version       int    `json:"version"`
			ReplicaSet    bool   `json:"replicaSet"`
			HasCredential bool   `json:"hasCredential"`
			Wide          bool   `json:"wide"`
			LastOK        string `json:"lastOK"`
		} `json:"mongo"`
		AclScript string `json:"aclScript"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !got.OK || got.Mongo.State != "credential-needed" || got.Mongo.Say == "" || !got.Mongo.ShowScript || got.Mongo.Version != 7 ||
		got.Mongo.HasCredential || got.Mongo.LastOK == "" {
		t.Fatalf("answer: %s", out)
	}
	if !strings.Contains(got.AclScript, "passwordPrompt()") || !strings.Contains(got.AclScript, `db.dropUser("unravis-bb")`) {
		t.Fatalf("script: %q", got.AclScript)
	}

	writeMongoStatusFile(t, path, "ok", 7, true, now)
	_, out, _ = r.do("mongo-status", "--config", path, "--json")
	if strings.Contains(out, "aclScript") || !strings.Contains(out, `"showScript":false`) || !strings.Contains(out, `"state":"ok"`) {
		t.Fatalf("ok: %s", out)
	}
	writeMongoStatusFile(t, path, "ok", 7, false, now)
	if _, out, _ = r.do("mongo-status", "--config", path, "--json"); !strings.Contains(out, `"state":"no-credential-needed"`) {
		t.Fatalf("no credential needed: %s", out)
	}
	if c, out, _ := r.do("mongo-status", "--config", path); c != 0 || !strings.Contains(out, "MongoDB is being recorded") {
		t.Fatalf("plain: %d %s", c, out)
	}
	if c, _, _ := r.do("mongo-status", "--config", filepath.Join(r.dir, "none.json")); c != exitFail {
		t.Error("a missing settings file did not fail")
	}
	cfg, _ := blackbox.LoadConfig(path)
	if err := os.Remove(filepath.Join(cfg.Folder, blackbox.MongoStatusFile)); err != nil {
		t.Fatal(err)
	}
	if _, out, _ = r.do("mongo-status", "--config", path, "--json"); !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, "aclScript") {
		t.Fatalf("no file: %s", out)
	}
}

func TestMongoStatusNeverElevatesOrConnects(t *testing.T) {
	r, path, _ := redisRig(t, "")
	now := r.d.now()
	writeMongoStatusFile(t, path, "auth-refused", 7, true, now)
	svc := &touchedSvc{memSvc: &memSvc{}}
	elev := &fakeElev{}
	var touched []string
	r.d.sqlMgr = &blackbox.SQLManager{Svc: svc, Env: r.env}
	r.d.elev = elev
	r.d.mongoCheck = func(bbmongo.Credential) (int, string, string, error) {
		touched = append(touched, "mongoCheck")
		return 0, "", "", nil
	}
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
	for _, args := range [][]string{{"mongo-status", "--config", path}, {"mongo-status", "--config", path, "--json"}} {
		if c, out, errs := r.do(args...); c != 0 {
			t.Fatalf("%d %s %s", c, out, errs)
		}
	}
	if len(elev.calls) != 0 || len(svc.calls) != 0 || len(svc.touched) != 0 || len(touched) != 0 {
		t.Fatalf("mongo-status reached elevation, a service or a connection: elev=%v svc=%v/%v seams=%v", elev.calls, svc.calls, svc.touched, touched)
	}
	cfg, _ := blackbox.LoadConfig(path)
	if _, err := os.Stat(filepath.Join(cfg.Folder, "mongo")); err == nil {
		t.Error("the locked mongo folder was created")
	}
}

func TestMongoStatusOldFileIsUnknown(t *testing.T) {
	r, path, _ := redisRig(t, "")
	writeMongoStatusFile(t, path, "ok", 7, true, r.d.now().Add(-25*time.Hour))
	c, out, errs := r.do("mongo-status", "--config", path, "--json")
	if c != 0 || errs != "" || !strings.Contains(out, `"state":"unknown"`) || strings.Contains(out, `"version":7`) || strings.Contains(out, "lastOK") {
		t.Fatalf("an old file: %d %s %s", c, out, errs)
	}
}
