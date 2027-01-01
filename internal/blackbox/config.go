// Package blackbox is the recorder behind unravis-blackbox.exe: a small service
// that samples the host every 15 seconds, keeps the samples as a manifest plus
// hourly NDJSON files, cleans up after itself, and answers status on a port
// behind a read key. It only reads the machine it runs on.
//
// Everything that touches the operating system sits behind an interface
// (Collector, DiskSpace, ServiceControl, Env), so the logic is tested with fakes
// and the recorder can also run as a normal foreground process.
package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/querytext"
)

// ServiceName is the Windows service the recorder runs as.
const ServiceName = "UnravisBlackbox"

// Defaults (decision A37: housekeeping cannot be turned off).
const (
	DefaultFolder         = `D:\UnravisBlackbox`
	FallbackFolder        = `C:\UnravisBlackbox` // when the machine has no D: drive
	DefaultIntervalSecond = 15
	DefaultKeepDays       = 7
	DefaultMaxGB          = 2.0
	DefaultMinFreePercent = 10
	DefaultPort           = 7788
	DefaultBind           = "127.0.0.1" // decision A53: loopback until the owner opts in
)

// LiveKeepDays is what an owner sets on a host marked Live (decision D8); the default for every other host stays
// DefaultKeepDays (7). The recorder has no Live flag: Live means `config set keep.days 30` and a keep.maxGB that holds it.
const LiveKeepDays = 30

// Limits on what blackbox.json may say. They bound the values from below too:
// the limits can be lowered but never switched off.
const (
	maxKeepDays    = 365
	minMaxGB       = 0.1
	maxMaxGB       = 10000
	maxMinFree     = 50
	maxLogPaths    = 20
	maxNameLen     = 63
	maxTargets     = 32
	maxConfigBytes = 1 << 20
)

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*$`)

// Record says what each sample holds.
type Record struct {
	// Processes records the process list: the busiest 10 by processor and the 5 largest by memory, plus any
	// selected target. Without them the web server process row in Step 5 says Cannot test yet.
	Processes bool `json:"processes"`
	// ProcessScope says how much of the process list is recorded: top10 (the default, also when absent) keeps the busiest
	// 10 and the 5 largest; top5, top20, top50, top100 keep N by CPU and (N+1)/2 by memory; "all" keeps every process,
	// up to MaxAllProcRows a sample, and costs far more space (see docs/blackbox/PROC-CAP-MEASUREMENT.md). An older
	// recorder refuses the key (CapProcessScope says whether this one reads it). It has no effect when Processes is off.
	ProcessScope string `json:"processScope,omitempty"`
	// LogsCatalogue records names, sizes and times of the IIS and application
	// logs. Never their content.
	LogsCatalogue bool `json:"logsCatalogue"`
	// CopyLogsOnSnapshot copies the log files of the snapshot window when a
	// snapshot is taken. Nothing is copied at any other time.
	CopyLogsOnSnapshot bool `json:"copyLogsOnSnapshot"`
}

// Probe is the SQL probe block. The probe is not part of Release 1: the block
// stays in the file, off and empty, so a later release can fill it. The trust
// anchor fields are the owner-supplied certificate the SQL connection verifies
// (encrypt stays on); they map onto bbsql.ConnConfig when the runner opens the
// connection. With no anchor a default self-signed cert fails closed.
type Probe struct {
	Enabled bool `json:"enabled"`
	// ServerCertificate is the absolute path to the local SQL instance
	// certificate PEM (.pem/.der). The driver byte-pins it. Mutually exclusive
	// with Certificate.
	ServerCertificate string `json:"serverCertificate,omitempty"`
	// Certificate is the absolute path to the CA PEM (.pem/.der) that issued
	// the instance certificate; chain validation. Paired with
	// HostNameInCertificate.
	Certificate string `json:"certificate,omitempty"`
	// HostNameInCertificate is the name the CA-issued certificate must carry.
	HostNameInCertificate string `json:"hostNameInCertificate,omitempty"`
	// Port is the TCP port of the LOCAL SQL Server (BL-811), 1..65535; 0 means
	// the driver default. The host is always the local machine: there is no
	// host setting. Mutually exclusive with Instance.
	Port int `json:"port,omitempty"`
	// Instance is the name of a LOCAL named instance (BL-811). The driver finds
	// its port through the SQL Browser service, over loopback only. Mutually
	// exclusive with Port.
	Instance string `json:"instance,omitempty"`
}

// instanceRe is the named-instance shape: a letter or underscore, then letters,
// digits and underscores, at most 16 characters in all. It carries no
// separator, quote, path or credential character, and no "$" or "#".
var instanceRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,15}$`)

