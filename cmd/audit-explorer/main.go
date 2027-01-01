package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	explorer "api-audit-explorer"
	"api-audit-explorer/internal/aireadable"
	"api-audit-explorer/internal/applog"
	"api-audit-explorer/internal/audit"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/dbhealth"
	"api-audit-explorer/internal/instance"
	"api-audit-explorer/internal/ledger"
	"api-audit-explorer/internal/locator"
	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/pipesrv"
	"api-audit-explorer/internal/power"
	"api-audit-explorer/internal/sealedfile"
	"api-audit-explorer/internal/server"
	"api-audit-explorer/internal/store"
	"api-audit-explorer/internal/tray"
	"api-audit-explorer/internal/update"
	"api-audit-explorer/internal/version"
)

const (
	// defaultPort 0 lets the OS choose a free loopback port, so no other local
	// process can claim a well-known port before the dashboard starts. The real
	// address is printed and written to the session file for --mcp.
	defaultPort      = 0
	httpReadTimeout  = 35 * time.Second
	httpWriteTimeout = httpReadTimeout + max(audit.OperationTimeout, dbhealth.LaneRunTimeout) + 10*time.Second
)

// stdout is where --version prints. Tests swap it.
var stdout io.Writer = os.Stdout

func main() {
	// The console shim comes first: a windowless build has no console until it
	// attaches to its parent's, and stdout was captured before that.
	attachParentConsole()
	stdout = os.Stdout
	err := run(os.Args[1:], os.Getenv)
	// run has returned: its cleanup (session file, server, tray icon) is done, so
	// an end-session handler waiting on runDone can let Windows go on.
	close(runDone)
	if err != nil {
		reportFatal(err)
	}
}

// runFlags is the parsed and validated command line.
type runFlags struct {
	demo                bool
	port                int
	noBrowser           bool
	mcp                 bool
	mcpAllowIdentifiers bool
	allowBroadScans     bool
	docsExaminedBudget  int64
	version             bool
	quit                bool
	checkUpdate         bool
	prunePulledDryRun   bool
	background          bool
	pipeServer          bool
	pipeOnly            bool
	portSet             bool
	loopback            bool
	ownerSet            bool
	owner               string // --owner: what hello says of this owner ("" means app)
}

