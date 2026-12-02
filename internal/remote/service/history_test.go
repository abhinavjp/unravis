package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/remote/registry"
	"api-audit-explorer/internal/remote/sshdirect"
	"api-audit-explorer/internal/remote/transport"
)

func historyAudit(t *testing.T, n int, damage func(*blackbox.AuditLine)) string {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	var prev string
	for seq := 1; seq <= n; seq++ {
		line := blackbox.AuditLine{Seq: seq, Who: "test", Prev: prev}
		unsigned, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(unsigned)
		line.Hash = hex.EncodeToString(hash[:])
		if seq == n && damage != nil {
			damage(&line)
		}
		if err := enc.Encode(line); err != nil {
			t.Fatal(err)
		}
		prev = line.Hash
	}
	return b.String()
}

type historyConn struct {
	*fakeConn
	listedSize int64
	opens      []string
}

func (c *historyConn) List(ctx context.Context, dir string) ([]transport.FileInfo, error) {
	files, err := c.fakeConn.List(ctx, dir)
	for i := range files {
		if files[i].Name == blackbox.ConfigAuditFile && c.listedSize != 0 {
			files[i].Size = c.listedSize
		}
	}
	return files, err
}

func (c *historyConn) Open(ctx context.Context, path string, off int64) (io.ReadCloser, error) {
	c.opens = append(c.opens, path)
	return c.fakeConn.Open(ctx, path, off)
}

func TestConfigHistory(t *testing.T) {
	const windowsDir = `D:\Blackbox\CoNfIg-ChAnGeS` // winok: fake remote path, never opened locally
	const slashDir = `D:/Blackbox/config-changes`
	const linuxDir = `/var/lib/blackbox/config-changes` // winok: fake remote path, never opened locally
	for _, tc := range []struct {
		name, dir, path string
		entries         int
		damage          func(*blackbox.AuditLine)
		missing         bool
		withPending     bool
		listedSize      int64
		wantProblem     string
		wantLines       int
		wantFirst       int
	}{
		{name: "good chain keeps newest", dir: windowsDir, path: windowsDir + `\audit.jsonl`, entries: 22, wantLines: 20, wantFirst: 3},
		{name: "broken sequence", dir: slashDir, path: `D:\Blackbox\config-changes\audit.jsonl`, entries: 2, damage: func(l *blackbox.AuditLine) { l.Seq++ }, wantProblem: "line 2 has the wrong number", wantLines: 1, wantFirst: 1}, // winok: expected path passed to the fake transport
		{name: "broken previous hash", dir: linuxDir, path: linuxDir + "/audit.jsonl", entries: 2, damage: func(l *blackbox.AuditLine) { l.Prev = "bad" }, wantProblem: "line 2 does not follow line 1", wantLines: 1, wantFirst: 1},
		{name: "broken hash", dir: windowsDir, path: windowsDir + `\audit.jsonl`, entries: 2, damage: func(l *blackbox.AuditLine) { l.Hash = "bad" }, wantProblem: "line 2 was changed", wantLines: 1, wantFirst: 1},
		{name: "empty", dir: windowsDir, path: windowsDir + `\audit.jsonl`},
		{name: "missing", dir: windowsDir, missing: true},
		{name: "pending without audit", dir: windowsDir, missing: true, withPending: true},
		{name: "over byte cap", dir: windowsDir, listedSize: RemoteAuditMaxBytes + 1, wantProblem: auditTooLong},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, func(in *registry.AddInput) {
				if strings.HasPrefix(tc.dir, "/") {
					in.OS = "linux"
				}
				in.Folders[registry.FolderBlackbox] = []string{`D:\Blackbox`, tc.dir} // winok: fake remote paths, never opened locally
			})
			r.pin(t)
			files := map[string]string{}
			if !tc.missing {
				files[blackbox.ConfigAuditFile] = historyAudit(t, tc.entries, tc.damage)
			}
			if tc.withPending {
				files["PENDING.JSON"] = "marker contents are never read"
			}
			dir := tc.dir
			if tc.path != "" {
				dir = tc.path[:strings.LastIndexAny(tc.path, `\/`)]
			}
			r.conn.files[dir] = files
			c := &historyConn{fakeConn: r.conn, listedSize: tc.listedSize}
			r.svc.d.Connect = func(context.Context, sshdirect.Config) (Conn, error) { return c, nil }

			got, err := r.svc.ConfigHistory(context.Background(), r.id, "")
			if err != nil || got.Verified != (tc.wantProblem == "") || got.Problem != tc.wantProblem || got.Pending != tc.withPending || len(got.Lines) != tc.wantLines {
				t.Fatalf("history = %+v, err = %v", got, err)
			}
			if tc.wantLines > 0 && got.Lines[0].Seq != tc.wantFirst {
				t.Errorf("first sequence = %d, want %d", got.Lines[0].Seq, tc.wantFirst)
			}
			if strings.Join(c.opens, ",") != tc.path || !c.closed {
				t.Errorf("opened = %q, want %q, closed = %v", c.opens, tc.path, c.closed)
			}
		})
	}
}

