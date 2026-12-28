package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-audit-explorer/internal/iislog"
)

// Redis (BL-796) and MongoDB (BL-797) log counts: how many lines of each important kind the server wrote since the
// reading before. No line, key, query, address or user is kept: a line is only counted.

func init() {
	// completeness: api-only for both, read by name through blackbox series (chart viewer, `unravis blackbox series`, blackbox_get_series, Code mode)
	RegisterGroup("redisLog", true, newRedisLogGroup)
	RegisterGroup("mongoLog", true, newMongoLogGroup)
}

const (
	RedisLogName = "redisLog"
	MongoLogName = "mongoLog"
)

// dbLogRoundBytes is the most one round reads of one log; more is left for the next round and flagged.
const dbLogRoundBytes = 256 << 10

// DBLogGroup is what the logs of one database server said since the reading before. A count a server does not have
// stays zero.
type DBLogGroup struct {
	source   string // the group that read it, so the block is placed without a list of names
	Lines    int    `json:"lines"`
	Warnings int    `json:"warnings"`
	Errors   int    `json:"errors"`
	Fatal    int    `json:"fatal"`
	Restarts int    `json:"restarts"`
	// Redis: failed saves, out of memory and slow disk. MongoDB: slow operations and elections.
	SaveFailed int `json:"saveFailed"`
	OutOfMem   int `json:"outOfMemory"`
	SlowDisk   int `json:"slowDisk"`
	SlowOps    int `json:"slowOperations"`
	Elections  int `json:"elections"`
	// Behind says more was written than one round reads.
	Behind bool `json:"behind,omitempty"`

	salt saltKinds // the Salt minion log only (saltlog.go), never written from here
}

// redisLogPaths and mongoLogPaths find the log files. Variables so tests can use temporary ones.
var (
	redisLogPaths = func() []string {
		var out []string
		for _, e := range redisSources(SourcesEnv{RedisConfs: redisConfCandidates, ReadFile: readBounded}) {
			out = append(out, filepath.Join(e.Dir, strings.TrimSuffix(e.Pattern, "*")))
		}
		return out
	}
	mongoLogPaths = defaultMongoLogPaths
)

// defaultMongoLogPaths reads systemLog.path of the mongod.cfg of each installed server version.
func defaultMongoLogPaths() []string {
	var out []string
	for _, root := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432")} {
		if root == "" {
			continue
		}
		confs, _ := filepath.Glob(filepath.Join(root, "MongoDB", "Server", "*", "bin", "mongod.cfg"))
		for _, c := range confs {
			data, err := readBounded(c, maxRedisConfBytes)
			if err != nil {
				continue
			}
			if p := mongoLogPath(data); p != "" && filepath.IsAbs(p) {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

// mongoLogPath is the systemLog.path of a mongod.cfg, or "" when it names no log file. No other value is read.
func mongoLogPath(data []byte) string {
	inLog, path, dest := false, "", ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r \t")
		if line == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			inLog = line == "systemLog:"
			continue
		}
		if !inLog {
			continue
		}
		key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		switch key {
		case "path":
			path = value
		case "destination":
			dest = value
		}
	}
	if dest != "" && !strings.EqualFold(dest, "file") {
		return ""
	}
	return path
}

func readBounded(path string, limit int64) ([]byte, error) {
	f, err := iislog.OpenShared(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, limit))
}

type logTail struct {
	path   string
	offset int64
}

type dbLogGroup struct {
	name  string
	tails []*logTail
	count func(*DBLogGroup, []byte)
}

func newRedisLogGroup(GroupDeps) (Group, error) {
	return newDBLogGroup("redisLog", redisLogPaths(), countRedisLine)
}

func newMongoLogGroup(GroupDeps) (Group, error) {
	return newDBLogGroup("mongoLog", mongoLogPaths(), countMongoLine)
}

func newDBLogGroup(name string, paths []string, count func(*DBLogGroup, []byte)) (Group, error) {
	g := &dbLogGroup{name: name, count: count}
	seen := map[string]bool{}
	found := false
	for _, p := range paths {
		if seen[strings.ToLower(p)] || len(g.tails) >= maxRedisConfs {
			continue
		}
		seen[strings.ToLower(p)] = true
		info, err := os.Stat(p)
		if errors.Is(err, fs.ErrNotExist) {
			g.tails = append(g.tails, &logTail{path: p}) // not written yet: read from its start when it appears
			continue
		}
		if err != nil {
			return nil, err // the log is there but cannot be looked at: say so, never "no errors"
		}
		// Start at the end: what happened before the recorder started is not counted as new.
		g.tails = append(g.tails, &logTail{path: p, offset: info.Size()})
		found = true
	}
	if !found {
		return nil, errNotApplicable
	}
	return g, nil
}

func (g *dbLogGroup) Name() string   { return g.name }
func (g *dbLogGroup) Optional() bool { return true }
func (g *dbLogGroup) Close() error   { return nil }

func (g *dbLogGroup) Collect(time.Time, float64) (any, error) {
	out := &DBLogGroup{source: g.name}
	failed := 0
	for _, t := range g.tails {
		if err := g.read(out, t); err != nil {
			failed++ // its offset did not move, so the lines are counted when it can be read again
		}
	}
	if failed == len(g.tails) {
		return nil, errGroupUnavailable
	}
	return out, nil
}

