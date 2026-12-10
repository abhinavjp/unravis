package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/sqlconn"
)

const (
	savedMongoUser   = "saved-reader@corp"
	savedMongoSecret = "Kd4!mongo-saved-SECRET" //nolint:gosec // test value, not a real credential
)

// saveMongo saves a link in the keeper with a stored password (withLogin) or with none.
func (h *harness) saveMongo(withLogin bool) string {
	h.t.Helper()
	in := audit.ConnectionInput{URI: "mongodb://127.0.0.1:27017", AuthSource: "admin", TLSMode: "system"}
	if withLogin {
		in.Username, in.Password = savedMongoUser, savedMongoSecret
	}
	rec, err := NewMongoStore(h.client).Remember("saved", in, "events", withLogin)
	if err != nil || rec.ID == "" {
		h.t.Fatalf("save mongo: %+v %v", rec, err)
	}
	return rec.ID
}

func (h *harness) noSavedMongoSecret() {
	h.t.Helper()
	for _, s := range []string{savedMongoSecret, savedMongoUser} {
		if strings.Contains(h.log.String(), s) {
			h.t.Fatal("the audit log holds a saved MongoDB sign-in value")
		}
	}
}

func TestMongoHandoverSavedGivesTicketOnlyAndIsTakenOnce(t *testing.T) {
	h := newHarness(t, nil)
	id := h.saveMongo(true)
	ho, err := NewMongoStore(h.client).HandoverSaved(context.Background(), id)
	if err != nil || len(ho.ID) != 32 {
		t.Fatalf("hand-over: %+v %v", ho, err)
	}
	raw, _ := json.Marshal(ho)
	if strings.Contains(string(raw), savedMongoSecret) || strings.Contains(string(raw), savedMongoUser) {
		t.Fatalf("the answer holds the sign-in: %s", raw)
	}
	h.noSavedMongoSecret()
	helper := h.helperClient("S-1-5-21-1000-1000-1000-500", 1)
	d, err := secretTakeAs(helper, ho.ID)
	if err != nil || d.V != 3 || d.Kind != "mongo" || d.User != savedMongoUser || d.Password != savedMongoSecret || d.Address != "127.0.0.1:27017" ||
		d.MongoHandoverSettings == nil || *d.MongoHandoverSettings != (MongoHandoverSettings{TLSMode: "system", AuthSource: "admin"}) {
		t.Fatalf("the helper did not get the saved sign-in: %+v %v", d, err)
	}
	if _, err := secretTakeAs(helper, ho.ID); !isRefused(err) {
		t.Fatalf("a second take must be refused: %v", err)
	}
	h.noSavedMongoSecret()
	if got := h.backend.secretHandovers().held(); got != 0 {
		t.Fatalf("the keeper still holds %d", got)
	}
}

func TestMongoHandoverSavedRefusesNoCredentialsAndUnknown(t *testing.T) {
	h := newHarness(t, nil)
	s := NewMongoStore(h.client)
	if _, err := s.HandoverSaved(context.Background(), h.saveMongo(false)); err == nil {
		t.Fatal("a record with no credentials must be refused")
	}
	_, errUnknown := s.HandoverSaved(context.Background(), "no-such-id")
	if errUnknown == nil {
		t.Fatal("an unknown id must be refused")
	}
	_, errDescribe := s.Describe("no-such-id")
	if errDescribe == nil || errUnknown.Error() != errDescribe.Error() {
		t.Fatalf("an unknown id must read like every other not-found: %v vs %v", errUnknown, errDescribe)
	}
	if got := h.backend.secretHandovers().held(); got != 0 {
		t.Fatalf("a refusal kept %d", got)
	}
}

