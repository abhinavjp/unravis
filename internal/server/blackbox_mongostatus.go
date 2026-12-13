package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/statuscards"
)

// The recorder's own Mongo state, as `unravis-blackbox mongo-status --json` prints it. Nothing the program says is shown as it came:
// the state is checked against a fixed list, the sentence comes from this program's own table (blackbox.DescribeMongo), the version is
// clamped and the script is shown only when it is exactly the one this build would print.
type bbMongoStatusDoc struct {
	OK    bool `json:"ok"`
	Mongo struct {
		State                 string     `json:"state"`
		ShowScript            bool       `json:"showScript"`
		Version               int        `json:"version"`
		ReplicaSet            bool       `json:"replicaSet"`
		HasCredential         bool       `json:"hasCredential"`
		AcceptedRemote        bool       `json:"acceptedRemote"`
		AcceptedRemoteAddress string     `json:"acceptedRemoteAddress"`
		Wide                  bool       `json:"wide"`
		LastOK                *time.Time `json:"lastOK"`
		// CredentialSavedAt is when the recorder sealed its Mongo login (a time, never a name). Absent from an older recorder.
		CredentialSavedAt string `json:"credentialSavedAt"`
	} `json:"mongo"`
	AclScript string `json:"aclScript"`
}

const (
	bbMongoStatusTimeout = 5 * time.Second
	bbMongoStatusMaxIn   = 8 << 10
	bbMongoScriptMax     = 2 << 10
	bbMongoNotReported   = "The recorder has not reported on MongoDB yet. If MongoDB is not on this machine, nothing is needed."
)

// bbMongoSource rebuilds, for each state word the program may print, the public status that DescribeMongo turns back into that word,
// so the sentence has one source. A word that is not here is not accepted.
func bbMongoSource(state string, version int) (blackbox.MongoStatus, bool) {
	switch state {
	case blackbox.MongoOK:
		return blackbox.MongoStatus{State: state, HasCredential: true, VersionMajor: version}, true
	case blackbox.MongoWordNoCredentialNeeded:
		return blackbox.MongoStatus{State: blackbox.MongoOK, VersionMajor: version}, true
	case blackbox.MongoCredentialNeeded, blackbox.MongoAuthRefused, blackbox.MongoWide, blackbox.MongoDenied,
		blackbox.MongoDown, blackbox.MongoNotTrusted, blackbox.MongoWordNotInstalled, blackbox.MongoWordUnknown:
		return blackbox.MongoStatus{State: state, VersionMajor: version}, true
	}
	return blackbox.MongoStatus{}, false
}

// fillMongo adds the recorder's Mongo state to the this-PC block. It only reads. A recorder that cannot be asked, prints something that is
// not the expected shape, or names a state this build does not know leaves the fields at zero and the state at "unknown".
func (b *blackboxHub) fillMongo(ctx context.Context, t *bbThisPC) {
	if b.deps.MongoStatus == nil || !t.Available || !t.Installed {
		return
	}
	t.mongoUnknown()
	ctx, cancel := context.WithTimeout(ctx, bbMongoStatusTimeout)
	defer cancel()
	raw, err := b.deps.MongoStatus(ctx)
	if err != nil || len(raw) == 0 || len(raw) > bbMongoStatusMaxIn {
		return
	}
	var doc bbMongoStatusDoc
	if json.Unmarshal(raw, &doc) != nil || !doc.OK {
		return
	}
	// The word as the program printed it is what DescribeMongo must give back, or the answer is not understood.
	src, known := bbMongoSource(doc.Mongo.State, doc.Mongo.Version)
	if !known {
		return
	}
	src.LastOK, src.ReplicaSet, src.Wide = doc.Mongo.LastOK, doc.Mongo.ReplicaSet, doc.Mongo.Wide
	w := blackbox.DescribeMongo(src, b.now())
	if w.State != doc.Mongo.State {
		return
	}
	t.MongoState, t.MongoSay = w.State, w.Say
	t.MongoVersion = min(max(doc.Mongo.Version, 0), 999)
	t.MongoReplicaSet, t.MongoHasCredential, t.MongoWide = doc.Mongo.ReplicaSet, doc.Mongo.HasCredential, doc.Mongo.Wide
	if t.MongoHasCredential && doc.Mongo.AcceptedRemote && bbmongo.ValidPinnedAddress(doc.Mongo.AcceptedRemoteAddress) {
		t.MongoAcceptedRemote = b.mongoAcceptedRemote(doc.Mongo.AcceptedRemoteAddress, doc.Mongo.CredentialSavedAt)
	}
	t.MongoLastOK = w.LastOK
	// The user name this app saved is shown only while the recorder's saved-at time still equals the one in the record.
	if t.MongoHasCredential && doc.Mongo.CredentialSavedAt != "" {
		if rec := b.setup.read(); rec.MongoUser != "" && sameSecond(rec.MongoSavedAt, doc.Mongo.CredentialSavedAt) {
			t.MongoUser = rec.MongoUser
		}
	}
	if w.ShowScript && doc.Mongo.ShowScript && doc.AclScript == blackbox.MongoAclScript() {
		t.MongoShowScript = true
		t.MongoAclScript = capRunes(doc.AclScript, bbMongoScriptMax)
	}
}

