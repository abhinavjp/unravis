package casestore

import (
	"bytes"
	"encoding/hex"
	"path/filepath"
	"testing"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
)

// BL-1241: the snapshot of an export opens the case database by itself and
// checkpoints it, so its connection must write page checksums as well.
func TestOpenCaseDBUsesPageChecksums(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "case.db")
	key := bytes.Repeat([]byte{7}, 32)
	writer, err := driver.Open("file:"+escapeCaseURIPath(path)+"?vfs=adiantum&mode=rwc", func(c *sqlite3.Conn) error {
		for _, q := range []string{"PRAGMA hexkey='" + hex.EncodeToString(key) + "'", "PRAGMA journal_mode=WAL"} {
			if err := c.Exec(q); err != nil {
				return err
			}
		}
		return c.EnableChecksums("main")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writer.Close() }()
	if _, err := writer.ExecContext(ctx, "CREATE TABLE zz(x)"); err != nil { // puts page 1 in the log
		t.Fatal(err)
	}
	db, err := openCaseDB(ctx, path, key)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var on string
	if err := db.QueryRowContext(ctx, "PRAGMA checksum_verification").Scan(&on); err != nil || on != "1" {
		t.Errorf("page checksums of the snapshot connection: %q, %v", on, err)
	}
	if _, err := openCaseDB(ctx, path, bytes.Repeat([]byte{8}, 32)); err == nil {
		t.Error("a wrong key opened the case")
	}
}
