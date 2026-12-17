package mongoversion

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/sealedfile"
)

type flipProtector struct{}

// Protect flips every byte so a test can tell the file is not the plain JSON.
func (flipProtector) Protect(v []byte) ([]byte, error) {
	out := make([]byte, len(v))
	for i, c := range v {
		out[i] = ^c
	}
	return out, nil
}
func (p flipProtector) Unprotect(v []byte) ([]byte, error) { return p.Protect(v) }

// mustKey is the book's key for hosts.
func mustKey(t *testing.T, b *Book, hosts string) string {
	t.Helper()
	key, err := b.KeyOf(hosts)
	if err != nil || !ValidKey(key) {
		t.Fatalf("KeyOf(%q) = %q, %v", hosts, key, err)
	}
	return key
}

func testBook(t *testing.T) (*Book, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "mongoversions.dat")
	b, err := Open(path, flipProtector{})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	b.now = func() time.Time { at = at.Add(time.Minute); return at }
	return b, path
}

func TestBookFirstConnectRemembersTheChosenPathAndOpens(t *testing.T) {
	b, path := testBook(t)
	key := mustKey(t, b, "Mongo-A:27017")
	d, err := b.Observe(key, "audit-a", FromVersion("7.0.14", 21), true)
	if err != nil || !d.Open || d.Change != nil {
		t.Fatalf("first connect = %+v, %v; want open with no change", d, err)
	}
	list, err := b.List()
	if err != nil || len(list) != 1 || list[0].Current.Generation != "7.0" || list[0].Current.DriverPath != PathModern || list[0].Label != "audit-a" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "audit-a") {
		t.Fatal("the book file holds the label in plain text; it must be sealed")
	}
}

func TestBookSamePathUpgradeIsANoticeAndStillOpens(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "mongo-a:27017")
	if _, err := b.Observe(key, "audit-a", FromVersion("7.0.14", 21), true); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(key, "audit-a", FromVersion("8.0.4", 25), true)
	if err != nil || !d.Open || d.Change == nil || d.Change.NeedsAccept || !strings.Contains(d.Change.Offer, "from MongoDB 7.0 to 8.0") {
		t.Fatalf("same-path upgrade = %+v, %v; want open with a notice", d, err)
	}
	e, err := b.Accept(key)
	if err != nil || e.Change != nil || e.Current.Generation != "8.0" {
		t.Fatalf("acknowledge notice = %+v, %v", e, err)
	}
	if _, err := b.Accept(key); !errors.Is(err, ErrUnknown) {
		t.Fatalf("second accept = %v; want ErrUnknown", err)
	}
}

// BL-1028: a server whose MongoDB changed so that it needs another driver path is never switched silently: the connect is refused with
// an offer until the person accepts it, and the remembered path stays the old one until then.
func TestBookDriverPathChangeWaitsForAcceptAndNeverSwitchesSilently(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "old-mongo:27017")
	if d, err := b.Observe(key, "legacy", read34(), true); err != nil || !d.Open {
		t.Fatalf("first 3.4 connect = %+v, %v", d, err)
	}
	d, err := b.Observe(key, "legacy", FromVersion("4.4.29", 9), true)
	if err != nil || d.Open || d.Change == nil || !d.Change.NeedsAccept {
		t.Fatalf("3.4 -> 4.4 connect = %+v, %v; want not open, an offer", d, err)
	}
	if !strings.Contains(d.Change.Offer, "unravis sources mongo-versions accept --key "+key) || !strings.Contains(d.Change.Offer, "the source stays closed until you accept") {
		t.Fatalf("offer text = %q", d.Change.Offer)
	}
	first := d.Change.SeenAt
	again, _ := b.Observe(key, "legacy", FromVersion("4.4.29", 9), true)
	if again.Open || again.Change.SeenAt != first {
		t.Fatalf("second connect = %+v; want still closed and the offer's first time kept", again)
	}
	list, _ := b.List()
	if list[0].Current.DriverPath != PathMongo34 {
		t.Fatalf("remembered path changed before accept: %+v", list[0])
	}
	e, err := b.Accept(key)
	if err != nil || e.Current.DriverPath != PathModern || e.Change != nil {
		t.Fatalf("accept = %+v, %v", e, err)
	}
	if d, err := b.Observe(key, "legacy", FromVersion("4.4.29", 9), true); err != nil || !d.Open || d.Change != nil {
		t.Fatalf("connect after accept = %+v, %v; want open", d, err)
	}
}

