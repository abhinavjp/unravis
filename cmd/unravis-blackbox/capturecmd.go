package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/capture"
)

// capture (BL-823, BL-824): the on-demand captures. A person starts one from an administrator console; it runs for a bounded number
// of seconds, saves one small result and ends. Nothing here is reached by the service entry points, and no flag takes a provider, a
// keyword, a command, a path or any other text: only a number of seconds.

const captureUsage = `Usage: unravis-blackbox capture network  [--seconds 5-300] [--json]
       unravis-blackbox capture defender [--seconds 5-300] [--json]
       unravis-blackbox capture list [--json]
       unravis-blackbox capture show <id|latest|latest-network|latest-defender> [--json]
       unravis-blackbox capture cleanup [--json]

network   Administrator only. Counts the bytes each program sends and receives (TCP and UDP, IPv4 and IPv6) for --seconds
          (default 30) and saves the totals by program name. Never records an address, a port or a command line.
defender  Administrator only. Records Microsoft Defender's scan cost for --seconds with Defender's own performance recorder
          (this starts Windows PowerShell once) and saves the totals by program name, by file extension and by scan type.
          Never records a file path. Says so when Defender is not installed, is off or runs in passive mode.
list      The saved results, newest first. No administrator rights needed.
show      One saved result.
cleanup   Administrator only. Stops what a crashed capture left behind: the network session, and any Defender performance
          recording on this PC, also one that somebody started by hand. A new capture clears its own leftovers by itself.

Results are kept in %ProgramData%\Unravis Blackbox: the newest 20 of each kind, none older than 30 days.
`

// captureDeps are what the command needs from Windows. Tests replace them.
type captureDeps struct {
	session  capture.Session
	identity capture.Identity
	defender capture.DefenderRunner
	// store returns the folder of results; write is true for a capture that will save one (the folder is made and locked then).
	store   func(write bool) (capture.Store, error)
	cleanup func() (bool, error)
	now     func() time.Time
}

// startCaptureWatchdog starts this same program as the watchdog of the capture that is about to begin (capture.RunWatchdog). The
// argument list is fixed but for two numbers this program made itself.
func startCaptureWatchdog(seconds int) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return capture.StartOutsideJob(func(breakaway bool) error {
		cmd := exec.Command(exe, "capture", "watchdog", "--pid", strconv.Itoa(os.Getpid()), "--seconds", strconv.Itoa(seconds)) //nolint:gosec // this program, fixed arguments
		detach(cmd, breakaway)
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	})
}

// captureHost is what the captures need of this program.
func captureHost() capture.Host {
	return capture.Host{
		Private:  func() (string, error) { return blackbox.PrepareCapturePrivateDir(blackbox.OSEnv{}) },
		Watchdog: startCaptureWatchdog,
	}
}

func realCaptureDeps() captureDeps {
	return captureDeps{
		session:  capture.NewSession(captureHost()),
		identity: capture.NewIdentity(),
		defender: capture.NewDefenderRunner(captureHost()),
		store: func(write bool) (capture.Store, error) {
			if write {
				return blackbox.PrepareCaptureStore(blackbox.OSEnv{})
			}
			return blackbox.CaptureStore(), nil
		},
		cleanup: func() (bool, error) { return capture.StopOrphan(captureHost()) },
		now:     time.Now,
	}
}

