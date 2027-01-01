package blackbox

import (
	"bufio"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/bbsql"
)

// B5: small, checked settings changes with a history, an undo, an automatic roll-back and a hash-chained audit file.
//
// The only changes that exist are the verbs in ChangeOp. A change is applied through the same path as `apply`
// (Manager.ApplyConfig: checked, saved through the locked-file path, restarted, undone when the restart fails), and is
// then watched: the recorder must be running and answer on its status port, three polls in a row, within a minute, or
// the previous settings are put back by themselves. Everything is written in the program folder, which only
// administrators can change. There is no listener and no way to run anything: a verb names a collector id or a counter
// path that the normal settings checks accept.
//
// Limits, stated plainly: the watch runs in the process that made the change. If that process dies in the middle of
// the minute, a pending marker is left; the next config command finishes the roll-back (recoverPending). The audit
// chain proves that lines were not changed or removed in the middle; it cannot prove that the newest lines were not cut
// off, because anyone who can write to the program folder can also write the file (administrators only).

// Change verbs.
const (
	OpCollector      = "collector"        // switch a collector on or off, or change how often it runs
	OpCounterAdd     = "counter-add"      // add a PDH path to counters.extra
	OpCounterRemove  = "counter-remove"   // take one out
	OpRollback       = "rollback"         // put the previous settings back (written by RollbackConfig)
	OpProbePort      = "probe-port"       // BL-811: the TCP port of the local SQL Server (0 clears it)
	OpProbeInstance  = "probe-instance"   // BL-811: the name of a local named instance (empty clears it)
	OpProbeCert      = "probe-cert"       // BL-811: pin the certificate sql-fetch-cert saved, or take the pin away
	OpSQLProfile     = "sql-profile"      // BL-808: choose the SQL checks to run
	OpSQLQueryText   = "sql-query-text"   // BL-808: switch query text on or off
	OpSQLQueryStore  = "sql-query-store"  // BL-1172: switch the Query Store reader on or off
	OpSQLObjectNames = "sql-object-names" // BL-1175: switch the object names of the heaviest statements on or off
	OpKeepDays       = "keep-days"        // D8: how many days of history housekeeping keeps (keepDays)
	OpKeepMaxGB      = "keep-maxgb"       // D8: the size cap of the history in GB (maxGB)
	OpAutoSnapshot   = "auto-snapshot"    // BL-697: switch one trigger of the automatic snapshots on or off
	OpProcessScope   = "process-scope"    // BL-1018: record the busiest processes (top10, default) or every process (all)
	OpShowNames      = "show-names"       // switch readable dependency names on or off (privacy.showNames)

	OpSQLExtraAdd    = "sql-extra-add"    // add one check id to sql.extras
	OpSQLExtraRemove = "sql-extra-remove" // take one out

	OpServicesAdd    = "services-add"    // BL-1008: add one exact service name to services.watch
	OpServicesRemove = "services-remove" // take one out
)

// ServiceNameSentence is the plain answer to a service name that is not an exact short name (BL-1008 REQ-003, D-2).
const ServiceNameSentence = "A service name is its short name as sc query shows it: 1 to 64 letters, digits or _ . $ - #, with no space, slash, quote or wildcard."

// Plain answers of the services.watch verbs (BL-1008 REQ-018, REQ-024).
const (
	serviceNotAdded     = "That name is not in your added list."
	serviceAlreadyAdded = "That name is already in your added list."
)

// Reasons added by B5.
const (
	// ReasonUnhealthy: the new settings were saved but the recorder was not healthy within the minute, so the previous
	// settings were put back.
	ReasonUnhealthy Reason = "unhealthy-rolled-back"
	// ReasonNothingToRollBack: there is no earlier settings snapshot.
	ReasonNothingToRollBack Reason = "nothing-to-roll-back"
	// ReasonChangeRefused: the change is not allowed (unknown collector, bad path, always-on collector ...).
	ReasonChangeRefused Reason = "change-refused"
	// ReasonAuditBroken: the audit chain does not verify, so nothing is changed until an administrator looks at it.
	ReasonAuditBroken Reason = "audit-broken"
)

const (
	changeDirName   = "config-changes"
	auditFileName   = "audit.jsonl"
	pendingFileName = "pending.json"
	historyKeep     = 20
	healthWindow    = 60 * time.Second
	healthStep      = 5 * time.Second
	healthStable    = 3 // polls in a row
	auditMaxLine    = 4096
	// auditMaxLines is the most lines one audit file may hold and still be read and verified. It is the hard stop
	// of the old design and is kept only as the read limit of a file written by an older version.
	auditMaxLines = 100000
	// auditTooLongProblem is the problem a file over auditMaxLines reports.
	auditTooLongProblem = "the audit file is too long"
)

// auditRollLines is how many lines the current audit file may hold. When it holds this many, the next change moves
// it to an archive file and starts a new one that carries on the chain (SWP-1126-4). Every change re-reads the
// current file, so this also bounds that cost to about 3 MB, under the 8 MiB the remote history read allows. It is a
// variable so tests can lower it.
var auditRollLines = 5000

// ConfigChangeDir, ConfigAuditFile and ConfigPendingFile name the history folder and its files.
const (
	ConfigChangeDir   = changeDirName
	ConfigAuditFile   = auditFileName
	ConfigPendingFile = pendingFileName
)

// ConfigAuditMaxBytes bounds a remote read by the verifier's line count and line size limits.
const ConfigAuditMaxBytes = auditMaxLines * auditMaxLine

// changeNow is the clock of the audit file. A variable so tests are exact.
var changeNow = time.Now

// ChangeOp is one settings change. Zero fields mean "leave as is".
type ChangeOp struct {
	Verb        string
	ID          string // collector id
	On          *bool
	EverySec    *int // 0 = every sample
	Path        string
	Extra       string // OpSQLExtraAdd, OpSQLExtraRemove: a check id
	Port        int    // OpProbePort
	Instance    string // OpProbeInstance
	Cert        string // OpProbeCert: ProbeCertFetched or ProbeCertOff
	Profile     string // OpSQLProfile
	QueryText   string // OpSQLQueryText: on or off
	QueryStore  string // OpSQLQueryStore: on or off
	ObjectNames string // OpSQLObjectNames: on or off

	Trigger string // OpAutoSnapshot: one of AutoTriggers, with On
	Minutes int    // OpAutoSnapshot, sql-blocking: how long; 0 leaves it as it is

	KeepDays int     // OpKeepDays: 1-365 (0 is refused, never "leave as is")
	MaxGB    float64 // OpKeepMaxGB: 0.1-10000
	Scope    string  // OpProcessScope: top5, top10, top20, top50, top100, all (or legacy "top")
	Name     string  // OpServicesAdd, OpServicesRemove: an exact short service name
}

