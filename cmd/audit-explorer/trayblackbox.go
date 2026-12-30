package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/server"
	"api-audit-explorer/internal/tray"
)

// What the tray says about the Blackboxes this app knows: one menu line, the dot, the tooltip and three pop-ups (a recorder was updated,
// an update failed, a recorder stopped). It only reads what the Blackbox pages already read, through server.BlackboxGlancer; it never
// writes to a recorder. Design: docs/desktop/TRAY-AND-UPDATE-NOTICES.md.

const (
	bbRefreshEvery       = 60 * time.Second // each look reads every saved Blackbox, so it is slower than the update refresh
	bbAwayEvery          = 5 * time.Minute  // the slower pace while nobody has touched this PC for bbAwayAfter (BL-843)
	bbAwayAfter          = 10 * time.Minute
	bbStoppedAfter       = 5 * time.Minute // a stopped recorder must stay stopped this long before the dot or a pop-up
	bbStoppedNoticeUntil = 24 * time.Hour  // a stop older than this still shows the dot but is no longer a news pop-up
	bbGlanceTimeout      = 20 * time.Second
	bbStopWait           = 3 * time.Second // how long quitting waits for the last look to end
	bbNameRunes          = 24
	bbToldKeep           = 40
	bbSeenKeep           = 64
)

// bbSnap is the last look at the saved Blackboxes and when each stopped one was first seen stopped.
type bbSnap struct {
	List  []server.BlackboxGlance
	Since map[string]time.Time
}

func (s bbSnap) stoppedLong(id string, now time.Time) bool {
	t, ok := s.Since[id]
	return ok && now.Sub(t) >= bbStoppedAfter
}

func bbStopped(g server.BlackboxGlance) bool { return g.State == string(blackbox.SStopped) }

// bbProblem is a state the person should hear about: the recorder is not writing and should be.
func bbProblem(g server.BlackboxGlance) bool {
	return bbStopped(g) || g.State == string(blackbox.SUnreachable)
}

func bbName(g server.BlackboxGlance) string {
	if g.Name == "" {
		return "this server"
	}
	return clipRunes(g.Name, bbNameRunes)
}

// sampleAge says how old a sample is, in seconds while it is fresh.
func sampleAge(now, t time.Time) string {
	d := now.Sub(t)
	if d < 0 {
		return "just now"
	}
	if d < 90*time.Second {
		return fmt.Sprintf("%d s ago", int(d/time.Second))
	}
	return agoWords(now, t)
}

// bbView is the Blackbox part of the tray for one look.
type bbView struct {
	Has       bool   // show the Blackbox lines at all
	Line      string // the menu line
	Act       bool   // pressing the line opens the Blackbox screen
	Attention bool
	Tip       string // added to the tooltip
}

func viewBlackbox(s bbSnap, now time.Time) bbView {
	if len(s.List) == 0 {
		return bbView{}
	}
	var rec, probs, failed, broken []server.BlackboxGlance
	v := bbView{Has: true}
	for _, g := range s.List {
		switch {
		case bbProblem(g):
			probs = append(probs, g)
		case g.Recording():
			rec = append(rec, g)
		default:
			broken = append(broken, g) // saved, but its service is gone or its place is not valid
		}
		if g.UpdateState == "failed" {
			failed = append(failed, g)
		}
		if s.stoppedLong(g.ID, now) {
			v.Attention = true
		}
	}
	if len(failed) > 0 {
		v.Attention = true
	}
	switch {
	case len(probs) == 1:
		word := "stopped"
		switch {
		case bbStopped(probs[0]):
		case probs[0].KeyRefused:
			word = "key not accepted"
		default:
			word = "not answering"
		}
		v.Line, v.Act, v.Tip = "Blackbox on "+bbName(probs[0])+": "+word, true, "Blackbox: "+bbName(probs[0])+" "+word
	case len(probs) > 1:
		v.Line, v.Act = fmt.Sprintf("Blackbox: %d need a look, click to check", len(probs)), true
		v.Tip = fmt.Sprintf("Blackbox: %d need a look, open Unravis to check", len(probs))
	case len(failed) == 1:
		v.Line, v.Act, v.Tip = "Blackbox on "+bbName(failed[0])+" could not update", true, "Blackbox: update failed"
	case len(failed) > 1:
		v.Line, v.Act = fmt.Sprintf("Blackbox: %d could not update", len(failed)), true
		v.Tip = v.Line
	case len(broken) == 1 && len(rec) == 0:
		v.Line, v.Act = "Blackbox on "+bbName(broken[0])+": not found, click to check", true
		v.Tip = "Blackbox: " + bbName(broken[0]) + " not found, open Unravis to check"
	case len(broken) > 1 && len(rec) == 0:
		v.Line, v.Act = fmt.Sprintf("Blackbox: %d not found, click to check", len(broken)), true
		v.Tip = fmt.Sprintf("Blackbox: %d not found, open Unravis to check", len(broken))
	case len(broken) > 0:
		v.Line, v.Act = fmt.Sprintf("Blackbox: %d recording, %d need a look, click to check", len(rec), len(broken)), true
		v.Tip = fmt.Sprintf("Blackbox: %d recording, %d need a look, open Unravis to check", len(rec), len(broken))
	case len(rec) == 1:
		v.Line = "Blackbox: recording"
		if t := rec[0].LastSample; t != nil {
			v.Line += ", last reading " + sampleAge(now, *t)
		}
		v.Tip = "Blackbox: " + v.Line[len("Blackbox: "):]
	case len(rec) > 1:
		v.Line = fmt.Sprintf("Blackbox: %d recording", len(rec))
		v.Tip = v.Line
	default:
		v.Line = "Blackbox: no recorder here yet"
	}
	v.Line = clipRunes(v.Line, tray.MaxTextRunes)
	return v
}