// validateReach checks the local port and instance (BL-811). They are honoured
// whatever probe.enabled says: that flag is the retired Release 1 switch and
// has no part in how the SQL service connects.
func (p Probe) validateReach() error {
	if p.Port != 0 && (p.Port < 1 || p.Port > 65535) {
		return invalidf(`"probe.port" must be a number from 1 to 65535`)
	}
	if p.Instance != "" {
		if !instanceRe.MatchString(p.Instance) || strings.EqualFold(p.Instance, "default") || strings.EqualFold(p.Instance, "mssqlserver") {
			return invalidf(`"probe.instance" must be a named instance such as SQL2022`)
		}
		if p.Port != 0 {
			return invalidf(`"probe.port" and "probe.instance" cannot both be set`)
		}
	}
	return nil
}

// validateTrust checks the owner-supplied SQL trust anchors: absolute
// credential-free PEM/DER paths, the CA pair set together, the two anchor
// modes never mixed, and a plain host name (no credentials can ride along).
func (p Probe) validateTrust() error {
	for _, f := range []struct{ name, path string }{
		{"probe.serverCertificate", p.ServerCertificate},
		{"probe.certificate", p.Certificate},
	} {
		if f.path == "" {
			continue
		}
		if !filepath.IsAbs(f.path) {
			return invalidf(`%q must be a full path`, f.name)
		}
		switch strings.ToLower(filepath.Ext(f.path)) {
		case ".pem", ".der":
		default:
			return invalidf(`%q must be a .pem or .der file`, f.name)
		}
		if strings.ContainsAny(f.path, ";=@'\"\t\r\n") {
			return invalidf(`%q must not carry credentials`, f.name)
		}
		lower := strings.ToLower(f.path)
		for _, tok := range []string{"password", "user id", "pwd"} {
			if strings.Contains(lower, tok) {
				return invalidf(`%q must not carry credentials`, f.name)
			}
		}
	}
	if p.ServerCertificate != "" && p.Certificate != "" {
		return invalidf(`"probe.serverCertificate" and "probe.certificate" cannot both be set`)
	}
	if (p.Certificate == "") != (p.HostNameInCertificate == "") {
		return invalidf(`"probe.certificate" and "probe.hostNameInCertificate" must be set together`)
	}
	if p.HostNameInCertificate != "" && !hostNameRe.MatchString(p.HostNameInCertificate) {
		return invalidf(`"probe.hostNameInCertificate" must be a host name`)
	}
	return nil
}

// SQL profiles: what the SQL service collects once it is on. Standard is the original seven checks.
const (
	SQLProfileStandard   = "standard"
	SQLProfileEverything = "everything"
	SQLProfileDeep       = "deep"
	maxSQLExtras         = 64
	// maxSQLChecks and maxSQLHostCounters bound the per-item lists (sql.checks, sql.hostCounters).
	maxSQLChecks       = 64
	maxSQLHostCounters = 32
)

var sqlExtraRe = regexp.MustCompile(`^[a-z][A-Za-z0-9]{0,31}$`)

