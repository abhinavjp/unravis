package server

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode"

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
	KeyRefused      bool   // the recorder answered but did not accept the saved read key
	LastSample      *time.Time
	IntervalSeconds int
	UpdateState     string // the recorder's update state (bbUpdateStates), "" when it does not say
	UpdateLatest    string // the version it found, when it says so
}

// maxGlances is how many saved Blackboxes the tray looks at. The list screen shows all of them.
const maxGlances = 24

const (
	glanceNameRunes    = 80
	glanceVersionRunes = 40
)

// cleanGlanceText makes recorder-supplied text safe to say out loud in the tray: line breaks and tabs become one space, control,
// direction (bidi), zero-width and other invisible format characters are dropped, spaces are collapsed, and the result is cut to max
// characters.
func cleanGlanceText(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t' || r == '\n' || r == '\r' || r == ' ' || r == ' ':
			b.WriteByte(' ')
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r):
		default:
			b.WriteRune(r)
		}
	}
	return capRunes(strings.Join(strings.Fields(b.String()), " "), max)
}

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
			gl := BlackboxGlance{ID: e.ID, Name: e.Name, ThisPC: e.ThisPC, State: string(l.State.State), KeyRefused: l.State.Reason == "key"}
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
			// The recorder's own words come over plain HTTP, so a name or version with a control or direction character must not reach
			// the tray (a menu with one in it is refused whole, and the tray would stop answering).
			gl.Name, gl.Version = cleanGlanceText(gl.Name, glanceNameRunes), cleanGlanceText(gl.Version, glanceVersionRunes)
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
