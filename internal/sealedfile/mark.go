package sealedfile

import (
	"crypto/sha256"
	"os"
	"time"
)

const (
	// maxMarkBytes bounds what a mark reads; the sealed files are a few KB (a CA certificate is the largest part).
	maxMarkBytes = 1 << 20
	// markSettled is longer than one tick of any file clock (FAT keeps 2 s): a file last looked at this long after it
	// was saved gets another time with its next save, so its bytes need not be read again.
	markSettled = 3 * time.Second
)

// Mark is what a small file was when it was looked at, to see later whether it was saved again or removed. The time
// alone does not tell: two saves can fall within one tick of the file clock. While that is possible the hash of the
// (sealed) bytes is compared too. It is kept in memory only. The zero Mark was never taken and always reads changed.
type Mark struct {
	path string
	mod  time.Time // zero: there was no file
	seen time.Time // when the bytes were last read
	sum  [sha256.Size]byte
}

// MarkOf looks at the file at path now.
func MarkOf(path string) Mark {
	m := Mark{path: path}
	fi, err := os.Stat(path)
	if err != nil {
		return m
	}
	m.mod = fi.ModTime()
	now := time.Now()
	if sum, ok := markSum(path, fi); ok {
		m.sum, m.seen = sum, now
	}
	return m
}

// Changed says whether the file was saved again or removed (or appeared) since the mark was taken. A file that cannot
// be read just then is judged by its time only, so a brief lock does not look like a new save.
func (m *Mark) Changed() bool {
	if m.path == "" {
		return true
	}
	fi, err := os.Stat(m.path)
	if err != nil {
		return !m.mod.IsZero()
	}
	if !fi.ModTime().Equal(m.mod) {
		return true
	}
	if m.seen.IsZero() || m.seen.Sub(m.mod) >= markSettled {
		return false
	}
	now := time.Now()
	sum, ok := markSum(m.path, fi)
	if !ok {
		return false
	}
	if sum != m.sum {
		return true
	}
	m.seen = now
	return false
}

// ModTime is the time of the file, or the zero time when there was none.
func (m Mark) ModTime() time.Time { return m.mod }

func markSum(path string, fi os.FileInfo) (sum [sha256.Size]byte, ok bool) {
	if !fi.Mode().IsRegular() || fi.Size() > maxMarkBytes {
		return sum, false
	}
	b, err := os.ReadFile(path) //nolint:gosec // a fixed name inside a locked data folder, chosen by the caller
	if err != nil {
		return sum, false
	}
	return sha256.Sum256(b), true
}
