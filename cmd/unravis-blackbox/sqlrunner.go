package main

// sqlrunner.go is the wiring for the separate SQL service process (BBX-5-10).
//
// This code path runs ONLY inside the UnravisBlackboxSql service, as
// NT SERVICE\UnravisBlackboxSql. It writes only to o.Dir (the DACL-locked \sql
// folder), never touches the host recorder's output, opens no connection of
// its own (the runner owns the single connection), serves no HTTP, and reads
// no credentials: the SQL text lives inside internal/bbsql (C1) and nothing
// here passes SQL, parameters or error text onward (C10).
//
// Two things cannot be proven without a real server, so the owner must check
// them on a live instance before this is believed:
//   1. that the SQL service samples a local instance end to end (connect, C8
//      ceiling check, allowlisted query, decode, NDJSON append);
//   2. that host sampling stays unaffected while SQL is slow or backed off.
//      Process separation makes it true by construction here, but the
//      measurable effect needs a loaded server.

import (
	"context"
	"os"
	"slices"
	"time"

	"api-audit-explorer/internal/crashlog"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/sealedfile"
)

// sqlLocalServer is the only SQL host this build can reach. C12 keeps the
// Blackbox to the machine it runs on, so there is no host setting. BL-811 lets
// the owner name a local TCP port (probe.port) or a local named instance
// (probe.instance); both stay on this machine.
const sqlLocalServer = "(local)"

// sqlBudgetShare is the SQL folder's part of the owner's single maxGB budget.
// It is deliberately the SAME constant the host recorder uses to reserve the
// remaining share (blackbox.SQLBudgetShare), so the two writers cannot drift
// apart: host keeps max - max/share, SQL keeps max/share, and together they stay
// within one ceiling (W10-02). The folder lives under the recorder's folder but
// host housekeeping never looks inside it, so the service must bound it itself.
//
// Measured worst case with every sampler at its row cap AND maximum numeric
// width is ~319 MB a day (internal/bbsql/budget_test.go prints the figure), so
// the default 2 GB budget gives the SQL folder ~537 MB - under two days - and a
// full 168-hour window at that rate would need ~2.2 GB. The byte cap therefore
// bites before the age limit on a busy instance, oldest whole hours going first.
//
// OWNER DECISION OPEN: C13's "<2 KB per sample" is NOT met at the C6 row caps
// (a realistic filestats line is ~4.4 KB, an at-cap max-width line ~53 KB). The
// bound was not relaxed to make a test pass; it needs an explicit owner ruling.
const sqlBudgetShare = blackbox.SQLBudgetShare

// runSQLServiceLoop is the real deps.sqlRun: it runs the bbsql runner in this
// process until ctx is done. The budgets (C4), the back-off and auto-off (C7)
// and the status file shape (C11) all live inside bbsql.Runner; this function
// only points it at the locked folder, the owner's trust anchors and the
// owner's disk bounds (C13).
func runSQLServiceLoop(ctx context.Context, o sqlRunOptions) error {
	return runSQLServiceLoopWith(ctx, o, sqlLoopHooks{})
}

// Per-call seams keep panic/restart tests on the real wiring, without a SQL
// server, a service install, process-global mocks or timing-based ordering.
type sqlLoopHooks struct {
	checkFolder     func(string) error
	crashOptions    *crashlog.Options
	configureRunner func(*bbsql.Runner)
	runRunner       func(context.Context, *bbsql.Runner) error
	// unreported replaces crashlog.Unreported, so a test can prove a refused folder is never even listed.
	unreported func(string) ([]crashlog.Finished, error)
}

// sqlCrashFolder is what this start proved about the crash folder before it may touch the files in it.
type sqlCrashFolder int

const (
	// sqlCrashFolderUnchecked: the folder could not be created, so SecureDir never ran and nothing vouches for it.
	sqlCrashFolderUnchecked sqlCrashFolder = iota
	// sqlCrashFolderRefused: SecureDir refused it - a reparse point, a hard link, an untrusted owner, an unexpected child
	// or a missing right above it. Its names may lead anywhere, so it is not read.
	sqlCrashFolderRefused
	// sqlCrashFolderVerified: SecureDir proved the folder and every file in it private (or no SecureDir is set, which
	// only a test does). A capture that fails after this point (a sweep, a prune or the pending file) leaves it verified.
	sqlCrashFolderVerified
)

// sqlCrashMayScan is the one rule for touching the files: only a verified folder is listed, counted or marked. A refused
// or unchecked folder is left exactly as it is and the durable report an earlier start wrote stays unchanged.
func sqlCrashMayScan(f sqlCrashFolder) bool { return f == sqlCrashFolderVerified }

// sqlCrashPrepLine is the fixed sentence this start logs about capture preparation, or "" when nothing went wrong. A
// privacy refusal has its own sentence (it is the one an operator has to act on); every other trouble shares one. Neither
// carries a path, a name or an OS error.
func sqlCrashPrepLine(f sqlCrashFolder, captureErr error) string {
	switch {
	case f == sqlCrashFolderRefused:
		return "sql: Crash capture could not be made private."
	case captureErr != nil:
		return "sql: Could not complete crash capture preparation."
	}
	return ""
}

