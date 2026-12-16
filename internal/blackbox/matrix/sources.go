package matrix

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/server"
)

// Sources is where Build reads the facts from. Its zero value reads the real registries; a test supplies one or
// more funcs to see how Build reacts to a collection (or a door) that the real registries do not have today, for
// example a fake group RegisterGroup never registered.
type Sources struct {
	Groups      func() []GroupInfo
	Catalogue   func() []blackbox.CollectorInfo
	DefaultOn   func(catalogueID string) bool
	SQLServed   func() map[string]int
	SQLWithheld func() map[string]string
	// SQLSelectors lists every SQL selector row: the sub-selectors of the SQL extras plus the two fixed selectors
	// sqlDmv.health and sqlDmv.qhash.
	SQLSelectors func() []string
	ChartList    func() []string
	MCPList      func() []string
	// OpsList lists every group name the one-shot ops reader / CLI (`unravis ops blackbox --group`) accepts: the
	// host sample groups and the SQL service groups together. The CLI and the ops reader share one list, so the
	// cli and opsReader doors both read it.
	OpsList func() []string
	// SaltList reads the Salt module's own group tuple. It is a parsed Python source file, so unlike the other
	// doors it can fail; Build surfaces that as an error instead of silently treating a broken parse as an empty
	// list.
	SaltList func() ([]string, error)
	// CoverageHasGroup reports whether the coverage door maps a group explicitly.
	CoverageHasGroup func(group string) bool
	// Planned lists the collections the status table says are not built yet (see PlannedInfo); each becomes a "planned" row at
	// "not built".
	Planned func() []PlannedInfo
	// LegacyDoc returns the text of the old prose status doc, used only for best-effort legacyIds. A failure here
	// is not fatal: Build just finds no legacy ids.
	LegacyDoc func() (string, error)
}

func realGroups() []GroupInfo {
	regs := blackbox.RegisteredGroups()
	out := make([]GroupInfo, len(regs))
	for i, r := range regs {
		out[i] = GroupInfo{Name: r.Name, Optional: r.Optional}
	}
	return out
}

func realSQLSelectors() []string {
	return append([]string{"sqlDmv.health", "sqlDmv.qhash"}, blackbox.SQLExtraSelectors()...)
}

func realOpsList() []string {
	return append(clioffline.GroupNames(), clioffline.SQLGroupNames()...)
}

// saltGroupsTupleRe finds the _BLACKBOX_GROUPS = (...) assignment in tools/salt/_modules/unravis.py.
var saltGroupsTupleRe = regexp.MustCompile(`(?s)_BLACKBOX_GROUPS\s*=\s*\(([^)]*)\)`)

// saltGroupsStringRe pulls one quoted Python string literal out of the tuple body.
var saltGroupsStringRe = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)

// parseSaltGroups reads the _BLACKBOX_GROUPS tuple out of src (the Salt module source), as-is: another work order
// fixes its content, this one only reads it.
func parseSaltGroups(src string) ([]string, error) {
	src = stripPythonComments(src)
	m := saltGroupsTupleRe.FindStringSubmatch(src)
	if m == nil {
		return nil, errNoSaltTuple
	}
	var out []string
	for _, sm := range saltGroupsStringRe.FindAllStringSubmatch(m[1], -1) {
		if sm[1] != "" {
			out = append(out, sm[1])
		} else {
			out = append(out, sm[2])
		}
	}
	return out, nil
}

func realSaltList() ([]string, error) {
	root, err := repoRoot()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(root, "tools", "salt", "_modules", "unravis.py")) //nolint:gosec // a fixed path inside the repo
	if err != nil {
		return nil, err
	}
	return parseSaltGroups(string(data))
}

func realLegacyDoc() (string, error) {
	root, err := repoRoot()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(root, "docs", "blackbox", "COLLECTIONS-STATUS.md")) //nolint:gosec // a fixed path inside the repo
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// repoRoot walks up from the current working directory to find the directory holding go.mod.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errGoModNotFound
		}
		dir = parent
	}
}

// withDefaults fills every nil func field with a reader of the real registries.
func (s Sources) withDefaults() Sources {
	if s.Groups == nil {
		s.Groups = realGroups
	}
	if s.Catalogue == nil {
		s.Catalogue = blackbox.Catalogue
	}
	if s.DefaultOn == nil {
		s.DefaultOn = func(id string) bool { return blackbox.Config{}.CollectorOn(id) }
	}
	if s.SQLServed == nil {
		s.SQLServed = func() map[string]int { return bbsql.SampleKinds }
	}
	if s.SQLWithheld == nil {
		s.SQLWithheld = func() map[string]string { return bbsql.NotServedKinds }
	}
	if s.SQLSelectors == nil {
		s.SQLSelectors = realSQLSelectors
	}
	if s.ChartList == nil {
		s.ChartList = server.BlackboxSeriesGroups
	}
	if s.MCPList == nil {
		s.MCPList = mcp.BlackboxSeriesSelectors
	}
	if s.OpsList == nil {
		s.OpsList = realOpsList
	}
	if s.SaltList == nil {
		s.SaltList = realSaltList
	}
	if s.CoverageHasGroup == nil {
		s.CoverageHasGroup = coverage.HasGroup
	}
	if s.Planned == nil {
		s.Planned = realPlanned
	}
	if s.LegacyDoc == nil {
		s.LegacyDoc = realLegacyDoc
	}
	return s
}

// stripPythonComments drops "# ..." comments, so a group commented out of the tuple is not counted as accepted.
func stripPythonComments(src string) string {
	lines := strings.Split(src, "\n")
	for i, l := range lines {
		inStr := rune(0)
		for j, r := range l {
			switch {
			case inStr != 0:
				if r == inStr {
					inStr = 0
				}
			case r == '"' || r == '\'':
				inStr = r
			case r == '#':
				lines[i] = l[:j]
			}
			if lines[i] != l {
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}
