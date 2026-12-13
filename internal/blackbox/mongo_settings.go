package blackbox

import (
	"path/filepath"

	"api-audit-explorer/internal/bbmongo"
)

// M4: settings, sample blocks and data folder of the MongoDB collector (docs/blackbox/MONGO-COLLECTOR.md). Types only:
// the collector itself comes later. A Mongo user name or password is never kept in blackbox.json or in the sample; both
// live only in the sealed file in the Blackbox's locked mongo folder.

// MongoDataSubdir holds the sealed credentials, inside the Blackbox folder.
const MongoDataSubdir = "mongo"

// MongoDataDir is the locked folder for the Mongo credentials of the Blackbox at folder.
func MongoDataDir(folder string) string { return filepath.Join(folder, MongoDataSubdir) }

// DefaultMongoPort is the port mongod listens on unless told otherwise.
const DefaultMongoPort = 27017

// Mongo profiles: what the collector reads beyond the server figures (serverStatus, always).
const (
	MongoProfileStandard   = "standard"   // server figures only
	MongoProfileEverything = "everything" // also running operations and the profiler's slow count
)

// MongoSettings is the "mongo" block of blackbox.json. Settings only: no user name or password is kept in this file.
type MongoSettings struct {
	// Profile is "standard" (default) or "everything".
	Profile string `json:"profile,omitempty"`
	// Port is the MongoDB port on this PC. 0 means 27017.
	Port int `json:"port,omitempty"`
	// Ops and Slow switch one optional row on or off against the profile.
	Ops  *bool `json:"ops,omitempty"`
	Slow *bool `json:"slow,omitempty"`
}

func (s MongoSettings) validate() error {
	switch s.Profile {
	case "", MongoProfileStandard, MongoProfileEverything:
	default:
		return invalidf(`"mongo.profile" must be "standard" or "everything"`)
	}
	if s.Port != 0 && (s.Port < 1 || s.Port > 65535) {
		return invalidf(`"mongo.port" must be 1 to 65535`)
	}
	return nil
}

// MongoPort is the port the collector connects to on this PC.
func (c Config) MongoPort() int {
	if c.Mongo == nil || c.Mongo.Port == 0 {
		return DefaultMongoPort
	}
	return c.Mongo.Port
}

func (c Config) mongoRow(pick func(*MongoSettings) *bool) bool {
	if c.Mongo == nil {
		return false
	}
	if v := pick(c.Mongo); v != nil {
		return *v
	}
	return c.Mongo.Profile == MongoProfileEverything
}

// MongoOps and MongoSlow say which optional rows are on under this configuration (both off by default).
func (c Config) MongoOps() bool {
	return c.mongoRow(func(m *MongoSettings) *bool { return m.Ops })
}
func (c Config) MongoSlow() bool {
	return c.mongoRow(func(m *MongoSettings) *bool { return m.Slow })
}

// Sample states of the Mongo blocks.
const (
	MongoOK              = "ok"
	MongoPasswordNeeded  = "password-needed"
	MongoPasswordRefused = "password-refused"
	MongoDown            = "down"        // not answering on this PC (stopped, restarting)
	MongoNotTrusted      = "not-trusted" // a program that is not an installed service holds the port: nothing sent
	MongoDenied          = "denied"      // the Mongo user may not run the command
)

// MongoGroup is the sample block of the core Mongo collector (mongo.status, mongo.cache and mongo.repl). Numbers and
// fixed names only. Numbers and Words are the M4 shape and stay for older samples; the collector fills the typed blocks.
type MongoGroup struct {
	Note    string             `json:"note,omitempty"`
	State   string             `json:"state"`
	Numbers map[string]float64 `json:"numbers,omitempty"`
	Words   map[string]string  `json:"words,omitempty"`
	Status  *bbmongo.Status    `json:"status,omitempty"`
	Cache   *bbmongo.Cache     `json:"cache,omitempty"`
	Repl    *bbmongo.Repl      `json:"repl,omitempty"`
	// ServerStatusMs is how long serverStatus took: a value, never a failure.
	ServerStatusMs int64 `json:"serverStatusMs,omitempty"`
	// Skipped says why a round has no figures although the state is ok (the socket-liveness limit).
	Skipped string `json:"skipped,omitempty"`
	// Denied names the commands this account may not run, so a missing block is explained.
	Denied []string `json:"denied,omitempty"`
}

// MongoOpsGroup is the sample block of the optional operations and slow-count reads: counts and milliseconds only,
// never an operation body, a namespace's content or a client address.
type MongoOpsGroup struct {
	State string `json:"state"`
	// Ops is the number of operations running now; LongestMs the longest of them (capped list, never their text).
	Ops       int   `json:"ops,omitempty"`
	LongestMs int64 `json:"longestMs,omitempty"`
	// ProfileLevel is the server's profiler level; SlowCount and SlowMaxMs come from system.profile (only when on).
	ProfileLevel int   `json:"profileLevel,omitempty"`
	SlowCount    int64 `json:"slowCount,omitempty"`
	SlowMaxMs    int64 `json:"slowMaxMs,omitempty"`
	// List is the longest-running operations, at most 20, fixed words and numbers only. Skipped says why a row is
	// missing although the state is ok; Denied names a command this account may not run.
	List    []bbmongo.Op `json:"list,omitempty"`
	Skipped string       `json:"skipped,omitempty"`
	Denied  []string     `json:"denied,omitempty"`
}