func TestBookOfferLapsesWhenTheServerGoesBack(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "h:1")
	_, _ = b.Observe(key, "", read34(), true)
	_, _ = b.Observe(key, "", FromVersion("4.4.1", 9), true)
	d, err := b.Observe(key, "", read34(), true)
	if err != nil || !d.Open {
		t.Fatalf("back to 3.4 = %+v, %v", d, err)
	}
	if list, _ := b.List(); list[0].Change != nil {
		t.Fatalf("offer kept after the server went back: %+v", list[0])
	}
}

func TestBookKeyIgnoresHostOrderAndCaseAndRejectsBadKeys(t *testing.T) {
	b, _ := testBook(t)
	if mustKey(t, b, "B:1,a:2") != mustKey(t, b, "a:2, b:1") {
		t.Fatal("host order or case changed the key")
	}
	if !ValidKey(mustKey(t, b, "x")) || ValidKey("../../etc") || ValidKey("") {
		t.Fatal("ValidKey wrong")
	}
	if _, err := b.Accept("nope"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("accept bad key = %v", err)
	}
	if d, err := b.Observe("nope", "", FromWire(21), true); !d.Open || !errors.Is(err, ErrInvalid) {
		t.Fatalf("observe bad key = %+v, %v; want open and ErrInvalid", d, err)
	}
}

func TestBookCorruptFileStartsAgainAndNeverBlocksAConnect(t *testing.T) {
	b, path := testBook(t)
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(mustKey(t, b, "h:1"), "", FromWire(21), true)
	if err != nil || !d.Open {
		t.Fatalf("observe over a corrupt file = %+v, %v", d, err)
	}
	if list, err := b.List(); err != nil || len(list) != 1 {
		t.Fatalf("list after restart = %+v, %v", list, err)
	}
}