// ---- cached look ----

// bbCache keeps the last look for the tray thread, which must never wait on the network.
type bbCache struct {
	read func(ctx context.Context) []server.BlackboxGlance
	now  func() time.Time
	away func() bool // nobody is at this PC; nil means never
	mu   sync.RWMutex
	snap bbSnap
	last time.Time // when the last look began
}

func newBBCache(read func(ctx context.Context) []server.BlackboxGlance, now func() time.Time) *bbCache {
	return &bbCache{read: read, now: now}
}

func (c *bbCache) get() bbSnap {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.snap
}

// refresh looks at every saved Blackbox once and remembers when each stopped one was first seen stopped.
func (c *bbCache) refresh(ctx context.Context) bbSnap {
	c.mu.Lock()
	c.last = c.now()
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, bbGlanceTimeout)
	list := c.read(ctx)
	cancel()
	now := c.now()
	prev := c.get()
	since := map[string]time.Time{}
	for _, g := range list {
		// A stop lasts until the recorder writes again, so one look that cannot reach it does not end it.
		if !bbStopped(g) && g.State != string(blackbox.SUnreachable) {
			continue
		}
		if t, ok := prev.Since[g.ID]; ok {
			since[g.ID] = t
		} else if bbStopped(g) {
			// The stop began when the last sample was written, which stays the same across restarts of this app.
			if g.LastSample != nil && !g.LastSample.After(now) {
				since[g.ID] = *g.LastSample
			} else {
				since[g.ID] = now
			}
		}
	}
	s := bbSnap{List: list, Since: since}
	c.mu.Lock()
	c.snap = s
	c.mu.Unlock()
	return s
}