func runSQLServiceLoopWith(ctx context.Context, o sqlRunOptions, hooks sqlLoopHooks) error {
	// install-sql sets the folder's ACL; this process only creates it - and
	// then proves the ACL before writing anything into it.
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return err
	}
	log := o.Log
	if log == nil {
		log = func(string, ...any) {}
	}
	checkFolder := hooks.checkFolder
	if checkFolder == nil {
		checkFolder = bbsql.CheckFolderAccess
	}
	if err := checkFolder(o.Dir); err != nil {
		// The samples are wait types, counts and database ids, but ids of real
		// databases in a real shop are business data: a folder the operator
		// repointed without re-running install-sql can inherit rights that let
		// ordinary users read it. The check also proves this process IS the
		// UnravisBlackboxSql service identity (W10-11): a console or helper
		// process is refused. Refusing to start is the only honest answer, and
		// the fixed code is what reaches the event log - never a path.
		log("sql: " + bbsql.CodeFolder)
		return err
	}
	// The settings-fallback marker is written or removed only in a folder the check above accepted.
	if perr := blackbox.PublishSQLSettingsFallback(o.Config.Folder, o.FellBack); perr != nil {
		log("sql: settings-fallback-mark")
	}
	// The pending-file grace is deliberately skipped (a negative grace = none). The grace exists so a second copy that is
	// still running is not swept; here there is no second copy: the Service Control Manager refuses to start a second
	// instance of a service that is already running, and CheckFolderAccess above already refused any process that is not
	// the UnravisBlackboxSql identity. With the grace kept, an immediate SCM restart - the ordinary crash case - would
	// leave the dump unsanitized and unreported until some later start, which could be days away.
	opts := crashlog.Options{Dir: blackbox.CrashDir(o.Dir), Grace: -time.Nanosecond,
		MaxBytes:  blackbox.SQLCrashBudget(o.Config.MaxBytes() / sqlBudgetShare),
		SecureDir: blackbox.SecureSQLCrashDir, SecureFile: blackbox.SecureSQLCrashFile}
	if hooks.crashOptions != nil {
		opts = *hooks.crashOptions
		opts.Dir = blackbox.CrashDir(o.Dir)
	}
	// A refusal to make the crash folder private is a DIFFERENT fact from any other capture trouble, and it is the one an
	// operator has to act on (a stray file, a reparse point, an untrusted owner or a missing right above the folder). The
	// callback below records only what SecureDir proved; crashlog.Start calls it once, right after creating the folder, and
	// never when the folder could not be created (which leaves it unchecked).
	folder := sqlCrashFolderUnchecked
	secureDir := opts.SecureDir
	opts.SecureDir = func(dir string) error {
		if secureDir != nil {
			if err := secureDir(dir); err != nil {
				folder = sqlCrashFolderRefused
				return err
			}
		}
		folder = sqlCrashFolderVerified
		return nil
	}
	capture, captureErr := crashlog.Start(opts)
	defer capture.CloseUnlessPanic()
	if line := sqlCrashPrepLine(folder, captureErr); line != "" {
		log(line)
	}
	r := bbsql.NewRunner(o.Dir, bbsql.ConnConfig{})
	r.Log = log
	if hooks.configureRunner != nil {
		hooks.configureRunner(r)
	}
	// The scan and the report run only on a folder SecureDir proved private (review round 2). A refused folder is not
	// read, counted or renamed: a junction in its place would lead crashlog.Unreported and MarkReported to another
	// folder, and a file nobody vouched for must not become a crash. The durable report an earlier start wrote is then
	// kept unchanged by the runner's own status writes. When the folder WAS verified but the capture still failed (a
	// sweep, a prune or the pending file), the dumps an earlier start captured and sanitized are still reported: they
	// read file names and modification times only, and capture being off only means no NEW dump will be written. The
	// folder and its files are locked to SYSTEM, Administrators and the service itself, so nobody else can swap them
	// between the check and the scan.
	if sqlCrashMayScan(folder) {
		unreported := hooks.unreported
		if unreported == nil {
			unreported = crashlog.Unreported
		}
		files, err := unreported(opts.Dir)
		if err != nil {
			log("sql: Could not read previous crash reports.")
		} else if err := r.ReportCrashes(files); err != nil {
			log("sql: Could not store the previous crash report; it will be retried.")
		}
	}
	// Query text that was kept while it was on is deleted at start once it is off (names matched exactly, links never followed). It runs
	// before the login is read, so a login that cannot be read never keeps old text on disk. A failure is not fatal and logs nothing.
	// A fallback start has text off only because the settings could not be read, so it keeps what is there.
	if sqlQueryTextChars(o.Config) == 0 && !o.FellBack {
		_ = blackbox.PurgeSQLQueryText(o.Dir)
	}
	conn, err := sqlConnFor(o.Dir, o.Config.Probe, loginProtector)
	if err != nil {
		code := bbsql.CodeLoginUnreadable
		if be, ok := err.(*bbsql.Error); ok && be.Code == bbsql.CodeTrustNotThisPC { //nolint:errorlint // LoadLogin returns the package's own *Error values
			code = bbsql.CodeTrustNotThisPC // the saved certificate skip is for this PC and this service no longer sees the server as this PC
		}
		log("sql: " + code) // the fixed code only, never a path or the login
		return err
	}
	r.Conn = conn
	r.AutoStart = o.Config.SQLAutoStart()
	r.EnabledExtras = sqlEnabledExtras(o.Config)
	r.QueryTextMaxChars = sqlQueryTextChars(o.Config)
	r.QueryStore = o.Config.SQLQueryStore()
	r.ObjectNames = o.Config.SQLObjectNames()
	r.MinFreePercent, r.KeepHours, r.MaxBytes = sqlDiskBounds(o.Config)
	r.FreePercent = sqlFreePercent
	if hooks.runRunner != nil {
		return hooks.runRunner(ctx, r)
	}
	return r.Run(ctx)
}