// parseFlags parses and validates the command line. Every privacy and
// live-source switch defaults to off.
func parseFlags(args []string) (runFlags, error) {
	var f runFlags
	flags := flag.NewFlagSet("unravis", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.BoolVar(&f.demo, "demo", false, "run with deterministic illustrative data")
	flags.IntVar(&f.port, "port", defaultPort, "loopback HTTP port; 0 (the default) chooses an available port. With --mcp, the running dashboard's port (by default read from its session file)")
	flags.BoolVar(&f.noBrowser, "no-browser", false, "do not open the local dashboard")
	flags.BoolVar(&f.mcp, "mcp", false, "serve read-only MCP over stdio, using the dashboard already running for this user (found through its session file)")
	flags.BoolVar(&f.mcpAllowIdentifiers, "mcp-allow-identifiers", false, "with --mcp: let MCP return user ids, user agents and IP addresses, and filter on them, URLs and audit ids (off by default, demo included)")
	flags.BoolVar(&f.allowBroadScans, "allow-broad-scans", false, "dashboard only: allow checks that read every record in a window on a live source (off by default)")
	flags.Int64Var(&f.docsExaminedBudget, "docs-examined-budget", 0, "dashboard only: cap on records examined per query; 0 leaves it unset")
	flags.BoolVar(&f.version, "version", false, "print the version and exit")
	flags.BoolVar(&f.quit, "quit", false, "ask the running Unravis to quit")
	flags.BoolVar(&f.checkUpdate, "check-update", false, "check the signed update feed once, print the answer as one line of JSON and exit (0 = latest or newer available, 2 = could not check); keeps no state")
	flags.BoolVar(&f.prunePulledDryRun, "prune-pulled-dry-run", false, "list the pulled server files the cleanup would remove (older than 14 days and not used by a saved Blackbox) and why each is kept or removed; deletes nothing and exits")
	flags.BoolVar(&f.background, "background", false, "start in the tray without opening a browser; used by start at sign-in")
	flags.BoolVar(&f.pipeServer, "pipe-server", false, "serve the dashboard over two secured named pipes (ui and ag) and open no TCP port unless --loopback is also given (Windows)")
	flags.BoolVar(&f.pipeOnly, "pipe-only", false, "like --pipe-server, and never opens a TCP port or writes a session file; used by the desktop shell (Windows)")
	flags.BoolVar(&f.loopback, "loopback", false, "with --pipe-server: also keep the loopback listener and the session file, as browser mode does")
	flags.StringVar(&f.owner, "owner", "", "with --pipe-server or --pipe-only: who owns this copy, headless or shell (the command line reads it in hello; headless is the one 'unravis app stop' may stop)")
	if err := flags.Parse(args); err != nil {
		return runFlags{}, err
	}
	flags.Visit(func(x *flag.Flag) {
		f.portSet = f.portSet || x.Name == "port"
		f.ownerSet = f.ownerSet || x.Name == "owner"
	})
	if f.version {
		// Asking for the version wins over every other flag, so it never fails on them.
		return runFlags{version: true}, nil
	}
	if flags.NArg() != 0 {
		return runFlags{}, fmt.Errorf("unexpected positional arguments")
	}
	if f.quit && flags.NFlag() > 1 {
		return runFlags{}, fmt.Errorf("--quit cannot be combined with other options")
	}
	if f.prunePulledDryRun && flags.NFlag() > 1 {
		return runFlags{}, fmt.Errorf("--prune-pulled-dry-run cannot be combined with other options")
	}
	if f.checkUpdate && flags.NFlag() > 1 {
		return runFlags{}, fmt.Errorf("--check-update cannot be combined with other options")
	}
	if f.background && hostOS != "windows" {
		return runFlags{}, fmt.Errorf("--background is only available on Windows")
	}
	if f.background && f.noBrowser {
		return runFlags{}, fmt.Errorf("--background and --no-browser cannot be combined")
	}
	if f.background && f.mcp {
		return runFlags{}, fmt.Errorf("--background starts the dashboard; do not combine it with --mcp")
	}
	if err := checkPipeFlags(f); err != nil {
		return runFlags{}, err
	}
	if f.port < 0 || f.port > 65535 {
		return runFlags{}, fmt.Errorf("port must be between 0 and 65535")
	}
	if f.mcpAllowIdentifiers && !f.mcp {
		return runFlags{}, fmt.Errorf("--mcp-allow-identifiers is only valid with --mcp")
	}
	if f.docsExaminedBudget < 0 {
		return runFlags{}, fmt.Errorf("--docs-examined-budget must not be negative")
	}
	if f.mcp {
		if f.demo {
			return runFlags{}, fmt.Errorf("--mcp connects to an existing dashboard; do not combine it with --demo")
		}
		if f.allowBroadScans || f.docsExaminedBudget != 0 {
			return runFlags{}, fmt.Errorf("--allow-broad-scans and --docs-examined-budget configure the dashboard; do not combine them with --mcp")
		}
	}
	return f, nil
}

// storeOptions turns the dashboard flags into store options.
func storeOptions(f runFlags) []store.Option {
	return []store.Option{store.WithBroadScans(f.allowBroadScans), store.WithDocsExaminedBudget(f.docsExaminedBudget)}
}

// run is the whole program after the command line is parsed. Each step is a small named function below; run keeps their order and the
// defers that undo them (they run last-in first-out, so the session file goes before the server, the server before the stores).
func run(args []string, getenv func(string) string) error {
	if len(args) > 0 && args[0] == aireadable.Flag {
		if code := runAIReadableHelper(args[1:], keeperPipeCall, confirmBox); code != 0 {
			exitProcess(code)
		}
		return nil
	}
	f, err := parseFlags(args)
	if err != nil {
		return err
	}
	if f.version {
		_, err := fmt.Fprintln(stdout, version.String())
		return err
	}
	if f.quit {
		if code := runQuit(os.Stderr, quitSignal); code != 0 {
			exitProcess(code)
		}
		return nil
	}
	if f.checkUpdate {
		if code := runCheckUpdate(stdout, os.Stderr, checkUpdateTimeout); code != 0 {
			exitProcess(code)
		}
		return nil
	}
	if f.prunePulledDryRun {
		if code := runPrunePulledDryRun(stdout, os.Stderr, getenv, time.Now()); code != 0 {
			exitProcess(code)
		}
		return nil
	}
	demoCfg, demoNotes, err := demoEnv(f.demo, getenv, time.Now())
	if err != nil {
		return err
	}
	for _, note := range demoNotes {
		log.Print(note)
	}
	// A real run (not --version, --quit, --check-update or a refused demo setting) records an unhandled panic locally (crashwire.go).
	// CloseUnlessPanic keeps the file open while a panic unwinds, so a panic on this goroutine still gets its dump.
	crash := startCrashCapture(getenv)
	defer crash.CloseUnlessPanic()
	if f.mcp {
		return runMCP(f, getenv)
	}
	// One interactive copy per user. --no-browser (the e2e launcher) never
	// reaches the gate: no mutex, no events. --mcp, --version and --quit have
	// already returned.
	pipeMode := f.pipeServer || f.pipeOnly
	interactive := !f.noBrowser && hostOS == "windows" && !pipeMode // same rule as startIsInteractive (restarthandoff.go), which a test pins
	background := f.background || pipeMode
	openBrowser := interactive && !background
	var instanceNames instance.Names
	var runDir string
	if pipeMode {
		// One owner per user also in pipe mode (BL-302; pipemode.go).
		release, rd, names, err := enterPipeSingleton(f.demo, getenv)
		if err != nil {
			return err
		}
		runDir, instanceNames = rd, names
		defer release()
	}
	if interactive {
		gate, err := enterSingleInstance(f.demo, background, false, productionGateDeps())
		if err != nil {
			return err
		}
		if !gate.proceed {
			return nil
		}
		defer gate.release()
		instanceNames = gate.names
	}
	// After an update restart the new copy answers on the old copy's port for a while, so the page that saw the update launched can be
	// sent on to this one (restarthandoff.go). The session and the app's own port are always new; the secret the old copy left only lets that page in.
	handoffEligible := restartHandoffEligible(f, interactive, getenv)
	token, err := sessionToken(getenv)
	if err != nil {
		return err
	}
	returnSecret, err := newReturnSecret()
	if err != nil {
		return err
	}
	applog.RegisterSecret(returnSecret)
	handedSecret, handoffListener := restartAddress(restartHandoffPath(getenv), handoffEligible, time.Now(), listenTCP, time.Sleep)
	if handoffListener != nil {
		defer func() { _ = handoffListener.Close() }() // a no-op once it was served and closed; frees the port on an early return
	}
	applyMemoryTuning()

	logFile := openSupportLog(getenv, token)
	if logFile != nil {
		defer logFile.Close()
	}
	// A freshly installed version is watched for its first starts; one that keeps failing hands over to the old setup (health.go).
	endHealth, handedOver := startHealth(f.demo, getenv)
	if handedOver {
		return nil
	}

	wired, err := wireData(f, demoCfg, getenv)
	if err != nil {
		return err
	}
	defer wired.closeCases()
	defer wired.closeRepo()
	serverOptions := wired.options

	// Pipe mode opens the two pipes and, only with --loopback, the TCP listener; --pipe-only never has one.
	var listener net.Listener
	if !pipeMode || f.loopback {
		if listener, err = listenTCP(f.port); err != nil {
			return err
		}
	}
	var pipes *pipesrv.Pipes
	if pipeMode {
		if pipes, err = openPipes(); err != nil {
			if listener != nil {
				_ = listener.Close()
			}
			return err
		}
		defer func() { _ = pipes.Close() }()
	}
	// Listen for Ctrl+C before the session file exists, so an early interrupt
	// still takes the clean path that removes it.
	// appCtx is cancelled by a quit signal from another copy (--quit, the tray);
	// the signal context below is its child, so it runs the same shutdown as Ctrl+C.
	appCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	signalContext, stop := signal.NotifyContext(appCtx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	localURL := ""
	if listener != nil {
		localURL = "http://" + listener.Addr().String()
	}
	// The session token never goes on a command line or into a log line. The
	// browser is opened on a single-use /launch link; the server answers it with
	// a redirect that carries the token in the fragment, which the browser never
	// sends back. The page reads the fragment and removes it from the address bar.
	codeLife := launchCodeLife(openBrowser, handoffListener != nil)
	// A --background start mints no code: one is made only when someone asks to open.
	code, err := startupCode(background, mintLaunchCode)
	if err != nil {
		return err
	}
	if code != "" {
		serverOptions = append(serverOptions, server.WithLaunchCode(code, time.Now().Add(codeLife)))
	}
	// A page that sees an update launched from this copy gets this copy's return secret (never the one it was handed).
	serverOptions = append(serverOptions, server.WithReturnSecret(returnSecret))
	// This copy also answers on the port of the one before the update: a page opened before it may come from there. When one does, no page is opened.
	pageReturned := make(chan struct{})
	if handoffListener != nil {
		applog.RegisterSecret(handedSecret)
		var returnedOnce sync.Once
		serverOptions = append(serverOptions, server.WithReturningPages(handedSecret, time.Now().Add(restartReturnLife), func() { returnedOnce.Do(func() { close(pageReturned) }) }))
	}
	if logFile != nil {
		serverOptions = append(serverOptions, server.WithLogger(logFile.Logger), server.WithLogDir(logFile.Dir), server.WithStatementAudit(logFile.AuditHandler()))
	}
	// The update checker (docs/auto-updater/SPEC.md). A demo run has none. It checks every 30 minutes unless the person changed that,
	// stops with the app, and only ever finds out whether a newer signed release exists.
	var updater *server.Updater
	if !f.demo {
		if dir, err := mcp.SessionDir(getenv); err != nil {
			log.Printf("Update checks are off: %v", err)
		} else {
			keys, kerr := update.TrustedKeys()
			if kerr != nil {
				log.Printf("Update checks are off: %v", kerr)
			} else {
				updater = server.NewUpdater(filepath.Join(dir, "update"), keys)
				launchSetup, launchSilent, launchReopen := server.Launcher(update.LaunchSetup), server.Launcher(update.LaunchSilent), server.Launcher(update.LaunchSilentReopen)
				if listener != nil && handoffEligible {
					// The setup program restarts this app: leave the new copy this address and the return secret (restarthandoff.go).
					// Only an interactive start whose session and port the person did not choose.
					deps := handoffDeps{now: time.Now, secure: casestore.SecureFile, logf: log.Printf, after: func(d time.Duration, fn func()) { time.AfterFunc(d, fn) }}
					keep := func(l server.Launcher) server.Launcher {
						return withRestartHandoff(l, restartHandoffPath(getenv), listenerPort(listener), returnSecret, deps)
					}
					launchSetup, launchSilent, launchReopen = keep(launchSetup), keep(launchSilent), keep(launchReopen)
				}
				if update.CanLaunch {
					// Downloads are big and need not follow the person to another PC, so they go to the local cache folder, not Roaming.
					if cache, cerr := os.UserCacheDir(); cerr == nil {
						updater.EnableInstall(filepath.Join(cache, "Unravis", "updates"), launchSetup)
						// Silent apply: no window, the setup program quits this app, updates and starts it again. Automatic only when it
						// needs no administrator prompt (a just-for-me install with no Blackbox); otherwise the person presses Apply now.
						exeDir := ""
						if exe, xerr := os.Executable(); xerr == nil {
							exeDir = filepath.Dir(exe)
						}
						updater.EnableSilentApply(launchSilent, func() bool { return update.SilentNoUAC(exeDir) }, nil)
						updater.EnableSilentReopen(launchReopen)
						updater.SetResultDir(filepath.Join(cache, "Unravis", "update-result"))
						if update.JustForMe(exeDir) {
							serverOptions = append(serverOptions, server.WithAITurnOn(update.NewTurnOn(filepath.Join(dir, "update"), cache, version.Version, keys).Do))
						}
					}
				}
				serverOptions = append(serverOptions, server.WithUpdater(updater))
			}
		}
	}
	// The AI access screen (BL-347): the routes are in the table of every run; they answer for real only once the grant store is open
	// (pipe mode below, or the screenshot demo with UNRAVIS_DEMO_MCP), and say "legacy" in a browser-mode run, which has no grants.
	mcpMount := server.NewMCPMount()
	serverOptions = append(serverOptions, server.WithMCPMount(mcpMount))
	// Code mode (BL-574): the routes answer 503 until the broker is mounted just below (it needs the server built first).
	codeMount := server.NewCodeMount()
	serverOptions = append(serverOptions, server.WithCodeMount(codeMount))
	var idlePower *power.Policy
	if !f.demo {
		idlePower = newPowerPolicy(updater, logFile)
		if updater != nil {
			updater.SetPowerTouch(idlePower.Touch)
		}
		serverOptions = append(serverOptions, server.WithPower(idlePower))
	}
	coverageMount := server.NewCoverageScreenMount()
	serverOptions = append(serverOptions, server.WithCoverageScreen(coverageMount))
	served := server.New(wired.repo, explorer.Assets(), token, f.demo, serverOptions...)
	mountCoverageScreen(served, token, coverageMount)
	codeBroker := mountCodeMode(getenv, served, token, codeMount)
	if f.demo && !pipeMode {
		closeDemoMCP := openDemoMCP(appCtx, getenv, wired.repo, mcpMount)
		defer closeDemoMCP()
	}
	if idlePower != nil {
		powerDone := make(chan struct{})
		go func() { defer close(powerDone); idlePower.Run(signalContext) }()
		defer func() { cancel(); <-powerDone }()
	}
	if updater != nil {
		updaterDone := make(chan struct{})
		go func() { defer close(updaterDone); updater.Run(signalContext) }()
		updater.StartAuto(signalContext) // Close below waits for it
		defer func() { cancel(); updater.Close(); <-updaterDone }()
	}
	if !f.demo {
		// Open the saved databases whose password is saved, one at a time and with a time limit, so a slow one never holds the app back.
		// It stops on Ctrl+C or a quit signal, and the deferred wait below ends it before the repository closes.
		reconnected := make(chan struct{})
		go func() {
			defer close(reconnected)
			server.ReconnectSavedSources(signalContext, served, server.StartupReconnectBudget)
		}()
		defer func() { cancel(); <-reconnected }()
	}
	reo := newReopener(served, localURL)
	defer server.LogAnalyzeRepeats(served)
	// Registered after the case store's close, so it runs first: background
	// imports stop and roll back before the store closes.
	defer server.CancelImports(served)
	var running inflight
	servedHandler := http.Handler(served)
	if pipeMode {
		servedHandler = running.wrap(served)
	}
	httpServer := newHTTPServer(servedHandler)
	serveDone := make(chan error, 3)
	var stopServers stoppers
	removeSession := func() {}
	if listener != nil {
		stopServers = append(stopServers, httpServer)
		go func() { serveDone <- httpServer.Serve(listener) }()
		if handoffListener != nil {
			defer serveOldAddress(handoffListener, served, listenerPort(listener), restartReturnLife)()
		}
		removeSession = writeSessionFile(getenv, listener, token)
		defer removeSession()
	}
	if pipes != nil {
		pipeOpts := []pipesrv.Option{pipesrv.WithShutdown(token, cancel), pipesrv.WithCLI(cliHandlerFor(f, served, token, cancel, codeBroker))}
		mcpHandler, closeMCP := openMCPEndpoint(appCtx, getenv, served, token, f.demo, sealedfile.CurrentUser, withMCPMount(mcpMount), withCodeBroker(codeBroker))
		defer closeMCP() // runs after the servers have stopped (awaitShutdownWithin below)
		if mcpHandler != nil {
			pipeOpts = append(pipeOpts, pipesrv.WithMCP(mcpHandler))
		}
		group := pipesrv.Serve(pipes, running.wrap(pipesrv.Handler(served, pipeOpts...)), newHTTPServer)
		stopServers = append(stopServers, group)
		go func() { serveDone <- <-group.Done() }()
		log.Print("Serving over the ui and ag pipes")
		// Publish the locator only now that both pipes serve, so a reader that finds it can connect. A locator that cannot be written
		// leaves the owner unreachable, so it is fatal.
		removeLocator, lerr := writeLocator(locator.FilePath(runDir, f.demo), pipes)
		if lerr != nil {
			_ = stopServers.Close()
			return lerr
		}
		defer removeLocator()
	}
	if interactive {
		group, closeChannel := openCommandChannel(f, getenv, served, token, cancel, codeBroker)
		if group != nil {
			stopServers = append(stopServers, group)
		}
		defer closeChannel()
	}
	afterServing(cancel)

	if pipeMode {
		defer listenInstanceEvents(appCtx, cancel, instanceNames)()
	}
	if interactive {
		defer startInteractive(appCtx, cancel, reo, instanceNames, updater, wired.glancer)()
	}

	opened := false
	if openBrowser && handoffListener != nil {
		// An update restart that holds the old address: the page that started it comes to this copy by itself. Open a page only if none does.
		link := launchLink(localURL, code)
		lines := startupLines(localURL, code, codeLife, f.demo, false)
		go openUnlessReturned(appCtx, pageReturned, time.After(restartReturnGrace), func() {
			openRestartPage(func() error { return openInBrowser(link) }, lines, os.Stderr, func(s string) { log.Print(s) })
		})
		opened = true // the page is either coming back by itself or opened by the line above
	} else if openBrowser {
		opened = openInBrowser(launchLink(localURL, code)) == nil
	}
	printed := false
	if pipeMode {
		log.Printf("%s running as a pipe server (demo=%t, loopback=%t)", version.Short(), f.demo, listener != nil)
	} else if code == "" {
		log.Printf("%s running in the tray at %s (demo=%t)", version.Short(), localURL, f.demo)
	} else {
		printed = printStartup(startupLines(localURL, code, codeLife, f.demo, opened), opened, func(s string) { log.Print(s) }, os.Stderr)
	}
	if logFile != nil {
		logStart(logFile, getenv, listenerPort(listener), f.demo, launchOutcome(opened, printed))
	}
	drain := shutdownTimeout
	if pipeMode {
		drain = pipeShutdownTimeout
	}
	err = awaitShutdownWithin(signalContext, drain, serveDone, removeSession, stopServers)
	if pipeMode {
		err = settlePipeShutdown(err, &running, pipeHandlerWait)
	}
	endHealth(err)
	return err
}

// runMCP serves the read-only MCP bridge over stdio, against the dashboard another copy already runs.
func runMCP(f runFlags, getenv func(string) string) error {
	options := []mcp.Option{mcp.WithIdentifiers(f.mcpAllowIdentifiers), mcp.WithToken(getenv("AUDIT_SESSION_TOKEN"))}
	if path, pathErr := mcp.SessionFilePath(getenv); pathErr == nil {
		options = append(options, mcp.WithSessionFile(path))
	}
	bridge, err := mcp.New(f.port, options...)
	if err != nil {
		return err
	}
	applyMemoryTuning()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return bridge.Serve(ctx, os.Stdin, os.Stdout)
}

// openSupportLog opens the journey log: one rotating file in the per-user logs folder, kept so the owner can send it to a developer
// when something goes wrong. If it cannot be opened the dashboard still runs (nil result); it just has no file to send. The caller
// closes a non-nil log.
func openSupportLog(getenv func(string) string, token string) *applog.File {
	logFile, logErr := applog.Open(applog.DefaultDir(getenv), applog.LevelFromEnv(getenv), casestore.SecureFile)
	if logErr != nil {
		log.Printf("Support log unavailable: %v", logErr)
		return nil
	}
	// The session token is registered so the sanitizer strips it wherever
	// it might turn up in an error message. It is never logged on purpose.
	applog.RegisterSecret(token)
	// The lines Unravis already prints keep going to the console, and to
	// the file as well.
	log.SetOutput(applog.Tee(os.Stderr, logFile.Writer()))
	return logFile
}

// dataWiring is what the audit data, the hypothesis ledger, the case store and the Blackbox contribute to the server.
type dataWiring struct {
	repo    audit.Repository
	options []server.Option
	// glancer reads the saved Blackboxes for the tray; nil when there are none to read.
	glancer *server.BlackboxGlancer
	// closeCases closes the case store; closeRepo closes the audit repository. The caller defers closeCases first, then closeRepo.
	closeCases func()
	closeRepo  func()
}

// wireData opens the audit repository (demo data or the saved sources), the ledger, the cases and the Blackbox, in that order.
func wireData(f runFlags, demoCfg demoSettings, getenv func(string) string) (dataWiring, error) {
	var repo audit.Repository
	var serverOptions []server.Option
	var saved savedWiring
	if f.demo {
		// The shipped demo carries a little unfinished work so the incomplete panel has something to show.
		repo = audit.NewDemoWithPatterns(demoCfg.now)
	} else {
		saved = wireSaved(getenv, storageFor(getenv))
		storeOpts := storeOptions(f)
		if book := openMongoVersions(getenv); book != nil {
			// The hold is on (owner answer BL-AUD-061.offer, 22 Dec 2026): a source whose server now needs the other driver waits for
			// Accept and open on the screen, or `unravis sources mongo-versions accept`.
			storeOpts = append(storeOpts, store.WithMongoVersionBook(book), store.WithMongoDriverHold())
			serverOptions = append(serverOptions, server.WithMongoVersions(book))
		}
		repo = saved.auditRepo(store.New(storeOpts...))
		serverOptions = append(serverOptions, saved.options...)
		if links := openSourceLinks(getenv); links != nil {
			serverOptions = append(serverOptions, server.WithSourceLinks(links))
		}
	}
	hypotheses, ledgerErr := openLedger(f.demo, getenv)
	if ledgerErr != nil {
		log.Printf("Hypothesis ledger unavailable: %v", ledgerErr)
		hypotheses = nil
	} else {
		serverOptions = append(serverOptions, server.WithLedger(hypotheses))
	}
	// Imported cases (the importer wave) are live-mode only: demo mode runs on
	// illustrative data and writes nothing to disk, so its case and host routes
	// answer 503 "not available" rather than keep a case store nobody asked for.
	// The one exception is the screenshot harness: --demo with UNRAVIS_DEMO_CASES=1
	// and AUDIT_CONFIG_DIR opens a seeded store under that folder.
	caseOptions, closeCases, casesErr := wireCases(f.demo, demoCfg, getenv, hypotheses)
	if casesErr != nil {
		return dataWiring{}, casesErr
	}
	serverOptions = append(serverOptions, caseOptions...)
	bbOptions, glancer := wireBlackbox(f.demo, demoCfg, getenv, saved.bb)
	serverOptions = append(serverOptions, bbOptions...)
	serverOptions = append(serverOptions, wireServers(f.demo, getenv, saved.bb)...)
	return dataWiring{
		repo:       repo,
		options:    serverOptions,
		glancer:    glancer,
		closeCases: closeCases,
		closeRepo: func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = repo.Close(ctx)
		},
	}, nil
}

// newReopener builds the "open Unravis" handler for the running server.
func newReopener(served http.Handler, localURL string) *reopener {
	return &reopener{
		base:    localURL,
		rearm:   func(c string, u time.Time) bool { return server.Rearm(served, c, u) },
		newCode: mintLaunchCode,
		open:    openInBrowser,
		warn:    showMessage,
		now:     time.Now,
		link:    func(c string) string { return launchLink(localURL, c) },
	}
}

// newHTTPServer wraps the dashboard handler with the server's limits.
func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       httpReadTimeout,
		WriteTimeout:      httpWriteTimeout,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}