func TestMongoHandoverSavedRevokedCannotBeTaken(t *testing.T) {
	h := newHarness(t, nil)
	ho, err := NewMongoStore(h.client).HandoverSaved(context.Background(), h.saveMongo(true))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.client.RevokeSecretHandover(context.Background(), ho.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := secretTakeAs(h.helperClient("S-1-5-21-1000-1000-1000-500", 1), ho.ID); !isRefused(err) {
		t.Fatalf("a revoked ticket must be refused: %v", err)
	}
}

func TestMongoHandoverSavedIsSeparateFromSQL(t *testing.T) {
	h := newHarness(t, nil)
	helper := h.helperClient("S-1-5-21-1000-1000-1000-500", 1)
	sqlHo, err := NewSQLStore(h.client).HandoverSaved(context.Background(), SQLRef{ID: h.saveSQL(sqlconn.AuthSQL).ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := secretTakeAs(helper, sqlHo.ID); !isRefused(err) {
		t.Fatalf("a SQL ticket must not open through the secret take: %v", err)
	}
	mongoHo, err := NewMongoStore(h.client).HandoverSaved(context.Background(), h.saveMongo(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := takeAs(helper, mongoHo.ID); !isRefused(err) {
		t.Fatalf("a MongoDB ticket must not open through the SQL take: %v", err)
	}
	// Neither wrong take used anything up.
	if d, err := secretTakeAs(helper, mongoHo.ID); err != nil || d.Password != savedMongoSecret {
		t.Fatalf("the MongoDB ticket was spent by a wrong take: %v", err)
	}
	if d, err := takeAs(helper, sqlHo.ID); err != nil || d.Password != sqlSecret {
		t.Fatalf("the SQL ticket was spent by a wrong take: %v", err)
	}
}

func TestMongoHandoverSavedRefusesAnotherServer(t *testing.T) {
	h := newHarness(t, nil)
	for _, uri := range []string{"mongodb://mongo01.example.test:27017", "mongodb://127.0.0.1:27017,db2.example.test:27017", "mongodb+srv://127.0.0.1"} {
		rec, err := NewMongoStore(h.client).Remember("remote", audit.ConnectionInput{URI: uri, Username: savedMongoUser, Password: savedMongoSecret, AuthSource: "admin", TLSMode: "system"}, "events", true)
		if err != nil {
			continue // the store itself may refuse this form
		}
		if _, err := NewMongoStore(h.client).HandoverSaved(context.Background(), rec.ID); err == nil {
			t.Fatalf("%s: a saved link naming another server was handed over", uri)
		}
	}
	if got := h.backend.secretHandovers().held(); got != 0 {
		t.Fatalf("a refusal kept %d", got)
	}
}

// BL-1040: matching the selected endpoint permits a ticket. A different host or port never gets one.
func TestBL1040MongoHandoverRequiresExactAcceptedAddress(t *testing.T) {
	h := newHarness(t, nil)
	store := NewMongoStore(h.client)
	rec, err := store.Remember("remote", audit.ConnectionInput{
		URI: "mongodb://Db.Example.Test:27018/?tls=true", Username: savedMongoUser, Password: savedMongoSecret, TLSMode: "uri",
	}, "events", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{"db.example.test:27017", "other.example.test:27018", "Db.Example.Test:27018"} {
		if ticket, err := store.HandoverSavedRemote(t.Context(), rec.ID, address); err == nil || ticket.ID != "" {
			t.Fatalf("%q got a ticket for another endpoint", address)
		}
	}
	ho, err := store.HandoverSavedRemote(t.Context(), rec.ID, "db.example.test:27018")
	if err != nil || ho.ID == "" {
		t.Fatalf("the exact endpoint did not get a ticket: %v", err)
	}
	helper := h.helperClient("S-1-5-21-1000-1000-1000-500", 1)
	d, err := secretTakeAs(helper, ho.ID)
	if err != nil || d.V != 3 || d.Address != "db.example.test:27018" || d.Password != savedMongoSecret ||
		d.MongoHandoverSettings == nil || *d.MongoHandoverSettings != (MongoHandoverSettings{TLSMode: "system"}) {
		t.Fatal("the helper did not get the one-time login")
	}
	h.noSavedMongoSecret()
}

func TestBL1040MongoSavedHandoverRefusesCustomCA(t *testing.T) {
	h := newHarness(t, nil)
	store := NewMongoStore(h.client)
	const ca = "-----BEGIN CERTIFICATE-----\nY2VydA==\n-----END CERTIFICATE-----\n"
	rec, err := store.Remember("remote", audit.ConnectionInput{
		URI: "mongodb://db.example.test", Username: savedMongoUser, Password: savedMongoSecret,
		TLSMode: "custom", CACertificate: ca, AuthSource: "ops",
	}, "events", true)
	if err != nil {
		t.Fatal(err)
	}
	ho, err := store.HandoverSavedRemote(t.Context(), rec.ID, "db.example.test:27017")
	var refusal *WireError
	const want = "The saved Mongo link uses a custom CA. Enter the sign-in details with a CA file path instead. Nothing was saved."
	if ho.ID != "" || !errors.As(err, &refusal) || refusal.Code != CodeInvalid || refusal.Message != want {
		t.Fatalf("expected a fixed refusal and no ticket: %v", err)
	}
	if h.backend.secretHandovers().held() != 0 {
		t.Fatal("the keeper retained a ticket for a saved custom CA")
	}
}