// SQLSettings is the "sql" block of blackbox.json: which set of SQL checks the SQL service runs, plus single checks added to
// or taken out of that set. Settings only: no server name, login or password is ever kept in this file.
type SQLSettings struct {
	// Profile is "standard" (default), "everything" or "deep".
	Profile string `json:"profile,omitempty"`
	// Extras are check ids added on top of the profile (a name that no check knows is ignored by the service).
	Extras []string `json:"extras,omitempty"`
	// Checks is the explicit list of extra check ids to run. When it is present (even empty) it REPLACES the profile's extras and
	// sql.extras: the seven Standard checks stay on and nothing else runs but what is listed. Absent means the profile decides.
	// omitzero keeps an empty list in the file, because "none ticked" is not the same as "not chosen".
	Checks []string `json:"checks,omitzero"`
	// HostCounters is the list of Windows SQL counters to read, by the field name of sqlHost.<field> (for example lockWaitsPerSec).
	// Absent means all thirteen and the eleven added ones (SQLHostExtraCounterNames); present reads only the names it holds, so an
	// added counter is read under a list only when named (config show lists the ones left out). Present and empty means none (the same as collectors."sql.host".on = false). A name no counter has is ignored.
	HostCounters []string `json:"hostCounters,omitzero"`
	// QueryText is the opt-in text level: the SQL service also keeps the text of the heaviest statements, with literals and credentials
	// removed (internal/querytext). It is honoured when Profile is "deep", or on any base when the Heaviest queries check (qhash) is on.
	QueryText bool `json:"queryText,omitempty"`
	// QueryTextMaxChars caps one kept statement. 0 is the default (querytext.DefaultMaxChars).
	QueryTextMaxChars int `json:"queryTextMaxChars,omitempty"`
	// QueryStore is the opt-in Query Store reader: the SQL service also opens each user database that has Query Store on, one at a time,
	// and keeps the numbers of its heaviest plans (bbsql, kind querystore). No profile turns it on. No text and no database name is kept.
	QueryStore bool `json:"queryStore,omitempty"`
	// ObjectNames is the opt-in object-name level (BL-1175): once an hour the SQL service also reads which procedure or function each heavy
	// statement belongs to. Honoured only when Profile is "deep" and the Heaviest queries check (qhash) runs. Names are kept as read, never text.
	ObjectNames bool `json:"objectNames,omitempty"`
	// Auto is the opt-in automatic start (BL-692): after install-sql the service waits for the grant and starts the Standard checks by
	// itself (Windows sign-in only). Absent means off. Write it only for a recorder that reports CapSQLAutoStart.
	Auto bool `json:"auto,omitempty"`
}

// SQLAutoStart says whether the owner opted in to the automatic start.
func (c Config) SQLAutoStart() bool { return c.SQL != nil && c.SQL.Auto }

// SQLQueryStore says whether the Query Store reader is on.
func (c Config) SQLQueryStore() bool { return c.SQL != nil && c.SQL.QueryStore }

// SQLObjectNames says whether the procedure and function names of the heaviest statements are read: the flag, the deep profile, and the
// Heaviest queries check whose statements they name.
func (c Config) SQLObjectNames() bool {
	return c.SQL != nil && c.SQL.ObjectNames && c.SQLProfileName() == SQLProfileDeep && slices.Contains(c.SQLEffectiveExtras(), "qhash")
}

// SQLRecordedOptionalKinds is every optional kind this SQL service records: the effective extras, and the kinds that have a setting of
// their own (bbsql.FlagKinds).
func (c Config) SQLRecordedOptionalKinds() []string {
	kinds := c.SQLEffectiveExtras()
	if c.SQLQueryStore() {
		kinds = append(kinds, "querystore")
	}
	if c.SQLObjectNames() {
		kinds = append(kinds, bbsql.KindQObject)
	}
	return kinds
}

