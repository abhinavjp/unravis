package casestore

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/vfs"
)

const (
	dbHeaderSize  = 100
	headerTries   = 100
	headerRepair  = 10 // the try before which the log is written back to the file
	headerTryWait = 2 * time.Millisecond
)

var dbHeaderMagic = []byte("SQLite format 3\x00")

// ArmPageChecksums makes a new connection write the page checksums of the
// database it has open (BL-1241). Every code path that opens a case database for
// writing must call it once, after the key is set.
//
// A case has a checksum at the end of each page. The driver computes them for a
// connection only after that connection has read the start of page 1 from the
// database file. When a connection opens while page 1 stands in the write-ahead
// log, SQLite takes it from the log, so the driver never sees it. A checkpoint
// on that connection then copies pages into the file with the checksums they
// had before, and the next reader gets IOERR_DATA: "case is damaged", for a case
// whose content is whole. Reading the start of the file here closes that gap.
//
// Another connection may be writing page 1 at this moment. The page is encrypted
// as one block, so a torn read has no header at all and is simply read again. If
// it stays torn, a power loss may have cut a checkpoint short: the good page is
// then still in the log, and a checkpoint here writes it to the file again.
func ArmPageChecksums(c *sqlite3.Conn) error {
	// A wrong key fails here at once, with SQLite's own error.
	if err := c.Exec("PRAGMA schema_version"); err != nil {
		return err
	}
	o, err := c.FileControl("main", sqlite3.FCNTL_FILE_POINTER)
	if err != nil {
		return err
	}
	f, ok := o.(vfs.File)
	if !ok {
		return fmt.Errorf("sqlite driver does not give the database file (%T)", o)
	}
	var head [dbHeaderSize]byte
	for try := 0; try < headerTries; try++ {
		if try > 0 {
			time.Sleep(headerTryWait)
		}
		if try == headerRepair {
			if err := c.Exec("PRAGMA wal_checkpoint(PASSIVE)"); err != nil {
				return err
			}
		}
		n, err := f.ReadAt(head[:], 0)
		if n == 0 && errors.Is(err, io.EOF) {
			return nil // a file that is being created has no page yet
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return sqlite3.IOERR_READ // the system's own error names the file
		}
		if n == len(head) && bytes.HasPrefix(head[:], dbHeaderMagic) {
			return nil
		}
	}
	return sqlite3.IOERR_DATA
}
