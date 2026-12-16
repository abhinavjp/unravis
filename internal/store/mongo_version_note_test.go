package store

import (
	"context"
	"crypto/tls"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mongoversion"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// BL-1027: Check connection names the server's MongoDB plainly. A server this build cannot read gets one sentence that says which
// MongoDB it runs and why it is not read, instead of the driver's wire-version text; nothing on the server is changed.
func TestCheckConnectionNamesAnUnreadableOldMongoPlainly(t *testing.T) {
	cases := []struct {
		wire int32
		want string
	}{
		{5, "This server runs MongoDB 3.4."},
		{8, "This server runs MongoDB 4.2, older than the MongoDB 4.4"},
	}
	for _, c := range cases {
		fake := startFakeOldMongo(t, c.wire)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		_, err := New().TestConnection(ctx, audit.ConnectionInput{URI: fake.uri()})
		cancel()
		var ce *audit.ConnectionError
		if !errors.As(err, &ce) || ce.Code != "unsupported_version" || !strings.HasPrefix(ce.Message, c.want) {
			t.Fatalf("check of a wire %d server = %#v; want code unsupported_version and a message starting %q", c.wire, err, c.want)
		}
		if strings.Contains(ce.Message, "wire version") || strings.Contains(ce.Message, "127.0.0.1") {
			t.Fatalf("message carries driver text or the address: %q", ce.Message)
		}
		if _, opMsgs := fake.counts(); opMsgs != 0 && c.wire < 6 {
			t.Fatalf("the check sent %d commands to a 3.4 server", opMsgs)
		}
	}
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
	book, err := mongoversion.Open(filepath.Join(t.TempDir(), "mongoversions.dat"), flipSeal{})
	if err != nil {
		t.Fatal(err)
	}
	next := &versionedClient{fakeLegacyFlag: fakeLegacyFlag{legacy: true}, version: "3.4.24"}
	s := newStore(func(context.Context, string, *tls.Config) (clientHandle, error) { return next, nil })
	s.versions = book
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
	if !errors.As(err, &ce) || ce.Code != "mongo_driver_change" || !strings.Contains(ce.Message, "from MongoDB 3.4 to 4.4") {
		t.Fatalf("add after the server moved to 4.4 = %v; want the mongo_driver_change offer", err)
	}
	if !upgraded.closed {
		t.Fatal("the refused add left its new client open")
	}
	if items, _ := s.Sources(context.Background()); len(items) != 0 {
		t.Fatalf("a refused add opened a source: %+v", items)
	}
	if _, err := book.Accept(mongoversion.KeyOf("old-mongo:27017")); err != nil {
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
