package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Kept query text lives in <folder>\sql\bb-sqlq-<hour>.ndjson (bbsql, the text sampler). When query text is switched off the
// service deletes those files at start, and RemoveSQL deletes them with the service. Only names of exactly that form are touched.

const (
	sqlTextPrefix = "bb-sqlq-"
	sqlTextSuffix = ".ndjson"
	// the hour stamp between them is the recorder's own hour name, YYYYMMDD-HH (for example 20261206-10)
	sqlTextStampLen = 11
)

// IsSQLQueryTextFile says whether name is exactly a kept query text file name. The sample files (bb-sql-...) and anything else
// are not.
func IsSQLQueryTextFile(name string) bool {
	if !strings.HasPrefix(name, sqlTextPrefix) || !strings.HasSuffix(name, sqlTextSuffix) {
		return false
	}
	stamp := name[len(sqlTextPrefix) : len(name)-len(sqlTextSuffix)]
	if len(stamp) != sqlTextStampLen {
		return false
	}
	for i := 0; i < len(stamp); i++ {
		if c := stamp[i]; i == 8 && c != '-' || i != 8 && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// PurgeSQLQueryText deletes the kept query text files directly inside dir (the SQL data folder). The folder itself must be a real
// folder (not a link); an entry is removed only when its name matches exactly and it is a plain file. A link, a junction or a
// folder with such a name is skipped and never followed. It returns nil when there was nothing to delete, and a fixed error
// (never a name or a path) when something could not be deleted; it goes on to the other files either way.
func PurgeSQLQueryText(dir string) error {
	if fi, err := os.Lstat(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return errPurgeText
	} else if !fi.IsDir() { // a link or a file in place of the folder: leave it alone
		return nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return errPurgeText
	}
	failed := false
	for _, e := range ents {
		if !IsSQLQueryTextFile(e.Name()) {
			continue
		}
		// A matching name that is a link, a junction or a folder is never followed and never deleted, but it is not "gone" either.
		if !e.Type().IsRegular() {
			failed = true
			continue
		}
		p := filepath.Join(dir, e.Name())
		if fi, lerr := os.Lstat(p); lerr != nil || !fi.Mode().IsRegular() {
			failed = true
			continue
		}
		if os.Remove(p) != nil {
			failed = true
		}
	}
	if failed {
		return errPurgeText
	}
	return nil
}

var errPurgeText = errors.New("some kept query text could not be deleted")
