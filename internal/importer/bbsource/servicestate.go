package bbsource

import (
	"time"

	"api-audit-explorer/internal/clock"
	"api-audit-explorer/internal/evidence"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/wincsv"
)

// KindServiceState is the event written when the recorder's state word for Redis or Mongo changes between two samples of one
// server (and for a first sample that is not "ok"). Its only attributes are "service" and "state", the state a closed
// allow-list of the recorder's own words; any other word is written as "unknown". No sample text is ever copied.
const KindServiceState = "service-state"

const (
	serviceRedis = "redis"
	serviceMongo = "mongo"

	stateUnknown = "unknown"
	stateOK      = "ok"

	idxServiceState = 1 << 23 // above every other base on a line; one slot per service
)

// The recorder's state words (internal/blackbox/redis.go, mongo.go and mongo_settings.go; a test holds these lists to them).
var (
	redisStateWords = fixedWords("ok", "password-needed", "password-refused", "down", "not-trusted", "denied")
	mongoStateWords = fixedWords("ok", "password-needed", "password-refused", "credential-needed", "auth-refused", "wide", "down", "not-trusted", "denied")
)

// serviceStateTracker remembers the last state word of one service in one file.
type serviceStateTracker struct {
	last string
	have bool
}

// change returns the state to report when word differs from the last one seen, or when it is the first and not "ok".
func (s *serviceStateTracker) change(word string, allowed map[string]bool) (string, bool) {
	if word == "" {
		return "", false // an older recording has no state word: nothing changed
	}
	state := word
	if !allowed[word] {
		state = stateUnknown
	}
	first := !s.have
	changed := first && state != stateOK || !first && state != s.last
	s.last, s.have = state, true
	return state, changed
}

// serviceStateEvents makes the service-state event of one sample, if its state changed.
func serviceStateEvents(tr *serviceStateTracker, service, word string, allowed map[string]bool, t time.Time, no int64, opts importer.Options, host string) []evidence.Event {
	state, changed := tr.change(word, allowed)
	if !changed {
		return nil
	}
	idx := idxServiceState
	if service == serviceMongo {
		idx++
	}
	e := wincsv.NewEvent(opts, Name, no, idx)
	e.Kind, e.Host, e.TZRule, e.Start, e.End, e.Severity = KindServiceState, host, clock.RuleUTCField, t, t, "info"
	e.Attrs = map[string]string{"service": service, "state": state}
	return []evidence.Event{e}
}