func TestConfigHistoryRequiresItsOwnBlackboxFolder(t *testing.T) {
	r := newRig(t, func(in *registry.AddInput) {
		in.Folders[registry.FolderOther] = []string{`D:\Blackbox\config-changes`} // winok: fake remote path, never opened locally
	})
	_, err := r.svc.ConfigHistory(context.Background(), r.id, "")
	if !errors.Is(err, ErrConfigHistoryFolder) || len(r.cfgSeen) != 0 {
		t.Fatalf("err = %v, sign-ins = %d", err, len(r.cfgSeen))
	}
}

type saltHistoryConn struct {
	*saltConn
	dir, audit string
}

func (c saltHistoryConn) Exec(ctx context.Context, cmd string, maxBytes int) ([]byte, error) {
	var result string
	switch {
	case strings.Contains(cmd, "realpath -e") && strings.Contains(cmd, c.dir+"/audit.jsonl"):
		result = c.dir + "/audit.jsonl"
	case strings.Contains(cmd, "realpath -e") && strings.Contains(cmd, c.dir):
		result = c.dir
	case strings.Contains(cmd, "ls -l") && strings.Contains(cmd, c.dir):
		result = fmt.Sprintf("-rw------- 1 root root %d 1700000100 audit.jsonl\n-rw------- 1 root root 1 1700000100 pending.json", len(c.audit))
	case strings.Contains(cmd, "stat -c") && strings.Contains(cmd, c.dir+"/audit.jsonl"):
		result = fmt.Sprint(len(c.audit))
	case strings.Contains(cmd, "dd if=") && strings.Contains(cmd, c.dir+"/audit.jsonl"):
		result = base64.StdEncoding.EncodeToString([]byte(c.audit))
	default:
		return c.saltConn.Exec(ctx, cmd, maxBytes)
	}
	if !strings.Contains(cmd, "'web-01'") {
		return nil, errors.New("history read did not select web-01")
	}
	return json.Marshal(map[string]string{"web-01": result})
}

func TestConfigHistoryOverSalt(t *testing.T) {
	const dir = "/var/lib/blackbox/config-changes" // winok: fake Salt minion path, never opened locally
	r, c := saltRig(t, "web-01", "web-02")
	if _, err := r.reg.Update(r.id, registry.Patch{Folders: &map[string][]string{registry.FolderBlackbox: {dir}}}); err != nil {
		t.Fatal(err)
	}
	conn := saltHistoryConn{saltConn: c, dir: dir, audit: historyAudit(t, 2, nil)}
	r.svc.d.Connect = func(context.Context, sshdirect.Config) (Conn, error) { return conn, nil }
	got, err := r.svc.ConfigHistory(context.Background(), r.id, "web-01")
	if err != nil || !got.Verified || !got.Pending || len(got.Lines) != 2 || !c.closed {
		t.Fatalf("history = %+v, closed = %v, err = %v", got, c.closed, err)
	}
}

