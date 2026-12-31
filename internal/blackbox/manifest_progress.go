package blackbox

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ManifestProgressName is the small file beside the manifest that a quiet stretch writes instead of the whole manifest (BL-1676). The
// whole file holds every hour, run, gap and event (over 100 KB in a full folder), and between two events only the figures below move. The
// manifest itself is still written whole on every event, gap, hour roll, start and stop. An older reader does not know this file and
// sees those figures at most an hour old; it takes the newest sample time from the recording file, as before.
const ManifestProgressName = ManifestName + ".progress"

// manifestProgress is what moves with every sample. It belongs to one run and counts only while it is newer than the manifest.
type manifestProgress struct {
	Run         string       `json:"run"`
	Updated     time.Time    `json:"updated"`
	FirstSample *time.Time   `json:"firstSample,omitempty"`
	LastSample  *time.Time   `json:"lastSample,omitempty"`
	File        FileEntry    `json:"file"`
	Self        *SelfStats   `json:"self,omitempty"`
	Budget      *BudgetState `json:"budget,omitempty"`
}

// newestFile is the index of the newest hour file, or -1.
func (m *Manifest) newestFile() int {
	at := -1
	for i := range m.Files {
		if at < 0 || m.Files[i].Hour.After(m.Files[at].Hour) {
			at = i
		}
	}
	return at
}

// withoutProgressSum is the hash of everything in the manifest that manifestProgress does not carry. The zero hash (a manifest that
// cannot be written as JSON) never equals a stored one, so the whole manifest is written then.
func (m *Manifest) withoutProgressSum() [sha256.Size]byte {
	c := *m
	c.Updated, c.FirstSample, c.LastSample, c.Budget = time.Time{}, nil, nil, nil
	c.Files, c.Runs = slices.Clone(m.Files), slices.Clone(m.Runs)
	if i := c.newestFile(); i >= 0 {
		c.Files[i] = FileEntry{Name: c.Files[i].Name, Hour: c.Files[i].Hour}
	}
	if n := len(c.Runs); n > 0 {
		c.Runs[n-1].Self = nil
	}
	b, err := json.Marshal(c)
	if err != nil {
		return [sha256.Size]byte{}
	}
	return sha256.Sum256(b)
}

// writeProgressLocked writes the progress file and says whether that was enough. False means the whole manifest must be written:
// something else in it changed since its last write, or the small file could not be written.
func (s *Store) writeProgressLocked() bool {
	i, n := s.m.newestFile(), len(s.m.Runs)
	// The sample just written must be in the newest file: after the clock went back it is not, and only the whole file tells that.
	if i < 0 || n == 0 || s.m.Files[i].Name != s.curN || s.fullSum == ([sha256.Size]byte{}) || s.m.withoutProgressSum() != s.fullSum {
		return false
	}
	now := s.now()
	data, err := json.Marshal(manifestProgress{Run: s.m.Runs[n-1].ID, Updated: now.UTC(), FirstSample: s.m.FirstSample, LastSample: s.m.LastSample,
		File: s.m.Files[i], Self: s.m.Runs[n-1].Self, Budget: s.m.Budget})
	if err != nil || manifestWriteFn(filepath.Join(s.dir, ManifestProgressName), data, 0o644, true) != nil {
		return false
	}
	s.m.Updated = now.UTC()
	s.manifestOK, s.lastWrite = true, now
	s.countManifestWriteLocked(len(data))
	return true
}

func (s *Store) countManifestWriteLocked(n int) {
	s.manifestWrites++
	s.manifestBytes += int64(n)
}

// ManifestWritten is how often this run wrote the manifest or its progress file, and how many bytes in all.
func (s *Store) ManifestWritten() (writes int, bytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.manifestWrites, s.manifestBytes
}

// applyProgress brings m up to date with the progress file b and says whether it did. A file of another run, one older than the
// manifest or one that does not read is ignored.
func (m *Manifest) applyProgress(b []byte) bool {
	var p manifestProgress
	n := len(m.Runs)
	if json.Unmarshal(b, &p) != nil || n == 0 || m.State != ManifestRunning || p.Run == "" || p.Run != m.Runs[n-1].ID || !p.Updated.After(m.Updated) {
		return false
	}
	i := m.newestFile()
	if i < 0 || m.Files[i].Name != p.File.Name || !m.Files[i].Hour.Equal(p.File.Hour) {
		return false
	}
	m.Files[i] = p.File
	m.Updated, m.FirstSample, m.LastSample, m.Budget = p.Updated, p.FirstSample, p.LastSample, p.Budget
	m.Runs[n-1].Self = p.Self
	return true
}

// withProgress is the manifest file raw with dir's progress file in it; raw as it is when there is nothing newer.
func withProgress(raw []byte, dir string) []byte {
	b, err := os.ReadFile(filepath.Join(dir, ManifestProgressName)) //nolint:gosec // a fixed name in the recordings folder
	var m Manifest
	if err != nil || json.Unmarshal(raw, &m) != nil || m.Format != FormatVersion || !m.applyProgress(b) {
		return raw
	}
	if out, err := json.Marshal(m); err == nil {
		return out
	}
	return raw
}
