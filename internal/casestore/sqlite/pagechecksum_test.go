package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/casestore"
)

// BL-1241: a case that was read while something wrote to it could read as
// "damaged" afterwards, because a connection opened at the wrong moment wrote
// pages without new checksums.

func pageChecksumsOn(t *testing.T, conn *sql.Conn) bool {
	t.Helper()
	var on string
	if err := conn.QueryRowContext(cctx, "PRAGMA checksum_verification").Scan(&on); err != nil {
		t.Fatal(err)
	}
	return on == "1"
}

func poolConn(t *testing.T, c *Case) *sql.Conn {
	t.Helper()
	conn, err := c.db.Conn(cctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func onConn(t *testing.T, conn *sql.Conn, q string) {
	t.Helper()
	if _, err := conn.ExecContext(cctx, q); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// The one order that did the damage, step by step.
func TestConnectionOpenedWhilePageOneIsInTheLogWritesChecksums(t *testing.T) {
	_, c, _ := newRunCase(t)
	a := poolConn(t, c)
	onConn(t, a, "CREATE TABLE zz(id INTEGER PRIMARY KEY, x)") // puts page 1 in the log
	onConn(t, a, "INSERT INTO zz VALUES(1, zeroblob(3000)),(2, zeroblob(3000))")
	b := poolConn(t, c)
	if !pageChecksumsOn(t, b) {
		t.Error("a connection opened while page 1 is in the log does not use page checksums")
	}
	onConn(t, a, "PRAGMA wal_checkpoint(PASSIVE)")
	onConn(t, a, "UPDATE zz SET x=randomblob(3000) WHERE id=2") // a data page only
	onConn(t, b, "PRAGMA wal_checkpoint(PASSIVE)")
	var got string
	if err := poolConn(t, c).QueryRowContext(cctx, "PRAGMA integrity_check").Scan(&got); err != nil || got != "ok" {
		t.Errorf("after the checkpoint: %q, %v", got, err)
	}
}

// A power loss in the middle of a checkpoint can leave page 1 torn in the file
// while the log still has the good one. SQLite recovers from that, so the case
// must open at the first try and not be called damaged.
func TestTornPageOneIsWrittenAgainFromTheLog(t *testing.T) {
	s, c, info := newRunCase(t)
	writer := poolConn(t, c)
	onConn(t, writer, "CREATE TABLE zz(id INTEGER PRIMARY KEY, x)") // puts page 1 in the log
	db := filepath.Join(c.dir, dbName)
	kept := map[string][]byte{}
	for _, name := range []string{db, db + "-wal"} {
		b, err := os.ReadFile(name) // #nosec G304 -- the test's own temporary case
		if err != nil || len(b) < pageSize {
			t.Fatalf("%s: %d bytes, %v", filepath.Base(name), len(b), err)
		}
		kept[name] = b
	}
	_ = writer.Close()
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	for i := pageSize / 2; i < pageSize; i++ {
		kept[db][i] ^= 0xff
	}
	for name, b := range kept {
		if err := os.WriteFile(name, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	again, err := s.Open(cctx, info.ID)
	if err != nil {
		t.Fatalf("open after a cut checkpoint: %v", err)
	}
	defer func() { _ = again.Close() }()
	conn := poolConn(t, again.(*Case))
	if !pageChecksumsOn(t, conn) {
		t.Error("the connection does not use page checksums")
	}
	var got string
	if err := conn.QueryRowContext(cctx, "PRAGMA integrity_check").Scan(&got); err != nil || got != "ok" {
		t.Errorf("after the recovery: %q, %v", got, err)
	}
}

// Runs are recorded while others read the same case. Before the fix 5 to 10 of
// 40 such cases could not be opened again.
func TestReadingWhileRecordingDoesNotDamageTheCase(t *testing.T) {
	cases := 24
	if testing.Short() {
		cases = 6
	}
	for i := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			s, c, info := newRunCase(t)
			ctx, stop := context.WithCancel(cctx)
			defer stop()
			var wg sync.WaitGroup
			for range 2 {
				wg.Go(func() {
					for ctx.Err() == nil {
						if _, err := c.VerifyCodeChain(cctx, nil); err != nil {
							t.Errorf("reading: %v", err)
							return
						}
					}
				})
			}
			recordRuns(t, c)
			stop()
			wg.Wait()
			if err := c.Close(); err != nil {
				t.Error(err)
			}
			again, err := s.Open(cctx, info.ID)
			if err != nil {
				t.Fatalf("the case does not open again: %v", err)
			}
			_ = again.Close()
		})
	}
}

func recordRuns(t *testing.T, c *Case) {
	t.Helper()
	for r := range 12 {
		run, err := c.BeginRun(cctx, casestore.RunStart{Surface: "cli", KeepResults: true, Source: "return 1"})
		if err != nil {
			t.Errorf("begin: %v", err)
			return
		}
		for i := 1; i <= 12; i++ {
			result, _ := json.Marshal(strings.Repeat("ab", (r*7919+i*4099)%20000))
			if err := c.RecordCall(cctx, run.RunID, call(i, "ok", `{"a":1}`, string(result))); err != nil {
				t.Errorf("call: %v", err)
				return
			}
		}
		if _, err := c.EndRun(cctx, run.RunID, casestore.RunEnd{Status: casestore.RunOK}); err != nil {
			t.Errorf("end: %v", err)
			return
		}
	}
}
