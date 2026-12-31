package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/applog"
	"api-audit-explorer/internal/autostart"
	"api-audit-explorer/internal/server"
	"api-audit-explorer/internal/tray"
	"api-audit-explorer/internal/version"
)

// Menu item IDs. Zero is reserved: a separator has no ID.
const (
	idOpen      uint32 = 1
	idLogs      uint32 = 2
	idAutostart uint32 = 3
	idQuit      uint32 = 4
	idInfo      uint32 = 5 // the greyed version line
	idUpdate    uint32 = 6 // the update line; some states make it a button
	idCheck     uint32 = 7
	idWhatsNew  uint32 = 8
	idBBLine    uint32 = 9  // the Blackbox line; a button while a recorder needs a look
	idBBOpen    uint32 = 10 // Open Blackbox
	idLite      uint32 = 11 // Open Unravis Lite, only when unravis-lite.exe is on this PC (BL-617)
)

// trayDeps is everything the tray menu does, so tests can use fakes. The update fields are nil in a run with no update checker (a demo
// run); the menu then leaves those lines out.
type trayDeps struct {
	reopen           func()
	litePath         func() string // the unravis-lite.exe found on this PC, or ""
	openLite         func(path string) error
	quit             func()
	openLogs         func()
	autostartAllowed func() bool
	autostartEnabled func() bool
	setAutostart     func(on bool) error
	warn             func(title, text string)

	openTo        func(to string)            // open a screen: "updates" or "whatsnew"
	update        func() server.UpdateStatus // the cached update status
	checking      func() bool                // a check the person started is running
	checkUpdates  func()                     // run one check (blocks until it ends)
	installUpdate func() error               // restart into the downloaded update (blocks)

	// shownAct is what the update line did when the menu was last built (nil means no menu yet). A press that
	// finds the status has moved on since then does nothing, so a line that said "see Updates" never restarts the app.
	shownAct *atomic.Pointer[trayAct]
	blackbox func() bbSnap // the cached look at the saved Blackboxes; nil when none are wired
}

// trayMenu builds the menu. "Start at sign-in" is shown only for an installed copy.
func trayMenu(d trayDeps) []tray.Item {
	var items []tray.Item
	busy := false
	if d.update != nil {
		st := d.update()
		checking := d.checking != nil && d.checking()
		v := viewUpdate(st, checking, time.Now())
		if d.shownAct != nil {
			act := v.Act
			d.shownAct.Store(&act)
		}
		busy = checking || (st.Install != nil && (st.Install.State == "launched" || st.Install.State == "downloading"))
		items = append(items,
			tray.Item{ID: idInfo, Text: versionLine(st), Disabled: true},
			tray.Item{ID: idUpdate, Text: v.Line, Disabled: v.Act == actNone})
	} else {
		items = append(items, tray.Item{ID: idInfo, Text: clipRunes("Unravis "+version.Version, tray.MaxTextRunes), Disabled: true})
	}
	bb := trayBlackbox(d)
	if bb.Has {
		items = append(items, tray.Item{ID: idBBLine, Text: bb.Line, Disabled: !bb.Act})
	}
	items = append(items, tray.Item{Separator: true}, tray.Item{ID: idOpen, Text: "Open Unravis"})
	if d.litePath != nil && d.litePath() != "" {
		items = append(items, tray.Item{ID: idLite, Text: "Open Unravis Lite"})
	}
	if d.update != nil {
		items = append(items, tray.Item{ID: idCheck, Text: "Check for updates", Disabled: busy})
	}
	if d.openTo != nil {
		items = append(items, tray.Item{ID: idWhatsNew, Text: "What's new"})
		if bb.Has {
			items = append(items, tray.Item{ID: idBBOpen, Text: "Open Blackbox"})
		}
	}
	if d.autostartAllowed() {
		items = append(items, tray.Item{ID: idAutostart, Text: "Start at sign-in", Checked: d.autostartEnabled()})
	}
	return append(items, tray.Item{ID: idLogs, Text: "Open log folder"}, tray.Item{Separator: true}, tray.Item{ID: idQuit, Text: "Quit Unravis"})
}

// trayState is the tooltip and the attention dot, polled by the tray every few seconds from the cached status.
func trayState(d trayDeps) tray.State {
	var st tray.State
	if d.update != nil {
		v := viewUpdate(d.update(), d.checking != nil && d.checking(), time.Now())
		st = tray.State{Tooltip: v.Tip, Attention: v.Attention}
	}
	if bb := trayBlackbox(d); bb.Has {
		st.Attention = st.Attention || bb.Attention
		if bb.Tip != "" {
			base := st.Tooltip
			if base == "" {
				base = "Unravis " + version.Version
			}
			st.Tooltip = clipRunes(base+" · "+bb.Tip, tray.MaxTooltipRunes)
		}
	}
	return st
}