func TestBookKeepsAtMostMaxEntriesAndKeepsWaitingOffers(t *testing.T) {
	b, _ := testBook(t)
	waiting := mustKey(t, b, "waiting:1")
	_, _ = b.Observe(waiting, "", read34(), true)
	_, _ = b.Observe(waiting, "", FromVersion("4.4.1", 9), true)
	for i := 0; i < MaxEntries+5; i++ {
		if _, err := b.Observe(mustKey(t, b, "h"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+":"+itoa(i)), "", FromWire(21), true); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := b.List()
	if len(list) != MaxEntries || list[0].Key != waiting {
		t.Fatalf("len %d, first %+v; want %d entries with the waiting offer kept first", len(list), list[0], MaxEntries)
	}
}

func TestBookConcurrentObserversDoNotLoseEntries(t *testing.T) {
	b, _ := testBook(t)
	var mu sync.Mutex
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	b.now = func() time.Time { mu.Lock(); defer mu.Unlock(); at = at.Add(time.Second); return at }
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			key, err := b.KeyOf("c:" + itoa(i))
			if err != nil {
				t.Error(err)
				return
			}
			if _, err := b.Observe(key, "", FromWire(21), true); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if list, _ := b.List(); len(list) != 16 {
		t.Fatalf("got %d entries; want 16", len(list))
	}
}

func TestNilBookOpensEverything(t *testing.T) {
	var b *Book
	if d, err := b.Observe("0123456789abcdef", "", FromWire(5), true); err != nil || !d.Open {
		t.Fatal("nil book blocked a connect")
	}
	if l, err := b.List(); err != nil || len(l) != 0 {
		t.Fatal("nil book list")
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	s := ""
	for ; i > 0; i /= 10 {
		s = string(rune('0'+i%10)) + s
	}
	return s
}

// A server that no path of this build reads has no driver to switch from or to: its change is a notice, never a held offer.
func TestBookUnreadableServerChangeIsANotice(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "old:27017")
	if _, err := b.Observe(key, "old", FromVersion("4.2.25", 8), true); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(key, "old", FromVersion("4.4.29", 9), true)
	if err != nil || !d.Open || d.Change == nil || d.Change.NeedsAccept {
		t.Fatalf("4.2 -> 4.4 = %+v, %v; want an open notice", d, err)
	}
	list, _ := b.List()
	if list[0].Current.DriverPath != PathModern {
		t.Fatalf("current = %+v", list[0].Current)
	}
}

// read34 is a MongoDB 3.4 server as a build whose 3.4 path reads it would see it (this build's cannot: mongo34Readable is false).
func read34() Facts {
	f := FromVersion("3.4.24", 5)
	f.Readable, f.Warning = true, ""
	return f
}

// Review of BL-AUD-061, MUST 1: a server this build never read (MongoDB 3.4 here, recorded by a failed check) that now runs 4.4 has
// no driver to switch from. Its change is a notice and the source opens; it never becomes a held offer.
func TestBookServerNeverReadOnThe34PathIsNotAHeldOffer(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "old:27017")
	if _, err := b.Observe(key, "", FromWire(5), true); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(key, "", FromVersion("4.4.29", 9), true)
	if err != nil || !d.Open || d.Change == nil || d.Change.NeedsAccept {
		t.Fatalf("unread 3.4 -> 4.4 = %+v, %v; want an open notice", d, err)
	}
	if list, _ := b.List(); list[0].Current.DriverPath != PathModern || !list[0].Current.Readable {
		t.Fatalf("current = %+v; want the 4.4 path it now reads", list[0].Current)
	}
	// The other way, a 4.4 server moved back to an unreadable 3.4, is a notice too: there is no path to offer.
	d, err = b.Observe(key, "", FromWire(5), true)
	if err != nil || !d.Open || d.Change == nil || d.Change.NeedsAccept || !strings.Contains(d.Change.Offer, "cannot read it") {
		t.Fatalf("4.4 -> unread 3.4 = %+v, %v; want an open notice that says this build cannot read it", d, err)
	}
}

// Review of BL-AUD-061, MUST 2: while the store does not hold the source (the product today), the offer says what this build did.
func TestBookOfferWordsFollowTheHold(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "old:27017")
	_, _ = b.Observe(key, "", read34(), false)
	d, err := b.Observe(key, "", FromVersion("4.4.29", 9), false)
	if err != nil || d.Change == nil || !d.Change.NeedsAccept {
		t.Fatalf("change = %+v, %v; want an offer", d, err)
	}
	for _, want := range []string{"opened the source as before", "accept --key " + key} {
		if !strings.Contains(d.Change.Offer, want) {
			t.Errorf("offer %q lacks %q", d.Change.Offer, want)
		}
	}
	for _, wrong := range []string{"stays closed", "does not switch drivers without your decision"} {
		if strings.Contains(d.Change.Offer, wrong) {
			t.Errorf("offer %q says %q, which this build does not do", d.Change.Offer, wrong)
		}
	}
}

// Review of BL-AUD-061, MUST 3: the offer and the notice name no label and no host; the key names the server.
func TestBookChangeWordsNameNoLabelOrHost(t *testing.T) {
	b, _ := testBook(t)
	key := mustKey(t, b, "customer-db.example:27017")
	_, _ = b.Observe(key, "Customer DB", read34(), true)
	offer, _ := b.Observe(key, "Customer DB", FromVersion("4.4.29", 9), true)
	_, _ = b.Accept(key)
	notice, _ := b.Observe(key, "Customer DB", FromVersion("7.0.1", 21), true)
	for _, c := range []*Change{offer.Change, notice.Change} {
		if c == nil || strings.Contains(c.Offer, "Customer DB") || strings.Contains(c.Offer, "customer-db") {
			t.Fatalf("change words = %+v; want no label and no host", c)
		}
	}
}

