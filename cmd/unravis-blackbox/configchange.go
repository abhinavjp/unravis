package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// config set | validate | history | rollback (B5). The verbs are fixed here and in blackbox.ChangeOp: nothing a caller
// writes can name a command, a file to run or a path to open. Each change is checked, applied through the locked
// settings path, watched for a minute, and rolled back by itself if the recorder is not healthy.

const configUsage = `usage:
  unravis-blackbox config show [--json]
  unravis-blackbox config set <collector-id> on|off [--every <seconds|5m>] [--json]
  unravis-blackbox config set <collector-id> --every <seconds|5m> [--json]
  unravis-blackbox config set counters.extra add|remove "<\Object(Instance)\Counter>" [--json]
  unravis-blackbox config set services.watch add|remove "<service name>" [--json]   (the short name sc query shows; at most 8 added)
  unravis-blackbox config set probe.port <1-65535>|clear [--json]
  unravis-blackbox config set probe.instance <name>|clear [--json]
  unravis-blackbox config set probe.serverCertificate fetched|off [--json]
  unravis-blackbox config set sql.profile standard|everything|deep [--json]
  unravis-blackbox config set sql.extras add|remove <check-id> [--json]
  unravis-blackbox config set sql.queryText on|off [--json]
  unravis-blackbox config set sql.queryStore on|off [--json]    (heaviest plans of each database's Query Store, numbers only)
  unravis-blackbox config set sql.objectNames on|off [--json]   (deep profile only: the procedure or function each heavy statement belongs to. on: those names are in the recordings, so anyone who gets the files reads them)
  unravis-blackbox config set keep.days <1-365> [--json]        (example: config set keep.days 30)
  unravis-blackbox config set keep.maxGB <0.1-10000> [--json]   (example: config set keep.maxGB 3)
  unravis-blackbox config set autoSnapshot.crashDump|serviceRestart|lowDisk on|off [--json]   (make a small bundle by itself; off unless switched on)
  unravis-blackbox config set autoSnapshot.sqlBlocking on|off|<minutes, 1-120> [--json]
  unravis-blackbox config set privacy.showNames on|off [--json]   (off, the default: names and addresses of saved dependencies are kept as keyed hashes. on: they are readable in recordings, exports and support bundles, so anyone who gets those files learns which servers this one depends on)
  unravis-blackbox config set record.processScope top5|top10|top20|top50|top100|all [--json]  (all records every process: far more disk, see the note it prints)
  unravis-blackbox config validate <file> [--json]
  unravis-blackbox config history [--json]
  unravis-blackbox config rollback [--json]`

// configSub splits "config <sub> ..." into the command name, the words before the first flag, and the flags after.
func configSub(rest []string) (cmd string, words, flags []string, ok bool) {
	if len(rest) == 0 {
		return "", nil, nil, false
	}
	switch rest[0] {
	case "show", "set", "validate", "history", "rollback":
		cmd = "config-" + rest[0]
	default:
		return "", nil, nil, false
	}
	tail := rest[1:]
	i := 0
	for i < len(tail) && !strings.HasPrefix(tail[i], "-") {
		i++
	}
	return cmd, tail[:i], tail[i:], true
}