// historyChain writes audit lines from..to that carry on from prev and returns the text and the last line's hash.
func historyChain(t *testing.T, from, to int, prev string) (string, string) {
	t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	for seq := from; seq <= to; seq++ {
		line := blackbox.AuditLine{Seq: seq, Who: "test", Prev: prev}
		unsigned, err := json.Marshal(line)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(unsigned)
		line.Hash = hex.EncodeToString(hash[:])
		if err := enc.Encode(line); err != nil {
			t.Fatal(err)
		}
		prev = line.Hash
	}
	return b.String(), prev
}

// After a roll-over the current file starts at a later line. It is trusted only when the archive right before it is
// there, verifies and ends on the line it follows; a current file that is missing or starts over while archives
// exist is tampering (SWP-1126-4 review).
func TestConfigHistoryChecksTheArchiveBeforeTheCurrentFile(t *testing.T) {
	const dir = `D:\Blackbox\config-changes` // winok: fake remote path, never opened locally
	archive3 := blackbox.AuditArchiveName(3)
	for _, tc := range []struct {
		name        string
		build       func(t *testing.T) map[string]string
		listedSize  int64
		wantProblem string
		wantLines   int
		wantOpens   int
	}{
		{name: "anchored", build: func(t *testing.T) map[string]string {
			a, last := historyChain(t, 1, 3, "")
			c, _ := historyChain(t, 4, 5, last)
			return map[string]string{archive3: a, blackbox.ConfigAuditFile: c}
		}, wantLines: 2, wantOpens: 2},
		{name: "archive missing from the folder", build: func(t *testing.T) map[string]string {
			_, last := historyChain(t, 1, 3, "")
			c, _ := historyChain(t, 4, 5, last)
			return map[string]string{blackbox.ConfigAuditFile: c}
		}, wantProblem: blackbox.AuditAnchorMissing, wantLines: 2, wantOpens: 1},
		{name: "archive from another chain", build: func(t *testing.T) map[string]string {
			a, _ := historyChain(t, 1, 3, "")
			c, _ := historyChain(t, 4, 5, "not-the-hash")
			return map[string]string{archive3: a, blackbox.ConfigAuditFile: c}
		}, wantProblem: blackbox.AuditAnchorMissing, wantLines: 2, wantOpens: 2},
		{name: "current file missing while an archive exists", build: func(t *testing.T) map[string]string {
			a, _ := historyChain(t, 1, 3, "")
			return map[string]string{archive3: a}
		}, wantProblem: blackbox.AuditArchivesCurrentProblem(false, nil), wantOpens: 0},
		{name: "current file starts over while an archive exists", build: func(t *testing.T) map[string]string {
			a, _ := historyChain(t, 1, 3, "")
			c, _ := historyChain(t, 1, 2, "")
			return map[string]string{archive3: a, blackbox.ConfigAuditFile: c}
		}, wantProblem: blackbox.AuditArchivesCurrentProblem(true, []blackbox.AuditLine{{Seq: 1}}), wantLines: 2, wantOpens: 1},
		{name: "a leftover temporary file means a roll-over stopped", build: func(t *testing.T) map[string]string {
			c, _ := historyChain(t, 4, 5, "x")
			return map[string]string{blackbox.ConfigAuditFile + ".new": c}
		}, wantProblem: blackbox.AuditArchivesCurrentProblem(false, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, func(in *registry.AddInput) {
				in.Folders[registry.FolderBlackbox] = []string{`D:\Blackbox`, dir} // winok: fake remote paths, never opened locally
			})
			r.pin(t)
			r.conn.files[dir] = tc.build(t)
			c := &historyConn{fakeConn: r.conn}
			r.svc.d.Connect = func(context.Context, sshdirect.Config) (Conn, error) { return c, nil }
			got, err := r.svc.ConfigHistory(context.Background(), r.id, "")
			if err != nil || got.Verified != (tc.wantProblem == "") || got.Problem != tc.wantProblem || len(got.Lines) != tc.wantLines {
				t.Fatalf("history = %+v, err = %v", got, err)
			}
			if len(c.opens) != tc.wantOpens {
				t.Errorf("opened %q, want %d files", c.opens, tc.wantOpens)
			}
		})
	}
}
