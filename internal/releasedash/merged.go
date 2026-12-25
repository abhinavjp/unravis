package releasedash

import (
	"context"
	"strings"
	"time"
)

// MergedPull is a pull request GitHub reports as merged.
type MergedPull struct {
	PR  int    `json:"pr"`
	At  string `json:"at"`
	SHA string `json:"sha,omitempty"`
}

// MergedAnswer is what /api/merged sends: the merged pull requests among the newest closed ones, or why there are none.
type MergedAnswer struct {
	Merged []MergedPull `json:"merged"`
	Stale  bool         `json:"stale,omitempty"` // GitHub could not be reached; this is its last answer
	Err    string       `json:"err,omitempty"`
}

const mergedPath = "/pulls?state=closed&sort=updated&direction=desc&per_page=60"

// merged reads the newest closed pull requests of the repository the GitHub reader serves. Another project's repository gets
// an empty answer that says so, never this repository's list.
func (d *Dash) merged(ctx context.Context, repo string) MergedAnswer {
	out := MergedAnswer{Merged: []MergedPull{}}
	base := apiBase
	if d.GH != nil && d.GH.Base != "" {
		base = d.GH.Base
	}
	if d.GH == nil || repo == "" || (d.GH.Base == "" && !strings.HasSuffix(base, "/"+repo)) {
		out.Err = "merge state is read only for " + strings.TrimPrefix(apiBase, "https://api.github.com/repos/")
		return out
	}
	var list []struct {
		Number   int    `json:"number"`
		MergedAt string `json:"merged_at"`
		SHA      string `json:"merge_commit_sha"`
	}
	stale, err := d.GH.GetJSON(ctx, mergedPath, 2*time.Minute, &list)
	if err != nil {
		out.Err = err.Error()
		return out
	}
	out.Stale = stale
	for _, p := range list {
		t, perr := time.Parse(time.RFC3339, p.MergedAt)
		if p.Number <= 0 || perr != nil {
			continue
		}
		sha := ""
		if hexRE.MatchString(p.SHA) {
			sha = p.SHA
		}
		out.Merged = append(out.Merged, MergedPull{PR: p.Number, At: t.UTC().Format(time.RFC3339), SHA: sha})
	}
	return out
}