// sqlDiskBounds resolves the C13 bounds of the SQL sample folder from the
// owner's housekeeping limits: the same free-space floor as the recorder, the
// same age window in hours, and sqlBudgetShare of the byte budget. Config
// validation already refuses zero and out-of-range values here, so there is no
// "housekeeping off" state to defend against.
func sqlDiskBounds(c blackbox.Config) (minFreePercent int, keepHours int, maxBytes int64) {
	share := c.MaxBytes() / sqlBudgetShare
	return c.MinFreePercent, c.KeepDays * 24, share - blackbox.SQLCrashBudget(share)
}

// sqlFreePercent reads the free space of the volume holding the sample folder.
// bbsql treats an error here as "no room" and writes nothing, so a volume this
// build cannot read (non-Windows) fails closed rather than unbounded.
func sqlFreePercent(path string) (float64, error) {
	info, err := blackbox.OSDisk{}.Free(path)
	if err != nil {
		return 0, err
	}
	return info.FreePercent(), nil
}

// sqlEnabledExtras is the extra sampler kinds to run on top of Standard: sql.checks when it is present, otherwise the ones the profile
// turns on plus the names in sql.extras (blackbox.Config.SQLEffectiveExtras). bbsql ignores a name no sampler knows, so a typo or a stale
// list cannot change what is sent. Standard (the default) adds nothing.
func sqlEnabledExtras(c blackbox.Config) []string { return c.SQLEffectiveExtras() }

// loginProtector is the machine-wide protector the stored login is sealed with.
// A test seam; nil-safe behaviour lives in bbsql.LoadLogin.
var loginProtector = func() (sealedfile.Protector, error) { return sealedfile.LocalMachine() }

// sqlConnFor is the connection the service uses: the stored login when one is
// saved in the locked folder, else Windows sign-in on the local instance. A
// login file that is there but cannot be read stops the service with a fixed
// error: it never falls back to Windows sign-in by surprise.
func sqlConnFor(dir string, p blackbox.Probe, prot func() (sealedfile.Protector, error)) (bbsql.ConnConfig, error) {
	base := sqlConnConfig(p)
	pr, err := prot()
	if err != nil {
		pr = nil // LoadLogin turns a missing protector into the fixed error when a login file is there
	}
	// LoadLogin alone decides: "not there" is the only answer that means Windows sign-in. A file that is there but cannot be checked or read
	// (access denied, a sharing violation, a damaged file) is an error, never a fall back.
	s, found, err := bbsql.LoadLogin(dir, pr)
	if err != nil {
		return bbsql.ConnConfig{}, err
	}
	if !found {
		return base, nil
	}
	return s.Conn(base), nil
}

// sqlConnConfig maps the probe block onto the connection settings. Empty
// anchors mean no anchor, and bbsql.Open then fails closed rather than
// accepting an unverifiable certificate. The C4 per-query budgets are not
// configurable: the runner derives them from each sampler's cadence.
//
// The port, the instance and the anchors are read from the probe block whatever
// probe.enabled says: that flag is the retired Release 1 switch (config.go
// refuses true) and plays no part in how this service connects.
func sqlConnConfig(p blackbox.Probe) bbsql.ConnConfig {
	server := sqlLocalServer
	if p.Instance != "" {
		server += `\` + p.Instance
	}
	return bbsql.ConnConfig{
		Server:                server,
		Port:                  p.Port,
		ServerCertificate:     p.ServerCertificate,
		Certificate:           p.Certificate,
		HostNameInCertificate: p.HostNameInCertificate,
	}
}

// sqlQueryTextChars is the size cap of one kept statement, or 0 when query text is off. It is nonzero only with sql.queryText set on the
// deep profile, or on any base with the Heaviest queries check (qhash) on (Config.SQLQueryText); the one value that switches the text
// sampler on in bbsql. The text also always needs qhash in the effective list, so unticking it never leaves a statement running that
// nobody ticked.
func sqlQueryTextChars(c blackbox.Config) int {
	on, n := c.SQLQueryText()
	if !on || !slices.Contains(sqlEnabledExtras(c), "qhash") {
		return 0
	}
	return n
}
