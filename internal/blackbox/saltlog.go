package blackbox

import (
	"bytes"
	"os"
	"path/filepath"
	"time"
)

// Salt minion log counts (BL-1640): how many lines of each severity and fixed kind the Salt minion wrote since the
// reading before. No message, job, function, argument or address is kept: a line is only counted. It reads the log
// the same way as the Redis and MongoDB logs (dblog.go).

func init() {
	// completeness: api-only, read by name through blackbox series (chart viewer, `unravis blackbox series`, blackbox_get_series, Code mode)
	RegisterGroup(SaltLogName, true, newSaltLogGroup)
}

// SaltLogName is the recorder group of the Salt minion log.
const SaltLogName = "saltLog"

// SaltLogGroup is what the Salt minion log said since the reading before.
type SaltLogGroup struct {
	Lines             int `json:"lines"`
	Warnings          int `json:"warnings"`
	Errors            int `json:"errors"`
	Fatal             int `json:"fatal"` // CRITICAL
	Restarts          int `json:"restarts"`
	MasterUnreachable int `json:"masterUnreachable"`
	AuthFailed        int `json:"authFailed"`
	JobFailed         int `json:"jobFailed"`
	// Behind says more was written than one round reads.
	Behind bool `json:"behind,omitempty"`
}

// saltKinds are the salt-only counts, carried through the shared log reader.
type saltKinds struct{ masterUnreachable, authFailed, jobFailed int }

// saltLogPaths finds the minion log. A variable so tests can use temporary ones.
var saltLogPaths = func() []string {
	var out []string
	if d := os.Getenv("ProgramData"); d != "" {
		out = append(out, filepath.Join(d, "Salt Project", "Salt", "var", "log", "salt", "minion"))
	}
	if d := os.Getenv("SystemDrive"); d != "" {
		out = append(out, d+`\salt\var\log\salt\minion`)
	}
	return out
}

type saltLogGroup struct{ *dbLogGroup }

func newSaltLogGroup(GroupDeps) (Group, error) {
	g, err := newDBLogGroup(SaltLogName, saltLogPaths(), countSaltLine)
	if err != nil {
		return nil, err
	}
	return saltLogGroup{g.(*dbLogGroup)}, nil
}

func (g saltLogGroup) Collect(now time.Time, sec float64) (any, error) {
	v, err := g.dbLogGroup.Collect(now, sec)
	if err != nil {
		return nil, err
	}
	d := v.(*DBLogGroup)
	return &SaltLogGroup{Lines: d.Lines, Warnings: d.Warnings, Errors: d.Errors, Fatal: d.Fatal, Restarts: d.Restarts,
		MasterUnreachable: d.salt.masterUnreachable, AuthFailed: d.salt.authFailed, JobFailed: d.salt.jobFailed, Behind: d.Behind}, nil
}

// saltLine splits "date time [logger:line][LEVEL   ][pid] message" into its level and message. A line without that
// header (a traceback, a wrapped message) is not counted.
func saltLine(line []byte) (level string, msg []byte, ok bool) {
	if len(line) < 20 || line[0] < '0' || line[0] > '9' {
		return "", nil, false
	}
	i := bytes.Index(line, []byte("]["))
	if i < 0 {
		return "", nil, false
	}
	rest := line[i+2:]
	j := bytes.IndexByte(rest, ']')
	if j < 0 {
		return "", nil, false
	}
	switch level = string(bytes.TrimSpace(rest[:j])); level {
	case "CRITICAL", "ERROR", "WARNING", "INFO", "DEBUG", "TRACE", "PROFILE", "GARBAGE":
	default:
		return "", nil, false
	}
	msg = rest[j+1:]
	if len(msg) > 0 && msg[0] == '[' { // the process id
		if k := bytes.IndexByte(msg, ']'); k >= 0 {
			msg = msg[k+1:]
		}
	}
	return level, bytes.TrimSpace(msg), true
}

func saltHas(msg []byte, any ...string) bool {
	for _, a := range any {
		if bytes.Contains(msg, []byte(a)) {
			return true
		}
	}
	return false
}

func countSaltLine(out *DBLogGroup, line []byte) {
	level, msg, ok := saltLine(line)
	if !ok {
		return
	}
	out.Lines++
	switch level {
	case "CRITICAL":
		out.Fatal++
	case "ERROR":
		out.Errors++
	case "WARNING":
		out.Warnings++
	}
	switch {
	case bytes.HasPrefix(msg, []byte("Setting up the Salt Minion")):
		out.Restarts++
	case saltHas(msg, "Unable to sign_in to master", "Salt Master has rejected this minion", "Authentication failure"):
		out.salt.authFailed++
	case saltHas(msg, "SaltReqTimeoutError", "Master could not be reached", "No master could be reached", "Connection to master"):
		if !saltHas(msg, "established", "restored") {
			out.salt.masterUnreachable++
		}
	case saltHas(msg, "The minion function caused an exception", "Passed invalid arguments"):
		out.salt.jobFailed++
	}
}
