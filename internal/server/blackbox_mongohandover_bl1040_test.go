package server

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore/storetest"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

// BL-1040: the real keeper ticket for a saved link and the argv the server builds for the same record must agree on the address, the
// mode, the CA path and the authentication database, by the rule the helper applies (mongoSecretFromKeeper in cmd/unravis-blackbox).
func TestBL1040RealKeeperTicketMatchesTheServerArgvForSavedRecords(t *testing.T) {
	protector := storetest.RandomProtector()
	mongo, err := history.New(filepath.Join(t.TempDir(), "connections.dat"), protector)
	if err != nil {
		t.Fatal(err)
	}
	srv := keeper.NewServer(keeper.ServerOptions{Limiter: keeper.NewRateLimiter(map[string]int{"read": 10000, "write": 10000, "reach": 10000, "blob": 10000, "audit": 10000}, time.Minute)})
	(&keeper.Backend{Mongo: mongo}).Register(srv)
	l := keeper.NewMemoryListener()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = srv.Serve(ctx, l) }()
	t.Cleanup(func() { cancel(); <-done })
	const sid = "S-1-5-21-1-2-3-1001"
	app := keeper.NewMongoStore(keeper.NewClient(l.Dialer(keeper.Caller{SID: sid, Name: `PC\analyst`, PID: 1, Session: 1})))
	helper := keeper.NewClient(l.Dialer(keeper.Caller{SID: sid, Name: `PC\helper`, PID: 2, Session: 1, Elevated: true}))

	cases := []struct{ name, uri, mode, authSource string }{
		{"off", "mongodb://127.0.0.1:27017", "off", "ops"},
		{"system", "mongodb://127.0.0.1:27017", "system", "ops"},
		{"uri plain", "mongodb://127.0.0.1:27017", "uri", "ops"},
		{"uri tls", "mongodb://127.0.0.1:27017/?tls=true", "uri", "ops"},
		{"empty mode", "mongodb://127.0.0.1:27017", "", "ops"},
		{"empty auth source", "mongodb://127.0.0.1:27017", "off", ""},
		{"empty auth source system", "mongodb://127.0.0.1:27017", "system", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			saved, err := mongo.Remember("saved", audit.ConnectionInput{URI: c.uri, Username: "reader", Password: "pw-for-test-1", AuthSource: c.authSource, TLSMode: c.mode}, "events", true) //nolint:gosec // test password for a fake store, not a real credential
			if err != nil {
				t.Fatal(err)
			}
			ho, err := app.HandoverSaved(ctx, saved.ID)
			if err != nil {
				t.Fatal(err)
			}
			// What the server derives from the same record.
			address, reason := mongoSavedAddress(saved.URI)
			if reason != "" {
				t.Fatal(reason)
			}
			tl, reason := mongoSavedTLS(string(saved.TLSMode), saved.URI)
			if reason != "" {
				t.Fatal(reason)
			}
			argv := blackbox.HelperArgs(blackbox.HelperRequest{Op: blackbox.OpSetMongoCredentials, MongoHandoverID: ho.ID, MongoHandoverPipe: ho.Pipe,
				MongoAddress: address, MongoAuthDB: saved.AuthSource, MongoTLS: tl}, "")
			flags := map[string]string{"--mongo-tls": "off", "--mongo-ca-file": "", "--auth-db": "", "--mongo-address": ""} // the helper's flag defaults
			for i := 0; i+1 < len(argv); i++ {
				if _, ok := flags[argv[i]]; ok {
					flags[argv[i]] = argv[i+1]
				}
			}
			// What the real keeper holds under the ticket.
			var raw json.RawMessage
			if err := helper.Call(ctx, keeper.OpSecretHandoverTake, keeper.HandoverArgs{ID: ho.ID}, &raw); err != nil {
				t.Fatal(err)
			}
			var doc struct {
				V          int     `json:"v"`
				Kind       string  `json:"kind"`
				Address    string  `json:"address"`
				TLSMode    *string `json:"tlsMode"`
				CAFile     *string `json:"caFile"`
				AuthSource *string `json:"authSource"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if doc.V != bbmongo.HandoverDocVersion || doc.Kind != "mongo" || doc.TLSMode == nil || doc.CAFile == nil || doc.AuthSource == nil {
				t.Fatalf("the ticket does not carry the bound fields: %s", raw)
			}
			// The helper's acceptance rule, field by field.
			if doc.Address != flags["--mongo-address"] || !bbmongo.ValidPinnedAddress(doc.Address) {
				t.Errorf("address: ticket %q, argv %q", doc.Address, flags["--mongo-address"])
			}
			if *doc.CAFile != flags["--mongo-ca-file"] {
				t.Errorf("CA file: ticket %q, argv %q", *doc.CAFile, flags["--mongo-ca-file"])
			}
			if *doc.AuthSource != flags["--auth-db"] {
				t.Errorf("auth db: ticket %q, argv %q", *doc.AuthSource, flags["--auth-db"])
			}
			ticket := bbmongo.Credential{TLSMode: *doc.TLSMode}
			want := bbmongo.Credential{TLSMode: strings.TrimSpace(flags["--mongo-tls"])}
			if want.TLSMode == bbmongo.TLSModeOff {
				want.TLSMode = "" // the helper stores "no TLS" as the empty mode
			}
			if ticket.EffectiveTLSMode() != want.EffectiveTLSMode() {
				t.Errorf("mode: ticket %q, argv %q", *doc.TLSMode, flags["--mongo-tls"])
			}
		})
	}
}