func runCapture(args []string, stdout, stderr io.Writer, d *captureDeps) int {
	usage := func(msg string) int {
		if msg != "" {
			_, _ = fmt.Fprintln(stderr, "capture: "+msg)
		}
		_, _ = fmt.Fprint(stderr, captureUsage)
		return exitUsage
	}
	if len(args) == 0 {
		return usage("say what to do: network, defender, list, show or cleanup")
	}
	if d == nil {
		r := realCaptureDeps()
		d = &r
	}
	sub := args[0]
	fs := flag.NewFlagSet("capture", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	seconds := fs.Int("seconds", capture.DefaultSeconds, "how long to capture, 5 to 300")
	asJSON := fs.Bool("json", false, "answer as JSON")
	pid := fs.Uint("pid", 0, "watchdog only")
	// show takes its id before or after the flags.
	rest := args[1:]
	id := ""
	if sub == "show" && len(rest) > 0 && len(rest[0]) > 0 && rest[0][0] != '-' {
		id, rest = rest[0], rest[1:]
	}
	if err := fs.Parse(rest); err != nil {
		return usage("unknown or malformed option")
	}
	if sub == "show" && id == "" && fs.NArg() == 1 {
		id = fs.Arg(0)
	} else if fs.NArg() > 0 {
		return usage("unexpected argument")
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["pid"] && sub != "watchdog" || set["seconds"] && sub != "network" && sub != "defender" && sub != "watchdog" {
		return usage(sub + " does not take that option")
	}
	emit := func(v any, text string) {
		if *asJSON {
			_ = json.NewEncoder(stdout).Encode(v)
		} else {
			_, _ = fmt.Fprint(stdout, text)
		}
	}

	switch sub {
	case "watchdog":
		// Not for a person: the helper a capture starts beside itself. It prints nothing.
		if *pid == 0 || *pid > 1<<32-1 {
			return exitUsage
		}
		capture.RunWatchdog(captureHost(), uint32(*pid), *seconds)
		return exitOK
	case "list":
		st, _ := d.store(false)
		list := st.List()
		emit(map[string]any{"captures": list, "howToStart": capture.HowToStart}, capture.FormatList(list))
		return exitOK
	case "show":
		if id == "" {
			return usage("show needs an id (see capture list), or latest")
		}
		st, _ := d.store(false)
		res, err := st.Read(id)
		if err != nil {
			say := "The saved capture could not be shown: " + err.Error() + "."
			if errors.Is(err, capture.ErrNotFound) || errors.Is(err, capture.ErrNoStore) {
				say = "There is no saved capture with that id. Run: unravis-blackbox capture list"
			}
			emit(map[string]any{"ok": false, "error": say}, say+"\n")
			return exitFail
		}
		emit(res, capture.FormatText(res))
		return exitOK
	case "cleanup":
		found, err := d.cleanup()
		text := "There was no capture session left behind."
		switch {
		case errors.Is(err, capture.ErrNoAdmin):
			text = "This needs administrator rights. Open PowerShell as administrator and run it again."
		case errors.Is(err, capture.ErrBusy):
			text = "A capture is running now. It ends by itself; nothing was stopped."
		case errors.Is(err, capture.ErrUnsupported):
			text = "Captures run on 64-bit Windows only."
		case err != nil:
			text = "The capture session could not be stopped: " + err.Error()
		case found:
			text = "A capture session left behind by an earlier run was stopped."
		}
		emit(map[string]any{"ok": err == nil, "stopped": found, "say": text}, text+"\n")
		if err != nil {
			return exitFail
		}
		return exitOK
	case "network", "defender":
	default:
		return usage("unknown capture " + strconv.Quote(sub))
	}

	if err := capture.ValidSeconds(*seconds); err != nil {
		return usage(err.Error())
	}
	// Ctrl+C and a closed console end a capture early; its session or recording is stopped on the way out.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	started := func() {
		if !*asJSON {
			_, _ = fmt.Fprintf(stderr, "Capturing for %d seconds...\n", *seconds)
		}
	}
	var res capture.SavedCapture
	if sub == "network" {
		res = capture.RunNetwork(ctx, d.session, d.identity, *seconds, d.now, started)
	} else {
		res = capture.RunDefender(ctx, d.defender, *seconds, d.now, started)
	}
	saved := false
	switch res.State {
	case capture.StateNoAdmin, capture.StateBusy, capture.StateUnsupported:
		// Nothing ran, so there is nothing to keep.
	default:
		st, err := d.store(true)
		if err == nil {
			err = st.Save(res, d.now())
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "The result could not be saved: "+err.Error())
		}
		saved = err == nil
	}
	text := capture.FormatText(res)
	if saved {
		text += "\nSaved. Read it again with: unravis-blackbox capture show " + res.ID + "\n"
	}
	emit(res, text)
	switch res.State {
	case capture.StateOK, capture.StateIncomplete, capture.StateAbsent, capture.StateOff:
		if !saved {
			return exitFail
		}
		return exitOK
	}
	return exitFail
}