// mongoAcceptedRemote builds the BL-1040 field. The date is the recorder's saved-at time for the sealed login, which is the same write
// that holds the pin; the administrators-only audit history is not read, because this app does not run elevated. The encryption mode is
// the one this app recorded when it saved the login, shown only while that record's saved-at time still equals the recorder's. A date
// or mode that cannot be shown is left out, never guessed.
func (b *blackboxHub) mongoAcceptedRemote(address, savedAt string) *statuscards.MongoAcceptedRemote {
	out := &statuscards.MongoAcceptedRemote{Address: address}
	if ts, err := time.Parse(time.RFC3339, savedAt); err == nil && !ts.IsZero() && !ts.After(b.now().Add(5*time.Minute)) {
		u := ts.UTC()
		out.AcceptedAt = &u
		if b.setup != nil {
			if rec := b.setup.read(); bbmongo.ValidTLSMode(rec.MongoTLSMode) && rec.MongoTLSMode != "" && sameSecond(rec.MongoSavedAt, savedAt) {
				out.TLSMode = rec.MongoTLSMode
			}
		}
	}
	return out
}

// mongoCredentialSavedAt asks the recorder (fresh, not the short reuse) when its Mongo login was sealed. Zero when the recorder cannot be
// asked, says it holds no login, is older and prints no time, or prints something that is not a time.
func (b *blackboxHub) mongoCredentialSavedAt(ctx context.Context) time.Time {
	if b.deps.MongoStatus == nil {
		return time.Time{}
	}
	ctx, cancel := context.WithTimeout(ctx, bbMongoStatusTimeout)
	defer cancel()
	raw, err := b.deps.MongoStatus(ctx)
	if err != nil || len(raw) == 0 || len(raw) > bbMongoStatusMaxIn {
		return time.Time{}
	}
	var doc bbMongoStatusDoc
	if json.Unmarshal(raw, &doc) != nil || !doc.OK || !doc.Mongo.HasCredential {
		return time.Time{}
	}
	ts, err := time.Parse(time.RFC3339, doc.Mongo.CredentialSavedAt)
	if err != nil {
		return time.Time{}
	}
	return ts.UTC()
}

func (t *bbThisPC) mongoUnknown() {
	t.MongoState, t.MongoSay = blackbox.MongoWordUnknown, bbMongoNotReported
	t.MongoShowScript, t.MongoAclScript, t.MongoVersion = false, "", 0
	t.MongoReplicaSet, t.MongoHasCredential, t.MongoWide, t.MongoLastOK = false, false, false, nil
	t.MongoUser = ""
	t.MongoAcceptedRemote = nil
}

// bbMongoCheck is "Check again" for Mongo: it asks the recorder afresh, without the short reuse, and answers the this-PC block.
func (h *handler) bbMongoCheck(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	if !h.tests.allow() { // a fresh look starts a helper program: keep it to the same few a minute as the other tests
		writeError(w, http.StatusTooManyRequests, "Too many checks in the last minute. Wait a minute, then try again.")
		return
	}
	entries, err := h.bb.deps.Store.List()
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	found, scanErr := h.bb.scan()
	pc := h.bb.thisPCBlock(entries, found, scanErr)
	// the answer replaces the block on screen, so it keeps its SQL and Redis words (reused, not asked again)
	h.bb.fillSQL(r.Context(), &pc)
	h.bb.fillRedis(r.Context(), &pc)
	h.bb.fillMongo(blackbox.FreshMongoStatus(r.Context()), &pc)
	writeJSON(w, http.StatusOK, pc, 16384+bbSQLScriptMax+bbRedisScriptMax+bbMongoScriptMax)
}