// FormatGB writes a size cap the way the person typed it: 3 or 3.5, never 3.000000 or an exponent.
func FormatGB(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// The two words of the cert change. There is no way to name any other file: the pin is always the file sql-fetch-cert wrote.
const (
	ProbeCertFetched = "fetched"
	ProbeCertOff     = "off"
)

// FetchedCertName is the one file name sql-fetch-cert writes inside the SQL data folder and the cert change pins.
const FetchedCertName = "server.der"

// FetchedCertPath is where the fetched server certificate lives for a recordings folder.
func FetchedCertPath(folder string) string { return filepath.Join(SQLDataDir(folder), FetchedCertName) }

// Describe is the fixed one-line text of the change, safe for the audit file (ids and checked paths only).
func (op ChangeOp) Describe() string {
	switch op.Verb {
	case OpCollector:
		var parts []string
		if op.On != nil {
			if *op.On {
				parts = append(parts, "on")
			} else {
				parts = append(parts, "off")
			}
		}
		if op.EverySec != nil {
			parts = append(parts, "every "+strconv.Itoa(*op.EverySec)+" s")
		}
		return "collector " + op.ID + " " + strings.Join(parts, ", ")
	case OpCounterAdd:
		return "counters.extra add " + op.Path
	case OpCounterRemove:
		return "counters.extra remove " + op.Path
	case OpRollback:
		return "rollback"
	case OpProbePort:
		if op.Port == 0 {
			return "probe.port clear"
		}
		return "probe.port " + strconv.Itoa(op.Port)
	case OpProbeInstance:
		if op.Instance == "" {
			return "probe.instance clear"
		}
		return "probe.instance " + op.Instance
	case OpProbeCert:
		if op.Cert == ProbeCertFetched {
			return "probe.serverCertificate fetched"
		}
		return "probe.serverCertificate off"
	case OpSQLProfile:
		return "sql.profile " + op.Profile
	case OpSQLQueryText:
		return "sql.queryText " + op.QueryText
	case OpSQLQueryStore:
		return "sql.queryStore " + op.QueryStore
	case OpSQLObjectNames:
		return "sql.objectNames " + op.ObjectNames
	case OpAutoSnapshot:
		word := "off"
		if op.On != nil && *op.On {
			word = "on"
			if op.Minutes > 0 {
				word += " after " + strconv.Itoa(op.Minutes) + " minutes"
			}
		}
		return "autoSnapshot " + op.Trigger + " " + word
	case OpShowNames:
		if op.On != nil && *op.On {
			return "privacy.showNames on"
		}
		return "privacy.showNames off"
	case OpKeepDays:
		return "keep.days " + strconv.Itoa(op.KeepDays)
	case OpKeepMaxGB:
		return "keep.maxGB " + FormatGB(op.MaxGB)
	case OpProcessScope:
		return "record.processScope " + op.Scope
	case OpSQLExtraAdd:
		return "sql.extras add " + op.Extra
	case OpSQLExtraRemove:
		return "sql.extras remove " + op.Extra
	case OpServicesAdd, OpServicesRemove:
		word := "add"
		if op.Verb == OpServicesRemove {
			word = "remove"
		}
		if !safeServiceName(op.Name) {
			return "services.watch " + word + " (a name that is not allowed)" // only checked names reach the audit file
		}
		return "services.watch " + word + " " + op.Name
	}
	return "unknown"
}

func refused(msg string) error { return &ApplyError{Reason: ReasonChangeRefused, Message: msg} }

// Apply returns cfg with the change made. cfg itself is not touched. The result is checked by Validate, so every rule
// of the settings file (known ids, always-on collectors, allowed intervals, counter path form) holds.
func (op ChangeOp) Apply(cfg Config) (Config, error) {
	data, err := cfg.Marshal()
	if err != nil {
		return cfg, refused("The settings could not be read.")
	}
	out, err := ParseConfig(data) // a deep copy
	if err != nil {
		return cfg, refused("The settings could not be read.")
	}
	switch op.Verb {
	case OpCollector:
		info, ok := LookupCollector(op.ID)
		if !ok {
			return cfg, refused("That collector id is not known. See `unravis-blackbox config show`.")
		}
		if op.On == nil && op.EverySec == nil {
			return cfg, refused("Say on or off, or how often (--every).")
		}
		set := out.Collectors[op.ID]
		if op.On != nil {
			v := *op.On
			set.On = &v
		}
		if op.EverySec != nil {
			set.EverySec = *op.EverySec
		}
		if set.On != nil && *set.On != info.DefaultOff && set.EverySec == 0 {
			set.On = nil // what the collector does when settings say nothing
		}
		if out.Collectors == nil {
			out.Collectors = map[string]CollectorSetting{}
		}
		if set.On == nil && set.EverySec == 0 {
			delete(out.Collectors, op.ID)
		} else {
			out.Collectors[op.ID] = set
		}
	case OpCounterAdd, OpCounterRemove:
		if out.Counters == nil {
			out.Counters = &CounterSettings{}
		}
		var next []string
		found := false
		for _, p := range out.Counters.Extra {
			if strings.EqualFold(p, op.Path) {
				found = true
				if op.Verb == OpCounterRemove {
					continue
				}
			}
			next = append(next, p)
		}
		switch {
		case op.Verb == OpCounterAdd && found:
			return cfg, refused("That counter is already in the list.")
		case op.Verb == OpCounterRemove && !found:
			return cfg, refused("That counter is not in the list.")
		case op.Verb == OpCounterAdd:
			next = append(next, op.Path)
		}
		out.Counters.Extra = next
		if len(next) == 0 {
			out.Counters = nil
		}
	case OpProbePort:
		// Setting a port drops an instance name (the two cannot be set together); 0 takes the port away.
		out.Probe.Port = op.Port
		if op.Port != 0 {
			out.Probe.Instance = ""
		}
	case OpProbeInstance:
		out.Probe.Instance = op.Instance
		if op.Instance != "" {
			out.Probe.Port = 0
		}
	case OpProbeCert:
		switch op.Cert {
		case ProbeCertFetched:
			p := FetchedCertPath(out.Folder)
			if err := checkFetchedCert(p); err != nil {
				return cfg, refused(err.Error())
			}
			out.Probe.ServerCertificate = p
		case ProbeCertOff:
			out.Probe.ServerCertificate = ""
		default:
			return cfg, refused("Say fetched or off.")
		}
	case OpSQLProfile:
		profile := op.Profile
		switch profile {
		case SQLProfileStandard:
			profile = ""
		case SQLProfileEverything, SQLProfileDeep:
		default:
			return cfg, refused("Say standard, everything or deep.")
		}
		queryText, _ := out.SQLQueryText()
		out.setSQLChangeFields(profile, profile == SQLProfileDeep && queryText)
		if profile != SQLProfileDeep {
			out.setSQLObjectNames(false) // leaving Deep switches them off, so coming back never turns them on unasked
		}
	case OpSQLQueryText:
		switch op.QueryText {
		case "on":
			if out.SQLProfileName() != SQLProfileDeep && !slices.Contains(out.SQLEffectiveExtras(), "qhash") {
				return cfg, refused("Query text needs the Heaviest queries check. Turn that check on first.")
			}
			profile := ""
			if out.SQL != nil {
				profile = out.SQL.Profile // the person's base stays as it is
			}
			out.setSQLChangeFields(profile, true)
		case "off":
			if out.SQL != nil {
				out.setSQLChangeFields(out.SQL.Profile, false)
			}
		default:
			return cfg, refused("Say on or off.")
		}
	case OpSQLQueryStore:
		if op.QueryStore != "on" && op.QueryStore != "off" {
			return cfg, refused("Say on or off.")
		}
		out.setSQLQueryStore(op.QueryStore == "on")
	case OpSQLObjectNames:
		if op.ObjectNames != "on" && op.ObjectNames != "off" {
			return cfg, refused("Say on or off.")
		}
		out.setSQLObjectNames(op.ObjectNames == "on")
		if op.ObjectNames == "on" && !out.SQLObjectNames() {
			return cfg, refused("Object names need the deep profile with the Heaviest queries check. Turn that on first.")
		}
	case OpSQLExtraAdd, OpSQLExtraRemove:
		if !sqlExtraRe.MatchString(op.Extra) {
			return cfg, refused("A check id is letters and numbers, starting with a lowercase letter, at most 32 characters.")
		}
		if op.Verb == OpSQLExtraAdd && !slices.Contains(bbsql.ExtraKinds(), op.Extra) {
			return cfg, refused("That is not a check the SQL recorder has. Choose one of: " + strings.Join(bbsql.ExtraKinds(), ", ") + ".")
		}
		var extras []string
		if out.SQL != nil {
			extras = slices.DeleteFunc(slices.Clone(out.SQL.Extras), func(x string) bool { return x == op.Extra })
		}
		if op.Verb == OpSQLExtraAdd {
			extras = append(extras, op.Extra)
			slices.Sort(extras)
		}
		out.setSQLExtras(extras)
	case OpAutoSnapshot:
		var set AutoSnapshotSettings
		if out.AutoSnapshot != nil {
			set = *out.AutoSnapshot
		}
		flag := set.flag(op.Trigger)
		if flag == nil || op.On == nil {
			return cfg, refused("Say which trigger (" + strings.Join(AutoTriggers(), ", ") + ") and on or off.")
		}
		*flag = *op.On
		if op.Trigger == AutoSQLBlocking && (op.Minutes != 0 || !*op.On) {
			set.SQLBlockingMinutes = op.Minutes // off forgets the minutes
		}
		out.AutoSnapshot = &set
		if set == (AutoSnapshotSettings{}) {
			out.AutoSnapshot = nil
		}
	case OpShowNames:
		if op.On == nil {
			return cfg, refused("Say on or off.")
		}
		out.Privacy = nil
		if *op.On {
			out.Privacy = &PrivacySettings{ShowNames: true}
		}
	case OpKeepDays:
		out.KeepDays = op.KeepDays // 0 or out of range: Validate refuses it
	case OpKeepMaxGB:
		if math.IsNaN(op.MaxGB) || math.IsInf(op.MaxGB, 0) {
			return cfg, refused(fmt.Sprintf("The settings would not be valid: \"maxGB\" must be %.1f to %d", minMaxGB, maxMaxGB))
		}
		out.MaxGB = op.MaxGB
	case OpProcessScope:
		lvl, err := ParseProcessScope(op.Scope)
		if err != nil {
			return cfg, refused("Say top5, top10, top20, top50, top100 or all.")
		}
		if lvl.Value == "all" {
			if !out.Record.Processes {
				return cfg, refused("Every process needs the process list. Turn the process list on first.")
			}
			out.Record.ProcessScope = "all"
		} else {
			// top5, top10, top20, top50, top100: write the value (top10 clears the key)
			if lvl.Value == "top10" {
				out.Record.ProcessScope = "" // the key stays absent
			} else {
				out.Record.ProcessScope = lvl.Value
			}
		}
	case OpServicesAdd, OpServicesRemove:
		if err := out.changeServiceWatch(op); err != nil {
			return cfg, err
		}
	default:
		return cfg, refused("That change is not one the Blackbox makes.")
	}
	if err := out.Validate(); err != nil {
		return cfg, refused("The settings would not be valid: " + oneLine(err.Error()))
	}
	return out, nil
}

// changeServiceWatch adds or removes one owner-added service name (BL-1008 REQ-018, REQ-024). The list stays sorted
// with no name twice ignoring case and at most maxServiceWatch names; an empty list drops the block. A default name may
// be added: the round still has one row for it. Validate checks the result again.
func (c *Config) changeServiceWatch(op ChangeOp) error {
	if !safeServiceName(op.Name) {
		return refused(ServiceNameSentence)
	}
	var watch []string
	if c.Services != nil {
		watch = slices.Clone(c.Services.Watch)
	}
	i := slices.IndexFunc(watch, func(n string) bool { return strings.EqualFold(n, op.Name) })
	switch {
	case op.Verb == OpServicesRemove && i < 0:
		return refused(serviceNotAdded)
	case op.Verb == OpServicesRemove:
		watch = slices.Delete(watch, i, i+1)
	case i >= 0:
		return refused(serviceAlreadyAdded)
	case len(watch) >= maxServiceWatch:
		return refused(fmt.Sprintf("You can add at most %d services. Remove one first with `config set services.watch remove <name>`.", maxServiceWatch))
	default:
		watch = append(watch, op.Name)
		slices.SortFunc(watch, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	}
	if len(watch) == 0 {
		c.Services = nil
		return nil
	}
	c.Services = &ServicesSettings{Watch: watch}
	return nil
}

// setSQLExtras replaces the extras and drops the block when nothing is left in it. Validate checks the list.
func (c *Config) setSQLExtras(extras []string) {
	if c.SQL == nil {
		if len(extras) == 0 {
			return
		}
		c.SQL = &SQLSettings{}
	}
	c.SQL.Extras = slices.Clip(extras)
	if len(extras) == 0 {
		c.SQL.Extras = nil
	}
	c.dropEmptySQL()
}

// setSQLPerItem sets sql.checks and sql.hostCounters to the snapshot's (nil when it had none), dropping the block when nothing is left.
func (c *Config) setSQLPerItem(src *SQLSettings) {
	if src == nil || (src.Checks == nil && src.HostCounters == nil) {
		if c.SQL != nil {
			c.SQL.Checks, c.SQL.HostCounters = nil, nil
			c.dropEmptySQL()
		}
		return
	}
	if c.SQL == nil {
		c.SQL = &SQLSettings{}
	}
	c.SQL.Checks, c.SQL.HostCounters = slices.Clone(src.Checks), slices.Clone(src.HostCounters)
}

// setSQLChangeFields leaves extras and the query text size cap as they are.
func (c *Config) setSQLChangeFields(profile string, queryText bool) {
	if c.SQL == nil {
		if profile == "" && !queryText {
			return
		}
		c.SQL = &SQLSettings{}
	}
	c.SQL.Profile, c.SQL.QueryText = profile, queryText
	c.dropEmptySQL()
}

// setSQLQueryStore switches the Query Store reader and leaves every other sql setting as it is.
func (c *Config) setSQLQueryStore(on bool) {
	if c.SQL == nil {
		if !on {
			return
		}
		c.SQL = &SQLSettings{}
	}
	c.SQL.QueryStore = on
	c.dropEmptySQL()
}

// setSQLObjectNames switches the object names and leaves every other sql setting as it is.
func (c *Config) setSQLObjectNames(on bool) {
	if c.SQL == nil {
		if !on {
			return
		}
		c.SQL = &SQLSettings{}
	}
	c.SQL.ObjectNames = on
	c.dropEmptySQL()
}

// dropEmptySQL removes the sql block when nothing is set in it. A present sql.checks or sql.hostCounters, even an empty one, is a setting.
func (c *Config) dropEmptySQL() {
	s := c.SQL
	if s != nil && s.Profile == "" && !s.QueryText && !s.QueryStore && !s.ObjectNames && len(s.Extras) == 0 && s.QueryTextMaxChars == 0 && s.Checks == nil && s.HostCounters == nil {
		c.SQL = nil
	}
}

func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return CutText(s, 200)
}

// CutText cuts s to at most n bytes without splitting a UTF-8 character.
func CutText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// ---- audit chain ----

// AuditLine is one line of audit.jsonl. Hash covers Prev and every other field.
type AuditLine struct {
	Seq    int       `json:"seq"`
	At     time.Time `json:"at"`
	Who    string    `json:"who"`
	Verb   string    `json:"verb"`
	Detail string    `json:"detail"`
	Before string    `json:"before"`        // SHA-256 of the settings before
	After  string    `json:"after"`         // SHA-256 of the settings after (equals Before when nothing changed)
	Result string    `json:"result"`        // applied, rolled-back, rollback, refused, recovered
	Ref    int       `json:"ref,omitempty"` // for a recovery line: the number of the unfinished change it dealt with
	Prev   string    `json:"prev"`
	Hash   string    `json:"hash"`
}

func (l AuditLine) computeHash() string {
	c := l
	c.Hash = ""
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// AuditArchiveName is the name an audit file gets when it is rolled over: audit.jsonl.<number of its last line>,
// zero-padded so the names sort in order. Archives are never deleted or rewritten by the program.
func AuditArchiveName(lastSeq int) string { return fmt.Sprintf("%s.%09d", auditFileName, lastSeq) }

// IsAuditArchiveName says whether name is the name of a rolled-over audit file (audit.jsonl.<digits>).
func IsAuditArchiveName(name string) bool {
	rest, ok := strings.CutPrefix(name, auditFileName+".")
	if !ok || rest == "" {
		return false
	}
	for _, c := range rest {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// auditNewName is the file the next audit file is written to before it takes the place of the current one.
const auditNewName = auditFileName + ".new"

// Problems ReadAudit and the remote history report when the current file does not carry on from the archives.
const (
	auditCurrentMissing = "the current audit file is missing although earlier audit files exist"
	auditStartedOver    = "the audit file starts over although earlier audit files exist"
	// AuditAnchorMissing is the problem when a current file that starts after line 1 has no matching earlier file.
	AuditAnchorMissing = "the earlier audit file is missing or does not match"
)

// auditArchivesExist says whether the folder holds any rolled-over audit file. Only called when the answer decides
// whether a missing or fresh-looking current file is tampering, so the folder listing is rare.
func auditArchivesExist(dir string) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if IsAuditArchiveName(e.Name()) {
			return true
		}
	}
	return false
}

// AuditArchivesCurrentProblem is the problem for a current audit file that is missing (have is false), empty, or
// starts at line 1 while archives exist: a roll-over never leaves such a file, so someone removed or replaced it.
func AuditArchivesCurrentProblem(have bool, lines []AuditLine) string {
	switch {
	case !have || len(lines) == 0:
		return auditCurrentMissing
	case lines[0].Seq == 1:
		return auditStartedOver
	}
	return ""
}

// ReadAudit returns the audit lines of the current audit file and the first problem in the chain ("" when it
// verifies). After a roll-over the current file starts at a later line number; its first line must carry on from the
// last line of the archive it follows, which is checked here. A current file that is missing, empty or starts at
// line 1 while archives exist is a problem too, so a removed file cannot silently start a new chain.
func ReadAudit(dir string) ([]AuditLine, string, error) {
	f, err := os.Open(filepath.Join(dir, auditFileName)) //nolint:gosec // the program folder, administrators only
	if errors.Is(err, os.ErrNotExist) {
		// A roll-over that stopped between its two renames leaves the new file under its temporary name.
		f, err = os.Open(filepath.Join(dir, auditNewName)) //nolint:gosec // the program folder, administrators only
	}
	if errors.Is(err, os.ErrNotExist) {
		if auditArchivesExist(dir) {
			return nil, AuditArchivesCurrentProblem(false, nil), nil
		}
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	lines, problem, err := VerifyAudit(f)
	if err != nil || problem != "" {
		return lines, problem, err
	}
	if len(lines) == 0 || lines[0].Seq == 1 {
		if auditArchivesExist(dir) {
			return lines, AuditArchivesCurrentProblem(true, lines), nil
		}
		return lines, "", nil
	}
	return lines, verifyAuditAnchor(dir, lines[0]), nil
}

// verifyAuditAnchor checks that the archive before the current file verifies and ends on the line the current
// file's first line follows. Only that one archive is read, so the cost stays bounded.
func verifyAuditAnchor(dir string, first AuditLine) string {
	f, err := os.Open(filepath.Join(dir, AuditArchiveName(first.Seq-1))) //nolint:gosec // the program folder, administrators only
	if err != nil {
		return AuditAnchorMissing
	}
	defer func() { _ = f.Close() }()
	return CheckAuditAnchor(f, first)
}

// CheckAuditAnchor reads an archive and says whether it verifies and ends on the line first follows ("" when it
// does). The remote history uses it too, so both sides judge a roll-over the same way.
func CheckAuditAnchor(archive io.Reader, first AuditLine) string {
	prior, problem, err := VerifyAudit(archive)
	if err != nil || problem != "" || len(prior) == 0 || prior[len(prior)-1].Seq != first.Seq-1 || prior[len(prior)-1].Hash != first.Prev {
		return AuditAnchorMissing
	}
	return ""
}

// VerifyAudit returns the verified prefix and the first problem in the chain, if any. The first line is number 1 with
// no previous hash, or, in a file that follows a roll-over, a later number whose previous hash is the last line of
// the archive (checked by ReadAudit, which can see the archive; this function sees one stream).
func VerifyAudit(r io.Reader) (lines []AuditLine, problem string, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 4096), auditMaxLine)
	for sc.Scan() {
		if len(lines) >= auditMaxLines {
			return lines, auditTooLongProblem, nil
		}
		var l AuditLine
		dec := json.NewDecoder(strings.NewReader(sc.Text()))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&l); err != nil {
			return lines, fmt.Sprintf("line %d is not valid", len(lines)+1), nil
		}
		if len(lines) == 0 {
			if l.Seq < 1 || (l.Seq == 1) != (l.Prev == "") {
				return lines, "line 1 has the wrong number", nil
			}
		} else {
			last := lines[len(lines)-1]
			switch {
			case l.Seq != last.Seq+1:
				return lines, fmt.Sprintf("line %d has the wrong number", last.Seq+1), nil
			case l.Prev != last.Hash:
				return lines, fmt.Sprintf("line %d does not follow line %d", l.Seq, l.Seq-1), nil
			}
		}
		if l.Hash != l.computeHash() {
			return lines, fmt.Sprintf("line %d was changed", l.Seq), nil
		}
		lines = append(lines, l)
	}
	if err := sc.Err(); err != nil {
		return lines, "the audit file could not be read to the end", nil
	}
	return lines, "", nil
}

