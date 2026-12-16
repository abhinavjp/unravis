package mongoversion

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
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
	key := KeyOf("Mongo-A:27017")
	d, err := b.Observe(key, "audit-a", FromVersion("7.0.14", 21))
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
	key := KeyOf("mongo-a:27017")
	if _, err := b.Observe(key, "audit-a", FromVersion("7.0.14", 21)); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(key, "audit-a", FromVersion("8.0.4", 25))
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
	key := KeyOf("old-mongo:27017")
	if d, err := b.Observe(key, "legacy", FromVersion("3.4.24", 5)); err != nil || !d.Open {
		t.Fatalf("first 3.4 connect = %+v, %v", d, err)
	}
	d, err := b.Observe(key, "legacy", FromVersion("4.4.29", 9))
	if err != nil || d.Open || d.Change == nil || !d.Change.NeedsAccept {
		t.Fatalf("3.4 -> 4.4 connect = %+v, %v; want not open, an offer", d, err)
	}
	if !strings.Contains(d.Change.Offer, "unravis sources mongo-versions accept --key "+key) || !strings.Contains(d.Change.Offer, "does not switch drivers without your decision") {
		t.Fatalf("offer text = %q", d.Change.Offer)
	}
	first := d.Change.SeenAt
	again, _ := b.Observe(key, "legacy", FromVersion("4.4.29", 9))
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
	if d, err := b.Observe(key, "legacy", FromVersion("4.4.29", 9)); err != nil || !d.Open || d.Change != nil {
		t.Fatalf("connect after accept = %+v, %v; want open", d, err)
	}
}

func TestBookOfferLapsesWhenTheServerGoesBack(t *testing.T) {
	b, _ := testBook(t)
	key := KeyOf("h:1")
	_, _ = b.Observe(key, "", FromVersion("3.4.1", 5))
	_, _ = b.Observe(key, "", FromVersion("4.4.1", 9))
	d, err := b.Observe(key, "", FromVersion("3.4.1", 5))
	if err != nil || !d.Open {
		t.Fatalf("back to 3.4 = %+v, %v", d, err)
	}
	if list, _ := b.List(); list[0].Change != nil {
		t.Fatalf("offer kept after the server went back: %+v", list[0])
	}
}

func TestBookKeyIgnoresHostOrderAndCaseAndRejectsBadKeys(t *testing.T) {
	if KeyOf("B:1,a:2") != KeyOf("a:2, b:1") {
		t.Fatal("host order or case changed the key")
	}
	if !ValidKey(KeyOf("x")) || ValidKey("../../etc") || ValidKey("") {
		t.Fatal("ValidKey wrong")
	}
	b, _ := testBook(t)
	if _, err := b.Accept("nope"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("accept bad key = %v", err)
	}
	if d, err := b.Observe("nope", "", FromWire(21)); !d.Open || !errors.Is(err, ErrInvalid) {
		t.Fatalf("observe bad key = %+v, %v; want open and ErrInvalid", d, err)
	}
}

func TestBookCorruptFileStartsAgainAndNeverBlocksAConnect(t *testing.T) {
	b, path := testBook(t)
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(KeyOf("h:1"), "", FromWire(21))
	if err != nil || !d.Open {
		t.Fatalf("observe over a corrupt file = %+v, %v", d, err)
	}
	if list, err := b.List(); err != nil || len(list) != 1 {
		t.Fatalf("list after restart = %+v, %v", list, err)
	}
}

func TestBookKeepsAtMostMaxEntriesAndKeepsWaitingOffers(t *testing.T) {
	b, _ := testBook(t)
	waiting := KeyOf("waiting:1")
	_, _ = b.Observe(waiting, "", FromVersion("3.4.1", 5))
	_, _ = b.Observe(waiting, "", FromVersion("4.4.1", 9))
	for i := 0; i < MaxEntries+5; i++ {
		if _, err := b.Observe(KeyOf("h"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+":"+itoa(i)), "", FromWire(21)); err != nil {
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
			if _, err := b.Observe(KeyOf("c:"+itoa(i)), "", FromWire(21)); err != nil {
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
	if d, err := b.Observe(KeyOf("x"), "", FromWire(5)); err != nil || !d.Open {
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
	key := KeyOf("old:27017")
	if _, err := b.Observe(key, "old", FromVersion("4.2.25", 8)); err != nil {
		t.Fatal(err)
	}
	d, err := b.Observe(key, "old", FromVersion("4.4.29", 9))
	if err != nil || !d.Open || d.Change == nil || d.Change.NeedsAccept {
		t.Fatalf("4.2 -> 4.4 = %+v, %v; want an open notice", d, err)
	}
	list, _ := b.List()
	if list[0].Current.DriverPath != PathModern {
		t.Fatalf("current = %+v", list[0].Current)
	}
}
