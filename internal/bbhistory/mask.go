package bbhistory

import (
	"regexp"
	"strconv"
	"strings"

	"api-audit-explorer/internal/blackbox"
)

// Host paths never leave a history row. The watched-paths collector gives a path of the recorder's own fixed list by name and any other path as
// "added path N" (the rule of blackbox_get_facts); the log files collector gives the file name without its folder; and every other text of a
// row that holds a drive path or a UNC path has that path replaced. The engine applies this once, so the route, the command line, the MCP tool
// and the ops reader all return the same masked rows.

// PathWithheld stands where a path was removed from a text.
const PathWithheld = "(path withheld)"

var hostPathRe = regexp.MustCompile(`(?i)(?:[A-Z]:[\\/]|\\\\[^\s\\/"]+[\\/])[^\s"'<>|*?]*`)

// MaskPaths replaces every drive path and UNC path in s.
func MaskPaths(s string) string {
	if !strings.ContainsAny(s, `\/`) {
		return s
	}
	return hostPathRe.ReplaceAllString(s, PathWithheld)
}

func baseName(p string) string {
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		p = p[i+1:]
	}
	return MaskPaths(p)
}

var fixedPathSet = func() map[string]bool {
	m := map[string]bool{}
	for _, p := range blackbox.FixedPaths() {
		m[strings.ToLower(p)] = true
	}
	return m
}()

// maskRowValues masks the values of one row of a collector, in place.
func maskRowValues(collector string, v map[string]any) {
	added := 0
	var walk func(parent string, x any) any
	walk = func(parent string, x any) any {
		switch t := x.(type) {
		case string:
			return MaskPaths(t)
		case []any:
			for i := range t {
				t[i] = walk(parent, t[i])
			}
			return t
		case map[string]any:
			for k, e := range t {
				if s, ok := e.(string); ok && k == "path" {
					switch collector {
					case "paths":
						if fixedPathSet[strings.ToLower(s)] {
							t[k] = s
						} else {
							added++
							t[k] = "added path " + strconv.Itoa(added)
						}
					case "logs":
						t[k] = baseName(s)
					default:
						t[k] = MaskPaths(s)
					}
					continue
				}
				t[k] = walk(k, e)
			}
			return t
		}
		return x
	}
	for k, e := range v {
		v[k] = walk(k, e)
	}
}
