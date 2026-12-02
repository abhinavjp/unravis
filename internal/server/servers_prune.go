package server

import (
	"errors"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/remote/pull"
)

// Cleanup of old pulled folders (SWP-1129-2). The rules live in pull.Prune; this file only supplies what the app knows: which pulls are
// running, which folders a saved Blackbox still reads, and when to run (at start and after each finished pull, in the background, one at a
// time). A pulled file that a case imported was copied into the case, so a case keeps no path into this folder.

// claim marks a folder as being removed. It refuses while a pull is running on the server or another claim is open, so the cleanup never
// takes the folder from under a running pull, and add refuses a pull for the claimed folder until release.
func (j *srvJobs) claim(server, job string) (func(), bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.claimed != nil {
		return nil, false
	}
	for _, other := range j.byID {
		if other.server == server && other.running() {
			return nil, false
		}
	}
	c := &srvClaim{server: server, job: job}
	j.claimed = c
	return func() {
		j.mu.Lock()
		defer j.mu.Unlock()
		if j.claimed == c {
			j.claimed = nil
		}
	}, true
}

// drop forgets a finished job whose folder is gone, so the page does not offer files that no longer exist.
func (j *srvJobs) drop(server, id string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if job := j.byID[id]; job != nil && job.server == server && !job.running() {
		delete(j.byID, id)
	}
}

// srvPruneKeep lists the folders a saved Blackbox reads. When the list cannot be read there is no proof a folder is unused, so it errors
// and nothing is removed.
func (h *handler) srvPruneKeep() ([]string, error) {
	if h.bb == nil || h.bb.deps.Store == nil {
		return nil, errors.New("the saved Blackbox list is not available")
	}
	list, err := h.bb.deps.Store.List()
	if err != nil {
		return nil, err
	}
	var keep []string
	for _, e := range list {
		if e.Kind == blackbox.LocFolder {
			keep = append(keep, e.Location, e.Canon)
		}
	}
	return keep, nil
}

// srvPruneNow runs one cleanup and logs one line. dry makes a plan only.
func (h *handler) srvPruneNow(dry bool) pull.PruneReport {
	rep := pull.Prune(pull.PruneOptions{
		Root:   h.servers.deps.StagingRoot,
		Now:    h.servers.now(),
		Keep:   h.srvPruneKeep,
		DryRun: dry,
		Claim:  h.servers.jobs.claim,
	})
	for _, it := range rep.Items {
		if it.Done {
			h.servers.jobs.drop(it.Server, it.Job)
		}
	}
	removed, removedBytes, kept, keptBytes := rep.Counts()
	h.logEvent("servers.prune", "dryRun", dry, "removed", removed, "removedBytes", removedBytes, "kept", kept, "keptBytes", keptBytes, "stopped", rep.Err != "")
	return rep
}

// srvPruneKick starts a cleanup in the background unless one is already running. It never blocks the caller.
func (h *handler) srvPruneKick() {
	if h.servers == nil || !h.servers.deps.Prune {
		return
	}
	if !h.servers.pruning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer h.servers.pruning.Store(false)
		defer func() {
			if recover() != nil {
				h.logEvent("servers.prune", "failed", true)
			}
		}()
		h.srvPruneNow(false)
	}()
}

// pruneStartDelay keeps the first cleanup out of the start-up work.
const pruneStartDelay = 20 * time.Second
