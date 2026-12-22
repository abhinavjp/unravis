package store

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mongoversion"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// BL-1027, BL-AUD-061: a server this build cannot read is named plainly. Check connection answers with the code unsupported_version
// (instead of "could not be reached") and the server's own words, as the approved mongo-version-offer prototype draws them; the same words
// go to the version memory, which `unravis sources mongo-versions list` shows. No command reaches a 3.4 server and nothing on it is changed.
func TestCheckConnectionNamesAnUnreadableOldMongoPlainly(t *testing.T) {
	cases := []struct {
		wire int32
		want string
	}{
		{5, "This server runs MongoDB 3.4."},
		{8, "This server runs MongoDB 4.2. Unravis reads MongoDB 4.4 or newer, so it cannot read this server. Nothing was changed on the server."},
	}
	for _, c := range cases {
		fake := startFakeOldMongo(t, c.wire)
		book := testVersionBook(t)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		_, err := New(WithMongoVersionBook(book)).TestConnection(ctx, audit.ConnectionInput{URI: fake.uri()})
		cancel()
		var ce *audit.ConnectionError
		if !errors.As(err, &ce) || ce.Code != "unsupported_version" || !strings.HasPrefix(ce.Message, c.want) || !strings.HasSuffix(ce.Message, "Nothing was changed on the server.") {
			t.Fatalf("check of a wire %d server = %#v; want code unsupported_version with the server's own words", c.wire, err)
		}
		list, err := book.List()
		if err != nil || len(list) != 1 || !strings.HasPrefix(list[0].Current.Warning, c.want) || list[0].Current.Readable {
			t.Fatalf("memory after a wire %d check = %+v, %v; want one unreadable server whose words start %q", c.wire, list, err, c.want)
		}
		if w := list[0].Current.Warning; strings.Contains(w, "wire version") || strings.Contains(w, "127.0.0.1") {
			t.Fatalf("the remembered words carry driver text or the address: %q", w)
		}
		if list[0].Label != "" {
			t.Fatalf("a check with no source remembered the label %q; want none (the memory holds no host)", list[0].Label)
		}
		if _, opMsgs := fake.counts(); opMsgs != 0 && c.wire < 6 {
			t.Fatalf("the check sent %d commands to a 3.4 server", opMsgs)
		}
	}
}

func testVersionBook(t *testing.T) *mongoversion.Book {
	t.Helper()
	book, err := mongoversion.Open(filepath.Join(t.TempDir(), "mongoversions.dat"), flipSeal{})
	if err != nil {
		t.Fatal(err)
	}
	return book
}

func TestServerFactsUseTheModernHeartbeatWithoutASecondHandshake(t *testing.T) {
	probes := 0
	h := newAdaptiveMongoHandle("mongodb://db.example", nil, &mongoHandle{wire: &wireSeen{}})
	h.modern.(*mongoHandle).wire.v.Store(21)
	h.probeWire = func(context.Context, string, *tls.Config) (int32, error) { probes++; return 0, errors.New("unused") }
	f, ok := h.ServerFacts(context.Background())
	if !ok || f.Generation != "7.0" || f.DriverPath != "modern" || !f.Readable || probes != 0 {
		t.Fatalf("facts = %+v ok=%v probes=%d; want 7.0 modern readable from the heartbeat, no probe", f, ok, probes)
	}
}

type versionedClient struct {
	fakeLegacyFlag
	version string
	closed  bool
}

type fakeLegacyFlag struct{ legacy bool }

func (f fakeLegacyFlag) isLegacy() bool { return f.legacy }

func (c *versionedClient) Probe(context.Context, string, string) (string, string, error) {
	return c.version, "", nil
}
func (*versionedClient) Aggregate(context.Context, string, string, mongo.Pipeline) (mongoCursor, error) {
	return nil, errors.New("unused")
}
func (c *versionedClient) Close(context.Context) error { c.closed = true; return nil }

// BL-1028: a server first read on the 3.4 path that now runs 4.4 is not opened with the 4.4 driver by itself. The source add is refused
// with the offer, nothing stays open, and after the person accepts the change the same add opens the source.
func TestAddSourceHoldsADriverPathChangeUntilAccepted(t *testing.T) {
	book := testVersionBook(t)
	next := &versionedClient{fakeLegacyFlag: fakeLegacyFlag{legacy: true}, version: "3.4.24"}
	s := newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return next, nil })
	s.versions, s.holdDriverChange = book, true
	first, err := s.AddSource(context.Background(), input("mongodb://Old-Mongo:27017", "payroll", "ApiAuditLog"))
	if err != nil {
		t.Fatalf("first add on 3.4: %v", err)
	}
	if err := s.DeleteSource(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	upgraded := &versionedClient{version: "4.4.29"}
	next = upgraded
	_, err = s.AddSource(context.Background(), input("mongodb://old-mongo:27017", "payroll", "ApiAuditLog"))
	var ce *audit.ConnectionError
	if !errors.As(err, &ce) || ce.Code != "mongo_driver_change" || !strings.Contains(ce.Message, "changed from 3.4 to 4.4.") ||
		!strings.HasSuffix(ce.Message, "Unravis read it with its MongoDB 3.4 path. MongoDB 4.4 needs the main MongoDB driver. Unravis does not switch drivers without your decision, so the source was not opened.") {
		t.Fatalf("add after the server moved to 4.4 = %v; want the mongo_driver_change offer in the approved words", err)
	}
	if mc := ce.MongoChange; mc == nil || !mongoversion.ValidKey(mc.Key) || mc.From != "3.4" || mc.To != "4.4" || mc.Driver != "the main MongoDB driver" || strings.Contains(mc.Label, "old-mongo") {
		t.Fatalf("the offer the screen needs = %+v; want the key, 3.4 to 4.4, the driver words and no host", ce.MongoChange)
	}
	if !upgraded.closed {
		t.Fatal("the refused add left its new client open")
	}
	if items, _ := s.Sources(context.Background()); len(items) != 0 {
		t.Fatalf("a refused add opened a source: %+v", items)
	}
	key, err := book.KeyOf("old-mongo:27017")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := book.Accept(key); err != nil {
		t.Fatalf("accept: %v", err)
	}
	next = &versionedClient{version: "4.4.29"}
	if _, err := s.AddSource(context.Background(), input("mongodb://old-mongo:27017", "payroll", "ApiAuditLog")); err != nil {
		t.Fatalf("add after accept: %v", err)
	}
}