// nextAuditSeq is the number the next audit line gets.
func nextAuditSeq(lines []AuditLine) int {
	if len(lines) == 0 {
		return 1
	}
	return lines[len(lines)-1].Seq + 1
}

// auditLineAt finds the line with number seq among the lines of the current file.
func auditLineAt(lines []AuditLine, seq int) (AuditLine, bool) {
	for _, l := range lines {
		if l.Seq == seq {
			return l, true
		}
	}
	return AuditLine{}, false
}

var auditMu sync.Mutex

// Test seams: the rename that moves audit files and the wait between its retries.
var (
	auditRename    = os.Rename
	auditRetryWait = 100 * time.Millisecond
)

// auditRenameTries is how often a rename is tried when another program (a virus scanner, an open history read) holds
// the file for a moment.
const auditRenameTries = 5

// renameAudit renames from to to, trying again briefly because Windows refuses a rename while another program has
// the file open without sharing.
func renameAudit(from, to string) error {
	var err error
	for i := 0; i < auditRenameTries; i++ {
		if err = auditRename(from, to); err == nil || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(auditRetryWait)
	}
	return err
}

// auditRollError is the plain answer when the audit file could not be moved: nothing was changed.
func auditRollError(cause error) error {
	return &ApplyError{Reason: ReasonSaveFailed, Cause: cause,
		Message: "The change history could not be moved to a new file, so nothing was changed. Another program may have it open. Try again in a minute."}
}