// writeSessionFile writes the session file --mcp reads (port and token) and returns the function that removes it. When the file
// cannot be written the dashboard keeps running: it logs the reason, leaves a note that `--mcp` reads ("the session file could not be
// written: ...", RV-SEC-7) and returns a function that only removes that note.
func writeSessionFile(getenv func(string) string, listener net.Listener, token string) (remove func()) {
	sessionPath, sessionErr := mcp.SessionFilePath(getenv)
	if sessionErr == nil {
		// The file is restricted to this user before the token is written to it.
		sessionErr = mcp.WriteSessionFileSecured(sessionPath, listener.Addr().(*net.TCPAddr).Port, token, casestore.SecureFile)
	}
	if sessionErr != nil {
		code := mcp.SessionFailureCode(sessionErr)
		log.Printf("The session file could not be written: %s (%v). --mcp needs --port and AUDIT_SESSION_TOKEN to reach this dashboard", mcp.SessionFailureText(code), sessionErr)
		mcp.RecordSessionFailure(sessionPath, code)
		return func() { mcp.ClearSessionFailure(sessionPath) }
	}
	mcp.ClearSessionFailure(sessionPath) // a note left by an earlier run that could not write it
	return func() { _ = mcp.RemoveSessionFile(sessionPath, token) }
}

