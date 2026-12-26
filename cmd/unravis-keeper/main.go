// Command unravis-keeper is the Unravis Key Keeper (P14): a small Windows service that holds saved SQL Server passwords, saved MongoDB
// link passwords and Blackbox read keys, and does the work that needs them (the fixed checks, the keyed Blackbox reads and the MongoDB
// audit sources opened from saved links) on behalf of Unravis, over a local named pipe. It never hands a secret back, except the one
// narrow Blackbox SQL set-up hand-over (internal/keeper: sql.handover.*), which gives a saved login once, from memory, to an elevated
// set-up helper in the same Windows session as the person who asked (a non-elevated caller is refused).
//
// It installs nothing. The installer registers it as a service (P14 installer work); on a developer PC "unravis-keeper console" runs the
// same thing in the foreground with the keeper folder taken from UNRAVIS_KEEPER_DIR, for trying it by hand.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/redisconn"
	"api-audit-explorer/internal/sealedfile"
	"api-audit-explorer/internal/sqlconn"
	"api-audit-explorer/internal/store"
)

// ServiceName is the Windows service name the installer registers.
const ServiceName = keeper.ServiceName

var version = "dev"

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
)

// deps are the outside world, replaced in tests.
type deps struct {
	getenv    func(string) string
	protector func() (sealedfile.Protector, error)
	listen    func(name string) (keeper.Listener, error)
	runner    func() keeper.Runner
	// trust checks the shared folder against the installer's record (datadir.TrustSharedFolder); fake in tests.
	trust func(root string) error
}

func realDeps() deps {
	return deps{
		getenv:    os.Getenv,
		protector: sealedfile.CurrentUser, // the keeper's own service account: nobody else can open its files
		listen:    func(name string) (keeper.Listener, error) { return keeper.ListenPipe(name, keeper.PipeListenOptions{}) },
		runner:    func() keeper.Runner { return keeper.NewRealRunner() },
		trust:     datadir.TrustInstalled,
	}
}

// checkRoot refuses to start in a shared folder the installer did not make: one moved there, copied, or replaced, or one with no
// installer record (the same check Unravis makes before it uses the folder). The keeper's files and audit log live in <shared
// folder>\keeper. A folder named by UNRAVIS_KEEPER_DIR or UNRAVIS_DATA_DIR (developer PCs, tests) is the operator's choice and is not
// checked.
func checkRoot(d deps, dir string) error {
	if d.getenv(datadir.EnvKeeperDir) != "" || d.getenv(datadir.EnvDataDir) != "" {
		return nil
	}
	root := filepath.Dir(dir)
	if d.trust == nil {
		return fmt.Errorf("%s cannot be checked", root)
	}
	if err := d.trust(root); err != nil {
		if errors.Is(err, datadir.ErrNotShared) {
			return fmt.Errorf("%s is missing; the Unravis installer makes it", root)
		}
		return fmt.Errorf("the shared folder is not trusted: %w", err)
	}
	return nil
}

// keeperFiles are the keeper's own files in its folder.
type keeperFiles struct {
	SQL, Mongo, BB, Redis, Policy, Log string
}

func filesIn(dir string) keeperFiles {
	return keeperFiles{
		SQL:    filepath.Join(dir, "sqlconnections.dat"),
		Mongo:  filepath.Join(dir, "connections.dat"),
		BB:     filepath.Join(dir, "blackboxes.dat"),
		Redis:  filepath.Join(dir, "redisconnections.dat"),
		Policy: filepath.Join(dir, "opspolicy.dat"),
		Log:    filepath.Join(dir, "audit.log"),
	}
}

// stopLimit is how long a stop waits for calls that still run. A test shortens it.
var stopLimit = blackbox.ServiceStopLimit

// serveService is serve for the Windows service: a call that does not end after a stop is left behind (BL-1552); the process exits
// right after.
func serveService(ctx context.Context, d deps, dir, pipe string, logf func(string, ...any), ready func()) error {
	ended, err := blackbox.EndRun(ctx, stopLimit, func() error { return serve(ctx, d, dir, pipe, logf, ready) })
	if !ended && logf != nil {
		logf("stop-forced: a call did not end in time")
	}
	return err
}