// appendAudit adds one line to the current audit file. It never rolls the file over (ensureAuditRoom does that
// before a change starts), so it cannot fail for that reason after the settings were applied.
func appendAudit(dir string, l AuditLine) (AuditLine, error) {
	auditMu.Lock()
	defer auditMu.Unlock()
	if err := promoteAuditNew(dir); err != nil {
		return l, auditRollError(err)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil {
		return l, err
	}
	if problem != "" {
		return l, auditBroken(problem)
	}
	l.Seq = nextAuditSeq(lines)
	if len(lines) > 0 {
		l.Prev = lines[len(lines)-1].Hash
	}
	l.At = changeNow().UTC().Truncate(time.Second)
	l.Hash = l.computeHash()
	b, err := json.Marshal(l)
	if err != nil {
		return l, err
	}
	b = append(b, '\n')
	return l, writeAuditFile(filepath.Join(dir, auditFileName), b, os.O_APPEND)
}

// ensureAuditRoom rolls the current audit file over when it holds auditRollLines lines (SWP-1126-4). It is its own
// step that runs before a change touches any setting: if the roll fails the change is refused and nothing was
// applied, so a setting is never applied without room to record it. The first line of the new file is a "roll" line
// that carries on the numbers and hashes.
func ensureAuditRoom(dir string) error {
	auditMu.Lock()
	defer auditMu.Unlock()
	if err := promoteAuditNew(dir); err != nil {
		return auditRollError(err)
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil {
		return applySaveError(err)
	}
	if problem != "" {
		return auditBroken(problem)
	}
	if len(lines) < auditRollLines {
		return nil
	}
	last := lines[len(lines)-1]
	roll := AuditLine{Seq: last.Seq + 1, At: changeNow().UTC().Truncate(time.Second), Who: "local-admin", Verb: "roll",
		Detail: "the change history moved to a new file (" + AuditArchiveName(last.Seq) + " holds the earlier lines)",
		Before: last.After, After: last.After, Result: "rolled", Prev: last.Hash}
	roll.Hash = roll.computeHash()
	b, err := json.Marshal(roll)
	if err != nil {
		return applySaveError(err)
	}
	return rollAudit(dir, last, append(b, '\n'))
}

// writeAuditFile writes b to path and flushes it to disk. flag is os.O_APPEND to add to the file or os.O_TRUNC to
// start it over.
func writeAuditFile(path string, b []byte, flag int) error {
	f, err := os.OpenFile(path, flag|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // program folder
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// rollAudit moves the full audit file to an archive named for its last line and starts a new file whose first line
// (first, already chained to last) carries on the numbers and the hashes. Nothing is deleted. The order is
// crash-safe: the new file is written and flushed under a temporary name first, then the current file is renamed to
// the archive, then the temporary file takes its place. If the process stops between the two renames the current file
// is missing and the temporary one is complete; promoteAuditNew and ReadAudit both handle that. An archive that
// already exists is an error that refuses the change, never overwritten. Every failure is an error the caller must
// treat as "refuse the change".
func rollAudit(dir string, last AuditLine, first []byte) error {
	cur := filepath.Join(dir, auditFileName)
	archive := filepath.Join(dir, AuditArchiveName(last.Seq))
	if _, err := os.Lstat(archive); err == nil {
		return auditBroken("the earlier audit file " + AuditArchiveName(last.Seq) + " already exists")
	}
	tmp := filepath.Join(dir, auditNewName)
	if err := writeAuditFile(tmp, first, os.O_TRUNC); err != nil {
		return auditRollError(err)
	}
	if err := renameAudit(cur, archive); err != nil {
		_ = os.Remove(tmp)
		return auditRollError(err)
	}
	if err := renameAudit(tmp, cur); err != nil {
		// The current file is missing and the temporary one is complete; the next call finishes the move.
		return auditRollError(err)
	}
	return nil
}

// promoteAuditNew finishes a roll-over that stopped between its two renames. A failed rename is returned so the
// caller refuses the change: going on would start a second file next to the complete temporary one.
func promoteAuditNew(dir string) error {
	cur := filepath.Join(dir, auditFileName)
	if _, err := os.Lstat(cur); err == nil {
		return nil
	}
	tmp := filepath.Join(dir, auditNewName)
	if _, err := os.Lstat(tmp); err != nil {
		return nil //nolint:nilerr // no temporary file: nothing to finish
	}
	return renameAudit(tmp, cur)
}

// ---- snapshots and the pending marker ----

func snapName(seq int) string { return fmt.Sprintf("snap-%06d.json", seq) }

type pendingMark struct {
	Seq      int    `json:"seq"` // the number the outcome line will get
	Snapshot string `json:"snapshot"`
	Detail   string `json:"detail"`
}

func hashConfig(c Config) string {
	b, _ := c.Marshal()
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (m *Manager) changeDir() (progDir, dir string, err error) {
	progDir, err = m.Env.ProgramDir()
	if err != nil {
		return "", "", applySaveError(err)
	}
	return progDir, filepath.Join(progDir, changeDirName), nil
}

// prepareChangeDir makes the folder, locked to administrators and SYSTEM.
func (m *Manager) prepareChangeDir(dir string) error {
	if fi, err := os.Lstat(dir); err == nil {
		if fi.Mode().Type() != os.ModeDir { // a link or junction is not a plain folder
			return applySaveError(errors.New("change folder is not a folder"))
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if creator, ok := m.Env.(SecureCreator); ok {
			if err := creator.CreateSecureDir(dir, false); err != nil {
				return applySaveError(err)
			}
			return nil
		}
		if err := os.Mkdir(dir, 0o700); err != nil {
			return applySaveError(err)
		}
	} else {
		return applySaveError(err)
	}
	if err := m.Env.SecureDir(dir, false); err != nil {
		return applySaveError(err)
	}
	return nil
}

func writeSnapshot(dir string, seq int, c Config) (string, error) {
	data, err := c.Marshal()
	if err != nil {
		return "", err
	}
	name := snapName(seq)
	if err := writeFileAtomic(filepath.Join(dir, name), data, 0o600); err != nil {
		return "", err
	}
	return name, nil
}

// pruneSnapshots keeps the newest historyKeep snapshots.
func pruneSnapshots(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "snap-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > historyKeep {
		_ = os.Remove(filepath.Join(dir, names[0]))
		names = names[1:]
	}
}

func latestSnapshot(dir string) (name string, cfg Config, err error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", cfg, err
	}
	var names []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "snap-") && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	if len(names) == 0 {
		return "", cfg, os.ErrNotExist
	}
	sort.Strings(names)
	name = names[len(names)-1]
	data, err := os.ReadFile(filepath.Join(dir, name)) //nolint:gosec // program folder
	if err != nil {
		return "", cfg, err
	}
	cfg, err = ParseConfig(data)
	return name, cfg, err
}

// ---- health ----

// watchHealthy returns nil once the recorder is running and answers on its status port healthStable polls in a row,
// within healthWindow. A stopped recorder is not watched (the new settings apply at its next start).
func (m *Manager) watchHealthy(cfg Config) error {
	ap, _ := m.Env.(AliveProber)
	good := 0
	for waited := time.Duration(0); waited <= healthWindow; waited += healthStep {
		ok := false
		if st, err := m.Svc.State(ServiceName); err == nil && st == SvcRunning {
			ok = true
			if ap != nil {
				ok = ap.ProbeAlive(ProbeHost(cfg.Bind), cfg.Port) == nil
			}
		}
		if ok {
			if good++; good >= healthStable {
				return nil
			}
		} else {
			good = 0
		}
		m.Env.Sleep(healthStep)
	}
	return errors.New("the recorder was not healthy in time")
}

// ---- the operations ----

// ChangeResult is a finished change.
type ChangeResult struct {
	Line      AuditLine
	Restarted bool
	Config    Config
}

// maxFetchedCert caps what a fetched certificate file may be: a server certificate is a few KB.
const maxFetchedCert = 64 * 1024

// MaxFetchedCertBytes is the same cap for the command that writes the file.
const MaxFetchedCertBytes = maxFetchedCert

// checkFetchedCert proves the file the pin would name is a plain file holding one X.509 certificate, so a pin can never point at
// nothing, a folder or junk. The messages are fixed text.
func checkFetchedCert(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return errors.New("There is no fetched certificate yet. Run sql-fetch-cert first.") //nolint:staticcheck // ST1005: shown to the person as a sentence
	}
	if !fi.Mode().IsRegular() || fi.Size() == 0 || fi.Size() > maxFetchedCert {
		return errors.New("The fetched certificate file is not usable. Run sql-fetch-cert again.") //nolint:staticcheck // ST1005: shown to the person as a sentence
	}
	f, err := os.Open(path) //nolint:gosec // path is the recorder's own fetched-certificate file, checked above as a plain file
	if err != nil {
		return errors.New("The fetched certificate file could not be read.") //nolint:staticcheck // ST1005: shown to the person as a sentence
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxFetchedCert+1))
	if err != nil || len(raw) > maxFetchedCert {
		return errors.New("The fetched certificate file could not be read.") //nolint:staticcheck // ST1005: shown to the person as a sentence
	}
	if _, err := x509.ParseCertificate(raw); err != nil {
		return errors.New("The fetched certificate file is not a certificate. Run sql-fetch-cert again.") //nolint:staticcheck // ST1005: shown to the person as a sentence
	}
	return nil
}

// ChangeConfig makes one change to the installed settings: checked, applied, watched, and rolled back by itself when the
// recorder is not healthy within a minute. It needs administrator rights and an installed recorder.
func (m *Manager) ChangeConfig(op ChangeOp) (ChangeResult, error) {
	return m.change(op, func(cur Config, _ string) (Config, error) { return op.Apply(cur) })
}

// RollbackConfig puts the settings from before the last change back, with the same watch. It is itself a change, so
// running it twice goes back and forth.
func (m *Manager) RollbackConfig() (ChangeResult, error) {
	op := ChangeOp{Verb: OpRollback}
	return m.change(op, func(cur Config, dir string) (Config, error) {
		_, snap, err := latestSnapshot(dir)
		if err != nil {
			return snap, &ApplyError{Reason: ReasonNothingToRollBack, Message: "There is no earlier change to go back to."}
		}
		// Restore the settings managed by config set.
		c, terr := tunables(cur, snap)
		if terr != nil {
			return cur, refused("The earlier settings no longer fit the settings now in force.")
		}
		return c, nil
	})
}

// staleLock is how long a lock file may sit before its owner counts as dead. The longest honest run is about three
// minutes (apply and restart, the one-minute watch, then a roll-back with its own restart), and the owner refreshes the
// lock before the watch.
const staleLock = 6 * time.Minute

const lockFileName = "lock"

// acquireChangeLock takes the one lock of the change folder (created exclusively and kept open until release). On
// Windows an open file cannot be deleted by another process, so a live owner's lock cannot be taken over; a lock older
// than staleLock whose owner is gone can. Release removes the file only if it is still the one this process made.
func acquireChangeLock(dir string) (release func(), err error) {
	path := filepath.Join(dir, lockFileName)
	for try := 0; try < 2; try++ {
		f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600) //nolint:gosec // program folder
		if e == nil {
			_, _ = f.WriteString(strconv.Itoa(os.Getpid()))
			return func() {
				mine := false
				if fi, e1 := f.Stat(); e1 == nil {
					if cur, e2 := os.Lstat(path); e2 == nil && os.SameFile(fi, cur) {
						mine = true
					}
				}
				_ = f.Close()
				if mine {
					_ = os.Remove(path)
				}
			}, nil
		}
		if !errors.Is(e, os.ErrExist) {
			return nil, applySaveError(e)
		}
		if fi, serr := os.Lstat(path); serr == nil && time.Since(fi.ModTime()) > staleLock {
			if os.Remove(path) != nil {
				break // still held open by a live process
			}
			continue
		}
		break
	}
	return nil, refused("Another change is running. Try again in a few minutes.")
}

