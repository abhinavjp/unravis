package blackbox

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/iislog"
)

// BL-798 HTTPERR counts: the requests HTTP.sys refused or dropped itself (a stopped or full app pool, idle timeouts),
// which never reach the IIS site logs. Only counts by reason, app pool and 503 are kept: no address, URL or host.

func init() { RegisterGroup("httpErr", true, newHTTPErrGroup) }

const (
	// httpErrRoundBytes is the most one round reads; more is left for the next round and flagged.
	httpErrRoundBytes = 256 << 10
	// httpErrHeaderBytes is how much of a file is read to find its column names.
	httpErrHeaderBytes = 4 << 10
	// httpErrMaxNames bounds the reasons and the pools of one round; the rest are counted under "other".
	httpErrMaxNames = 24
	httpErrOther    = "other"
)

var httpErrName = regexp.MustCompile(`^[A-Za-z0-9_$#-]{1,64}$`)

// httpErrFolder is where HTTP.sys writes by default. A variable so tests can use a temporary folder.
var httpErrFolder = func() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		return ""
	}
	return filepath.Join(root, "System32", "LogFiles", "HTTPERR")
}

// HTTPErrGroup is what HTTP.sys logged since the reading before.
type HTTPErrGroup struct {
	Lines   int            `json:"lines"`
	Status  int            `json:"status503"`
	Reasons map[string]int `json:"reasons,omitempty"`
	Pools   map[string]int `json:"pools,omitempty"`
	// Behind says more was written than one round reads.
	Behind bool `json:"behind,omitempty"`
}

type httpErrGroup struct {
	folder  string
	name    string
	offset  int64
	columns map[string]int
}

func newHTTPErrGroup(GroupDeps) (Group, error) {
	folder := httpErrFolder()
	if folder == "" {
		return nil, errNotApplicable
	}
	g := &httpErrGroup{folder: folder}
	names, err := g.files()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errNotApplicable
	}
	if err != nil {
		return nil, err // the folder is there but cannot be listed: say so, never "no errors"
	}
	// Start at the end of the newest file: what happened before the recorder started is not counted as new.
	if len(names) > 0 {
		newest := names[len(names)-1]
		g.name, g.offset = newest.name, newest.size
	}
	return g, nil
}

func (g *httpErrGroup) Name() string   { return "httpErr" }
func (g *httpErrGroup) Optional() bool { return true }
func (g *httpErrGroup) Close() error   { return nil }

type httpErrFile struct {
	name string
	size int64
	mod  time.Time
}

// files lists the HTTPERR logs, oldest first.
func (g *httpErrGroup) files() ([]httpErrFile, error) {
	entries, err := os.ReadDir(g.folder)
	if err != nil {
		return nil, err
	}
	var out []httpErrFile
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		if !strings.HasPrefix(n, "httperr") || !strings.HasSuffix(n, ".log") || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, httpErrFile{e.Name(), info.Size(), info.ModTime()})
	}
	// ReadDir is in name order; httperr10 sorts before httperr9, so order by the time of the last write.
	slices.SortStableFunc(out, func(a, b httpErrFile) int { return a.mod.Compare(b.mod) })
	return out, nil
}

func (g *httpErrGroup) Collect(time.Time, float64) (any, error) {
	files, err := g.files()
	if err != nil {
		return nil, errGroupUnavailable
	}
	out := &HTTPErrGroup{Reasons: map[string]int{}, Pools: map[string]int{}}
	budget := int64(httpErrRoundBytes)
	// The file being read, then every file written after it.
	from := 0
	for i, f := range files {
		if f.name == g.name {
			from = i
			if f.size < g.offset {
				g.offset, g.columns = 0, nil // replaced under the same name
			}
		}
	}
	for _, f := range files[from:] {
		if f.name != g.name {
			g.name, g.offset, g.columns = f.name, 0, nil
		}
		if budget <= 0 {
			out.Behind = true
			break
		}
		used, more, err := g.read(out, f, budget)
		if err != nil {
			return nil, errGroupUnavailable
		}
		budget -= used
		if more {
			out.Behind = true
			break
		}
	}
	return out, nil
}

// read counts the whole new lines of one file, up to limit bytes, and says whether complete lines are left.
func (g *httpErrGroup) read(out *HTTPErrGroup, f httpErrFile, limit int64) (used int64, more bool, err error) {
	h, err := iislog.OpenShared(filepath.Join(g.folder, f.name))
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = h.Close() }()
	if g.columns == nil {
		head := make([]byte, httpErrHeaderBytes)
		n, err := h.ReadAt(head, 0)
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, false, err
		}
		for _, line := range strings.Split(string(head[:n]), "\n") {
			g.header(line)
		}
	}
	size := min(f.size-g.offset, limit)
	if size <= 0 {
		return 0, f.size > g.offset, nil
	}
	buf := make([]byte, size)
	n, err := h.ReadAt(buf, g.offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return 0, false, err
	}
	end := bytes.LastIndexByte(buf[:n], '\n') + 1
	if end == 0 {
		if int64(n) == limit {
			g.offset += int64(n) // one line longer than the whole budget: skipped, never re-read for ever
			return int64(n), true, nil
		}
		return 0, false, nil // a line still being written
	}
	for _, line := range strings.Split(string(buf[:end]), "\n") {
		g.line(out, line)
	}
	g.offset += int64(end)
	return int64(end), g.offset < f.size && int64(n) == limit, nil
}

func (g *httpErrGroup) header(line string) {
	rest, ok := strings.CutPrefix(line, "#Fields:")
	if !ok {
		return
	}
	g.columns = map[string]int{}
	for i, name := range strings.Fields(rest) {
		g.columns[name] = i
	}
}

func (g *httpErrGroup) line(out *HTTPErrGroup, line string) {
	line = strings.TrimRight(line, "\r")
	if line == "" {
		return
	}
	if line[0] == '#' {
		g.header(line)
		return
	}
	fields := strings.Fields(line)
	get := func(name string) string {
		if i, ok := g.columns[name]; ok && i < len(fields) {
			return fields[i]
		}
		return ""
	}
	reason := get("s-reason")
	if reason == "" || reason == "-" {
		return // not a row of the declared layout
	}
	out.Lines++
	if get("sc-status") == "503" {
		out.Status++
	}
	countName(out.Reasons, reason)
	if pool := get("s-queuename"); pool != "" && pool != "-" {
		countName(out.Pools, pool)
	}
}

// countName counts a name from the log: one that is not a plain name, or one past the cap, counts under "other".
func countName(m map[string]int, name string) {
	if _, ok := m[name]; !ok && (!httpErrName.MatchString(name) || len(m) >= httpErrMaxNames) {
		name = httpErrOther
	}
	m[name]++
}