// SQLQueryText says whether query text is kept and the size cap for one statement. Text is kept when the flag is set and either the
// profile is "deep" or the Heaviest queries check (qhash) is on, whatever the base: the text sampler needs qhash, so a base without it
// would show text as ticked and record nothing.
func (c Config) SQLQueryText() (on bool, maxChars int) {
	if c.SQL == nil || !c.SQL.QueryText {
		return false, 0
	}
	if c.SQLProfileName() != SQLProfileDeep && !slices.Contains(c.SQLEffectiveExtras(), "qhash") {
		return false, 0
	}
	if c.SQL.QueryTextMaxChars == 0 {
		return true, querytext.DefaultMaxChars
	}
	return true, c.SQL.QueryTextMaxChars
}

// SQLProfileName is the profile in force: a missing block or an empty profile is standard.
func (c Config) SQLProfileName() string {
	if c.SQL == nil || c.SQL.Profile == "" {
		return SQLProfileStandard
	}
	return c.SQL.Profile
}

func (s SQLSettings) validate() error {
	switch s.Profile {
	case "", SQLProfileStandard, SQLProfileEverything, SQLProfileDeep:
	default:
		return invalidf(`"sql.profile" must be "standard", "everything" or "deep"`)
	}
	if s.QueryTextMaxChars != 0 && (s.QueryTextMaxChars < querytext.MinMaxChars || s.QueryTextMaxChars > querytext.MaxMaxChars) {
		return invalidf(`"sql.queryTextMaxChars" must be 0 or between %d and %d`, querytext.MinMaxChars, querytext.MaxMaxChars)
	}
	if err := validateSQLNames("sql.extras", s.Extras, maxSQLExtras); err != nil {
		return err
	}
	if err := validateSQLNames("sql.checks", s.Checks, maxSQLChecks); err != nil {
		return err
	}
	if s.Checks != nil && len(s.Extras) > 0 {
		return invalidf(`"sql.checks" already replaces "sql.extras": set only one of them`)
	}
	return validateSQLNames("sql.hostCounters", s.HostCounters, maxSQLHostCounters)
}

// validateSQLNames checks one list of check ids or counter names: at most max, each a plain id, none twice.
func validateSQLNames(key string, names []string, limit int) error {
	if len(names) > limit {
		return invalidf(`"%s" holds at most %d names`, key, limit)
	}
	seen := map[string]bool{}
	for _, x := range names {
		if !sqlExtraRe.MatchString(x) {
			return invalidf(`"%s" names must be letters and numbers, starting with a lowercase letter`, key)
		}
		if seen[x] {
			return invalidf(`"%s" lists %q twice`, key, x)
		}
		seen[x] = true
	}
	return nil
}

// Target is one owner-selected app pool or Windows service for per-process detail.
type Target struct {
	Kind string `json:"kind"` // "appPool" or "service"
	Name string `json:"name"`
}