func touchLock(dir string) {
	now := time.Now()
	_ = os.Chtimes(filepath.Join(dir, lockFileName), now, now)
}

// tunables restores the config set fields from the snapshot and keeps the administrator's other settings.
func tunables(cur, from Config) (Config, error) {
	d1, err := cur.Marshal()
	if err != nil {
		return cur, err
	}
	out, err := ParseConfig(d1)
	if err != nil {
		return cur, err
	}
	d2, err := from.Marshal()
	if err != nil {
		return cur, err
	}
	src, err := ParseConfig(d2)
	if err != nil {
		return cur, err
	}
	out.Collectors, out.Counters = src.Collectors, src.Counters
	out.KeepDays, out.MaxGB = src.KeepDays, src.MaxGB // D8: keep.days and keep.maxGB roll back too
	out.AutoSnapshot = src.AutoSnapshot
	out.Record.ProcessScope = src.Record.ProcessScope // BL-1592; the other record switches are not config set fields
	out.Services = src.Services                       // BL-1008: services.watch rolls back too
	out.Probe.Port, out.Probe.Instance, out.Probe.ServerCertificate = src.Probe.Port, src.Probe.Instance, src.Probe.ServerCertificate
	if src.SQL != nil {
		out.setSQLChangeFields(src.SQL.Profile, src.SQL.QueryText)
	} else {
		out.setSQLChangeFields("", false)
	}
	var extras []string
	if src.SQL != nil {
		extras = src.SQL.Extras
	}
	out.setSQLExtras(extras)
	out.setSQLPerItem(src.SQL)
	out.setSQLQueryStore(src.SQLQueryStore())
	out.setSQLObjectNames(src.SQL != nil && src.SQL.ObjectNames)
	return out, out.Validate()
}