// due says whether this tick should look: always while someone is at the PC, else only every bbAwayEvery. The first tick after they come
// back looks again, so what they see is never older than before.
func (c *bbCache) due() bool {
	if c.away == nil || !c.away() {
		return true
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.now().Sub(c.last) >= bbAwayEvery
}

// run looks every `every` until ctx ends, handing each look to onSnap.
func (c *bbCache) run(ctx context.Context, every time.Duration, onSnap func(bbSnap)) {
	// idle-ok: one read of the saved Blackboxes a minute so the tray line, dot and pop-ups follow them; only the tray app runs this, and only when a Blackbox is saved.
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if c.due() {
			onSnap(c.refresh(ctx))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ---- memory ----

// bbMemory remembers, in a small file, the version each Blackbox last showed and which failures and stops were told, so a restart
// repeats nothing.
type bbMemory struct {
	path string
	mu   sync.Mutex
	Seen map[string]string `json:"seen"`
	Told []string          `json:"told"`
}

func openBBMemory(path string) *bbMemory {
	m := &bbMemory{path: path, Seen: map[string]string{}}
	if b := readSmall(path, toldMaxBytes); b != nil {
		var f bbMemory
		if json.Unmarshal(b, &f) == nil {
			if f.Seen != nil {
				m.Seen = f.Seen
			}
			m.Told = f.Told
		}
	}
	return m
}

func (m *bbMemory) seen(id string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.Seen[id]
	return v, ok
}

func (m *bbMemory) hasTold(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, k := range m.Told {
		if k == key {
			return true
		}
	}
	return false
}

func (m *bbMemory) setSeen(id, v string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Seen[id] = v
	m.saveLocked()
}

func (m *bbMemory) addTold(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Told = append(m.Told, key)
	if len(m.Told) > bbToldKeep {
		m.Told = m.Told[len(m.Told)-bbToldKeep:]
	}
	m.saveLocked()
}

// untell drops every told key that starts with prefix, so the next failure or stop of that kind is told again.
func (m *bbMemory) untell(prefix string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.Told[:0:0]
	for _, k := range m.Told {
		if !strings.HasPrefix(k, prefix) {
			kept = append(kept, k)
		}
	}
	if len(kept) != len(m.Told) {
		m.Told = kept
		m.saveLocked()
	}
}

// forget drops the versions of Blackboxes no longer saved, so the file stays small.
func (m *bbMemory) forget(keep map[string]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for id := range m.Seen {
		if !keep[id] {
			delete(m.Seen, id)
			n++
		}
	}
	if len(m.Seen) > bbSeenKeep {
		ids := make([]string, 0, len(m.Seen))
		for id := range m.Seen {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids[bbSeenKeep:] {
			delete(m.Seen, id)
			n++
		}
	}
	if n > 0 {
		m.saveLocked()
	}
}

// encodeTrimmed is the file's text, never bigger than openBBMemory reads: the oldest told keys go first, then remembered versions.
func (m *bbMemory) encodeTrimmed() ([]byte, error) {
	for {
		b, err := json.Marshal(struct {
			Seen map[string]string `json:"seen"`
			Told []string          `json:"told"`
		}{m.Seen, m.Told})
		if err != nil || len(b) <= toldMaxBytes {
			return b, err
		}
		switch {
		case len(m.Told) > 0:
			m.Told = m.Told[1:]
		case len(m.Seen) > 0:
			ids := make([]string, 0, len(m.Seen))
			for id := range m.Seen {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			delete(m.Seen, ids[len(ids)-1])
		default:
			return b, nil
		}
	}
}

// saveLocked writes the file. A save that fails is ignored: the worst case is one repeated pop-up.
func (m *bbMemory) saveLocked() {
	if m.path == "" {
		return
	}
	b, err := m.encodeTrimmed()
	if err != nil || os.MkdirAll(filepath.Dir(m.path), 0o700) != nil {
		return
	}
	tmp := m.path + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, m.path) != nil {
		_ = os.Remove(tmp)
	}
}

// bbMemoryPath is in the per-user configuration folder, which cache cleaners leave alone (BL-843). "" means memory only.
func bbMemoryPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Unravis", "tray-blackbox.json")
}

// bbMemoryFile is bbMemoryPath, after moving there the file an earlier version kept in the cache folder.
func bbMemoryFile() string {
	path := bbMemoryPath()
	if cache, err := os.UserCacheDir(); err == nil && path != "" {
		moveOnce(filepath.Join(cache, "Unravis", "tray-blackbox.json"), path)
	}
	return path
}

// moveOnce moves old to path when there is nothing at path yet. A failure only costs a repeated pop-up.
func moveOnce(old, path string) {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) || old == path { //nolint:gosec // the user's own config folder
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) == nil { //nolint:gosec // the user's own config folder
		_ = os.Rename(old, path) //nolint:gosec // both paths are built from the user's own cache and config folders
	}
}

// ---- notices ----

// bbNoticer shows the Blackbox pop-ups, each once. A recorder updated while this app was closed is told on the next start (its version
// differs from the remembered one); the first time a recorder is seen only its version is remembered.
type bbNoticer struct {
	mem    *bbMemory
	notify func(tray.Notice) error
	openTo func(to string)
	logf   func(format string, args ...any)
	now    func() time.Time
}

// bbStopKey names one stop of one recorder for the told list.
func bbStopKey(g server.BlackboxGlance, s bbSnap, now time.Time) string {
	if g.LastSample == nil || g.LastSample.After(now) {
		return "bb-stopped:" + g.ID + ":unknown-start"
	}
	return "bb-stopped:" + g.ID + ":" + fmt.Sprint(s.Since[g.ID].Unix())
}

type bbCandidate struct {
	title, text string
	done        func() // runs once the pop-up was handed over (or can never be)
}

func (n *bbNoticer) candidates(s bbSnap, now time.Time) []bbCandidate {
	var out []bbCandidate
	for _, g := range s.List {
		g := g
		// A look that read the recorder and found its update no longer failed ends that failure, so a later one is told even when it
		// names the same version (or none).
		if g.UpdateState != "" && g.UpdateState != "failed" {
			n.mem.untell("bb-failed:" + g.ID + ":")
		}
		if g.Recording() {
			n.mem.untell("bb-stopped:" + g.ID + ":")
		}
		if g.UpdateState == "failed" {
			latest := g.UpdateLatest
			if latest == "" {
				latest = "unknown"
			}
			key := "bb-failed:" + g.ID + ":" + latest
			if !n.mem.hasTold(key) {
				text := "Click to see why."
				if g.Version != "" && g.Recording() {
					text = "It is still recording on " + g.Version + ". Click to see why."
				}
				out = append(out, bbCandidate{"Blackbox on " + bbName(g) + " could not update", text, func() { n.mem.addTold(key) }})
			}
		}
		// One pop-up per stop, remembered in the file. A stop is named by when it began (the last sample), so a restart or a look that
		// could not reach the recorder does not tell it again. With no last sample the start is only when this app first saw it, which
		// changes at every restart, so the stop is named by nothing but the recorder and the next recording ends it. A stop older than
		// bbStoppedNoticeUntil keeps the dot but gets no pop-up: nobody wants a "stopped 3 days ago" balloon at the first start.
		if key := bbStopKey(g, s, now); s.stoppedLong(g.ID, now) && bbStopped(g) && now.Sub(s.Since[g.ID]) <= bbStoppedNoticeUntil && !n.mem.hasTold(key) {
			out = append(out, bbCandidate{"Blackbox on " + bbName(g) + " has stopped recording",
				"It stopped " + agoWords(now, s.Since[g.ID]) + ". Click to open Blackbox.", func() { n.mem.addTold(key) }})
		}
	}
	for _, g := range s.List {
		g := g
		if g.Version == "" {
			continue
		}
		old, known := n.mem.seen(g.ID)
		switch {
		case !known:
			n.mem.setSeen(g.ID, g.Version) // first sight: nothing changed, so nothing to tell
		case old != g.Version:
			out = append(out, bbCandidate{"Blackbox on " + bbName(g) + " has been updated", "It is now on " + g.Version + ". Click to open Blackbox.",
				func() { n.mem.setSeen(g.ID, g.Version) }})
		}
	}
	return out
}

// onSnap is called with every fresh look and shows the most important pop-up not yet told. One pop-up per look; the rest follow on the
// next looks, so a burst never stacks.
func (n *bbNoticer) onSnap(s bbSnap) {
	keep := map[string]bool{}
	for _, g := range s.List {
		keep[g.ID] = true
	}
	if len(keep) > 0 {
		n.mem.forget(keep)
	}
	cands := n.candidates(s, n.now())
	if len(cands) == 0 {
		return
	}
	c := cands[0]
	note := tray.Notice{Title: clipRunes(c.title, tray.MaxNoticeTitleRunes), Text: clipRunes(c.text, tray.MaxNoticeTextRunes)}
	if n.openTo != nil {
		note.OnClick = func() { n.openTo("blackbox") }
	}
	if deliverNotice(n.notify, n.logf, note) {
		c.done()
	}
}

// deliverNotice hands a pop-up to the tray. It returns false only when there is no icon yet (the caller tries again later); any other
// answer, including a refusal, counts as handled because a refused notice will not be accepted later either.
func deliverNotice(notify func(tray.Notice) error, logf func(string, ...any), note tray.Notice) bool {
	switch err := notify(note); {
	case err == nil:
		return true
	case errors.Is(err, tray.ErrNotRunning), errors.Is(err, tray.ErrUnsupported):
		return false
	default:
		if logf != nil {
			logf("tray: pop-up not shown: %v", err)
		}
		return true
	}
}

// wireTrayBlackbox connects the tray to the saved Blackboxes. With no glancer (a demo run, or no list) it changes nothing. The returned
// function waits for the refresh loop, which ends with ctx.
func wireTrayBlackbox(ctx context.Context, d *trayDeps, g *server.BlackboxGlancer, notify func(tray.Notice) error, logf func(string, ...any)) (stop func()) {
	if g == nil {
		return func() {}
	}
	cache := newBBCache(g.Glance, time.Now)
	cache.away = func() bool { return userIdleFor() >= bbAwayAfter }
	d.blackbox = cache.get
	n := &bbNoticer{mem: openBBMemory(bbMemoryFile()), notify: notify, openTo: d.openTo, logf: logf, now: time.Now}
	done := make(chan struct{})
	go func() {
		defer close(done)
		cache.run(ctx, bbRefreshEvery, n.onSnap)
	}()
	return func() {
		select {
		case <-done:
		case <-time.After(bbStopWait):
		}
	}
}