// serve opens the keeper's stores and answers on the pipe until ctx ends. ready (optional) is called once, when the pipe is open and
// every operation is registered.
func serve(ctx context.Context, d deps, dir, pipe string, logf func(string, ...any), ready func()) error {
	if dir == "" {
		return errors.New("no keeper folder")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("keeper folder: %w", err)
	}
	p, err := d.protector()
	if err != nil {
		return fmt.Errorf("sealing is not available: %w", err)
	}
	f := filesIn(dir)
	sql, err := sqlconn.New(f.SQL, p)
	if err != nil {
		return err
	}
	mongo, err := history.New(f.Mongo, p)
	if err != nil {
		return err
	}
	bb, err := bbsaved.New(f.BB, p)
	if err != nil {
		return err
	}
	redis, err := redisconn.New(f.Redis, p)
	if err != nil {
		return err
	}
	l, err := d.listen(pipe)
	if err != nil {
		return fmt.Errorf("pipe: %w", err)
	}
	audit := keeper.NewAuditLog(f.Log, 0)
	defer audit.Flush()
	s := keeper.NewServer(keeper.ServerOptions{
		Log:     audit,
		Limiter: keeper.NewRateLimiter(nil, 0),
	})
	// Older keepers wrote a saved SQL login to a temp file for the set-up helper (RV-SEC-2 replaced that with a hand-over in memory). Any such
	// file an old run left behind is removed before anything else is served. Only the count is logged, never a name or content.
	if n := blackbox.SweepSQLLoginFiles(""); n > 0 && logf != nil {
		logf("Removed %d leftover SQL login file(s) an older key keeper had left in its temp folder.", n)
	}
	// The audit sources opened from saved MongoDB links (P14b) run on the same repository Unravis uses, with its default limits.
	hosted := keeper.NewAuditHost(func() keeper.HostedRepo { return store.New() })
	defer hosted.Close()
	policy := keeper.NewOpsPolicy(f.Policy, p)
	(&keeper.Backend{SQL: sql, Redis: redis, Mongo: mongo, BB: bb, Runner: d.runner(), Audit: hosted, Policy: policy, OpsCaller: keeper.NewOpsCaller(keeper.NewWindowsOpsOS()), OpsLogin: opsLoginCheck}).Register(s)
	if logf != nil {
		logf("Unravis Key Keeper %s is answering on %s", version, pipe)
	}
	if ready != nil {
		ready()
	}
	checked := make(chan struct{})
	go func() {
		defer close(checked)
		checkSaved(logf, []savedFile{
			{"SQL Server connections", func() error { _, err := sql.List(); return err }},
			{"MongoDB connections", func() error { _, err := mongo.List(); return err }},
			{"Blackbox list", func() error { _, err := bb.List(); return err }},
			{"Redis connections", func() error { _, err := redis.List(); return err }},
			{"database access marks", func() error { _, _, err := policy.Marks(); return err }},
		})
	}()
	defer func() { <-checked }()
	err = s.Serve(ctx, l)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

// savedFile is one saved file of the keeper, by the words the event log uses for it.
type savedFile struct {
	name string
	read func() error
}

// checkSaved opens every saved file once at the start and logs each that cannot be read, so a damaged one is known before somebody needs
// a password from it (BL-1561). It changes no file and never stops the keeper: the other files still work. Fixed words only, never a
// path, a name or the cause.
func checkSaved(logf func(string, ...any), files []savedFile) {
	if logf == nil {
		return
	}
	for _, f := range files {
		switch err := f.read(); {
		case err == nil:
		case errors.Is(err, sqlconn.ErrCorrupt), errors.Is(err, history.ErrCorrupt), errors.Is(err, bbsaved.ErrCorrupt), errors.Is(err, redisconn.ErrCorrupt):
			logf("saved-file-damaged: the saved %s cannot be opened (damaged, or sealed for another account). The file was left as it is.", f.name)
		default:
			logf("saved-file-unavailable: the saved %s could not be read at the start. The file was left as it is.", f.name)
		}
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Unravis Key Keeper "+version)
	fmt.Fprintln(w, "  unravis-keeper console   answer on the keeper pipe in this window (developer PCs; Ctrl+C stops)")
	fmt.Fprintln(w, "  unravis-keeper version")
	fmt.Fprintln(w, "The installer runs it as the Windows service "+ServiceName+". This program never installs anything itself.")
}

func run(args []string, stdout, stderr io.Writer, d deps) int {
	if len(args) == 0 {
		usage(stderr)
		return exitUsage
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, version)
		return exitOK
	case "console":
		fs := flag.NewFlagSet("console", flag.ContinueOnError)
		fs.SetOutput(stderr)
		if err := fs.Parse(args[1:]); err != nil {
			return exitUsage
		}
		dir, pipe := datadir.KeeperDefault(d.getenv)
		if err := checkRoot(d, dir); err != nil {
			fmt.Fprintln(stderr, "The key keeper did not start:", err)
			return exitFail
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		logf := func(f string, a ...any) { fmt.Fprintf(stdout, f+"\n", a...) }
		if err := serve(ctx, d, dir, pipe, logf, nil); err != nil {
			fmt.Fprintln(stderr, "The key keeper stopped:", err)
			return exitFail
		}
		return exitOK
	case "help", "-h", "--help", "/?":
		usage(stdout)
		return exitOK
	default:
		usage(stderr)
		return exitUsage
	}
}

func main() {
	d := realDeps()
	if handled, code := serviceEntry(os.Args[1:], d); handled {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, d))
}