func (m *Manager) change(op ChangeOp, next func(cur Config, dir string) (Config, error)) (res ChangeResult, err error) {
	if !m.Env.IsAdmin() {
		return res, ErrNotAdmin
	}
	st, err := m.Svc.State(ServiceName)
	if err != nil {
		return res, err
	}
	if st == SvcNotInstalled {
		return res, ErrNotInstalled
	}
	progDir, dir, err := m.changeDir()
	if err != nil {
		return res, err
	}
	if err := m.prepareChangeDir(dir); err != nil {
		return res, err
	}
	release, err := acquireChangeLock(dir)
	if err != nil {
		return res, err
	}
	defer release()
	// Holding the lock means no other change is running: a marker that is still here belongs to one that died.
	recovered, err := m.recoverPending(progDir, dir)
	if err != nil {
		return res, err
	}
	if recovered && op.Verb == OpRollback {
		// The unfinished change was the one to undo. Going on would undo the change before it as well.
		return res, refused("An earlier change had not finished. It was undone now. Nothing else was rolled back.")
	}
	installed := installedPaths(progDir).ConfigPath
	cur, err := LoadConfig(installed)
	if err != nil {
		return res, err
	}
	want, err := next(cur, dir)
	if err != nil {
		return res, err
	}
	before, after := hashConfig(cur), hashConfig(want)
	line := AuditLine{Who: "local-admin", Verb: op.Verb, Detail: op.Describe(), Before: before, After: after}
	if before == after {
		// Nothing to do, and nothing is written: a loop of no-ops must not fill the audit file.
		res.Config = cur
		return res, refused("That is already how it is set. Nothing was changed.")
	}
	// Room for the outcome line is made first, as its own step: a failed roll refuses the change before any setting
	// is touched, so nothing is ever applied that could not be recorded.
	if err := ensureAuditRoom(dir); err != nil {
		return res, err
	}
	// The snapshot of "before" is named for the line the outcome will get, so a roll-back finds the newest.
	lines, problem, rerr := ReadAudit(dir)
	if rerr != nil {
		return res, applySaveError(rerr)
	}
	if problem != "" {
		return res, auditBroken(problem)
	}
	seq := nextAuditSeq(lines)
	snap, err := writeSnapshot(dir, seq, cur)
	if err != nil {
		return res, applySaveError(err)
	}
	if err := writePending(dir, pendingMark{Seq: seq, Snapshot: snap, Detail: line.Detail}); err != nil {
		_ = os.Remove(filepath.Join(dir, snap))
		return res, applySaveError(err)
	}
	ar, aerr := m.ApplyConfig(want)
	if aerr != nil {
		// ApplyConfig already put the previous settings back. The marker and snapshot go only once the line is
		// written: if it cannot be, they stay and the next change command writes the missing line.
		line.Result, line.After = "refused", before
		line.Detail += " (not applied)"
		if _, e := appendAudit(dir, line); e != nil {
			return res, e
		}
		_ = os.Remove(filepath.Join(dir, pendingFileName))
		_ = os.Remove(filepath.Join(dir, snap))
		return res, aerr
	}
	res.Restarted, res.Config = ar.Restarted, want
	line.Result = "applied"
	if op.Verb == OpRollback {
		line.Result = "rollback"
	}
	if ar.Restarted {
		touchLock(dir)
		if herr := m.watchHealthy(want); herr != nil {
			touchLock(dir)
			// Not healthy: the previous settings go back by themselves, and the recorder is started again if it is down.
			_, rb := m.ApplyConfig(cur)
			running := rb == nil && m.recoverService()
			if rb != nil {
				// The roll-back did not take. The snapshot and the marker stay, so the next change command tries again.
				line.Result = "rollback-failed"
			} else {
				line.Result, line.After = "rolled-back", before
			}
			l, aerr := appendAudit(dir, line)
			if aerr != nil {
				// No line was written: the marker and the snapshot stay, so the next change command finishes the record.
				return res, aerr
			}
			if rb == nil {
				_ = os.Remove(filepath.Join(dir, pendingFileName))
				_ = os.Remove(filepath.Join(dir, snap)) // it equals the settings now in force: nothing to go back to
			}
			res.Line, res.Config = l, cur
			return res, unhealthyError(rb == nil, running)
		}
	}
	l, aerr := appendAudit(dir, line)
	if aerr != nil {
		// The change is in force but has no line. The marker stays, so the next change command undoes it and says so.
		return res, aerr
	}
	_ = os.Remove(filepath.Join(dir, pendingFileName))
	pruneSnapshots(dir)
	res.Line = l
	return res, nil
}

