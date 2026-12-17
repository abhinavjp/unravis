package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// The recorder's own Redis state, as `unravis-blackbox redis-status --json` prints it. Nothing the program says is shown as it came:
// the state is checked against a fixed list, the sentence comes from this program's own table (blackbox.DescribeRedis), the version is
// clamped and the script is shown only when it is exactly the one this build would print.
type bbRedisStatusDoc struct {
	OK    bool `json:"ok"`
	Redis struct {
		State         string     `json:"state"`
		ShowScript    bool       `json:"showScript"`
		Version       int        `json:"version"`
		AclPossible   bool       `json:"aclPossible"`
		HasCredential bool       `json:"hasCredential"`
		LastOK        *time.Time `json:"lastOK"`
		RemoteAddress string     `json:"remoteAddress"`
		Encryption    string     `json:"encryption"`
	} `json:"redis"`
	AclScript string `json:"aclScript"`
}

const (
	bbRedisStatusTimeout = 5 * time.Second
	bbRedisStatusMaxIn   = 8 << 10
	bbRedisScriptMax     = 2 << 10
	bbRedisNotReported   = "The recorder has not reported on Redis yet."
)

// bbRedisSource rebuilds, for each state word the program may print, the public status that DescribeRedis turns back into that word,
// so the sentence has one source. A word that is not here is not accepted.
func bbRedisSource(state string, version int) (blackbox.RedisStatus, bool) {
	switch state {
	case blackbox.RedisOK:
		return blackbox.RedisStatus{State: state, HasCredential: true}, true
	case blackbox.RedisWordNoPasswordNeeded:
		return blackbox.RedisStatus{State: blackbox.RedisOK}, true
	case blackbox.RedisWordTooOldForUser:
		return blackbox.RedisStatus{State: blackbox.RedisPasswordNeeded, VersionMajor: 5}, true
	case blackbox.RedisPasswordNeeded, blackbox.RedisPasswordRefused, blackbox.RedisDenied:
		// Version 6 or later, so the word stays what the program said; "too-old-for-user" is its own word above.
		return blackbox.RedisStatus{State: state, VersionMajor: max(version, 6)}, true
	case blackbox.RedisDown, blackbox.RedisNotTrusted, blackbox.RedisWordNotInstalled, blackbox.RedisWordUnknown:
		return blackbox.RedisStatus{State: state}, true
	}
	return blackbox.RedisStatus{}, false
}

// fillRedis adds the recorder's Redis state to the this-PC block. It only reads. A recorder that cannot be asked, prints something that is
// not the expected shape, or names a state this build does not know leaves the fields at zero and the state at "unknown".
func (b *blackboxHub) fillRedis(ctx context.Context, t *bbThisPC) {
	if b.deps.RedisStatus == nil || !t.Available || !t.Installed {
		return
	}
	t.redisUnknown()
	ctx, cancel := context.WithTimeout(ctx, bbRedisStatusTimeout)
	defer cancel()
	raw, err := b.deps.RedisStatus(ctx)
	if err != nil || len(raw) == 0 || len(raw) > bbRedisStatusMaxIn {
		return
	}
	var doc bbRedisStatusDoc
	if json.Unmarshal(raw, &doc) != nil || !doc.OK {
		return
	}
	// The word as the program printed it is what DescribeRedis must give back, or the answer is not understood.
	src, known := bbRedisSource(doc.Redis.State, doc.Redis.Version)
	if !known {
		return
	}
	src.LastOK = doc.Redis.LastOK
	// Kept so the sentence names the other server and carries its warning.
	src.RemoteAddress, src.Encryption = blackbox.PublishedRedisRemote(doc.Redis.RemoteAddress, doc.Redis.Encryption)
	w := blackbox.DescribeRedis(src, b.now())
	if w.State != doc.Redis.State {
		return
	}
	t.RedisState, t.RedisSay = w.State, w.Say
	t.RedisVersion = min(max(doc.Redis.Version, 0), 999)
	t.RedisAclPossible, t.RedisHasCredential = doc.Redis.AclPossible, doc.Redis.HasCredential
	t.RedisLastOK = w.LastOK
	t.RedisRemoteAddress = src.RemoteAddress
	if w.ShowScript && doc.Redis.ShowScript && doc.AclScript == blackbox.RedisAclScript() {
		t.RedisShowScript = true
		t.RedisAclScript = capRunes(doc.AclScript, bbRedisScriptMax)
	}
}

func (t *bbThisPC) redisUnknown() {
	t.RedisState, t.RedisSay = blackbox.RedisWordUnknown, bbRedisNotReported
	t.RedisShowScript, t.RedisAclScript, t.RedisVersion = false, "", 0
	t.RedisAclPossible, t.RedisHasCredential, t.RedisLastOK = false, false, nil
	t.RedisRemoteAddress = ""
}

// bbRedisCheck is "Check again" for Redis: it asks the recorder afresh, without the short reuse, and answers the this-PC block.
func (h *handler) bbRedisCheck(w http.ResponseWriter, r *http.Request) {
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
	h.bb.fillSQL(r.Context(), &pc) // the answer replaces the block on screen, so it keeps its SQL words (reused, not asked again)
	h.bb.fillRedis(blackbox.FreshRedisStatus(r.Context()), &pc)
	h.bb.fillMongo(r.Context(), &pc)
	writeJSON(w, http.StatusOK, pc, 16384+bbSQLScriptMax+bbRedisScriptMax+bbMongoScriptMax)
}