// Config is blackbox.json.
type Config struct {
	Name            string   `json:"name"`
	Folder          string   `json:"folder"`
	IntervalSeconds int      `json:"intervalSeconds"`
	KeepDays        int      `json:"keepDays"`
	MaxGB           float64  `json:"maxGB"`
	MinFreePercent  int      `json:"minFreePercent"`
	Port            int      `json:"port"`
	Bind            string   `json:"bind"`
	Record          Record   `json:"record"`
	LogPaths        []string `json:"logPaths"`
	Probe           Probe    `json:"probe"`
	// SQL says which SQL checks the SQL service runs. Absent means the standard set.
	SQL     *SQLSettings `json:"sql,omitempty"`
	Targets []Target     `json:"targets,omitempty"`
	// Collectors switches single sources (by catalogue id) on or off and sets how often they run. Absent means every
	// source runs every sample. It can name only known ids: settings never add a collector.
	Collectors map[string]CollectorSetting `json:"collectors,omitempty"`
	// IISRouteTemplates are route templates the administrator names for the collector web.iisroutes, such as
	// "/api/payslips/{id}/lines". A request that matches one is recorded under exactly that text; every other route is held to the
	// program's own strict word list (internal/iislog/routes.go). At most 64 entries of at most 120 characters.
	IISRouteTemplates []string `json:"iisRouteTemplates,omitempty"`
	// Counters lists extra Windows performance counters to record, by path (B7).
	Counters *CounterSettings `json:"counters,omitempty"`
	// Paths lists extra files or folders whose path, size and time are reported (never their content) (B7).
	Paths *PathSettings `json:"paths,omitempty"`
	// Redis says what the Redis collector reads on this PC (B4). Absent means the standard set on port 6379.
	Redis *RedisSettings `json:"redis,omitempty"`
	// Mongo says what the MongoDB collector reads on this PC. Absent means the standard set on port 27017.
	Mongo *MongoSettings `json:"mongo,omitempty"`
	// AutoUpdate is left out of a new settings file: the defaults apply (install, every 30 minutes).
	AutoUpdate *AutoUpdate `json:"autoUpdate,omitempty"`
	// DiskDrives says which drives and shares the Disk space card watches (FID-22, diskdrives.go). Absent changes nothing: every
	// fixed drive is still recorded in the samples and the card shows the recording drive. An older recorder refuses the key
	// (CapDiskDrives says whether this one reads it). MinFreePercent always stays tied to the recording drive.
	DiskDrives *DiskDrivesSettings `json:"diskDrives,omitempty"`
	// Services lists the Windows services the owner added to the services recorder's default list (BL-1008). Absent or
	// empty means the default list only; an empty block is not written. An older recorder refuses the key.
	Services *ServicesSettings `json:"services,omitempty"`
	// AutoSnapshot says on which triggers the recorder makes a small bundle by itself (autosnapshot.go). Absent means never. An
	// older recorder refuses the key (CapAutoSnapshot says whether this one reads it).
	AutoSnapshot *AutoSnapshotSettings `json:"autoSnapshot,omitempty"`
	// Summaries asks for per-minute summaries beside the finished hourly recordings (BL-1009, summary.go). Absent means
	// on (MinuteSummaries); only "minute": false switches them off, and none is built at an interval of 30 s or more. An older
	// recorder refuses the key (CapMinuteSummaries says whether this one reads it).
	Summaries *SummarySettings `json:"summaries,omitempty"`
	// Privacy says whether names and addresses of configured dependencies are recorded readable (privacy.go). Absent
	// means scrubbed. An older recorder refuses the key.
	Privacy *PrivacySettings `json:"privacy,omitempty"`
}

// ServicesSettings is the "services" block of blackbox.json.
type ServicesSettings struct {
	// Watch holds the exact short names (as sc query shows them) of services to watch on top of the default list: at most
	// 8, each 1 to 64 letters, digits or _ . $ - #, none twice ignoring case, no wildcard (BL-1008 D-2).
	Watch []string `json:"watch,omitempty"`
}

func (s ServicesSettings) validate() error {
	if len(s.Watch) > maxServiceWatch {
		return invalidf(`"services.watch" holds at most %d names`, maxServiceWatch)
	}
	for i, name := range s.Watch {
		if strings.ContainsAny(name, "*?[]") {
			return invalidf(`"services.watch" takes exact service names only, no wildcard: %q`, name)
		}
		if !safeServiceName(name) {
			return invalidf(`"services.watch" names must be 1 to %d letters, digits or _ . $ - # (the short name sc query shows)`, maxServiceNameLen)
		}
		for _, prev := range s.Watch[:i] {
			if strings.EqualFold(prev, name) {
				return invalidf(`"services.watch" lists %q twice`, name)
			}
		}
	}
	return nil
}

// DefaultLogPaths are the folders the logs catalogue looks in when blackbox.json
// names none.
func DefaultLogPaths() []string {
	return []string{`C:\inetpub\logs\LogFiles`}
}

// Default returns the settings of a new Blackbox. The name is empty: the caller
// picks one (normally the server name).
func Default() Config {
	return Config{
		Folder:          DefaultFolder,
		IntervalSeconds: DefaultIntervalSecond,
		KeepDays:        DefaultKeepDays,
		MaxGB:           DefaultMaxGB,
		MinFreePercent:  DefaultMinFreePercent,
		Port:            DefaultPort,
		Bind:            DefaultBind,
		Record:          Record{Processes: true, LogsCatalogue: true},
		LogPaths:        DefaultLogPaths(),
	}
}