// auditSeqFinished says whether the change whose outcome line is number seq wrote that line. A line that is no longer
// in the current file was written before a roll-over, so it finished.
func auditSeqFinished(lines []AuditLine, seq int) bool {
	if l, ok := auditLineAt(lines, seq); ok {
		return l.Result != "rollback-failed"
	}
	return len(lines) > 0 && seq < lines[0].Seq
}

func auditBroken(problem string) error {
	if problem == auditTooLongProblem {
		return &ApplyError{Reason: ReasonAuditBroken, Message: "The change history file is full, so nothing was changed. An administrator must look at " + changeDirName + " in the program folder."}
	}
	return &ApplyError{Reason: ReasonAuditBroken, Message: "The change history does not verify (" + problem + "). Nothing was changed. An administrator must look at " + changeDirName + " in the program folder."}
}

func unhealthyError(restored, running bool) error {
	msg := "The recorder was not healthy a minute after the change, so the previous settings were put back."
	switch {
	case !restored:
		msg = "The recorder was not healthy a minute after the change and the previous settings could not be put back. Check the Blackbox now."
	case !running:
		msg = "The recorder was not healthy a minute after the change. The previous settings were put back, but the recorder is stopped. Press Start on the Blackbox, or check Services in Windows."
	}
	return &ApplyError{Reason: ReasonUnhealthy, Message: msg, Running: running}
}

