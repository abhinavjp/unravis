//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"

	"api-audit-explorer/internal/blackbox"
)

// serviceEntry runs as the Windows service when the service manager started us:
// either with the hidden "service" command that install registers, or with no
// arguments at all.
func serviceEntry(args []string, d deps) (bool, int) {
	isSvc, err := svc.IsWindowsService()
	if err != nil {
		return false, 0
	}
	hidden := len(args) > 0 && args[0] == "service"
	if !isSvc && !hidden {
		return false, 0
	}
	if !isSvc {
		// "service" from a console: the same as run, for testing a registered command line.
		return true, run(append([]string{"run"}, args[1:]...), os.Stdout, os.Stderr, d)
	}
	var rest []string
	if hidden {
		rest = args[1:]
	}
	fs := flag.NewFlagSet("service", flag.ContinueOnError)
	cfgPath := fs.String("config", filepath.Join(d.exeDir(), defaultConfigName), "")
	keyPath := fs.String("key-file", filepath.Join(d.exeDir(), defaultKeyName), "")
	_ = fs.Parse(rest)
	h := &handler{cfgPath: *cfgPath, keyPath: *keyPath, d: d}
	if err := svc.Run(blackbox.ServiceName, h); err != nil {
		return true, exitFail
	}
	return true, exitOK
}

// updaterStopLimit is how long a stop waits for the updater after the recorder ended. Together with hostStopLimit it stays below the
// 30 seconds an update or setup waits for this service.
const updaterStopLimit = 5 * time.Second

type handler struct {
	cfgPath, keyPath string
	d                deps
}

// Execute is the service main loop: start recording, answer Stop and Shutdown by
// ending the run cleanly.
func (h *handler) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown
	status <- svc.Status{State: svc.StartPending}
	var logf func(string, ...any)
	if el, err := eventlog.Open(blackbox.ServiceName); err == nil {
		defer el.Close()
		logf = func(f string, a ...any) { _ = el.Info(1, fmt.Sprintf(f, a...)) }
	}
	s, err := blackbox.LoadStartSettings(h.cfgPath)
	if err != nil {
		if logf != nil {
			msg := "cannot start: the settings file, the last-known-good copy and the previous copy could not be read."
			if reason := blackbox.PlainReason(s.LoadErr); reason != "" {
				msg += " " + reason
			}
			logf("%s", msg)
		}
		return false, 1
	}
	cfg := s.Config
	// Keep a copy of the settings that "Scan this PC" can read (the program folder is for administrators only). Best effort.
	// Skip on a fallback start so stale settings do not overwrite the Scan-this-PC copy.
	logfOrNoop := func(msg string) {
		if logf != nil {
			logf("%s", msg)
		}
	}
	s.SecureCopy = func() error {
		return (&blackbox.SQLManager{Svc: blackbox.WinService{}, Env: blackbox.OSEnv{}}).ResecureLastKnownGood(h.cfgPath, cfg)
	}
	if s.FellBackTo == "" {
		s.KeepFirstCopy(h.cfgPath, logfOrNoop)
		if perr := blackbox.PublishThisPC(blackbox.OSEnv{}, cfg); perr != nil && logf != nil {
			logf("could not keep the settings copy for Scan this PC: %v", perr)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	opts := blackbox.HostOptions{
		Config:           cfg,
		KeyPath:          h.keyPath,
		Version:          version,
		Log:              logf,
		CrashCapture:     true,
		SettingsFallback: s.FellBackTo,
	}
	// Crash capture (RV-BB-10) is installed inside hostRun, a few milliseconds after the updater below starts: a panic in the updater goroutine
	// in that first moment is not recorded. Every panic after it is, in any goroutine (the runtime crash output is process wide).
	// The service updates itself (docs/auto-updater/SPEC.md 8.1). Without trusted keys in this build, or on a development build, it
	// runs exactly as before. The updater stops with the service.
	var watch *blackbox.ProgramWatch // BL-1550: the program this service was started from
	if exe, xerr := os.Executable(); xerr == nil {
		watch = blackbox.WatchProgram(exe)
		if upd, uerr := blackbox.NewServiceUpdater(cfg, version, exe, logf); uerr != nil {
			blackbox.DropStalePending(exe)
			opts.Update = blackbox.UpdateOffStatus(cfg.UpdateMode(), uerr)
			if logf != nil {
				logf("self-update is off: %v", uerr)
			}
		} else {
			opts.Update = upd.Status
			updDone := make(chan struct{})
			go func() { defer close(updDone); upd.Run(ctx) }()
			defer func() {
				cancel()
				select {
				case <-updDone:
				case <-time.After(updaterStopLimit):
				}
			}()
		}
	}
	if opts.Update == nil {
		opts.Update = blackbox.UpdateOffStatus(cfg.UpdateMode(), nil)
	}
	go func() {
		done <- runHostService(ctx, h.d, opts)
	}()
	var ended atomic.Bool
	stop := s.PromoteWhenHealthy(h.cfgPath, blackbox.LastKnownGoodAfter, func() bool { return !ended.Load() }, logfOrNoop)
	defer stop()
	status <- svc.Status{State: svc.Running, Accepts: accepted}
	for {
		select {
		case err := <-done:
			ended.Store(true)
			cancel()
			if err != nil {
				if logf != nil {
					logf("stopped: %v", err)
				}
				return false, 2
			}
			return false, 0
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				ended.Store(true)
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, 0
			case svc.Cmd(blackbox.ControlProgramReplaced):
				// BL-1550: an update replaced the program. End with an error, so that Windows starts the service again on the new
				// program even when the update helper is gone. Anyone may send this control, so the file decides, not the sender.
				if !watch.Replaced() {
					continue
				}
				ended.Store(true)
				status <- svc.Status{State: svc.StopPending}
				cancel()
				<-done
				return false, blackbox.ProgramReplacedExitCode
			}
		}
	}
}