// read counts the whole new lines of one log.
func (g *dbLogGroup) read(out *DBLogGroup, t *logTail) error {
	f, err := iislog.OpenShared(t.path)
	if errors.Is(err, fs.ErrNotExist) {
		t.offset = 0 // rotated away; the new file is read from its start
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Size() < t.offset {
		t.offset = 0 // replaced under the same name
	}
	size := min(info.Size()-t.offset, dbLogRoundBytes)
	if size <= 0 {
		return nil
	}
	buf := make([]byte, size)
	n, err := f.ReadAt(buf, t.offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	end := bytes.LastIndexByte(buf[:n], '\n') + 1
	if end == 0 {
		if int64(n) == dbLogRoundBytes {
			t.offset += int64(n) // one line longer than the whole budget: skipped, never re-read for ever
			out.Behind = true
		}
		return nil // a line still being written
	}
	for _, line := range bytes.Split(buf[:end], []byte("\n")) {
		if line = bytes.TrimRight(line, "\r"); len(line) > 0 {
			g.count(out, line)
		}
	}
	t.offset += int64(end)
	if t.offset < info.Size() && int64(n) == dbLogRoundBytes {
		out.Behind = true
	}
	return nil
}

// Kinds of a server log line, a closed set. The counters above and the log tail of a bundle (bundle_logs.go) use the same
// recognisers, so both agree on what a line is.
const (
	logKindSaveFailed = "save-failed"
	logKindOutOfMem   = "out-of-memory"
	logKindSlowDisk   = "slow-disk"
	logKindRestart    = "restart"
	logKindSlowOp     = "slow-operation"
	logKindElection   = "election"
)

// redisLogLine is what is kept of one Redis log line: whether it carries the warning mark and its fixed kind ("" when it is
// none of them). mark is the index of the mark among the fields of the line, 0 when the line has none.
func redisLogLine(f [][]byte, line []byte) (warning bool, kind string, mark int) {
	// The mark follows the time, which Linux builds put after a year and Windows builds do not.
	for i := 1; i+1 < len(f) && i < 6; i++ {
		if bytes.Count(f[i], []byte(":")) == 2 {
			warning, mark = string(f[i+1]) == "#", i+1
			break
		}
	}
	has := func(s string) bool { return bytes.Contains(line, []byte(s)) }
	switch {
	case has("Background saving error"), has("MISCONF"), has("Can't save in background"), has("Error saving"), has("Error writing to the AOF file"):
		kind = logKindSaveFailed
	case has("Out Of Memory"), has("OOM command not allowed"):
		kind = logKindOutOfMem
	case has("Asynchronous AOF fsync is taking too long"):
		kind = logKindSlowDisk
	case has("Server started"), has("Server initialized"):
		kind = logKindRestart
	}
	return warning, kind, mark
}

// countRedisLine counts one line of "pid:role DD Mon YYYY HH:MM:SS.mmm <mark> message"; the mark # is a warning.
func countRedisLine(out *DBLogGroup, line []byte) {
	out.Lines++
	warning, kind, _ := redisLogLine(bytes.Fields(line), line)
	if warning {
		out.Warnings++
	}
	switch kind {
	case logKindSaveFailed:
		out.SaveFailed++
	case logKindOutOfMem:
		out.OutOfMem++
	case logKindSlowDisk:
		out.SlowDisk++
	case logKindRestart:
		out.Restarts++
	}
}

// mongoLine is the part of one JSON log line of MongoDB 4.4 and later that is read: severity s, component c, message msg, and
// for the bundle the log message number and the time. attr, which holds the data, is never decoded.
type mongoLine struct {
	S   string `json:"s"`
	C   string `json:"c"`
	Msg string `json:"msg"`
	ID  uint32 `json:"id"`
	T   struct {
		Date time.Time `json:"$date"`
	} `json:"t"`
}

func (l mongoLine) kind() string {
	switch {
	case l.Msg == "Slow query":
		return logKindSlowOp
	case l.C == "ELECTION" && strings.HasPrefix(l.Msg, "Starting an election"):
		return logKindElection
	case l.Msg == "Waiting for connections":
		return logKindRestart
	}
	return ""
}

// countMongoLine counts one line of the JSON log of MongoDB 4.4 and later: severity s, component c, message msg.
func countMongoLine(out *DBLogGroup, line []byte) {
	var l struct {
		S   string `json:"s"`
		C   string `json:"c"`
		Msg string `json:"msg"`
	}
	if json.Unmarshal(line, &l) != nil || l.S == "" {
		return // not a line of the declared layout
	}
	out.Lines++
	switch l.S {
	case "F":
		out.Fatal++
	case "E":
		out.Errors++
	case "W":
		out.Warnings++
	}
	switch (mongoLine{C: l.C, Msg: l.Msg}).kind() {
	case logKindSlowOp:
		out.SlowOps++
	case logKindElection:
		out.Elections++
	case logKindRestart:
		out.Restarts++
	}
}