// Review of BL-AUD-061, SHOULD 5: MaxEntries servers at their largest (longest label of characters JSON escapes, the longest version,
// a newer-than-known warning, an offer waiting with both sides filled) still fit the file.
func TestBookFileSizeFitsMaxEntriesAtTheirLargest(t *testing.T) {
	b, _ := testBook(t)
	label := strings.Repeat("<", maxLabel)
	long := "99.99." + strings.Repeat("9", 26)
	from := read34()
	from.Version = long
	for i := 0; i < MaxEntries; i++ {
		key := mustKey(t, b, "worst-"+itoa(i))
		if _, err := b.Observe(key, label, from, false); err != nil {
			t.Fatalf("entry %d, first connect: %v", i, err)
		}
		if d, err := b.Observe(key, label, FromVersion(long, 400), false); err != nil || d.Change == nil || !d.Change.NeedsAccept {
			t.Fatalf("entry %d, offer: %+v, %v", i, d, err)
		}
	}
	list, err := b.List()
	if err != nil || len(list) != MaxEntries {
		t.Fatalf("list = %d entries, %v", len(list), err)
	}
}

type failingSealer struct{ err error }

func (failingSealer) Protect(v []byte) ([]byte, error)   { return flipProtector{}.Protect(v) }
func (f failingSealer) Unprotect([]byte) ([]byte, error) { return nil, f.err }

// Review of BL-AUD-061, SHOULD 6: only bytes the sealer says it cannot open (sealedfile.ErrBadData) make the file start again. A sealer
// that cannot run now (a service that failed) leaves the file as it is and reports the memory unavailable.
func TestBookOnlyBadDataStartsAgain(t *testing.T) {
	b, path := testBook(t)
	if _, err := b.Observe(mustKey(t, b, "h:1"), "", FromWire(21), true); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Clean(path))
	b.protector = failingSealer{err: errors.New("the sealing service did not answer")}
	if d, err := b.Observe(mustKey(t, b, "h:2"), "", FromWire(21), true); !d.Open || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("observe with a sealer that cannot run = %+v, %v; want open and ErrUnavailable", d, err)
	}
	if _, err := b.List(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("list = %v; want ErrUnavailable", err)
	}
	if after, _ := os.ReadFile(filepath.Clean(path)); string(after) != string(before) {
		t.Fatal("a sealer that could not run replaced the file")
	}
	b.protector = failingSealer{err: fmt.Errorf("damaged: %w", sealedfile.ErrBadData)}
	if d, err := b.Observe(mustKey(t, b, "h:3"), "", FromWire(21), true); err != nil || !d.Open {
		t.Fatalf("observe over bytes the sealer cannot open = %+v, %v; want it to start again", d, err)
	}
}

// Review of BL-AUD-061, SHOULD 9: when the book is full and every server was seen in the same second, the one just added stays.
func TestBookTrimKeepsTheNewServerOnATie(t *testing.T) {
	b, _ := testBook(t)
	at := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	b.now = func() time.Time { return at }
	for i := 0; i < MaxEntries; i++ {
		if _, err := b.Observe(mustKey(t, b, "same-"+itoa(i)), "", FromWire(21), true); err != nil {
			t.Fatal(err)
		}
	}
	newKey := mustKey(t, b, "the-new-one")
	if _, err := b.Observe(newKey, "", FromWire(21), true); err != nil {
		t.Fatal(err)
	}
	list, _ := b.List()
	if len(list) != MaxEntries || indexOf(list, newKey) < 0 {
		t.Fatalf("the server just added was trimmed (%d entries)", len(list))
	}
}