func writePending(dir string, p pendingMark) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, pendingFileName), b, 0o600)
}

// recoverPending finishes a change whose process died (the caller holds the lock, so no other change is running): the
// settings of the snapshot (the config set fields, see tunables) are applied again and one line is written. When the
// audit already has the line, the change did finish and only the marker is removed. It reports whether it undid a
// change.
func (m *Manager) recoverPending(_ string, dir string) (recovered bool, err error) {
	b, err := os.ReadFile(filepath.Join(dir, pendingFileName)) //nolint:gosec // program folder
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, applySaveError(err)
	}
	removeMarker := func() { _ = os.Remove(filepath.Join(dir, pendingFileName)) }
	fail := func(why string, seq int) (bool, error) {
		_, aerr := appendAudit(dir, AuditLine{Who: "local-admin", Verb: "recover", Detail: "an unfinished change could not be undone (" + why + ")", Result: "recover-failed", Ref: seq})
		if aerr == nil {
			removeMarker()
		}
		return false, aerr
	}
	var p pendingMark
	if json.Unmarshal(b, &p) != nil || p.Seq < 1 || p.Snapshot != snapName(p.Seq) {
		return fail("the marker is not valid", 0)
	}
	detail := CutText(oneLine(p.Detail), 120)
	lines, problem, rerr := ReadAudit(dir)
	if rerr != nil {
		return false, applySaveError(rerr)
	}
	if problem != "" {
		return false, auditBroken(problem)
	}
	finished := auditSeqFinished(lines, p.Seq)
	for _, l := range lines {
		if l.Ref == p.Seq && (l.Result == "recovered" || l.Result == "recover-failed") {
			finished = true // an earlier recovery wrote its line and died before it removed the marker
		}
	}
	if finished {
		removeMarker() // the change finished and wrote its line; only the marker was left
		_ = os.Remove(filepath.Join(dir, p.Snapshot))
		return false, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, p.Snapshot)) //nolint:gosec // program folder
	if err != nil {
		return fail("its snapshot is missing", p.Seq)
	}
	snap, err := ParseConfig(data)
	if err != nil {
		return fail("its snapshot is not valid", p.Seq)
	}
	installed := installedPaths(filepath.Dir(dir)).ConfigPath
	cur, err := LoadConfig(installed)
	if err != nil {
		return false, err
	}
	old, err := tunables(cur, snap)
	if err != nil {
		return fail("the snapshot does not fit the settings now in force", p.Seq)
	}
	if hashConfig(old) != hashConfig(cur) { // nothing to put back when the dead process had not saved yet
		if _, err := m.ApplyConfig(old); err != nil {
			return false, &ApplyError{Reason: ReasonRestartFailed, Cause: err,
				Message: "An earlier change did not finish and could not be undone now (the recorder would not restart). Start the recorder or fix it, then run any config command again."}
		}
	}
	_, aerr := appendAudit(dir, AuditLine{Who: "local-admin", Verb: "recover", Detail: detail + " (the process that made it did not finish)", After: hashConfig(old), Result: "recovered", Ref: p.Seq})
	if aerr != nil {
		return false, aerr
	}
	removeMarker()
	_ = os.Remove(filepath.Join(dir, p.Snapshot)) // it equals the settings now in force
	return true, nil
}

// ConfigHistory is what `config history` shows: the newest changes (at most historyKeep) and whether the chain verifies.
type ConfigHistory struct {
	Lines    []AuditLine `json:"lines"`
	Verified bool        `json:"verified"`
	Problem  string      `json:"problem,omitempty"`
	Pending  bool        `json:"pending"`
	// Undo is the change whose earlier settings can still be put back, 0 when none.
	Undo int `json:"undo,omitempty"`
}

// History reads the audit file. It needs no administrator rights.
func (m *Manager) History() (ConfigHistory, error) {
	_, dir, err := m.changeDir()
	if err != nil {
		return ConfigHistory{}, err
	}
	lines, problem, err := ReadAudit(dir)
	if err != nil {
		return ConfigHistory{}, errors.New("The change history could not be read. Run this as an administrator") //nolint:staticcheck // shown to the person as a sentence
	}
	_, pendingErr := os.Stat(filepath.Join(dir, pendingFileName))
	if problem == "" && len(lines) > 0 && len(lines) < historyKeep && lines[0].Seq > 1 {
		// Just after a roll-over the current file is short: the newest lines of the archive before it (which
		// ReadAudit has just verified) fill the list, so the history does not seem to start over.
		lines = append(auditArchiveTail(dir, lines[0].Seq-1, historyKeep-len(lines)), lines...)
	}
	h := HistoryFromAudit(lines, problem, pendingErr == nil)
	h.Undo = m.undoable(h, dir)
	return h, nil
}

// auditArchiveTail returns the last n lines of the archive that ends on line lastSeq, or nothing if it cannot be read.
func auditArchiveTail(dir string, lastSeq, n int) []AuditLine {
	f, err := os.Open(filepath.Join(dir, AuditArchiveName(lastSeq))) //nolint:gosec // the program folder, administrators only
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	lines, problem, err := VerifyAudit(f)
	if err != nil || problem != "" || len(lines) == 0 {
		return nil
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

// HistoryFromAudit keeps the newest changes from the verified prefix.
func HistoryFromAudit(lines []AuditLine, problem string, pending bool) ConfigHistory {
	if len(lines) > historyKeep {
		lines = lines[len(lines)-historyKeep:]
	}
	return ConfigHistory{Lines: lines, Verified: problem == "", Problem: problem, Pending: pending}
}