// ChooseFolder returns D:\UnravisBlackbox, or C:\UnravisBlackbox when driveExists
// says there is no D: drive.
func ChooseFolder(driveExists func(root string) bool) string {
	if driveExists != nil && driveExists(`D:\`) {
		return DefaultFolder
	}
	return FallbackFolder
}

// MaxBytes is the size limit in bytes.
func (c Config) MaxBytes() int64 { return int64(c.MaxGB * (1 << 30)) }

// ErrInvalidConfig wraps every validation problem so callers can tell a bad file
// from an unreadable one.
var ErrInvalidConfig = errors.New("blackbox.json is not valid")

func invalidf(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidConfig, fmt.Sprintf(format, a...))
}

// The two refusals a person can type their way into on the Place screen. Each has a plain sentence for the page
// (PlainReason), so the page never shows a file name or a field name.
var (
	// ErrUnsafeFolder: the folder is a drive or share root or a Windows system folder.
	ErrUnsafeFolder = errors.New("the recordings folder is not safe")
	// ErrBadBind: "bind" is not an address.
	ErrBadBind = errors.New("the listen address is not an address")
)

// PlainReason is a sentence for the page when err is one of the refusals above, else "".
func PlainReason(err error) string {
	switch {
	case errors.Is(err, ErrUnsafeFolder):
		return "Choose a folder that only the Blackbox uses, such as " + DefaultFolder + ". A drive, a share root or a Windows system folder is not allowed."
	case errors.Is(err, ErrBadBind):
		return "Listens on needs an address such as 127.0.0.1, or a server name. Spaces and other symbols are not allowed."
	}
	return ""
}

var hostNameRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)
var digitsAndDotsRe = regexp.MustCompile(`^[0-9.]+$`)

// validBind says whether s can be a listen address: an IP address (v4 or v6) or a host name. Digits and dots that
// do not make an address (999.1.1.1) are refused rather than taken as a name.
func validBind(s string) bool {
	if len(s) > 253 {
		return false
	}
	if net.ParseIP(s) != nil {
		return true
	}
	if digitsAndDotsRe.MatchString(s) {
		return false
	}
	return hostNameRe.MatchString(s)
}

// BindWarning is the plain sentence to show when the status port listens beyond
// this PC (SEC-10): the read key and the recordings cross the network unencrypted,
// because the status port has no TLS. Empty for a loopback address.
func BindWarning(bind string) string {
	b := strings.ToLower(strings.TrimSpace(bind))
	if b == "" || b == "localhost" || b == "::1" || b == "[::1]" {
		return ""
	}
	if ip := net.ParseIP(b); ip != nil && ip.IsLoopback() {
		return ""
	}
	return "The Blackbox listens beyond this PC and its status port is not encrypted, so the read key and the readings can be seen on the network. " +
		"In Windows Firewall, allow this port only from the Unravis PC, or change Listens on to 127.0.0.1 and read it through the same PC."
}

// Validate checks every field and says which one is wrong. Housekeeping limits
// below their minimum are refused, not clamped: the limits cannot be turned off.
func (c Config) Validate() error {
	if c.Name == "" || len(c.Name) > maxNameLen || !nameRe.MatchString(c.Name) {
		return invalidf(`"name" must be 1 to %d letters, numbers or dashes, starting with a letter or number`, maxNameLen)
	}
	if strings.TrimSpace(c.Folder) == "" || !filepath.IsAbs(c.Folder) {
		return invalidf(`"folder" must be a full path such as %s`, DefaultFolder)
	}
	if why := unsafeFolder(c.Folder); why != "" {
		return fmt.Errorf("%w: %w", invalidf(`"folder" must be a folder of its own such as %s, not %s`, DefaultFolder, why), ErrUnsafeFolder)
	}
	switch c.IntervalSeconds {
	case 5, 15, 30, 60:
	default:
		return invalidf(`"intervalSeconds" must be 5, 15, 30 or 60`)
	}
	if c.KeepDays < 1 || c.KeepDays > maxKeepDays {
		return invalidf(`"keepDays" must be 1 to %d: housekeeping cannot be turned off`, maxKeepDays)
	}
	if c.MaxGB < minMaxGB || c.MaxGB > maxMaxGB {
		return invalidf(`"maxGB" must be %.1f to %d: housekeeping cannot be turned off`, minMaxGB, maxMaxGB)
	}
	if c.MinFreePercent < 1 || c.MinFreePercent > maxMinFree {
		return invalidf(`"minFreePercent" must be 1 to %d: housekeeping cannot be turned off`, maxMinFree)
	}
	if c.Port < 1 || c.Port > 65535 {
		return invalidf(`"port" must be 1 to 65535`)
	}
	if err := c.AutoUpdate.validate(); err != nil {
		return err
	}
	if !validBind(c.Bind) {
		return fmt.Errorf("%w: %w", invalidf(`"bind" must be an address such as 127.0.0.1 or 0.0.0.0`), ErrBadBind)
	}
	if len(c.LogPaths) > maxLogPaths {
		return invalidf(`"logPaths" may list at most %d folders`, maxLogPaths)
	}
	for _, p := range c.LogPaths {
		if !filepath.IsAbs(p) {
			return invalidf(`"logPaths" entry %q must be a full path`, p)
		}
		// The recorder runs as SYSTEM: a network share would make this PC's account
		// sign in to another machine on every scan (SEC-07).
		if strings.HasPrefix(strings.ReplaceAll(p, "/", `\`), `\\`) {
			return invalidf(`"logPaths" entry %q is a network share: list a folder on this PC instead`, p)
		}
	}
	if len(c.Targets) > maxTargets {
		return invalidf("too many targets (max %d)", maxTargets)
	}
	// Duplicates are judged the way the Windows resolver judges them: pool and
	// service names are matched case-insensitively, so "EmailSvc" and "emailsvc"
	// are one target, not two. At most 32 entries, so a pairwise scan is cheap.
	var seen []Target
	for _, target := range c.Targets {
		if target.Kind != "appPool" && target.Kind != "service" {
			return invalidf("target kind must be appPool or service")
		}
		if target.Name == "" || len(target.Name) > 128 || strings.ContainsAny(target.Name, `\/:*?"<>|`) {
			return invalidf("target name has invalid characters")
		}
		for _, r := range target.Name {
			if r < 0x20 {
				return invalidf("target name has invalid characters")
			}
		}
		for _, prev := range seen {
			if prev.Kind == target.Kind && strings.EqualFold(prev.Name, target.Name) {
				return invalidf("duplicate target")
			}
		}
		seen = append(seen, target)
	}
	if c.Probe.Enabled {
		return invalidf(`"probe.enabled" must be false: the SQL probe is not part of this release`)
	}
	if err := c.Record.validate(); err != nil {
		return err
	}
	if c.SQL != nil {
		if err := c.SQL.validate(); err != nil {
			return err
		}
	}
	if c.DiskDrives != nil {
		if err := c.DiskDrives.validate(RecordingLetter(c.Folder)); err != nil {
			return err
		}
	}
	if err := c.validateCollectors(); err != nil {
		return err
	}
	if c.Counters != nil {
		if err := c.Counters.validate(); err != nil {
			return err
		}
	}
	if c.Paths != nil {
		if err := c.Paths.validate(); err != nil {
			return err
		}
	}
	if c.Redis != nil {
		if err := c.Redis.validate(); err != nil {
			return err
		}
	}
	if c.Mongo != nil {
		if err := c.Mongo.validate(); err != nil {
			return err
		}
	}
	if c.Services != nil {
		if err := c.Services.validate(); err != nil {
			return err
		}
	}
	if c.AutoSnapshot != nil {
		if err := c.AutoSnapshot.validate(); err != nil {
			return err
		}
	}
	if err := c.Probe.validateTrust(); err != nil {
		return err
	}
	return c.Probe.validateReach()
}

