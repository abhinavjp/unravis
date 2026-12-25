package localci

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// The storage state is what the PC's cleanup job says about its drives (Agent.StorageState): one JSON file, written whole
// about every five minutes. The agent only reads it. A fresh file that says admitHeavy=false holds new runs; a missing or
// old one is reported as stale and holds nothing, so a dead cleanup job cannot stop CI for ever (the agent's own
// free-space check still applies).
const (
	storageSchema   = 1
	storageMaxAge   = 20 * time.Minute
	storageMaxAhead = 5 * time.Minute
	storageMaxBytes = 64 << 10
)

type storageState struct {
	Schema     int       `json:"schema"`
	TS         time.Time `json:"ts"`
	AdmitHeavy *bool     `json:"admitHeavy"`
	Cleanup    struct {
		OK              *bool  `json:"ok"`
		Error           string `json:"error"`
		IneffectiveRuns int    `json:"ineffectiveRuns"`
	} `json:"cleanup"`
}

// judgeStorage says whether to hold new runs and what to report ("" when all is well).
func judgeStorage(path string, now time.Time) (hold bool, note string) {
	stale := func(why string) (bool, string) {
		return false, "storage cleanup state is stale (" + why + "); going by the own free-space check"
	}
	f, err := os.Open(path) //nolint:gosec // the path is set by whoever starts the agent
	if err != nil {
		return stale("no file")
	}
	defer func() { _ = f.Close() }()
	var s storageState
	if err := json.NewDecoder(io.LimitReader(f, storageMaxBytes)).Decode(&s); err != nil {
		return stale("unreadable")
	}
	age := now.Sub(s.TS)
	switch {
	case s.Schema != storageSchema:
		return stale(fmt.Sprintf("schema %d", s.Schema))
	case s.AdmitHeavy == nil:
		return stale("no admitHeavy")
	case age > storageMaxAge || age < -storageMaxAhead:
		return stale("written " + s.TS.UTC().Format(time.RFC3339))
	}
	var notes []string
	if !*s.AdmitHeavy {
		notes = append(notes, "storage is under pressure; claiming nothing until the cleanup admits heavy work")
	}
	if s.Cleanup.OK != nil && !*s.Cleanup.OK {
		why := strings.Join(strings.Fields(s.Cleanup.Error), " ")
		notes = append(notes, fmt.Sprintf("the last storage cleanup failed: %.200s", why))
	}
	if s.Cleanup.IneffectiveRuns > 0 {
		notes = append(notes, fmt.Sprintf("storage cleanup freed too little %d times in a row", s.Cleanup.IneffectiveRuns))
	}
	return !*s.AdmitHeavy, strings.Join(notes, "; ")
}

// storageHold applies judgeStorage and logs each change once.
func (a *Agent) storageHold(ctx context.Context) bool {
	if a.StorageState == "" {
		return false
	}
	hold, note := judgeStorage(a.StorageState, a.now())
	if note != a.storageNote {
		a.storageNote = note
		if note == "" {
			a.logf("storage cleanup is healthy again")
		} else {
			a.logf("%s", note)
		}
	}
	a.storageHeld.Store(hold)
	if hold {
		a.trimForRoom(ctx)
	}
	return hold
}
