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
	"strconv"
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

// The limits on what a pull request can make the runner read, list and log.
const (
	maxImpactMapBytes = 2 << 20
	maxNewSpecs       = 200
	maxLoggedNames    = 20
	maxLoggedNameLen  = 100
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
		size, _, err := quiet.git(ctx, quiet.Store.RepoPath(), nil, "cat-file", "-s", commit+":"+impactMapPath)
		if err != nil {
			return nil, err.Error()
		}
		if n, err := strconv.ParseInt(size, 10, 64); err != nil || n > maxImpactMapBytes {
			return nil, "larger than " + strconv.Itoa(maxImpactMapBytes) + " bytes"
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

	fresh := 0
	for name := range prSpecs {
		if _, have := baseSpecs[name]; !have {
			fresh++
		}
	}
	if fresh > maxNewSpecs {
		c.note(impactMapPath + ": the pull request's file is not used (" + strconv.Itoa(fresh) + " new e2e.specs entries, more than " + strconv.Itoa(maxNewSpecs) + "); the base file stays")
		return nil
	}
	specs, err := quiet.specFiles(ctx, wt.Commit)
	if err != nil {
		c.note(impactMapPath + ": the spec files cannot be listed; the base file stays")
		return nil //nolint:nilerr // every doubt leaves the base file
	}

	var added, removed, refused []string
	for name, v := range prSpecs {
		if _, have := baseSpecs[name]; have {
			continue
		}
		switch {
		case !specName.MatchString(name) || !specs[name] || !knownAreas(v, areas):
			refused = append(refused, name)
		default:
			added = append(added, name)
		}
	}
	for name := range baseSpecs {
		if _, keep := prSpecs[name]; keep || !specName.MatchString(name) {
			continue
		}
		if _, there := specs[name]; !there {
			removed = append(removed, name)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	sort.Strings(refused)
	if len(refused) > 0 {
		c.note(impactMapPath + ": entries not taken from the pull request (each needs a spec file in the merge and only areas of the base branch): " + logNames(refused))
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
	if err := os.WriteFile(filepath.Join(wt.Path, filepath.FromSlash(impactMapPath)), buf.Bytes(), 0o644); err != nil { //nolint:gosec // a checkout file, the same mode git gives it
		return err
	}
	c.note(impactMapPath + ": base file plus the pull request's e2e.specs entries; added [" + logNames(added) + "] removed [" + logNames(removed) + "]; any other change to it is not used")
	return nil
}

// specFiles lists the spec folder of commit in one call: every name in it, true when it is an ordinary file.
func (c *Checkout) specFiles(ctx context.Context, commit string) (map[string]bool, error) {
	out, _, err := c.git(ctx, c.Store.RepoPath(), nil, "ls-tree", "-z", commit, "--", e2eSpecDir)
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, rec := range strings.Split(out, "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		mode, _, _ := strings.Cut(meta, " ")
		files[strings.TrimPrefix(path, e2eSpecDir)] = mode == "100644" || mode == "100755"
	}
	return files, nil
}

// logNames writes names a pull request chose into the transcript: quoted (no forged lines or terminal codes),
// each cut short, and only the first few.
func logNames(names []string) string {
	var out []string
	for i, n := range names {
		if i == maxLoggedNames {
			out = append(out, "and "+strconv.Itoa(len(names)-i)+" more")
			break
		}
		if len(n) > maxLoggedNameLen {
			n = n[:maxLoggedNameLen] + "..."
		}
		out = append(out, strconv.QuoteToASCII(n))
	}
	return strings.Join(out, " ")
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