// unsafeFolder says why folder must not hold recordings: a drive or share root,
// or a Windows system folder. Recordings are deleted from this folder by Remove
// and by a failed install, so it must be one only the Blackbox uses. Empty when
// the folder is fine.
func unsafeFolder(folder string) string {
	p := filepath.Clean(folder)
	rest := strings.Trim(strings.TrimPrefix(p, filepath.VolumeName(p)), `\/`)
	if rest == "" || rest == "." {
		return "a drive or share root"
	}
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '\\' || r == '/' })
	switch strings.ToLower(parts[0]) {
	case "windows", "program files", "program files (x86)", "system volume information", "$recycle.bin":
		return "a Windows system folder"
	case "users", "programdata", "documents and settings":
		if len(parts) == 1 {
			return "a Windows system folder"
		}
	}
	return ""
}

// ParseConfig reads blackbox.json text. A UTF-8 byte order mark (which
// PowerShell's Out-File adds) is ignored. Unknown fields are refused, so a typo
// cannot silently leave a limit at its default. Fields that are missing take
// their defaults, except the name, which has none.
func ParseConfig(data []byte) (Config, error) {
	c, err := parseDraft(data)
	if err != nil {
		return Config{}, err
	}
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

// LoadConfigDraft reads the file at path without checking the values. Install
// uses it so the pack's blackbox.json can leave the name empty (install then
// names the Blackbox after the computer); Install validates the result.
func LoadConfigDraft(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return parseDraft(data)
}

// ParseConfigDraft is LoadConfigDraft for bytes that were already read, so a
// caller that checked a hash of the bytes parses exactly those bytes.
func ParseConfigDraft(data []byte) (Config, error) { return parseDraft(data) }

func parseDraft(data []byte) (Config, error) {
	if len(data) > maxConfigBytes {
		return Config{}, invalidf("the file is too large")
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	c := Default()
	c.LogPaths = nil
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return Config{}, invalidf("%v", err)
	}
	if dec.More() {
		return Config{}, invalidf("unexpected text after the closing brace")
	}
	if c.LogPaths == nil {
		c.LogPaths = DefaultLogPaths()
	}
	return c, nil
}

// LoadConfig reads and validates the file at path.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return ParseConfig(data)
}

