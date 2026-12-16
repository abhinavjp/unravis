package mongoversion

import (
	"bytes"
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
// "a prompt only, never a silent switch"), the source is not opened, and the person accepts the change once (app, CLI, MCP or Code mode).
// A change on the same path (7.0 to 8.0) is only a notice; the source opens. The file is sealed for the person, like the source links,
// because a server label can name a customer's host.

const (
	// MaxEntries is the most servers remembered; the one seen longest ago goes first.
	MaxEntries  = 256
	maxFileSize = 256 << 10
	maxLabel    = 120
	keyLen      = 16 // hex characters of the address hash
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
	// Key names the server in commands (unravis sources mongo-versions accept --key KEY): a hash of the address, never the address.
	Key string `json:"key"`
	// Label is the connection's label or host, as the sources list shows it.
	Label string `json:"label"`
	// Current is the generation and path Unravis reads the server with now.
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
}

type document struct {
	Version int     `json:"version"`
	Entries []Entry `json:"entries"`
}

// Open returns the book at path. The file is created on the first connect.
func Open(path string, protector sealedfile.Protector) (*Book, error) {
	if path == "" || protector == nil {
		return nil, ErrUnavailable
	}
	return &Book{path: path, protector: protector, now: time.Now}, nil
}

// KeyOf is the key of a server address: hosts in lower case and sorted, so the same deployment typed in another order is one server.
// The address must carry no user name or password; callers pass hosts only.
func KeyOf(hosts string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(hosts)), ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte("unravis-mongo-server\x00" + strings.Join(parts, ",")))
	return hex.EncodeToString(sum[:])[:keyLen]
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
// Accept. A book that cannot be read or written never blocks a connect: it answers Open true and the error, so the caller can log it.
func (b *Book) Observe(key, label string, seen Facts) (Decision, error) {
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
			trim(d)
			return true
		}
		e := &d.Entries[i]
		if label != "" {
			e.Label = label
		}
		e.SeenAt = now
		if e.Current.DriverPath != seen.DriverPath && e.Current.DriverPath != PathNone && seen.DriverPath != PathNone {
			c := &Change{From: e.Current, To: seen, SeenAt: now, NeedsAccept: true, Offer: offerText(e.Label, e.Current, seen, key)}
			if e.Change != nil && e.Change.NeedsAccept && sameGeneration(e.Change.To, seen) {
				c.SeenAt = e.Change.SeenAt // the same offer again: keep when it was first seen
			}
			e.Change = c
			decision.Open, decision.Change = false, c
			return true
		}
		if !sameGeneration(e.Current, seen) {
			c := &Change{From: e.Current, To: seen, SeenAt: now, Offer: noticeText(e.Label, e.Current, seen)}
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

func offerText(label string, from, to Facts, key string) string {
	who := "The MongoDB server"
	if label != "" {
		who = "The MongoDB server " + label
	}
	return fmt.Sprintf("%s changed from MongoDB %s to %s since Unravis last read it. Unravis read it with %s; MongoDB %s needs %s. "+
		"Unravis does not switch drivers without your decision. Accept the change to read it with %s from now on: "+
		"unravis sources mongo-versions accept --key %s", who, from.Generation, to.Generation, pathWords(from.DriverPath), to.Generation,
		pathWords(to.DriverPath), pathWords(to.DriverPath), key)
}

func noticeText(label string, from, to Facts) string {
	who := "The MongoDB server"
	if label != "" {
		who = "The MongoDB server " + label
	}
	return fmt.Sprintf("%s changed from MongoDB %s to %s since Unravis last read it. Unravis still reads it with %s; nothing else changed.",
		who, from.Generation, to.Generation, pathWords(to.DriverPath))
}

func indexOf(entries []Entry, key string) int {
	for i := range entries {
		if entries[i].Key == key {
			return i
		}
	}
	return -1
}

// trim drops the servers seen longest ago once the book is over MaxEntries; a server with a waiting offer goes last.
func trim(d *document) {
	if len(d.Entries) <= MaxEntries {
		return
	}
	sort.SliceStable(d.Entries, func(i, j int) bool {
		wi := d.Entries[i].Change != nil && d.Entries[i].Change.NeedsAccept
		wj := d.Entries[j].Change != nil && d.Entries[j].Change.NeedsAccept
		if wi != wj {
			return wi
		}
		return d.Entries[i].SeenAt.After(d.Entries[j].SeenAt)
	})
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
		// A file that cannot be read starts again: the book is a memory, not a secret, and the next connect fills it again.
		d = document{Version: 1, Entries: []Entry{}}
	}
	if !change(&d) {
		return nil
	}
	plain, err := json.Marshal(d)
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
		return document{Version: 1, Entries: []Entry{}}, nil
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
	if err != nil || len(plain) == 0 || len(plain) > maxFileSize {
		return document{}, errCorrupt
	}
	var d document
	decoder := json.NewDecoder(bytes.NewReader(plain))
	if decoder.Decode(&d) != nil || d.Version != 1 || d.Entries == nil || len(d.Entries) > MaxEntries {
		return document{}, errCorrupt
	}
	for _, e := range d.Entries {
		if !ValidKey(e.Key) {
			return document{}, errCorrupt
		}
	}
	return d, nil
}