type flipSeal struct{}

func (flipSeal) Protect(v []byte) ([]byte, error) {
	out := make([]byte, len(v))
	for i, c := range v {
		out[i] = ^c
	}
	return out, nil
}
func (f flipSeal) Unprotect(v []byte) ([]byte, error) { return f.Protect(v) }

// Until the offer screen is approved the hold is off (BL-AUD-061): the same change opens the source as before, and the change waits in
// the memory with its offer for `unravis sources mongo-versions list` and accept.
func TestAddSourceWithoutTheHoldOpensAndKeepsTheOfferWaiting(t *testing.T) {
	book := testVersionBook(t)
	next := &versionedClient{fakeLegacyFlag: fakeLegacyFlag{legacy: true}, version: "3.4.24"}
	s := newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return next, nil })
	s.versions = book
	first, err := s.AddSource(context.Background(), input("mongodb://old-mongo:27017", "payroll", "ApiAuditLog"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSource(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	next = &versionedClient{version: "4.4.29"}
	if _, err := s.AddSource(context.Background(), input("mongodb://old-mongo:27017", "payroll", "ApiAuditLog")); err != nil {
		t.Fatalf("add without the hold = %v; want it open as before", err)
	}
	list, _ := book.List()
	if len(list) != 1 || list[0].Change == nil || !list[0].Change.NeedsAccept || !strings.Contains(list[0].Change.Offer, "mongo-versions accept --key") {
		t.Fatalf("memory = %+v; want the offer waiting", list)
	}
}

// Review of BL-AUD-061, MUST 3: a connection added by its host alone (no label given) is named in the version memory by its public
// connection id, never by its host; the label the person gave is kept as given. Nothing in the memory, its list or its offer holds the host.
func TestVersionMemoryNamesAHostOnlyConnectionWithoutItsHost(t *testing.T) {
	book := testVersionBook(t)
	next := &versionedClient{fakeLegacyFlag: fakeLegacyFlag{legacy: true}, version: "3.4.24"}
	s := newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return next, nil })
	s.versions = book
	first, err := s.AddSource(context.Background(), input("mongodb://customer-db.example:27017", "payroll", "ApiAuditLog"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSource(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	next = &versionedClient{version: "4.4.29"}
	second, err := s.AddSource(context.Background(), input("mongodb://customer-db.example:27017", "payroll", "ApiAuditLog"))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := book.List()
	if len(list) != 1 || list[0].Change == nil || list[0].Label != "connection "+second.ConnectionID {
		t.Fatalf("memory = %+v; want one server named by its connection id %q with a change", list, second.ConnectionID)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "customer-db") {
		t.Fatalf("the memory holds the host: %s", raw)
	}

	named := testVersionBook(t)
	s.versions = named
	in := input("mongodb://other-db.example:27017", "payroll", "ApiAuditLog")
	in.ConnectionLabel = "Payroll live"
	if _, err := s.AddSource(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if list, _ := named.List(); len(list) != 1 || list[0].Label != "Payroll live" {
		t.Fatalf("memory = %+v; want the label the person gave", list)
	}
}

// BL-AUD-061 state 4: a version change that keeps the same driver opens the source as usual, and the source's line carries the notice.
func TestAddSourceSameDriverChangeCarriesTheNotice(t *testing.T) {
	book := testVersionBook(t)
	next := &versionedClient{version: "6.0.20"}
	s := newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return next, nil })
	s.versions, s.holdDriverChange = book, true
	in := input("mongodb://orders:27017", "orders", "ApiAuditLog")
	in.ConnectionLabel = "Orders Mongo"
	first, err := s.AddSource(context.Background(), in)
	if err != nil {
		t.Fatalf("first add on 6.0: %v", err)
	}
	if first.Mongo == nil || first.Mongo.Generation != "6.0" || first.Mongo.Driver != "main driver" || first.Mongo.Notice != "" {
		t.Fatalf("first source line = %+v; want 6.0, main driver, no notice", first.Mongo)
	}
	if err := s.DeleteSource(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	next = &versionedClient{version: "7.0.14"}
	again, err := s.AddSource(context.Background(), in)
	if err != nil {
		t.Fatalf("add after the server moved to 7.0: %v", err)
	}
	if again.Mongo == nil || again.Mongo.Generation != "7.0" || again.Mongo.Notice != "MongoDB on Orders Mongo changed from 6.0 to 7.0. Unravis reads it the same way as before." {
		t.Fatalf("source line after 6.0 to 7.0 = %+v; want the approved notice", again.Mongo)
	}
	listed, _ := s.Sources(context.Background())
	if len(listed) != 1 || listed[0].Mongo == nil || listed[0].Mongo.Notice != again.Mongo.Notice {
		t.Fatalf("the sources list lost the notice: %+v", listed)
	}
}