// Review of BL-AUD-061, SHOULD 10: a host typed without its port is the same server as with MongoDB's default port.
func TestBookKeyAddsTheDefaultPort(t *testing.T) {
	b, _ := testBook(t)
	if mustKey(t, b, "db") != mustKey(t, b, "db:27017") || mustKey(t, b, "a,B:1") != mustKey(t, b, "b:1, a:27017") || mustKey(t, b, "[::1]") != mustKey(t, b, "[::1]:27017") {
		t.Fatal("the default port changed the key")
	}
	if mustKey(t, b, "db:27018") == mustKey(t, b, "db") {
		t.Fatal("another port gave the same key")
	}
}

// plainBook reads the book file as the sealer gives it back (the flip protector), for tests that look inside it.
func plainBook(t *testing.T, path string) document {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := flipProtector{}.Unprotect(raw)
	var d document
	if err := json.Unmarshal(plain, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// Whole-diff review of BL-AUD-061, MUST 7: the key is a keyed hash with this install's secret, so nobody can turn a key back into an
// address by hashing host:27017 for every host they can think of.
func TestBookKeyIsAKeyedHashStableForThisInstall(t *testing.T) {
	b, path := testBook(t)
	key := mustKey(t, b, "customer-db.example:27017")
	if _, err := b.Observe(key, "Customer DB", read34(), true); err != nil {
		t.Fatal(err)
	}
	if d, err := b.Observe(key, "Customer DB", FromVersion("4.4.29", 9), true); err != nil || d.Change == nil {
		t.Fatalf("offer = %+v, %v", d, err)
	}
	plain := sha256.Sum256([]byte("unravis-mongo-server\x00customer-db.example:27017"))
	for _, n := range []int{keyLen, len(hex.EncodeToString(plain[:]))} {
		if key == hex.EncodeToString(plain[:])[:n] {
			t.Fatal("the key is the plain sha256 of the address: anyone can recompute it")
		}
	}
	if bare := sha256.Sum256([]byte("customer-db.example:27017")); strings.HasPrefix(hex.EncodeToString(bare[:]), key) {
		t.Fatal("the key is the bare sha256 of the address")
	}
	// The same install: a new Book on the same file (a restart) gives the same key, so an accept key stays valid.
	again, err := Open(path, flipProtector{})
	if err != nil {
		t.Fatal(err)
	}
	if k := mustKey(t, again, "Customer-DB.example"); k != key {
		t.Fatalf("after a reload the key is %s; want %s", k, key)
	}
	if _, err := again.Accept(key); err != nil {
		t.Fatalf("accept with the key from before the reload: %v", err)
	}
	// Another install (another secret) gives another key for the same address.
	other, _ := testBook(t)
	if mustKey(t, other, "customer-db.example:27017") == key {
		t.Fatal("two installs with different secrets gave the same key")
	}
	// The file keeps the secret and no host, and the secret is never in a listed entry.
	d := plainBook(t, path)
	if secret, err := hex.DecodeString(d.Secret); err != nil || len(secret) != secretLen || d.Version != bookVersion {
		t.Fatalf("book version %d, secret %q; want version %d and a %d-byte secret", d.Version, d.Secret, bookVersion, secretLen)
	}
	raw, _ := os.ReadFile(filepath.Clean(path))
	plainText, _ := flipProtector{}.Unprotect(raw)
	if strings.Contains(strings.ToLower(string(plainText)), "customer-db") {
		t.Fatal("the book holds the host")
	}
	list, _ := again.List()
	if out, _ := json.Marshal(list); strings.Contains(string(out), d.Secret) || strings.Contains(string(out), "secret") {
		t.Fatalf("a listed entry carries the secret: %s", out)
	}
}

// A file that has to start again keeps the secret the app is running with: keys do not change while it runs.
func TestBookKeyStaysTheSameWhenTheFileStartsAgain(t *testing.T) {
	b, path := testBook(t)
	key := mustKey(t, b, "h:1")
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Observe(key, "", FromWire(21), true); err != nil {
		t.Fatal(err)
	}
	if k := mustKey(t, b, "h:1"); k != key {
		t.Fatalf("key %s after the file started again; want %s", k, key)
	}
	if d := plainBook(t, path); d.Secret != hex.EncodeToString(b.secret) {
		t.Fatal("the restarted file does not keep the running secret")
	}
}

// A version 1 book (plain-hash keys) is upgraded: its servers are listed under new keys that reveal nothing, a waiting offer can still
// be accepted, and a server takes its keyed hash, with its history, the first time a connect names it again.
func TestBookUpgradesAVersion1BookWithoutLosingAWaitingOffer(t *testing.T) {
	_, path := testBook(t)
	oldWaiting := legacyHash(normalHosts("old-mongo:27017"))
	oldOther := legacyHash(normalHosts("other:27017"))
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	v1 := document{Version: 1, Entries: []Entry{
		{Key: oldWaiting, Label: "legacy", Current: read34(), SeenAt: at, Change: &Change{From: read34(), To: FromVersion("4.4.29", 9), SeenAt: at,
			NeedsAccept: true, Offer: "... unravis sources mongo-versions accept --key " + oldWaiting}},
		{Key: oldOther, Label: "other", Current: FromVersion("7.0.1", 21), SeenAt: at},
	}}
	plain, _ := json.Marshal(v1) //nolint:gosec // G117: a version 1 book has no secret; the field is empty in this test
	sealed, _ := flipProtector{}.Protect(plain)
	if err := os.WriteFile(path, sealed, 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := Open(path, flipProtector{})
	if err != nil {
		t.Fatal(err)
	}
	list, err := b.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	for _, e := range list {
		if e.Key == oldWaiting || e.Key == oldOther || !ValidKey(e.Key) {
			t.Fatalf("listed key %q is the plain hash of a version 1 book", e.Key)
		}
		if e.Change != nil && strings.Contains(e.Change.Offer, oldWaiting) {
			t.Fatalf("the offer still names the plain hash: %q", e.Change.Offer)
		}
	}
	if again, _ := b.List(); again[0].Key != list[0].Key {
		t.Fatal("the upgraded keys changed between two lists: an accept would not find them")
	}
	// The connect names the waiting server again: it takes its keyed hash and keeps its offer and its remembered path.
	key := mustKey(t, b, "OLD-MONGO")
	after, _ := b.List()
	i := indexOf(after, key)
	if i < 0 || after[i].Change == nil || !after[i].Change.NeedsAccept || after[i].Current.DriverPath != PathMongo34 || after[i].Label != "legacy" {
		t.Fatalf("after the connect named it: %+v; want the waiting offer under the keyed hash", after)
	}
	if !strings.Contains(after[i].Change.Offer, "--key "+key) {
		t.Fatalf("offer %q does not name the new key", after[i].Change.Offer)
	}
	if _, err := b.Accept(key); err != nil {
		t.Fatalf("accept with the new key: %v", err)
	}
	d := plainBook(t, path)
	if d.Version != bookVersion || len(d.Legacy) != 1 {
		t.Fatalf("version %d, %d carried-over servers left; want %d and 1 (the other server is not named yet)", d.Version, len(d.Legacy), bookVersion)
	}
	for _, was := range d.Legacy {
		if was != oldOther {
			t.Fatalf("the carried-over server left is %q; want the other one", was)
		}
	}
	// The other server, once named, is re-keyed too, and the file keeps no plain hash.
	if k := mustKey(t, b, "other"); indexOf(mustList(t, b), k) < 0 {
		t.Fatal("the other server was not re-keyed")
	}
	if d := plainBook(t, path); len(d.Legacy) != 0 {
		t.Fatalf("plain hashes left in the file: %v", d.Legacy)
	}
	if b.legacyWaiting {
		t.Fatal("every carried-over server was named again, but the book still looks for them on every key")
	}
}

func mustList(t *testing.T, b *Book) []Entry {
	t.Helper()
	l, err := b.List()
	if err != nil {
		t.Fatal(err)
	}
	return l
}
