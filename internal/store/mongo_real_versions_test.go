package store

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/mongoversion"
)

// TestRealMongoServerVersions checks BL-AUD-061 against real MongoDB servers, one per release line, started for the test (a CI job runs
// the official images; nothing here touches a server anyone uses). AUDIT_REAL_MONGO_SERVERS lists them as "line=uri" pairs separated
// by commas, for example "3.4=mongodb://127.0.0.1:27034,7.0=mongodb://127.0.0.1:27070". It is skipped when the variable is not set.
func TestRealMongoServerVersions(t *testing.T) {
	list := os.Getenv("AUDIT_REAL_MONGO_SERVERS")
	if list == "" {
		t.Skip("set AUDIT_REAL_MONGO_SERVERS to check real MongoDB servers")
	}
	for _, pair := range strings.Split(list, ",") {
		line, uri, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok || line == "" || uri == "" {
			t.Fatalf("AUDIT_REAL_MONGO_SERVERS entry %q is not line=uri", pair)
		}
		t.Run("MongoDB "+line, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			readable := line != "3.4" && line != "3.6" && line != "4.0" && line != "4.2"

			// The check a person runs from Add a source.
			s := New()
			defer func() { _ = s.Close(context.Background()) }()
			res, err := s.TestConnection(ctx, audit.ConnectionInput{URI: uri})
			if readable {
				if err != nil {
					t.Fatalf("connection check: %v", err)
				}
				if res.Mongo == nil || res.Mongo.Generation != line || !res.Mongo.Readable || res.Mongo.DriverPath != mongoversion.PathModern || res.Mongo.Warning != "" {
					t.Fatalf("version note = %+v; want MongoDB %s read with the 4.4 and later driver, no warning", res.Mongo, line)
				}
				// The check reads the release line from the handshake (no login, so no buildInfo version).
				t.Logf("MongoDB %s: %s", line, res.Mongo.Note)
				return
			}
			var ce *audit.ConnectionError
			if !errors.As(err, &ce) || ce.Code != "unsupported_version" {
				t.Fatalf("connection check = %v; want the unsupported_version refusal", err)
			}

			// What the version memory, the CLI and MCP say about it: read from the server's own handshake, after the refusal.
			client, err := s.newClient(ctx, uri, nil)
			if err != nil {
				t.Fatalf("client: %v", err)
			}
			defer closeClientWithTimeout(client)
			pingErr := client.(connectionTestClient).Ping(ctx)
			if pingErr == nil {
				t.Fatalf("Ping to MongoDB %s succeeded; this build should refuse it", line)
			}
			facts := unreadableServer(ctx, client, pingErr)
			if facts == nil || facts.Generation != line || facts.Readable {
				t.Fatalf("facts after the refusal = %+v; want MongoDB %s, not readable", facts, line)
			}
			wantWarning := "This server runs MongoDB " + line + ". Unravis reads MongoDB 4.4 or newer, so it cannot read this server. Nothing was changed on the server."
			if line == "3.4" {
				wantWarning = "This server runs MongoDB 3.4. This Unravis build cannot read it yet: the MongoDB driver its 3.4 path uses needs MongoDB 3.6 or later. Nothing was changed on the server."
				if facts.DriverPath != mongoversion.PathMongo34 {
					t.Fatalf("driver path %q; want the 3.4 path", facts.DriverPath)
				}
				// The 3.4 path's own driver refuses a real 3.4 server before any command (the fake-server test proves the same).
				legacy, err := newLegacyMongoHandle(ctx, uri, nil)
				if err != nil {
					t.Fatalf("legacy client: %v", err)
				}
				defer closeClientWithTimeout(legacy)
				if err := legacy.Ping(ctx); err == nil || !strings.Contains(err.Error(), "wire version 5") {
					t.Fatalf("legacy Ping against a real MongoDB 3.4 = %v; want the driver's wire version refusal", err)
				}
			}
			if facts.Warning != wantWarning {
				t.Fatalf("warning = %q; want %q", facts.Warning, wantWarning)
			}
			// The screens show the same words (BL-AUD-061, approved prototype state 1).
			if ce.Message != wantWarning {
				t.Fatalf("the screen's words = %q; want %q", ce.Message, wantWarning)
			}
			t.Logf("MongoDB %s: refused (%s) and the memory would say: %s", line, ce.Message, facts.Warning)
		})
	}
}
