package server

import (
	"context"
	"sync"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BlackboxGlance is one saved Blackbox in a few words, for the tray (menu lines, the dot and pop-ups). It carries no address, key,
// path or error text: only what the tray says out loud.
type BlackboxGlance struct {
	ID              string
	Name            string // the recorder's own name, else the saved one
	ThisPC          bool
	State           string // blackbox.PageState: "running", "stopped", "unreachable", ...
	Version         string // the recorder program's version, when it could be read
	LastSample      *time.Time
	IntervalSeconds int
	UpdateState     string // the recorder's update state (bbUpdateStates), "" when it does not say
	UpdateLatest    string // the version it found, when it says so
}

// maxGlances is how many saved Blackboxes the tray looks at. The list screen shows all of them.
const maxGlances = 24

// BlackboxGlancer reads the saved Blackboxes for the tray. It shares the saved list and the readers of the Blackbox pages, so it sees
// exactly what those pages see.
type BlackboxGlancer struct{ hub *blackboxHub }

// NewBlackboxGlancer builds a glancer over the same dependencies as WithBlackbox. A list with no Store gives nil.
func NewBlackboxGlancer(d BlackboxDeps) *BlackboxGlancer {
	if d.Store == nil {
		return nil
	}
	return &BlackboxGlancer{hub: newBlackboxHub(d)}
}

// Glance looks at every saved Blackbox (up to maxGlances) at the same time and returns them in the saved order. A Blackbox that cannot
// be read is still returned, with the state the Blackbox pages would show for it.
func (g *BlackboxGlancer) Glance(ctx context.Context) []BlackboxGlance {
	if g == nil {
		return nil
	}
	b := g.hub
	entries, err := b.deps.Store.List()
	if err != nil || len(entries) == 0 {
		return nil
	}
	if len(entries) > maxGlances {
		entries = entries[:maxGlances]
	}
	found, _ := b.scan()
	out := make([]BlackboxGlance, len(entries))
	var wg sync.WaitGroup
	for i := range entries {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			e := entries[i]
			l := b.lookEntry(ctx, e, found)
			gl := BlackboxGlance{ID: e.ID, Name: e.Name, ThisPC: e.ThisPC, State: string(l.State.State)}
			if f := b.facts(l.Reading, l.Report); f != nil {
				if f.Name != "" {
					gl.Name = f.Name
				}
				gl.Version = f.Version
				gl.LastSample = f.LastSample
				gl.IntervalSeconds = f.IntervalSeconds
				if f.Update != nil {
					gl.UpdateState, gl.UpdateLatest = f.Update.State, f.Update.Latest
				}
			}
			out[i] = gl
		}(i)
	}
	wg.Wait()
	return out
}

// Recording says whether the state is one where the recorder is writing samples (running, late or with a note such as a low disk).
func (g BlackboxGlance) Recording() bool {
	switch blackbox.PageState(g.State) {
	case blackbox.SRunning, blackbox.SRunningLate, blackbox.SDiskLow, blackbox.SClockDiffers, blackbox.SIncomplete:
		return true
	}
	return false
}