// trayBlackbox is the Blackbox part of the tray from the cached look; the zero view when none are wired.
func trayBlackbox(d trayDeps) bbView {
	if d.blackbox == nil {
		return bbView{}
	}
	return viewBlackbox(d.blackbox(), time.Now())
}

// trayOnSelect returns the menu handler. It runs on the tray thread, so it
// never blocks: a failed sign-in change, a check and an install each run on their own goroutine.
func trayOnSelect(d trayDeps) func(uint32) {
	return func(id uint32) {
		switch id {
		case idOpen:
			d.reopen()
		case idLite:
			if d.litePath != nil && d.openLite != nil {
				if path := d.litePath(); path != "" {
					go func() {
						if err := d.openLite(path); err != nil {
							d.warn("Unravis", "Could not open Unravis Lite: "+err.Error())
						}
					}()
				}
			}
		case idLogs:
			d.openLogs()
		case idAutostart:
			if err := d.setAutostart(!d.autostartEnabled()); err != nil {
				go d.warn("Unravis", "Could not change start at sign-in: "+err.Error())
			}
		case idQuit:
			d.quit()
		case idWhatsNew:
			if d.openTo != nil {
				d.openTo("whatsnew")
			}
		case idBBLine, idBBOpen:
			if d.openTo != nil && (id == idBBOpen || trayBlackbox(d).Act) {
				d.openTo("blackbox")
			}
		case idCheck:
			if d.checkUpdates != nil {
				go d.checkUpdates()
			}
		case idUpdate:
			trayUpdatePressed(d)
		}
	}
}

// trayUpdatePressed does what the update line says, from the status as it is now.
func trayUpdatePressed(d trayDeps) {
	if d.update == nil {
		return
	}
	act := viewUpdate(d.update(), false, time.Now()).Act
	if d.shownAct != nil {
		if shown := d.shownAct.Load(); shown != nil && *shown != act {
			return // the line the person clicked said something else; they can open the menu again
		}
	}
	switch act {
	case actInstall:
		if d.installUpdate != nil {
			go func() {
				if err := d.installUpdate(); err != nil {
					d.warn("Unravis could not start the update", err.Error())
				}
			}()
		}
	case actUpdates:
		if d.openTo != nil {
			d.openTo("updates")
		}
	}
}

// windowsFile returns the full path of a file under the Windows folder (parts are joined below it), so the
// program is never looked up through PATH or the current folder.
func windowsFile(parts ...string) string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(append([]string{root}, parts...)...)
}

// productionTrayDeps wires the menu to the real log folder and Startup folder.
// runProgram is injectable for tests; production starts the program directly,
// with no shell.
func productionTrayDeps(reopen, quit func(), warn func(title, text string)) trayDeps {
	return trayDepsWith(reopen, quit, warn, runProgram)
}

var runProgram = func(name string, arg string) error {
	return exec.Command(name, arg).Start()
}

func trayDepsWith(reopen, quit func(), warn func(title, text string), run func(name, arg string) error) trayDeps {
	// The exe path and the Startup folder do not change while the app runs, so each menu action reads them once, not on every call from
	// the tray thread.
	var (
		once          sync.Once
		startExe, dir string
		startOK       bool
	)
	startup := func() (string, string, bool) {
		once.Do(func() {
			exe, err := os.Executable()
			if err != nil {
				return
			}
			d, err := autostart.StartupDir()
			if err != nil {
				return
			}
			startExe, dir, startOK = exe, d, true
		})
		return startExe, dir, startOK
	}
	return trayDeps{
		shownAct: new(atomic.Pointer[trayAct]),
		reopen:   reopen,
		litePath: func() string { return findLite(liteDirs()) },
		openLite: openLiteProgram,
		quit:     quit,
		warn:     warn,
		openLogs: func() {
			_ = run(windowsFile("explorer.exe"), applog.DefaultDir(os.Getenv))
		},
		autostartAllowed: func() bool {
			exe, _, ok := startup()
			return ok && autostart.Allowed(exe)
		},
		autostartEnabled: func() bool {
			exe, dir, ok := startup()
			return ok && autostart.Enabled(dir, exe)
		},
		setAutostart: func(on bool) error {
			exe, dir, ok := startup()
			if !ok {
				return autostart.ErrNotInstalled
			}
			if on {
				return autostart.Enable(dir, exe)
			}
			return autostart.Disable(dir, exe)
		},
	}
}