// parseEvery reads "--every": whole seconds ("60") or a short duration ("60s", "5m"). 0 means every sample. Whether the
// value is one the recorder allows is the settings check's job (Validate).
func parseEvery(v string) (int, error) {
	v = strings.TrimSpace(v)
	if n, err := strconv.Atoi(v); err == nil {
		if n < 0 {
			return 0, fmt.Errorf("--every cannot be negative")
		}
		return n, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 || d%time.Second != 0 {
		return 0, fmt.Errorf("--every must be whole seconds, or a duration such as 60s or 5m")
	}
	return int(d / time.Second), nil
}

// parseSetArgs turns the words of `config set` into one ChangeOp.
func parseSetArgs(words []string, every string) (blackbox.ChangeOp, error) {
	var op blackbox.ChangeOp
	if len(words) >= 1 && strings.HasPrefix(words[0], "probe.") {
		return parseProbeArgs(words, every)
	}
	if len(words) >= 1 && (words[0] == "sql.profile" || words[0] == "sql.queryText" || words[0] == "sql.queryStore" || words[0] == "sql.objectNames" || words[0] == "sql.extras") {
		return parseSQLSetArgs(words, every)
	}
	if len(words) >= 1 && words[0] == "record.processScope" {
		if len(words) != 2 || every != "" {
			return op, fmt.Errorf("usage: config set record.processScope top5|top10|top20|top50|top100|all")
		}
		if _, err := blackbox.ParseProcessScope(words[1]); err != nil {
			return op, fmt.Errorf("record.processScope must be one of: top5, top10, top20, top50, top100, all")
		}
		return blackbox.ChangeOp{Verb: blackbox.OpProcessScope, Scope: words[1]}, nil
	}
	if len(words) >= 1 && strings.HasPrefix(words[0], "keep.") {
		return parseKeepArgs(words, every)
	}
	if len(words) >= 1 && strings.HasPrefix(words[0], "autoSnapshot.") {
		return parseAutoSnapshotArgs(words, every)
	}
	if len(words) >= 1 && words[0] == "privacy.showNames" {
		if len(words) != 2 || every != "" || words[1] != "on" && words[1] != "off" {
			return op, errors.New("usage: config set privacy.showNames on|off")
		}
		on := words[1] == "on"
		return blackbox.ChangeOp{Verb: blackbox.OpShowNames, On: &on}, nil
	}
	if len(words) >= 1 && words[0] == "services.watch" {
		return parseServicesWatchArgs(words, every)
	}
	if len(words) >= 1 && words[0] == "counters.extra" {
		if len(words) != 3 || every != "" {
			return op, fmt.Errorf("usage: config set counters.extra add|remove \"<counter path>\"")
		}
		switch words[1] {
		case "add":
			return blackbox.ChangeOp{Verb: blackbox.OpCounterAdd, Path: words[2]}, nil
		case "remove":
			return blackbox.ChangeOp{Verb: blackbox.OpCounterRemove, Path: words[2]}, nil
		}
		return op, fmt.Errorf("counters.extra takes add or remove")
	}
	if len(words) < 1 || len(words) > 2 {
		return op, fmt.Errorf("usage: config set <collector-id> on|off [--every <seconds>]")
	}
	op = blackbox.ChangeOp{Verb: blackbox.OpCollector, ID: words[0]}
	if len(words) == 2 {
		switch words[1] {
		case "on", "off":
			v := words[1] == "on"
			op.On = &v
		default:
			return op, fmt.Errorf("say on or off")
		}
	}
	if every != "" {
		n, err := parseEvery(every)
		if err != nil {
			return op, err
		}
		op.EverySec = &n
	}
	return op, nil
}

// servicesWatchUsage is the answer to every shape of `config set services.watch` that is not add or remove with one name.
const servicesWatchUsage = `usage: config set services.watch add|remove "<service name>"`

// parseServicesWatchArgs turns "config set services.watch add|remove <name>" into one ChangeOp (BL-1008 REQ-018). The
// name is checked here with the rule of REQ-003 and again by Validate; nothing in it can name a command or a path.
func parseServicesWatchArgs(words []string, every string) (blackbox.ChangeOp, error) {
	if len(words) != 3 || every != "" || (words[1] != "add" && words[1] != "remove") {
		return blackbox.ChangeOp{}, errors.New(servicesWatchUsage)
	}
	if !blackbox.SafeServiceName(words[2]) {
		return blackbox.ChangeOp{}, errors.New(blackbox.ServiceNameSentence) //nolint:staticcheck // shown to the person as a sentence
	}
	verb := blackbox.OpServicesAdd
	if words[1] == "remove" {
		verb = blackbox.OpServicesRemove
	}
	return blackbox.ChangeOp{Verb: verb, Name: words[2]}, nil
}

// servicesWatchReport is the host's current services lists for config show; a variable so tests give a fake report.
var servicesWatchReport = blackbox.ServicesWatchReport

// servicesShowText is the services lines of `config show` (BL-1008 REQ-018, REQ-022, REQ-023): each added name with
// "found" or "added, not found on this host", and the names the 16-row cap leaves out. Names only, never a path.
func servicesShowText(cfg blackbox.Config, report func(blackbox.Config) (watched, notFound, leftOut []string, ok bool)) string {
	var added []string
	if cfg.Services != nil {
		added = cfg.Services.Watch
	}
	_, notFound, leftOut, ok := report(cfg)
	if len(added) == 0 {
		if !ok {
			return "  services.watch none added (only the default list is watched; cannot be checked on this system)\n"
		}
		return "  services.watch none added (only the default list is watched)\n" + servicesLeftOutLine(leftOut)
	}
	if !ok {
		return "  services.watch " + strings.Join(added, ", ") + " (cannot be checked on this system)\n"
	}
	marks := make([]string, 0, len(added))
	for _, name := range added {
		word := "found"
		if slices.ContainsFunc(notFound, func(n string) bool { return strings.EqualFold(n, name) }) {
			word = "added, not found on this host"
		}
		marks = append(marks, name+" "+word)
	}
	return "  services.watch " + strings.Join(marks, "; ") + "\n" + servicesLeftOutLine(leftOut)
}

func servicesLeftOutLine(leftOut []string) string {
	if len(leftOut) == 0 {
		return ""
	}
	return "  Left out because more than 16 matched: " + strings.Join(leftOut, ", ") + "\n"
}

// parseKeepArgs turns "config set keep.days <1-365>" or "config set keep.maxGB <0.1-10000>" into one ChangeOp (decision D8).
// The value is digits only, and for maxGB one point: no sign, no exponent, no NaN. The range is checked here and again by Validate.
func parseKeepArgs(words []string, every string) (blackbox.ChangeOp, error) {
	var op blackbox.ChangeOp
	switch {
	case len(words) != 2 || every != "":
		return op, fmt.Errorf("usage: config set keep.days <1-365> or keep.maxGB <0.1-10000>")
	case words[0] == "keep.days":
		n, ok := digitsOnly(words[1], 3)
		if !ok || n < 1 || n > 365 {
			return op, fmt.Errorf("keep.days must be a whole number from 1 to 365")
		}
		return blackbox.ChangeOp{Verb: blackbox.OpKeepDays, KeepDays: int(n)}, nil
	case words[0] == "keep.maxGB":
		v := words[1]
		whole, frac, _ := strings.Cut(v, ".")
		if len(v) > 12 || strings.Count(v, ".") > 1 || (strings.Contains(v, ".") && frac == "") ||
			whole == "" || strings.Trim(whole+frac, "0123456789") != "" {
			return op, fmt.Errorf("keep.maxGB must be a number from 0.1 to 10000, such as 3 or 3.5")
		}
		g, err := strconv.ParseFloat(v, 64)
		if err != nil || g < 0.1 || g > 10000 {
			return op, fmt.Errorf("keep.maxGB must be a number from 0.1 to 10000, such as 3 or 3.5")
		}
		return blackbox.ChangeOp{Verb: blackbox.OpKeepMaxGB, MaxGB: g}, nil
	}
	return op, fmt.Errorf("that setting cannot be changed with config set")
}

// autoSnapshotKeys are the setting names of the automatic snapshot triggers (BL-697).
var autoSnapshotKeys = map[string]string{
	"autoSnapshot.crashDump": blackbox.AutoCrashDump, "autoSnapshot.serviceRestart": blackbox.AutoServiceRestart,
	"autoSnapshot.lowDisk": blackbox.AutoLowDisk, "autoSnapshot.sqlBlocking": blackbox.AutoSQLBlocking,
}

// parseAutoSnapshotArgs turns "config set autoSnapshot.<trigger> on|off" into one ChangeOp; SQL blocking also takes the minutes.
func parseAutoSnapshotArgs(words []string, every string) (blackbox.ChangeOp, error) {
	trigger := autoSnapshotKeys[words[0]]
	if trigger == "" || len(words) != 2 || every != "" {
		return blackbox.ChangeOp{}, fmt.Errorf("usage: config set autoSnapshot.crashDump|serviceRestart|lowDisk on|off, or autoSnapshot.sqlBlocking on|off|<minutes, 1-120>")
	}
	op := blackbox.ChangeOp{Verb: blackbox.OpAutoSnapshot, Trigger: trigger}
	on := words[1] != "off"
	op.On = &on
	if words[1] == "on" || words[1] == "off" {
		return op, nil
	}
	n, ok := digitsOnly(words[1], 3)
	if trigger != blackbox.AutoSQLBlocking {
		return blackbox.ChangeOp{}, fmt.Errorf("say on or off")
	}
	if !ok || n < 1 || n > 120 {
		return blackbox.ChangeOp{}, fmt.Errorf("autoSnapshot.sqlBlocking takes on, off or a whole number of minutes from 1 to 120")
	}
	op.Minutes = int(n)
	return op, nil
}

// autoSnapshotShowText is the line of config show for the automatic snapshots.
func autoSnapshotShowText(cfg blackbox.Config) string {
	on := cfg.AutoSnapshotOn()
	if len(on) == 0 {
		return "  autoSnapshot off\n"
	}
	line := "  autoSnapshot on for " + strings.Join(on, ", ")
	if slices.Contains(on, blackbox.AutoSQLBlocking) {
		line += fmt.Sprintf(" (blocked for %d minutes)", cfg.AutoSnapshotBlockingMinutes())
	}
	return line + "\n"
}

// processScopeNote is added to the answer of record.processScope when not top10: what it costs, in the numbers measured on a PC with about 650 programs.
func processScopeNote(scope string) string {
	return blackbox.ProcessScopeCostWords(scope) + " Go back with `config set record.processScope top10`."
}

// digitsOnly reads 1 to maxLen ASCII digits and nothing else.
func digitsOnly(v string, maxLen int) (int64, bool) {
	if v == "" || len(v) > maxLen || strings.Trim(v, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	return n, err == nil
}

// keepDaysNote is added to the answer of keep.days. It uses the new value only, never a path.
func keepDaysNote(maxGB float64) string {
	g := blackbox.FormatGB(maxGB)
	return "History is also capped at " + g + " GB; if that fills first, the oldest hours go first. " +
		"Check with `unravis blackbox coverage` (retention.limitedBy)."
}

// changesSQLService is true for the changes the SQL service reads at its start: the probe settings and every sql.* key.
func changesSQLService(op blackbox.ChangeOp) bool {
	switch op.Verb {
	case blackbox.OpSQLProfile, blackbox.OpSQLQueryText, blackbox.OpSQLQueryStore, blackbox.OpSQLObjectNames, blackbox.OpSQLExtraAdd, blackbox.OpSQLExtraRemove:
		return true
	case blackbox.OpCollector:
		return strings.HasPrefix(op.ID, "sql.")
	}
	return strings.HasPrefix(op.Verb, "probe-")
}

// sqlShowText is the SQL lines of `config show`: the profile, the extra checks, whether query text is kept and whether Query Store is read.
func sqlShowText(cfg blackbox.Config) string {
	extras, extrasKey := "none", "sql.extras"
	if cfg.SQL != nil && len(cfg.SQL.Extras) > 0 {
		extras = strings.Join(cfg.SQL.Extras, ", ")
	}
	if cfg.SQL != nil && cfg.SQL.Checks != nil { // an explicit list replaces the profile's extras
		extrasKey, extras = "sql.checks", "none"
		if len(cfg.SQL.Checks) > 0 {
			extras = strings.Join(cfg.SQL.Checks, ", ")
		}
	}
	counters := ""
	if fields, restricted := cfg.SQLHostCounterFields(); restricted {
		list := "none"
		if len(fields) > 0 {
			list = strings.Join(fields, ", ")
		}
		counters = "  sql.hostCounters " + list + "\n"
		var off []string // R-22: the added counters a saved list leaves out, named so the owner can add them
		for _, name := range blackbox.SQLHostExtraCounterNames() {
			if !slices.Contains(fields, name) {
				off = append(off, name)
			}
		}
		if len(off) > 0 {
			counters += "  sql.hostCounters not read (add a name to the list to read it): " + strings.Join(off, ", ") + "\n"
		}
	}
	text := "off"
	if on, _ := cfg.SQLQueryText(); on {
		text = "on"
	}
	store := "off"
	if cfg.SQLQueryStore() {
		store = "on"
	}
	names := "off"
	if cfg.SQLObjectNames() {
		names = "on"
	}
	warning := ""
	if cfg.SQLHeavyOutsideDeep() {
		warning = "  " + blackbox.SQLHeavyWarning + "\n"
	}
	port, instance := "default", "default"
	if cfg.Probe.Port > 0 {
		port = strconv.Itoa(cfg.Probe.Port)
	}
	if cfg.Probe.Instance != "" {
		instance = cfg.Probe.Instance
	}
	return fmt.Sprintf("  sql.profile %s, %s %s, sql.queryText %s, sql.queryStore %s, sql.objectNames %s\n", cfg.SQLProfileName(), extrasKey, extras, text, store, names) + counters + warning +
		fmt.Sprintf("  sql.connect port %s, instance %s, server certificate pin %s, CA certificate %s\n",
			port, instance, yesNoWord(cfg.Probe.ServerCertificate != ""), yesNoWord(cfg.Probe.Certificate != ""))
}

func yesNoWord(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func parseSQLSetArgs(words []string, every string) (blackbox.ChangeOp, error) {
	if words[0] == "sql.extras" {
		if len(words) != 3 || every != "" || (words[1] != "add" && words[1] != "remove") {
			return blackbox.ChangeOp{}, fmt.Errorf("use config set sql.extras add|remove <check-id>")
		}
		verb := blackbox.OpSQLExtraAdd
		if words[1] == "remove" {
			verb = blackbox.OpSQLExtraRemove
		}
		return blackbox.ChangeOp{Verb: verb, Extra: words[2]}, nil
	}
	if len(words) != 2 || every != "" {
		return blackbox.ChangeOp{}, fmt.Errorf("use config set sql.profile standard|everything|deep, sql.extras add|remove <check-id>, sql.queryText on|off, sql.queryStore on|off or sql.objectNames on|off")
	}
	switch words[0] {
	case "sql.profile":
		return blackbox.ChangeOp{Verb: blackbox.OpSQLProfile, Profile: words[1]}, nil
	case "sql.queryText":
		return blackbox.ChangeOp{Verb: blackbox.OpSQLQueryText, QueryText: words[1]}, nil
	case "sql.queryStore":
		return blackbox.ChangeOp{Verb: blackbox.OpSQLQueryStore, QueryStore: words[1]}, nil
	case "sql.objectNames":
		return blackbox.ChangeOp{Verb: blackbox.OpSQLObjectNames, ObjectNames: words[1]}, nil
	default:
		return blackbox.ChangeOp{}, fmt.Errorf("that SQL setting cannot be changed with config set")
	}
}

func historyText(h blackbox.ConfigHistory) string {
	var b strings.Builder
	if !h.Verified {
		fmt.Fprintf(&b, "WARNING: the change history does not verify (%s). Changes are refused until an administrator looks at it.\n", h.Problem)
	}
	if h.Pending {
		b.WriteString("A change is being checked, or did not finish. The next change command finishes it.\n")
	}
	if len(h.Lines) == 0 {
		b.WriteString("No changes have been made with this command.\n")
	}
	for _, l := range h.Lines {
		fmt.Fprintf(&b, "%3d  %s  %-11s  %s\n", l.Seq, l.At.Format("2006-01-02 15:04:05Z"), cleanText(l.Result, 20), cleanText(l.Detail, 160))
	}
	return strings.TrimRight(b.String(), "\n")
}

// cleanText keeps printable text only and cuts it, so a forged audit line cannot put control characters on a screen.
func cleanText(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
	return blackbox.CutText(s, max)
}

const validateMaxBytes = 1 << 20

// validateFile reads a settings file for `config validate`. It runs as an administrator or SYSTEM, so it opens only an
// ordinary file on a local drive: no network path, device name, pipe, link or junction, and nothing larger than a
// settings file. Every failure to read says the same sentence, so the answer tells nobody what exists on the disk.
func validateFile(path string) (blackbox.Config, error) {
	bad := fmt.Errorf("That file cannot be read as Blackbox settings. Give the full path of an ordinary settings file on this PC: %w", blackbox.ErrInvalidConfig) //nolint:staticcheck // shown to the person as a sentence
	if !validatePathAllowed(path) {
		return blackbox.Config{}, bad
	}
	fi, err := os.Lstat(path) //nolint:gosec // path rules checked above: absolute, fixed local drive, no link in any parent
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > validateMaxBytes {
		return blackbox.Config{}, bad
	}
	f, err := os.Open(path) //nolint:gosec // checked above: absolute, local, regular, small
	if err != nil {
		return blackbox.Config{}, bad
	}
	defer func() { _ = f.Close() }()
	if fi2, err := f.Stat(); err != nil || !fi2.Mode().IsRegular() || !os.SameFile(fi, fi2) {
		return blackbox.Config{}, bad
	}
	data, err := io.ReadAll(io.LimitReader(f, validateMaxBytes+1))
	if err != nil || len(data) > validateMaxBytes {
		return blackbox.Config{}, bad
	}
	draft, err := blackbox.ParseConfigDraft(data)
	if err != nil {
		// Not settings at all (or an unknown field): no detail, so a non-settings file is not echoed back.
		return blackbox.Config{}, fmt.Errorf("That file is not valid Blackbox settings: %w", blackbox.ErrInvalidConfig) //nolint:staticcheck // shown to the person as a sentence
	}
	if err := draft.Validate(); err != nil {
		return blackbox.Config{}, fmt.Errorf("%s: %w", cleanText(err.Error(), 200), blackbox.ErrInvalidConfig)
	}
	return draft, nil
}

// parseProbeArgs turns "config set probe.port|probe.instance|probe.serverCertificate <value>" into one ChangeOp (BL-811). These are the only
// SQL reach settings a command may change: the host is always this PC, and the certificate is only ever the file sql-fetch-cert wrote, so there
// is no way to name a path or a server here.
func parseProbeArgs(words []string, every string) (blackbox.ChangeOp, error) {
	var op blackbox.ChangeOp
	if len(words) != 2 || every != "" {
		return op, fmt.Errorf("usage: config set probe.port <1-65535>|clear, probe.instance <name>|clear or probe.serverCertificate fetched|off")
	}
	switch words[0] {
	case "probe.port":
		if words[1] == "clear" {
			return blackbox.ChangeOp{Verb: blackbox.OpProbePort}, nil
		}
		n, err := strconv.Atoi(words[1])
		if err != nil || n < 1 || n > 65535 {
			return op, fmt.Errorf("probe.port must be a number from 1 to 65535, or clear")
		}
		return blackbox.ChangeOp{Verb: blackbox.OpProbePort, Port: n}, nil
	case "probe.instance":
		if words[1] == "clear" {
			return blackbox.ChangeOp{Verb: blackbox.OpProbeInstance}, nil
		}
		return blackbox.ChangeOp{Verb: blackbox.OpProbeInstance, Instance: words[1]}, nil
	case "probe.serverCertificate":
		if words[1] != blackbox.ProbeCertFetched && words[1] != blackbox.ProbeCertOff {
			return op, fmt.Errorf("probe.serverCertificate takes fetched or off")
		}
		return blackbox.ChangeOp{Verb: blackbox.OpProbeCert, Cert: words[1]}, nil
	}
	return op, fmt.Errorf("that setting cannot be changed with config set")
}

// restartSQLAfterSettingChange reloads settings that affect the SQL service. The service reads blackbox.json at startup,
// independently of the host recorder. A running SQL service is stopped and started with enable-sql's checks, which also
// clear the auto-off latch. A stopped or uninstalled service reads the settings at its next start. The returned note
// reports the restart outcome for the already saved and audited change.
func restartSQLAfterSettingChange(d deps, configPath string) (restarted bool, note string) {
	restarted, note = restartSQLRunning(d, configPath)
	// Query text that is now off is deleted whether or not the SQL service runs, so a stopped or latched service never leaves it on disk.
	if abs, aerr := filepath.Abs(configPath); aerr == nil {
		if cfg, lerr := loadInstalledConfig(abs); lerr == nil {
			if on, _ := cfg.SQLQueryText(); !on && blackbox.PurgeSQLQueryText(blackbox.SQLDataDir(cfg.Folder)) != nil {
				note = strings.TrimSpace(note + " " + blackbox.SQLTextNotDeleted)
			}
		}
	}
	return restarted, note
}

func restartSQLRunning(d deps, configPath string) (restarted bool, note string) {
	if d.sqlMgr == nil || d.sqlMgr.Svc == nil {
		return false, "The SQL service was not restarted. Run enable-sql to use the new setting."
	}
	st, err := d.sqlMgr.Svc.State(blackbox.SQLServiceName)
	if err != nil {
		return false, "The SQL service could not be read, so it was not restarted. Run enable-sql to use the new setting."
	}
	if st != blackbox.SvcRunning && st != blackbox.SvcStartPending {
		return false, "The SQL service is not running. The new setting is used the next time it starts (enable-sql)."
	}
	abs, err := filepath.Abs(configPath)
	if err != nil {
		return false, "The SQL service was not restarted. Run enable-sql to use the new setting."
	}
	cfg, err := loadInstalledConfig(abs)
	if err != nil {
		return false, "The SQL service was not restarted. Run enable-sql to use the new setting."
	}
	if err := stopSQLService(d, 30*time.Second); err != nil {
		return false, "The SQL service did not stop, so it was not restarted. Run enable-sql to use the new setting."
	}
	reason, err := enableSQLChecked(d, cfg, abs)
	if err != nil {
		return false, "The SQL service was stopped but could not be started again. Run enable-sql."
	}
	if reason != "" {
		return false, "The SQL service was restarted but stopped again. Run unravis-blackbox doctor and read the SQL checks; the Windows Application log (source UnravisBlackboxSql) has the reason."
	}
	return true, "The SQL service was restarted so it uses the new setting."
}

// probeReachDiffers is true when a roll-back changed what the SQL service connects to (port, instance or the pinned certificate).
func probeReachDiffers(a, b blackbox.Probe) bool {
	return a.Port != b.Port || a.Instance != b.Instance || a.ServerCertificate != b.ServerCertificate
}

// listDiffers compares two optional lists: absent (nil) and empty are different settings, because none ticked is not the same as not chosen.
func listDiffers(a, b []string) bool { return (a == nil) != (b == nil) || !slices.Equal(a, b) }

// sqlSettingsDiffer compares SQL blocks using the effective profile and zero defaults for an absent block.
func sqlSettingsDiffer(a, b *blackbox.SQLSettings) bool {
	var zero blackbox.SQLSettings
	if a == nil {
		a = &zero
	}
	if b == nil {
		b = &zero
	}
	return (blackbox.Config{SQL: a}).SQLProfileName() != (blackbox.Config{SQL: b}).SQLProfileName() || a.QueryText != b.QueryText || a.QueryStore != b.QueryStore ||
		a.QueryTextMaxChars != b.QueryTextMaxChars || !slices.Equal(a.Extras, b.Extras) ||
		listDiffers(a.Checks, b.Checks) || listDiffers(a.HostCounters, b.HostCounters)
}
