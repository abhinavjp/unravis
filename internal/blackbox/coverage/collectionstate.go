package coverage

import (
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/state"
)

// collectionstate.go gives every data type that is not SQL the shared state word, the reason and the number of readings (BL-1177), as
// SQLState and SQLKindStates do for SQL. `unravis ops coverage` (and Salt through it) and MCP blackbox_get_coverage (and Code Mode and
// `unravis blackbox coverage` through it) call the same function; they differ only in the evidence they can hand it.

// DetailTypes are the data types a coverage answer lists for one recording: Order, then the collections with a type of their own.
func DetailTypes() []string {
	return append(append([]string(nil), Order...), TypeRedis, TypeMongo, TypeHostConfig, TypePaths, TypeExtraCounters)
}

// CollectionInput is what a door knows about one data type in the window it read. A field the door cannot know stays zero.
type CollectionInput struct {
	Type string
	// Recorded says the window holds a record of the type; Rows is how many readings, nil when the door cannot count them. Rows without a
	// record means the recorder read the type and found nothing to write.
	Recorded bool
	Rows     *int
	Newest   *time.Time
	// Status is the row's own word (RowVerdict).
	Status Status
	// LastSample is the newest reading of the recorder at any time, also outside the window.
	LastSample *time.Time
	// Failure is why the server behind the type could not be read, in the recorder's own word (down, denied, password-needed...), or
	// FailureUnknown when the door only knows that it could not. FailedAt is when that was last seen.
	Failure  string
	FailedAt time.Time
	// NotHere says the recorder reported that this type does not apply on this server (for example no IIS).
	NotHere bool
	// Config is the recorder's settings; nil when the door cannot see them, and then a type is never called disabled.
	Config         *blackbox.Config
	Truncated      bool
	WindowEnd, Now time.Time
}

// Failure words of this package, beside the recorder's own.
const (
	FailureUnknown        = "unknown"
	FailureServiceStopped = "service-stopped"
)

// CollectionStateOut is the shared answer for one data type. Setting is named only when the state is disabled, Missing only when it is
// insufficient_permissions; neither is ever a secret.
type CollectionStateOut struct {
	State       state.State
	StateReason string
	Say         string
	Setting     string
	Missing     string
	Rows        *int
}

// CollectionState judges one data type. What was read is evidence; for a live window a server that failed after the newest reading, or a
// recorder that stopped, is the answer instead (the rule SQLState has).
func CollectionState(in CollectionInput) CollectionStateOut {
	live := SQLStateInput{WindowEnd: in.WindowEnd, Now: in.Now}.windowIsLive()
	age := int64(-1)
	if in.Newest != nil && !in.Now.IsZero() {
		age = max(int64(in.Now.Sub(*in.Newest)/time.Second), 0)
	}
	out := func(ans state.Answer, say string, err error) CollectionStateOut {
		if err != nil { // the evidence did not hold: never observed
			ans, _ = state.StaleOrFailed(-1, "error")
			say = ""
		}
		if say == "" {
			say = ans.Say
		}
		o := CollectionStateOut{State: ans.State, StateReason: ans.Reason, Say: say, Missing: ans.Missing, Rows: in.Rows}
		if ans.State == state.StateDisabled {
			o.Setting = ans.Setting
		}
		return o
	}
	if in.Failure != "" && (!in.Recorded || live && in.Newest != nil && in.FailedAt.After(*in.Newest)) {
		return out(collectionFailure(in.Type, in.Failure))
	}
	if in.Recorded {
		if live && (in.Status == Stopped || in.Status == Behind) {
			ans, err := state.StaleOrFailed(age, "stale")
			return out(ans, "", err)
		}
		if in.Newest == nil { // counted, with no time of its own (event id counts): there is no newest to give state.Observed
			return CollectionStateOut{State: state.StateObserved, Say: state.SayFor(state.StateObserved), Rows: in.Rows}
		}
		n := 1
		if in.Rows != nil {
			n = max(*in.Rows, 1)
		}
		ans, err := state.Observed(*in.Newest, n)
		return out(ans, "", err)
	}
	if setting, say := switchedOff(in.Type, in.Config); setting != "" {
		ans, err := state.Disabled(setting)
		return out(ans, say, err)
	}
	if in.NotHere {
		ans, err := state.ServiceUnavailable("not_installed")
		return out(ans, "The recorder says this does not apply on this server, so there is nothing to record.", err)
	}
	if in.Truncated || in.Status == CannotTell {
		ans, err := state.StaleOrFailed(-1, "partial")
		return out(ans, "", err)
	}
	if live && in.LastSample != nil && !in.Now.IsZero() && in.Now.Sub(*in.LastSample) > liveWindowSlack {
		ans, err := state.StaleOrFailed(int64(in.Now.Sub(*in.LastSample)/time.Second), "stale")
		return out(ans, "The recorder has stopped writing, so nothing new is recorded. Run unravis-blackbox status on that server.", err)
	}
	if in.Rows != nil && *in.Rows > 0 && in.LastSample != nil {
		ans, err := state.NoIncident(*in.Rows, *in.LastSample)
		return out(ans, "", err)
	}
	ans, err := state.NoData("")
	say := ""
	switch {
	case in.LastSample == nil && in.Status == NotRecorded && in.Type == TypeHost:
		say = "No reading of the recorder exists in this window."
	case in.Type == TypeEvents:
		say = "No Windows event is recorded in this window. That can mean nothing happened; it is not proof."
	}
	return out(ans, say, err)
}