// startInteractive wires the parts of an interactive (single-instance, Windows) start: the instance events other copies reach this one
// through ("open" re-arms a launch code and opens the browser, "quit" cancels appCtx) and the tray icon. Quit and an end-session cancel
// appCtx, which runs the same shutdown as Ctrl+C. If either cannot start the app still runs. The result stops the tray, then the
// instance listener; the caller defers it.
func startInteractive(appCtx context.Context, cancel context.CancelFunc, reo *reopener, names instance.Names, updater *server.Updater, glancer *server.BlackboxGlancer) (stop func()) {
	stopListen := func() {}
	if stopFn, lerr := instance.Listen(appCtx, names, reo.Reopen, cancel); lerr != nil {
		log.Printf("Second launches cannot reach this copy: %v", lerr)
	} else {
		stopListen = stopFn
	}
	deps := productionTrayDeps(reo.Reopen, cancel, showMessage)
	deps.openTo = reo.ReopenTo
	stopUpdates := wireTrayUpdates(appCtx, &deps, updater, tray.Notify, log.Printf)
	stopBlackbox := wireTrayBlackbox(appCtx, &deps, glancer, tray.Notify, log.Printf)
	opts := tray.Options{
		Tooltip:      "Unravis",
		State:        func() tray.State { return trayState(deps) },
		Menu:         func() []tray.Item { return trayMenu(deps) },
		OnSelect:     trayOnSelect(deps),
		OnOpen:       reo.Reopen,
		OnEndSession: endSessionHandler(cancel, &endingSession, runDone, endSessionGuard),
		Logf:         log.Printf,
	}
	trayDone := startTray(appCtx, tray.Run, opts, log.Printf)
	return func() {
		stopTray(cancel, &endingSession, trayDone, trayExitGuard)
		stopUpdates()
		stopBlackbox()
		stopListen()
	}
}

