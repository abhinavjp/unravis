package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

type repairFakeSvc struct {
	state     blackbox.SvcState
	repairRes blackbox.RepairResult
	repairErr error
	repaired  []string
	calls     []string
}

func (f *repairFakeSvc) State(string) (blackbox.SvcState, error) { return f.state, nil }
func (f *repairFakeSvc) Create(blackbox.ServiceSpec) error {
	f.calls = append(f.calls, "create")
	return nil
}
func (f *repairFakeSvc) Start(string) error  { f.calls = append(f.calls, "start"); return nil }
func (f *repairFakeSvc) Stop(string) error   { f.calls = append(f.calls, "stop"); return nil }
func (f *repairFakeSvc) Delete(string) error { f.calls = append(f.calls, "delete"); return nil }
func (f *repairFakeSvc) Repair(name string) (blackbox.RepairResult, error) {
	f.calls = append(f.calls, "repair")
	f.repaired = append(f.repaired, name)
	return f.repairRes, f.repairErr
}

type repairFakeEnv struct {
	blackbox.Env
	admin   bool
	progDir string
}

func (e repairFakeEnv) IsAdmin() bool               { return e.admin }
func (e repairFakeEnv) ProgramDir() (string, error) { return e.progDir, nil }

func TestRepairCommandsAcceptOnlyJSONAndAnswerFile(t *testing.T) {
	for _, cmd := range []string{"repair-service", "repair-sql-service"} {
		for _, badArgs := range [][]string{
			{cmd, "--config", "x.json"},
			{cmd, "--key-file", "k"},
			{cmd, "--port", "1234"},
			{cmd, "--name", "bb"},
			{cmd, "--service", "svc"},
			{cmd, "--delete-recordings"},
			{cmd, "extra-arg"},
		} {
			t.Run(strings.Join(badArgs, "_"), func(t *testing.T) {
				svc := &repairFakeSvc{state: blackbox.SvcStopped}
				env := repairFakeEnv{admin: true, progDir: t.TempDir()}
				d := deps{
					mgr:    &blackbox.Manager{Svc: svc, Env: env},
					sqlMgr: &blackbox.SQLManager{Svc: svc, Env: env},
					exeDir: func() string { return t.TempDir() },
					now:    time.Now,
				}
				var out, errBuf bytes.Buffer
				code := run(badArgs, &out, &errBuf, d)
				if code != exitUsage {
					t.Fatalf("args %v: code=%d, want %d (stderr=%q)", badArgs, code, exitUsage, errBuf.String())
				}
				if len(svc.calls) != 0 {
					t.Fatalf("args %v: service was called: %v", badArgs, svc.calls)
				}
			})
		}
	}
}

func TestRepairCommandsAcceptAnswerFile(t *testing.T) {
	cases := []struct {
		cmd     string
		service string
	}{
		{"repair-service", blackbox.ServiceName},
		{"repair-sql-service", blackbox.SQLServiceName},
	}
	for _, tc := range cases {
		t.Run(tc.cmd, func(t *testing.T) {
			ansPath := filepath.Join(t.TempDir(), "answer.json")
			if err := os.WriteFile(ansPath, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			svc := &repairFakeSvc{
				state:     blackbox.SvcStopped,
				repairRes: blackbox.RepairResult{StartChanged: true, RecoveryChanged: false},
			}
			env := repairFakeEnv{admin: true, progDir: t.TempDir()}
			d := deps{
				mgr:    &blackbox.Manager{Svc: svc, Env: env},
				sqlMgr: &blackbox.SQLManager{Svc: svc, Env: env},
				exeDir: func() string { return t.TempDir() },
				now:    time.Now,
			}
			var out, errBuf bytes.Buffer
			code := run([]string{tc.cmd, "--json", blackbox.AnswerFileFlag, ansPath}, &out, &errBuf, d)
			if code == exitUsage {
				t.Fatalf("args rejected as usage error: stderr=%q", errBuf.String())
			}
			if code == exitOK {
				raw, err := os.ReadFile(ansPath)
				if err != nil {
					t.Fatal(err)
				}
				var got struct {
					OK      bool   `json:"ok"`
					Service string `json:"service"`
				}
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatalf("bad json in answer file %q: %v", string(raw), err)
				}
				if !got.OK || got.Service != tc.service {
					t.Fatalf("unexpected answer: %+v", got)
				}
				if len(svc.repaired) != 1 || svc.repaired[0] != tc.service {
					t.Fatalf("repaired=%v, want [%s]", svc.repaired, tc.service)
				}
			}
		})
	}
}

func TestConfigsMatchMarshalledJSON(t *testing.T) {
	base := blackbox.Default()
	base.Name = "web-a"

	// Empty Targets slice vs nil both marshal with Targets omitted.
	emptyTargets := base
	emptyTargets.Targets = []blackbox.Target{}
	if !configsMatch(base, emptyTargets) {
		t.Fatal("expected nil and empty Targets slice to match")
	}

	// Default ProcessScope spellings ("", "top", "top10") all marshal omitted.
	top := base
	top.Record.ProcessScope = "top"
	top10 := base
	top10.Record.ProcessScope = "top10"
	if !configsMatch(base, top) || !configsMatch(base, top10) || !configsMatch(top, top10) {
		t.Fatal("expected empty, top and top10 processScope to match")
	}

	// A real setting difference must not match.
	diff := base
	diff.Port = base.Port + 1
	if configsMatch(base, diff) {
		t.Fatal("expected configs with different ports not to match")
	}
}

func TestRepairCommandsJSONAnswer(t *testing.T) {
	cases := []struct {
		cmd     string
		service string
	}{
		{"repair-service", blackbox.ServiceName},
		{"repair-sql-service", blackbox.SQLServiceName},
	}
	for _, tc := range cases {
		t.Run(tc.cmd, func(t *testing.T) {
			svc := &repairFakeSvc{
				state:     blackbox.SvcStopped,
				repairRes: blackbox.RepairResult{StartChanged: true, RecoveryChanged: false},
			}
			env := repairFakeEnv{admin: true, progDir: t.TempDir()}
			d := deps{
				mgr:    &blackbox.Manager{Svc: svc, Env: env},
				sqlMgr: &blackbox.SQLManager{Svc: svc, Env: env},
				exeDir: func() string { return t.TempDir() },
				now:    time.Now,
			}
			var out, errBuf bytes.Buffer
			code := run([]string{tc.cmd, "--json"}, &out, &errBuf, d)
			if code != exitOK {
				t.Fatalf("code=%d, want 0 (stderr=%q)", code, errBuf.String())
			}
			var got struct {
				OK              bool   `json:"ok"`
				StartChanged    bool   `json:"startChanged"`
				RecoveryChanged bool   `json:"recoveryChanged"`
				Service         string `json:"service"`
			}
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("bad json %q: %v", out.String(), err)
			}
			if !got.OK || !got.StartChanged || got.RecoveryChanged || got.Service != tc.service {
				t.Fatalf("unexpected answer: %+v", got)
			}
			if len(svc.repaired) != 1 || svc.repaired[0] != tc.service {
				t.Fatalf("repaired=%v, want [%s]", svc.repaired, tc.service)
			}
		})
	}
}

func TestRepairCommandsInSEC15PickList(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	for _, want := range []string{`cmd == "repair-service"`, `cmd == "repair-sql-service"`} {
		if !strings.Contains(text, want) {
			t.Errorf("main.go SEC-15 pick list missing %s", want)
		}
	}
}
