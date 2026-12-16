package localci

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// A pull request that adds an e2e spec must also map it in tools/ci/impact-map.json, or the base branch's own
// checks fail it ("spec missing from the map"). The map is data, but most of it decides what runs, so the pull
// request's file is never taken. overlayImpactSpecs builds the file from the base content plus the only changes
// that cannot narrow what is selected or checked:
//
//   - a new e2e.specs entry for a spec file that the merge commit has, naming only areas the base already has;
//   - the removal of an entry whose spec file the merge commit does not have.
//
// It is compiled into the runner: nothing of the pull request runs to make this decision.
const (
	impactMapPath = "tools/ci/impact-map.json"
	e2eSpecDir    = "tools/e2e/specs/"
)

var specName = regexp.MustCompile(`^[A-Za-z0-9._-]+\.spec\.ts$`)

// overlayImpactSpecs runs after the protected paths of wt hold their base content. Every doubt leaves the base
// file as it is.
func (c *Checkout) overlayImpactSpecs(ctx context.Context, wt *Worktree) error {
	quiet := *c
	quiet.Log = nil // two whole JSON files per checkout would drown the transcript
	// read gives the map of one commit, or why it cannot be used.
	read := func(commit string) (map[string]any, string) {
		if !quiet.regularBlob(ctx, commit, impactMapPath) {
			return nil, "not a regular file"
		}
		out, _, err := quiet.git(ctx, quiet.Store.RepoPath(), nil, "cat-file", "blob", commit+":"+impactMapPath)
		if err != nil {
			return nil, err.Error()
		}
		m, err := parseObject([]byte(out))
		if err != nil {
			return nil, err.Error()
		}
		return m, ""
	}
	base, why := read(wt.BaseSHA)
	if why != "" {
		return nil // no usable base map: there is nothing to add to
	}
	pr, why := read(wt.Commit)
	if why != "" {
		c.note(impactMapPath + ": the pull request's file is not used (" + why + "); the base file stays")
		return nil
	}
	baseE2E, _ := base["e2e"].(map[string]any)
	baseSpecs, _ := baseE2E["specs"].(map[string]any)
	areas, _ := baseE2E["areas"].(map[string]any)
	prE2E, _ := pr["e2e"].(map[string]any)
	prSpecs, ok := prE2E["specs"].(map[string]any)
	if baseSpecs == nil || areas == nil || !ok {
		return nil
	}

	var added, removed, refused []string
	for name, v := range prSpecs {
		if _, have := baseSpecs[name]; have {
			continue
		}
		switch {
		case !specName.MatchString(name) || !quiet.regularBlob(ctx, wt.Commit, e2eSpecDir+name):
			refused = append(refused, name+" (no such spec file)")
		case !knownAreas(v, areas):
			refused = append(refused, name+" (needs at least one area, all of them known on the base branch)")
		default:
			added = append(added, name)
		}
	}
	for name := range baseSpecs {
		if _, keep := prSpecs[name]; keep || !specName.MatchString(name) {
			continue
		}
		out, _, err := quiet.git(ctx, quiet.Store.RepoPath(), nil, "ls-tree", wt.Commit, "--", e2eSpecDir+name)
		if err == nil && out == "" {
			removed = append(removed, name)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(refused)
	if len(refused) > 0 {
		c.note(impactMapPath + ": entries not taken from the pull request: " + strings.Join(refused, ", "))
	}
	if len(added)+len(removed) == 0 {
		return nil
	}
	for _, name := range added {
		baseSpecs[name] = prSpecs[name]
	}
	for _, name := range removed {
		delete(baseSpecs, name)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(base); err != nil {
		return err
	}
	// The base content was just checked out, so the folders on the way are plain folders of the base.
	if err := os.WriteFile(filepath.Join(wt.Path, filepath.FromSlash(impactMapPath)), buf.Bytes(), 0o600); err != nil {
		return err
	}
	c.note(impactMapPath + ": base file plus the pull request's e2e.specs entries; added [" + strings.Join(added, " ") + "] removed [" + strings.Join(removed, " ") + "]; any other change to it is not used")
	return nil
}

// regularBlob says whether commit holds an ordinary file (not a link or a folder) at path.
func (c *Checkout) regularBlob(ctx context.Context, commit, path string) bool {
	out, _, err := c.git(ctx, c.Store.RepoPath(), nil, "ls-tree", commit, "--", path)
	mode, _, _ := strings.Cut(out, " ")
	return err == nil && (mode == "100644" || mode == "100755")
}

// parseObject reads one JSON object, refusing anything JavaScript's JSON.parse would refuse (a BOM, text after
// the object). Numbers keep their text.
func parseObject(data []byte) (map[string]any, error) {
	if !json.Valid(data) {
		return nil, errors.New("not valid JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil || m == nil {
		return nil, errors.New("not a JSON object")
	}
	return m, nil
}

func knownAreas(v any, areas map[string]any) bool {
	list, ok := v.([]any)
	return ok && len(list) > 0 && !slices.ContainsFunc(list, func(a any) bool {
		s, ok := a.(string)
		if !ok {
			return true
		}
		_, known := areas[s]
		return !known
	})
}