// launchOutcome names how the user gets in, for the start line. The launch code itself is never written, only this outcome.
func launchOutcome(opened, printed bool) string {
	switch {
	case opened:
		return "browser_opened"
	case printed:
		return "link_printed"
	}
	return "none"
}

// logStart writes the start line to the support log: what is running, where, and how the user gets in.
func logStart(logFile *applog.File, getenv func(string) string, port int, demo bool, launch string) {
	layout := datadir.Default(getenv)
	dataDir := layout.Base
	if layout.Root != "" {
		dataDir = layout.Root
	}
	var shownPort any = port
	if port <= 0 {
		shownPort = "none" // pipe-only mode has no TCP listener
	}
	logFile.Logger.Info("start",
		"version", version.Version,
		"os", runtime.GOOS+"/"+runtime.GOARCH,
		"port", shownPort,
		"data_dir", dataDir,
		"demo", demo,
		"launch", launch)
}

// awaitShutdown blocks until the server stops by itself or a quit signal arrives, then shuts it down cleanly.
func awaitShutdown(signalContext context.Context, serveDone <-chan error, removeSession func(), httpServer shutdowner) error {
	return awaitShutdownWithin(signalContext, shutdownTimeout, serveDone, removeSession, httpServer)
}

// awaitShutdownWithin is awaitShutdown with the drain time of the http servers given.
func awaitShutdownWithin(signalContext context.Context, drain time.Duration, serveDone <-chan error, removeSession func(), httpServer shutdowner) error {
	select {
	case err := <-serveDone:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		// One server stopped on its own: stop the others now (the TCP server and both pipe servers), not at process exit.
		_ = httpServer.Close()
		return err
	case <-signalContext.Done():
		if err := shutdownOnSignalWithin(drain, removeSession, httpServer); err != nil {
			return err
		}
		if err := <-serveDone; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

// openInBrowser opens url in the default browser. rundll32 is started by full
// path, so a planted rundll32.exe in the current folder or on PATH is never found.
func openInBrowser(url string) error {
	return exec.Command(system32File("rundll32.exe"), "url.dll,FileProtocolHandler", url).Start()
}

// listenLoopback opens the dashboard's listening socket on 127.0.0.1. When the port is taken it says so in plain words and names the
// next step instead of printing the raw bind error (D-C-18); any other failure keeps the raw error behind a short lead.
func listenLoopback(port int) (net.Listener, error) {
	listener, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err == nil {
		return listener, nil
	}
	if port != 0 && isAddressInUse(err) {
		return nil, fmt.Errorf("port %d on 127.0.0.1 is already in use. Another Unravis may already be running; close it, or start this one with a different --port (--port 0 picks a free one)", port)
	}
	return nil, fmt.Errorf("could not listen on loopback address: %w", err)
}

// isAddressInUse reports whether a listen error means the port is already taken. Windows reports WSAEADDRINUSE (10048), which is not
// syscall.EADDRINUSE there, so both are checked; the text is the last resort for a wrapped error that lost its code.
func isAddressInUse(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if errno == syscall.EADDRINUSE || uintptr(errno) == 10048 {
			return true
		}
	}
	text := strings.ToLower(err.Error())
	return strings.Contains(text, "address already in use") || strings.Contains(text, "only one usage of each socket address")
}

const (
	// The code in a link we open ourselves only has to outlive the browser start.
	launchCodeLifeBrowser = 2 * time.Minute
	// A link printed for the user to open by hand gets longer.
	launchCodeLifeManual = 10 * time.Minute
)

// newLaunchCode returns a random single-use code for the /launch link. It is
// not the session token and cannot be used to call the API.
func newLaunchCode() (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("could not generate a local launch code")
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}

func launchLink(localURL, code string) string {
	return localURL + "/launch?c=" + code
}

// startupLines is what the dashboard logs when it starts. It never contains the
// session token. When the browser was opened for the user, it contains no link
// at all. Otherwise it contains the one-time launch link, which works once and
// then expires.
func startupLines(localURL, code string, life time.Duration, demo, opened bool) []string {
	lines := []string{fmt.Sprintf("%s listening at %s (demo=%t)", version.Short(), localURL, demo)}
	if opened {
		return append(lines, "Unravis was opened in your browser. To open it again, restart it, or start it with --no-browser to get a link.")
	}
	return append(lines, fmt.Sprintf("Open Unravis with this one-time link (works once, expires in %d minutes): %s", int(life/time.Minute), launchLink(localURL, code)))
}

// shutdownTimeout stays under the five seconds Windows gives a console process
// after its window is closed (CTRL_CLOSE_EVENT, delivered as SIGTERM).
const shutdownTimeout = 4 * time.Second

// pipeShutdownTimeout is the drain time in pipe mode. The desktop shell waits 5 s for a shutdown RPC (spec 01 BL-303); 2 s here leaves
// the rest for the deferred import stop, the case checkpoint and close, and the process exit.
const pipeShutdownTimeout = 2 * time.Second

type shutdowner interface {
	Shutdown(context.Context) error
	Close() error
}

// shutdownOnSignal removes the session file first, so a dashboard killed while
// it drains requests never leaves a file pointing at a port it no longer
// holds, then shuts the server down within shutdownTimeout.
func shutdownOnSignal(removeSession func(), server shutdowner) error {
	return shutdownOnSignalWithin(shutdownTimeout, removeSession, server)
}

// shutdownOnSignalWithin is shutdownOnSignal with the drain time given.
func shutdownOnSignalWithin(drain time.Duration, removeSession func(), server shutdowner) error {
	removeSession()
	ctx, cancel := context.WithTimeout(context.Background(), drain)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		_ = server.Close()
		return errDrainTimeout
	}
	return nil
}

