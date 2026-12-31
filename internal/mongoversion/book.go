package mongoversion

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/sealedfile"
)

// The book remembers, per MongoDB server, the generation and driver path Unravis last read it with. When a connect sees another
// generation it records a change. A change that needs another driver path is an offer: Unravis does not switch by itself (owner, BL-1028:
// "a prompt only, never a silent switch"), the source is not opened, and the person accepts the change once (app or CLI; MCP and Code mode only read the offer).
// A change on the same path (7.0 to 8.0) is only a notice; the source opens. The app holds the source (store.WithMongoDriverHold, on in
// cmd/audit-explorer since the offer screen was approved); a store built without the hold says that the source opened as before.
// The file is sealed for the person, like the source links. It holds no host: the key is a keyed hash (HMAC-SHA256 with a random secret
// that this install keeps inside the sealed file and never shows), so a key cannot be turned back into an address by trying addresses,
// and the label is the one the person gave.

const (
	// MaxEntries is the most servers remembered; the one seen longest ago goes first.
	MaxEntries = 256
	// maxFileSize fits MaxEntries entries at their largest (every text field at its longest, both sides of a change filled; see
	// TestBookFileSizeFitsMaxEntriesAtTheirLargest), with room to spare.
	maxFileSize = 2 << 20
	maxLabel    = 120
	keyLen      = 16 // hex characters of the keyed address hash
	secretLen   = 32 // bytes of the install's key secret
	// bookVersion 2 keeps the key secret; a version 1 book (keys were a plain hash of the address) is upgraded when it is next read.
	bookVersion = 2
)

var (
	// ErrUnavailable is a book that cannot be read or written (no sealing for this account, a locked file).
	ErrUnavailable = errors.New("the MongoDB version memory is unavailable")
	// ErrUnknown is an accept for a server the book does not hold, or one with no change waiting.
	ErrUnknown = errors.New("no MongoDB version change is waiting for that server")
	// ErrInvalid is a bad key.
	ErrInvalid = errors.New("invalid MongoDB server key")
)

// Change is a generation change seen at a connect.
type Change struct {
	From Facts `json:"from"`
	To   Facts `json:"to"`
	// SeenAt is when the change was first seen (UTC, whole seconds).
	SeenAt time.Time `json:"seenAt"`
	// NeedsAccept is true when the new generation needs another driver path: the source stays closed until the change is accepted.
	NeedsAccept bool `json:"needsAccept"`
	// Offer is the plain sentence for the person.
	Offer string `json:"offer"`
}

// Entry is one remembered server.
type Entry struct {
	// Key names the server in commands (unravis sources mongo-versions accept --key KEY): a keyed hash of the address, never the
	// address, and stable for this install.
	Key string `json:"key"`
	// Label is the connection label the person gave, or "connection" and the public connection id; never a host. Empty when a check
	// saw the server before any source was opened on it.
	Label string `json:"label"`
	// Current is the generation and path Unravis first read the server with, or the one last accepted.
	Current Facts `json:"current"`
	// SeenAt is the last connect (UTC, whole seconds).
	SeenAt time.Time `json:"seenAt"`
	// Change is the change waiting to be accepted or acknowledged, if any.
	Change *Change `json:"change,omitempty"`
}

// Decision is what a connect may do after Observe.
type Decision struct {
	// Open is false when a driver path change waits for the person: the connect must not open the source.
	Open bool
	// Change is the change seen, if any (a notice when Open is true, an offer when it is false).
	Change *Change
	// Key is the server's key.
	Key string
}

// Book is the sealed memory file. A nil *Book remembers nothing and opens every source.
type Book struct {
	path      string
	protector sealedfile.Protector
	now       func() time.Time
	mu        sync.Mutex
	// secret is the key secret last read from or written to the file: kept so a key stays the same while the app runs, even when
	// the file had to start again.
	secret []byte
	// legacyWaiting is true while the file holds servers of a version 1 book that no connect has named again.
	legacyWaiting bool
}