// collectionFailure is the state of a server that could not be read. The word goes through state.FromDoctorCheck, so coverage and the
// doctor give one answer for one cause.
func collectionFailure(typ, word string) (state.Answer, string, error) {
	name := map[string]string{TypeRedis: "Redis", TypeMongo: "MongoDB"}[typ]
	if word == FailureServiceStopped {
		ans, err := state.ServiceUnavailable("stopped")
		return ans, "The Windows service that serves the web sites (W3SVC) is stopped, so there is nothing to record.", err
	}
	st, reason, ok := state.FromDoctorCheck(typ, "", word)
	look := " Run unravis-blackbox " + typ + "-status on that server."
	switch {
	case ok && st == state.StateInsufficientPermissions:
		missing := typ + " sign-in"
		say := name + " is there, but the recorder has no working sign-in for it."
		if word == blackbox.RedisDenied { // the same word for MongoDB
			missing = typ + " read-only user"
			say = name + " is there, but the user the recorder signs in with may not read its figures."
		}
		ans, err := state.InsufficientPermissions(missing)
		return ans, say + look, err
	case ok && st == state.StateServiceUnavailable && reason == "not_installed":
		ans, err := state.ServiceUnavailable(reason)
		return ans, "There is no " + name + " on this server, so there is nothing to record.", err
	case ok && st == state.StateServiceUnavailable:
		ans, err := state.ServiceUnavailable(reason)
		return ans, name + " is not answering the recorder." + look, err
	}
	ans, err := state.ServiceUnavailable("unknown")
	return ans, "The recorder tried and could not read " + name + ": it is not answering, or its sign-in or permission is refused." + look, err
}

// FailureSay is the sentence for why the server behind a type could not be read, with the next step.
func FailureSay(typ, word string) string {
	_, say, _ := collectionFailure(typ, word)
	return say
}

// CollectionFailureKnown says word is one a server failure is told by, and not a healthy or unknown state word.
func CollectionFailureKnown(typ, word string) bool {
	_, _, ok := state.FromDoctorCheck(typ, "", word)
	return ok && word != "not-configured"
}

// switchedOff names the setting that keeps a data type from being recorded, or "". Only the group that writes the type's record counts
// (recordGroup): Redis figures switched off is the reason there are none, whatever its log reader does. SQL has its own profile
// (SQLKindStates).
func switchedOff(typ string, cfg *blackbox.Config) (setting, say string) {
	group, ok := recordGroup(typ)
	if cfg == nil || !ok {
		return "", ""
	}
	col, ok := blackbox.CollectorOfGroup(group)
	if !ok || col.Always || cfg.CollectorOn(col.ID) && (typ != TypeExtraCounters || cfg.Counters != nil && len(cfg.Counters.Extra) > 0) {
		return "", ""
	}
	_, say, fix, _, ok := blackbox.CollectionGuidance(group, blackbox.CollectionOff)
	if !ok {
		return col.ID, ""
	}
	say += " Setting: " + col.ID + "."
	if len(fix) > 0 && !strings.Contains(fix[0], `\`) { // a counter path is an example, not a next step to paste
		say += " " + fix[0]
	}
	return col.ID, say
}

// NotHere says the recorder's own absent list covers every group of a data type, so the type does not apply on this server.
func NotHere(typ string, absent []string) bool {
	if typ == TypeHost || len(absent) == 0 {
		return false
	}
	has := map[string]bool{}
	for _, a := range absent {
		has[a] = true
	}
	n := 0
	for _, col := range blackbox.Catalogue() {
		if col.Group != "" && TypeOfGroup(col.Group) == typ {
			if !has[col.Group] {
				return false
			}
			n++
		}
	}
	return n > 0
}

// SampleFailure is the newest word a sample gives for why the server behind a type could not be read ("" when it was read, or the type has
// no such word). Redis and MongoDB write it in their own block.
func SampleFailure(typ string, s *blackbox.Sample) string {
	switch {
	case typ == TypeRedis && s.Redis != nil && s.Redis.State != blackbox.RedisOK:
		return s.Redis.State
	case typ == TypeMongo && s.Mongo != nil && s.Mongo.State != blackbox.MongoOK:
		return s.Mongo.State
	case typ == TypeMongo && s.Mongo == nil && s.MongoOps != nil && s.MongoOps.State != blackbox.MongoOK:
		return s.MongoOps.State
	}
	return ""
}

// WebServiceState reads the web service (W3SVC) in one sample, for the data types it feeds: known is false when the sample has no reading of it.
func WebServiceState(s *blackbox.Sample) (stopped, known bool) {
	if s.Services == nil {
		return false, false
	}
	for _, r := range s.Services.Items {
		if strings.EqualFold(r.Name, webServiceName) {
			return r.State == blackbox.ServiceStopped, true
		}
	}
	return false, false
}

const webServiceName = "W3SVC"

// IsWebServiceStateLine says a chart line key is the state line of the web service.
func IsWebServiceStateLine(key string) bool {
	return strings.EqualFold(key, "services."+webServiceName+".state")
}

// ServiceStateStopped says a service state number, as a chart line carries it, means stopped.
func ServiceStateStopped(v float64) bool { return v == float64(blackbox.ServiceStopped) }

// FedByWebService says the data type is written only while the web service runs.
func FedByWebService(typ string) bool { return typ == TypeIISLog || typ == TypeQueue }