// openLedger opens the hypothesis ledger. Demo mode keeps it in memory; live
// mode keeps it sealed (ledger.dat) in the base folder: per user, beside the
// saved connections, sealed for the current user; shared, in the data folder,
// sealed for this PC. An older plain ledger.json is migrated on first start.
// Without a sealing backend the ledger is unavailable rather than written in
// plaintext.
func openLedger(demo bool, getenv func(string) string) (ledger.Store, error) {
	if demo {
		return ledger.Open("")
	}
	st := storageFor(getenv)
	base, err := st.base(getenv)
	if err != nil {
		return nil, err
	}
	protector, err := st.protector()
	if err != nil {
		return nil, err
	}
	return ledger.OpenSealed(filepath.Join(base, "ledger.dat"), filepath.Join(base, "ledger.json"), protector)
}

func sessionToken(getenv func(string) string) (string, error) {
	if token := getenv("AUDIT_SESSION_TOKEN"); token != "" {
		if utf8.RuneCountInString(token) < 32 {
			return "", fmt.Errorf("AUDIT_SESSION_TOKEN must contain at least 32 characters")
		}
		if len(token) > 4096 {
			return "", fmt.Errorf("AUDIT_SESSION_TOKEN must not exceed 4096 bytes")
		}
		for _, value := range token {
			if value < 0x21 || value > 0x7e {
				return "", fmt.Errorf("AUDIT_SESSION_TOKEN must use visible ASCII characters")
			}
		}
		return token, nil
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("could not generate a local session token")
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