// Marshal is the text of blackbox.json: indented, with a final newline.
func (c Config) Marshal() ([]byte, error) {
	// The default level is never written (the key stays absent), whichever way it was spelled (BL-1018).
	if c.Record.ProcessScope == "top" || c.Record.ProcessScope == "top10" {
		c.Record.ProcessScope = ""
	}
	if c.Services != nil && len(c.Services.Watch) == 0 {
		c.Services = nil
	}
	if c.Privacy != nil && *c.Privacy == (PrivacySettings{}) {
		c.Privacy = nil
	}
	if c.AutoSnapshot != nil && *c.AutoSnapshot == (AutoSnapshotSettings{}) {
		c.AutoSnapshot = nil
	}
	out, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// SaveConfig validates c and writes it to path through a temporary file, so a
// crash never leaves half a file. When keepBackup is set and a valid file is
// already there, the old one is copied to path+".bak" first.
func SaveConfig(path string, c Config, keepBackup bool) error {
	if err := c.Validate(); err != nil {
		return err
	}
	data, err := c.Marshal()
	if err != nil {
		return err
	}
	if keepBackup {
		if old, err := os.ReadFile(path); err == nil {
			if _, perr := ParseConfig(old); perr == nil {
				if err := os.WriteFile(path+".bak", old, 0o644); err != nil { //nolint:gosec // same mode as the settings file; the program folder ACL protects both
					return err
				}
			}
		}
	}
	return writeFileAtomic(path, data, 0o644)
}

// writeFileAtomic writes data to a temporary file next to path, flushes it, and
// renames it over path.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}
