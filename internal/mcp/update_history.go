package mcp

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	explorer "api-audit-explorer"
)

// BL-1046 (GAP-61): the read door of the "Update history" list of the Updates panel. It reads the release notes bundled in this program, the
// same file the screen reads. It asks no server and no feed. Folder verify and the setting writes of GAP-61 are not here.

const (
	upHistoryDefault = 5
	upHistoryMax     = 20
	upHistoryLines   = 200
)

// UpdateRelease is one released version as the Update history list shows it.
type UpdateRelease struct {
	Version    string   `json:"version"`
	Date       string   `json:"date"`
	Headline   string   `json:"headline"`
	Highlights []string `json:"highlights"`
	Changes    []string `json:"changes,omitempty"` // the full developer list, only when one release is asked for
}

var releaseNotesJSON = func() []byte { return explorer.ReleaseNotesJSON }

// releaseOrder gives a sortable key for 1.2.3 and 1.2.3-rc.4; a final release comes after its candidates.
func releaseOrder(v string) (key [4]int) {
	num, rc, isRC := strings.Cut(v, "-rc.")
	for i, p := range strings.SplitN(num, ".", 3) {
		key[i], _ = strconv.Atoi(p)
	}
	key[3] = 1 << 30
	if isRC {
		key[3], _ = strconv.Atoi(rc)
	}
	return key
}

// updateHistory returns the newest releases (limit of them), or the one named release with its full change list, and how many there are.
func updateHistory(release string, limit int) ([]UpdateRelease, int, error) {
	var file struct {
		Schema   int `json:"schema"`
		Releases []struct {
			Version    string `json:"version"`
			Date       string `json:"date"`
			Headline   string `json:"headline"`
			Highlights []struct {
				Text string `json:"text"`
			} `json:"highlights"`
			Changes []string `json:"changes"`
		} `json:"releases"`
	}
	if err := json.Unmarshal(releaseNotesJSON(), &file); err != nil || file.Schema != 1 {
		return nil, 0, coded(CodeInternal, "The list of past versions is not in this copy of Unravis.")
	}
	all := file.Releases
	sort.SliceStable(all, func(i, j int) bool {
		a, b := releaseOrder(all[i].Version), releaseOrder(all[j].Version)
		for k := range a {
			if a[k] != b[k] {
				return a[k] > b[k]
			}
		}
		return false
	})
	if limit == 0 {
		limit = upHistoryDefault
	}
	want := strings.TrimPrefix(strings.TrimSpace(release), "v")
	out := []UpdateRelease{}
	for _, r := range all {
		if want != "" && r.Version != want && !strings.HasSuffix(r.Version, "-"+want) {
			continue
		}
		row := UpdateRelease{Version: cleanText(r.Version), Date: cleanText(r.Date), Headline: cleanText(r.Headline), Highlights: []string{}}
		for _, h := range r.Highlights {
			row.Highlights = append(row.Highlights, cleanText(h.Text))
		}
		if want != "" {
			for _, line := range r.Changes[:min(len(r.Changes), upHistoryLines)] {
				row.Changes = append(row.Changes, cleanText(line))
			}
		}
		out = append(out, row)
		if len(out) == limit || want != "" {
			break
		}
	}
	if want != "" && len(out) == 0 {
		return nil, 0, coded(CodeInvalidArguments, "that release is not in the bundled list; call with history true and no release to see the versions")
	}
	return out, len(all), nil
}
