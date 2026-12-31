package update

import (
	"context"
	"path/filepath"
)

// The answers of TurnOn.Do.
const (
	TurnOnDone      = "done"
	TurnOnCancelled = "cancelled" // no yes in Windows; nothing changed
	TurnOnUpdate    = "update"    // a newer release is offered: this version's setup program is no longer on the feed
	TurnOnOffline   = "offline"   // the feed or the file could not be reached
	TurnOnNoSetup   = "nosetup"   // the signed feed has no setup program for exactly this version
	TurnOnBlocked   = "blocked"   // setup found something to fix first; nothing changed
	TurnOnFailed    = "failed"    // nothing changed, or everything was put back
	TurnOnPartly    = "partly"    // setup could not put everything back
)

// TurnOn turns a just-for-me install into the one for everyone on this PC (BL-1007, docs/prototypes/ai-readable-mark/TURN-ON-DESIGN.md).
// This program's own folder can be changed by anything that runs as the person, so nothing in it is ever started as administrator: the
// setup program of exactly this version is downloaded again and must match the signed feed.
type TurnOn struct {
	Fetcher    *Fetcher
	Downloader *Downloader
	// Run starts the checked setup program and waits for its exit code (RunForThisPC).
	Run func(path, sha256hex, version string) (int, error)
}

// NewTurnOn is the real one: stateDir is the updater's (its memory refuses an older feed), cache the person's local cache folder.
func NewTurnOn(stateDir, cache, current string, keys []Key) *TurnOn {
	build := ""
	if v, err := ParseVersion(current); err == nil {
		build = ChannelOf(v)
	}
	return &TurnOn{Run: RunForThisPC,
		Fetcher:    &Fetcher{Keys: keys, Build: build, Current: current, StatePath: filepath.Join(stateDir, "state.json")},
		Downloader: &Downloader{Dir: filepath.Join(cache, "Unravis", "updates"), Current: current}}
}

// Do checks the feed, downloads the setup program of the running version and runs it. ctx ends the first two; once setup is started it is
// waited for, because Windows may be asking.
func (t *TurnOn) Do(ctx context.Context) string {
	res := t.Fetcher.Check(ctx)
	switch {
	case res.Status == StatusUnreachable:
		return TurnOnOffline
	case res.Status == StatusAvailable:
		return TurnOnUpdate
	case res.Status != StatusLatest || res.Held || res.Manifest == nil:
		return TurnOnNoSetup
	}
	offered, err1 := ParseVersion(res.Manifest.Version)
	running, err2 := ParseVersion(t.Fetcher.Current)
	if err1 != nil || err2 != nil || Compare(offered, running) != 0 {
		return TurnOnNoSetup
	}
	got, err := t.Downloader.Download(ctx, res.Manifest, AssetSetup, nil)
	if err != nil || ctx.Err() != nil {
		return TurnOnOffline
	}
	code, err := t.Run(got.Path, got.SHA256, res.Manifest.Version)
	if err != nil {
		return TurnOnFailed
	}
	// The exit codes of setup's outcomes (internal/setup Outcome.ExitCode).
	switch code {
	case 0:
		return TurnOnDone
	case 1:
		return TurnOnBlocked
	case 3:
		return TurnOnCancelled
	case 5:
		return TurnOnPartly
	}
	return TurnOnFailed
}