type document struct {
	Version int `json:"version"`
	// Secret is the install's key secret (hex). It never leaves the sealed file.
	Secret  string  `json:"secret,omitempty"`
	Entries []Entry `json:"entries"`
	// Legacy maps the key of a server carried over from a version 1 book to the plain hash that book named it by, until a connect
	// names that server again (KeyOf then gives it its keyed hash). Inside the sealed file only; never listed.
	Legacy map[string]string `json:"legacy,omitempty"`
}

// Open returns the book at path. The file is created on the first connect.
func Open(path string, protector sealedfile.Protector) (*Book, error) {
	if path == "" || protector == nil {
		return nil, ErrUnavailable
	}
	return &Book{path: path, protector: protector, now: time.Now}, nil
}

// KeyOf is the key of a server address in this book: a keyed hash (HMAC-SHA256 with the install's secret) of the hosts in lower case
// and sorted, a host typed without a port given MongoDB's default port 27017, so the same deployment typed in another order or with the
// port spelled out is one server. The secret is made on the first use and kept in the sealed file, so the key stays the same across
// restarts and an accept key stays valid. A server carried over from a version 1 book takes its keyed hash here, the first time a
// connect names it again. The address must carry no user name or password; callers pass hosts only, and the book never stores them.
func (b *Book) KeyOf(hosts string) (string, error) {
	if b == nil {
		return "", ErrUnavailable
	}
	norm := normalHosts(hosts)
	if norm == "" {
		return "", ErrInvalid
	}
	b.mu.Lock()
	secret, waiting := b.secret, b.legacyWaiting
	b.mu.Unlock()
	if secret != nil && !waiting {
		return keyedHash(secret, norm), nil
	}
	var key string
	err := b.mutate(func(d *document) bool {
		key = keyedHash(b.secret, norm)
		old := legacyHash(norm)
		for carried, was := range d.Legacy {
			if was != old {
				continue
			}
			delete(d.Legacy, carried)
			b.legacyWaiting = len(d.Legacy) > 0 // mutate holds b.mu
			if i := indexOf(d.Entries, carried); i >= 0 && indexOf(d.Entries, key) < 0 {
				rekey(&d.Entries[i], carried, key)
			}
			return true
		}
		return false
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// normalHosts is the host list as one server: lower case, trimmed, the default port added, sorted.
func normalHosts(hosts string) string {
	if strings.TrimSpace(hosts) == "" {
		return ""
	}
	parts := strings.Split(strings.ToLower(strings.TrimSpace(hosts)), ",")
	for i := range parts {
		parts[i] = withDefaultPort(strings.TrimSpace(parts[i]))
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func keyedHash(secret []byte, norm string) string {
	m := hmac.New(sha256.New, secret)
	_, _ = m.Write([]byte("unravis-mongo-server\x00" + norm))
	return hex.EncodeToString(m.Sum(nil))[:keyLen]
}

// legacyHash is how a version 1 book named a server (a plain hash, which anyone could recompute from an address). It is used only to
// find a carried-over server again; it is never a key and never listed.
func legacyHash(norm string) string {
	sum := sha256.Sum256([]byte("unravis-mongo-server\x00" + norm))
	return hex.EncodeToString(sum[:])[:keyLen]
}

// rekey renames an entry, in its offer's command too.
func rekey(e *Entry, from, to string) {
	e.Key = to
	if e.Change != nil {
		e.Change.Offer = strings.ReplaceAll(e.Change.Offer, from, to)
	}
}

func randomKey() (string, error) {
	buf := make([]byte, keyLen/2)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// prepare gives the document the install's secret (the one in memory, else a new one) and upgrades a version 1 book: each of its
// servers gets a random key until a connect names it again, and its plain hash moves to Legacy. It says whether the document changed.
// The caller holds b.mu.
func (b *Book) prepare(d *document) (bool, error) {
	changed := false
	if d.Secret == "" {
		if b.secret == nil {
			secret := make([]byte, secretLen)
			if _, err := rand.Read(secret); err != nil {
				return false, err
			}
			b.secret = secret
		}
		d.Secret = hex.EncodeToString(b.secret)
		changed = true
	} else if secret, err := hex.DecodeString(d.Secret); err == nil {
		b.secret = secret
	}
	if d.Version == 1 {
		d.Version = bookVersion
		for i := range d.Entries {
			carried, err := randomKey()
			if err != nil {
				return false, err
			}
			if d.Legacy == nil {
				d.Legacy = map[string]string{}
			}
			d.Legacy[carried] = d.Entries[i].Key
			rekey(&d.Entries[i], d.Entries[i].Key, carried)
		}
		changed = true
	}
	b.legacyWaiting = len(d.Legacy) > 0
	return changed, nil
}

// withDefaultPort adds :27017 to a host that names no port ("db" and "db:27017" are one server; "[::1]" and "[::1]:27017" too).
func withDefaultPort(host string) string {
	if host == "" {
		return host
	}
	if strings.HasPrefix(host, "[") {
		if strings.HasSuffix(host, "]") {
			return host + ":27017"
		}
		return host
	}
	if strings.Count(host, ":") == 0 {
		return host + ":27017"
	}
	return host
}

// ValidKey reports whether s has the shape of a key.
func ValidKey(s string) bool {
	if len(s) != keyLen {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func cleanLabel(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) > maxLabel {
		s = s[:maxLabel]
	}
	return s
}

func (b *Book) clock() time.Time { return b.now().UTC().Truncate(time.Second) }

// Observe records what a connect saw for the server and says whether the source may open. The first connect of a server records its
// generation and path (chosen by version, BL-1027). A later connect with the same path updates it, recording a notice when the
// generation changed. A later connect that needs another path records an offer and returns Open false; the remembered path stays until
// Accept. Only a change between two paths that this build actually read the server with is an offer: a server it never read (Readable
// false, such as MongoDB 3.4 in this build) has no driver to switch from or to, so its change is a notice. held says whether the caller
// keeps the source closed until the accept; it only changes the offer's words. A book that cannot be read or written never blocks a
// connect: it answers Open true and the error, so the caller can log it.
func (b *Book) Observe(key, label string, seen Facts, held bool) (Decision, error) {
	if b == nil {
		return Decision{Open: true, Key: key}, nil
	}
	if !ValidKey(key) {
		return Decision{Open: true, Key: key}, ErrInvalid
	}
	label = cleanLabel(label)
	decision := Decision{Open: true, Key: key}
	err := b.mutate(func(d *document) bool {
		now := b.clock()
		i := indexOf(d.Entries, key)
		if i < 0 {
			d.Entries = append(d.Entries, Entry{Key: key, Label: label, Current: seen, SeenAt: now})
			trim(d, key)
			return true
		}
		e := &d.Entries[i]
		if label != "" {
			e.Label = label
		}
		e.SeenAt = now
		if e.Current.DriverPath != seen.DriverPath && e.Current.Readable && seen.Readable && e.Current.DriverPath != PathNone && seen.DriverPath != PathNone {
			c := &Change{From: e.Current, To: seen, SeenAt: now, NeedsAccept: true, Offer: offerText(e.Current, seen, key, held)}
			if e.Change != nil && e.Change.NeedsAccept && sameGeneration(e.Change.To, seen) {
				c.SeenAt = e.Change.SeenAt // the same offer again: keep when it was first seen
			}
			e.Change = c
			decision.Open, decision.Change = false, c
			return true
		}
		if !sameGeneration(e.Current, seen) {
			c := &Change{From: e.Current, To: seen, SeenAt: now, Offer: noticeText(e.Current, seen)}
			e.Change = c
			decision.Change = c
		} else if e.Change != nil && e.Change.NeedsAccept {
			e.Change = nil // the server went back to the generation Unravis reads: the offer no longer holds
		}
		e.Current = seen
		return true
	})
	if err != nil {
		return Decision{Open: true, Key: key}, err
	}
	return decision, nil
}

// Accept takes the waiting change of a server: an offer switches the remembered driver path to the new one (the next connect opens
// the source with it); a notice is acknowledged. It returns the entry as it is now.
func (b *Book) Accept(key string) (Entry, error) {
	if b == nil {
		return Entry{}, ErrUnavailable
	}
	if !ValidKey(key) {
		return Entry{}, ErrInvalid
	}
	var out Entry
	found := false
	err := b.mutate(func(d *document) bool {
		i := indexOf(d.Entries, key)
		if i < 0 || d.Entries[i].Change == nil {
			return false
		}
		e := &d.Entries[i]
		e.Current, e.Change = e.Change.To, nil
		out, found = *e, true
		return true
	})
	if err != nil {
		return Entry{}, err
	}
	if !found {
		return Entry{}, ErrUnknown
	}
	return out, nil
}

// List returns every remembered server, changes waiting first, then the most recently seen.
func (b *Book) List() ([]Entry, error) {
	if b == nil {
		return []Entry{}, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	unlock, err := sealedfile.Lock(b.path)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer unlock()
	d, err := b.read()
	if err != nil {
		return nil, err
	}
	// A version 1 book is upgraded and saved before its keys are shown, so a listed key is one an accept finds.
	if prepared, err := b.prepare(&d); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	} else if prepared && len(d.Entries) > 0 {
		if err := b.write(d); err != nil {
			return nil, err
		}
	}
	out := append([]Entry(nil), d.Entries...)
	sort.SliceStable(out, func(i, j int) bool {
		ci, cj := out[i].Change != nil, out[j].Change != nil
		if ci != cj {
			return ci
		}
		return out[i].SeenAt.After(out[j].SeenAt)
	})
	return out, nil
}

func sameGeneration(a, b Facts) bool {
	if a.Version != "" && b.Version != "" {
		return generationOf(a) == generationOf(b)
	}
	return a.Generation == b.Generation
}

func generationOf(f Facts) string {
	if major, minor, ok := majorMinor(f.Version); ok {
		return fmt.Sprintf("%d.%d", major, minor)
	}
	return f.Generation
}

func pathWords(p string) string {
	switch p {
	case PathMongo34:
		return "its MongoDB 3.4 path"
	case PathNone:
		return "no driver (this build cannot read it)"
	}
	return "its MongoDB 4.4 and later driver"
}

// offerText names no host and no label: the key in the command is the only name of the server.
func offerText(from, to Facts, key string, held bool) string {
	head := fmt.Sprintf("This MongoDB server changed from MongoDB %s to %s since Unravis last read it. Unravis read it with %s; MongoDB %s needs %s. ",
		from.Generation, to.Generation, pathWords(from.DriverPath), to.Generation, pathWords(to.DriverPath))
	if held {
		return head + fmt.Sprintf("Unravis does not switch drivers without your decision: the source stays closed until you accept the change, "+
			"and is then read with %s: unravis sources mongo-versions accept --key %s", pathWords(to.DriverPath), key)
	}
	return head + fmt.Sprintf("This build does not hold the source for your decision yet: it opened the source as before, reading it with %s. "+
		"Accept the change to record it: unravis sources mongo-versions accept --key %s", pathWords(to.DriverPath), key)
}

func noticeText(from, to Facts) string {
	return fmt.Sprintf("This MongoDB server changed from MongoDB %s to %s since Unravis last read it. %s; nothing else changed.",
		from.Generation, to.Generation, readWords(to))
}

func readWords(f Facts) string {
	if !f.Readable {
		return "This Unravis build cannot read it"
	}
	return "Unravis reads it with " + pathWords(f.DriverPath)
}

func indexOf(entries []Entry, key string) int {
	for i := range entries {
		if entries[i].Key == key {
			return i
		}
	}
	return -1
}

// trim drops the servers seen longest ago once the book is over MaxEntries; a server with a waiting offer goes last, and the server just
// added (newest) wins a tie on the time it was seen, so a burst of connects in one second never drops the one that was just recorded.
func trim(d *document, newest string) {
	if len(d.Entries) <= MaxEntries {
		return
	}
	sort.SliceStable(d.Entries, func(i, j int) bool {
		wi := d.Entries[i].Change != nil && d.Entries[i].Change.NeedsAccept
		wj := d.Entries[j].Change != nil && d.Entries[j].Change.NeedsAccept
		if wi != wj {
			return wi
		}
		if !d.Entries[i].SeenAt.Equal(d.Entries[j].SeenAt) {
			return d.Entries[i].SeenAt.After(d.Entries[j].SeenAt)
		}
		return d.Entries[i].Key == newest
	})
	for _, gone := range d.Entries[MaxEntries:] {
		delete(d.Legacy, gone.Key)
	}
	d.Entries = d.Entries[:MaxEntries]
}

func (b *Book) mutate(change func(*document) bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	unlock, err := sealedfile.Lock(b.path)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer unlock()
	d, err := b.read()
	if err != nil {
		if !errors.Is(err, errCorrupt) {
			return err
		}
		// A file that cannot be read starts again: the book is a memory, and the next connect fills it again. The secret in memory is
		// kept, so the keys do not change while the app runs.
		d = document{Version: bookVersion, Entries: []Entry{}}
	}
	prepared, err := b.prepare(&d)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if !change(&d) && !prepared {
		return nil
	}
	return b.write(d)
}

// write seals and saves the document. The caller holds b.mu and the file lock.
func (b *Book) write(d document) error {
	plain, err := json.Marshal(d) //nolint:gosec // G117: the key secret goes only into this document, which is sealed before it is written
	if err != nil || len(plain) > maxFileSize {
		return ErrUnavailable
	}
	sealed, err := b.protector.Protect(plain)
	if err != nil || len(sealed) == 0 || len(sealed) > maxFileSize {
		return ErrUnavailable
	}
	if err := sealedfile.WriteAtomic(b.path, ".mongoversions-*.tmp", sealed); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

var errCorrupt = errors.New("the MongoDB version memory could not be read")

func (b *Book) read() (document, error) {
	file, err := os.Open(b.path)
	if errors.Is(err, os.ErrNotExist) {
		return document{Version: bookVersion, Entries: []Entry{}}, nil
	}
	if err != nil {
		return document{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return document{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(data) == 0 || len(data) > maxFileSize {
		return document{}, errCorrupt
	}
	plain, err := b.protector.Unprotect(data)
	if err != nil {
		if errors.Is(err, sealedfile.ErrBadData) {
			return document{}, errCorrupt
		}
		// The sealer could not run now (a service that failed, a profile not loaded yet): the file may be fine, so it is not replaced.
		return document{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if len(plain) == 0 || len(plain) > maxFileSize {
		return document{}, errCorrupt
	}
	var d document
	decoder := json.NewDecoder(bytes.NewReader(plain))
	if decoder.Decode(&d) != nil || (d.Version != 1 && d.Version != bookVersion) || d.Entries == nil || len(d.Entries) > MaxEntries {
		return document{}, errCorrupt
	}
	if d.Version == 1 && (d.Secret != "" || d.Legacy != nil) {
		return document{}, errCorrupt
	}
	if d.Version == bookVersion {
		if secret, err := hex.DecodeString(d.Secret); err != nil || len(secret) != secretLen {
			return document{}, errCorrupt
		}
	}
	for carried, was := range d.Legacy {
		if !ValidKey(carried) || !ValidKey(was) {
			return document{}, errCorrupt
		}
	}
	for _, e := range d.Entries {
		if !ValidKey(e.Key) {
			return document{}, errCorrupt
		}
	}
	return d, nil
}
