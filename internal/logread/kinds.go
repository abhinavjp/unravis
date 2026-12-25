// Package logread is the one read-only reader of Unravis's own logs (BL-1022, docs/ops/LOGS-AND-DIAGNOSTICS-DESIGN.md). The command
// line (`unravis logs`, `unravis diag`), the ops reader (`unravis ops logs`, `ops diag`), the MCP tools and Code Mode all call it, so they
// share one catalogue, one set of caps and one scrubbing rule.
//
// What it guarantees, for every kind of log:
//   - the caller names a KIND from a closed list; no path, file name, glob or environment variable ever comes from the caller, and a
//     file is picked by its number (0 is the newest), never by name;
//   - every line is scrubbed BEFORE it is counted, searched, filtered, cut or returned, with a Carry that starts well above the first line
//     it shows, and a line that cannot be scrubbed with confidence is withheld whole;
//   - nothing is written, locked, followed through a link or created; files are opened with every share flag so a log can still rotate
//     or be pruned while it is read;
//   - reading stops at the byte budget and the caller's stop signals, and says so (Partial and the cap names);
//   - the admin-only logs are served only on the ops route, with a fixed set of fields per route (exposure.go).
//
// What it does not do: it does not decide who the caller is (the ops runner checks that), it does not read sealed or database files, and
// it never interprets what it reads: every line is untrusted text.
package logread

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Kind names one log. The list is closed.
type Kind string

const (
	KindApp         Kind = "app"
	KindCrash       Kind = "crash"
	KindSetup       Kind = "setup"
	KindBlackbox    Kind = "blackbox"
	KindFactory     Kind = "factory"
	KindOpsAudit    Kind = "ops-audit"
	KindKeeperAudit Kind = "keeper-audit"
)

// Route is the door a call came through. It decides which kinds exist for the caller and which fields a line may carry.
type Route int

const (
	// RouteUser is the plain command line, the MCP tools and Code Mode: the person's own logs, what the person's account can read.
	RouteUser Route = iota
	// RouteOps is `unravis ops logs|diag`, the one-shot reader that Salt runs: it adds the admin-only logs, with fewer fields.
	RouteOps
)

// The reader's fixed limits. A flag can lower them; nothing raises them.
const (
	// MaxBytesRead is the most a call reads from disk, summed over every file and block.
	MaxBytesRead int64 = 8 << 20
	// MaxOutBytes is the most an answer may hold (the text of its lines plus their fields).
	MaxOutBytes int64 = 2 << 20
	// MaxLines is the most lines a tail or a search returns.
	MaxLines = 500
	// DefaultLines is the default of --lines.
	DefaultLines = 100
	// MaxLineBytes is the most bytes of one returned line; a longer one is cut after scrubbing and marked.
	MaxLineBytes = 2048
	// MaxRawLine is the longest raw line the reader will scrub; a longer one is withheld whole, never cut first.
	MaxRawLine = 256 << 10
	// MaxFiles is how many files of one kind are listed.
	MaxFiles = 64
	// MaxText is the longest search text.
	MaxText = 128
	// MinText is the shortest search text.
	MinText = 2
	// leadInLines and leadInBytes are how far above the first line it shows a block starts feeding the scrubber's Carry.
	leadInLines = 200
	leadInBytes = 64 << 10
	blockBytes  = 128 << 10
)

// Errors. The messages are fixed sentences: they never repeat a path, a SID, a user name or a caller's text.
var (
	// ErrNoSuchLog is an unknown kind, a kind that does not exist for this caller, or a file number out of range.
	ErrNoSuchLog = errors.New("there is no such log")
	// ErrDenied is a log this caller's account may not read, or a folder that is not safe to read.
	ErrDenied = errors.New("that log is not available to this account")
	// ErrNotFound is a log whose folder or files do not exist on this PC.
	ErrNotFound = errors.New("that log does not exist on this PC")
	// ErrInvalid is a bad option (the message says which option).
	ErrInvalid = errors.New("invalid option")
)

// OptionError is an ErrInvalid that names the option and what is wrong with it.
type OptionError struct{ Msg string }

func (e *OptionError) Error() string        { return e.Msg }
func (e *OptionError) Is(target error) bool { return target == ErrInvalid }

func invalid(msg string) error { return &OptionError{Msg: msg} }

// spec is what the reader knows about a kind.
type spec struct {
	kind     Kind
	admin    bool   // served only on RouteOps
	perUser  bool   // lives in a person's own folder: refused to a SYSTEM caller
	desc     string // one plain sentence
	format   format
	span     bool // a tail may continue into the next older file (a rotated log); false for one report per file
	hasLevel bool // lines carry a level
	hasTime  bool // lines carry a time
}

type format int

const (
	fmtSlog format = iota // time=... level=... msg=...
	fmtDiag               // 2026-12-09T10:46:36.068Z word k=v
	fmtText               // free text, a report per file
	fmtOpsAudit
	fmtKeeperAudit
)

var specs = []spec{
	{kind: KindApp, perUser: true, desc: "The app's journey and error log: screens, actions, what the server answered, where a read failed.", format: fmtSlog, span: true, hasLevel: true, hasTime: true},
	{kind: KindCrash, perUser: true, desc: "Finished crash reports (the stack of a crash of the app). Raw files still being written are never read.", format: fmtText},
	{kind: KindSetup, perUser: true, desc: "The installer's logs: one file per install, update or repair.", format: fmtText},
	{kind: KindBlackbox, desc: "The recorder's diagnostics log: timings, counts and fixed codes of each round, and why it slowed down.", format: fmtDiag, span: true, hasTime: true},
	{kind: KindFactory, perUser: true, desc: "The unattended factory tasks' logs: one file per task (the file name is the task), with each run's steps and exit code.", format: fmtText},
	{kind: KindOpsAudit, admin: true, desc: "The audit of every ops-reader call (administrators only; some fields are left out).", format: fmtOpsAudit, span: true, hasTime: true},
	{kind: KindKeeperAudit, admin: true, desc: "The key keeper's audit of who asked it for what (administrators only; some fields are left out).", format: fmtKeeperAudit, span: true, hasTime: true},
}

func specOf(k Kind) (spec, bool) {
	for _, s := range specs {
		if s.kind == k {
			return s, true
		}
	}
	return spec{}, false
}

// KindInfo is one catalogue entry.
type KindInfo struct {
	Kind        Kind   `json:"kind"`
	Description string `json:"description"`
	AdminOnly   bool   `json:"adminOnly"`
	HasLevel    bool   `json:"hasLevel"`
	HasTime     bool   `json:"hasTime"`
}

// Catalogue lists the kinds that exist on a route, in a fixed order.
func Catalogue(route Route) []KindInfo {
	var out []KindInfo
	for _, s := range specs {
		if s.admin && route != RouteOps {
			continue
		}
		out = append(out, KindInfo{Kind: s.kind, Description: s.desc, AdminOnly: s.admin, HasLevel: s.hasLevel, HasTime: s.hasTime})
	}
	return out
}

// ParseKind checks a kind name against the closed list for a route. An admin-only kind on the user route is reported exactly like an
// unknown one, so the plain command line does not tell a caller that an admin-only log exists.
func ParseKind(route Route, name string) (Kind, error) {
	k := Kind(name)
	s, ok := specOf(k)
	if !ok || (s.admin && route != RouteOps) {
		return "", ErrNoSuchLog
	}
	return k, nil
}

// File is one file of a kind, newest first (Index 0).
type File struct {
	Index    int       `json:"file"`
	Name     string    `json:"name"`
	Bytes    int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
	path     string
}

// listFiles lists the files of a kind in dir, newest content first. Only regular files that match the kind's own naming are listed;
// links, folders, partial files (.pending), minidumps and anything else are left out.
func listFiles(s spec, dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		if errors.Is(err, os.ErrPermission) {
			return nil, ErrDenied
		}
		return nil, ErrDenied
	}
	type cand struct {
		name string
		rank int // rotation number or day, for the order
		mod  time.Time
		size int64
	}
	var cands []cand
	for _, e := range entries {
		if e.Type()&os.ModeType != 0 { // a link, a folder, a device: never read
			continue
		}
		name := e.Name()
		rank, ok := matchName(s.kind, name)
		if !ok {
			continue
		}
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		cands = append(cands, cand{name: name, rank: rank, mod: fi.ModTime(), size: fi.Size()})
	}
	switch s.kind {
	case KindApp, KindBlackbox, KindKeeperAudit:
		sort.Slice(cands, func(i, j int) bool { return cands[i].rank < cands[j].rank }) // 0 current, 1 the one before it
	case KindOpsAudit:
		sort.Slice(cands, func(i, j int) bool { return cands[i].name > cands[j].name }) // day files, newest day first
	default:
		sort.Slice(cands, func(i, j int) bool {
			if !cands[i].mod.Equal(cands[j].mod) {
				return cands[i].mod.After(cands[j].mod)
			}
			return cands[i].name > cands[j].name
		})
	}
	if len(cands) > MaxFiles {
		cands = cands[:MaxFiles]
	}
	files := make([]File, len(cands))
	for i, c := range cands {
		files[i] = File{Index: i, Name: displayName(c.name), Bytes: c.size, Modified: c.mod.UTC(), path: filepath.Join(dir, c.name)}
	}
	return files, nil
}

// matchName says whether a file name belongs to a kind, and its rotation number (0 for the current file).
func matchName(k Kind, name string) (int, bool) {
	rotated := func(base string) (int, bool) {
		if name == base {
			return 0, true
		}
		if strings.HasPrefix(name, base+".") {
			n, err := strconv.Atoi(name[len(base)+1:])
			if err == nil && n >= 1 && n <= 99 {
				return n, true
			}
		}
		return 0, false
	}
	switch k {
	case KindApp:
		return rotated("unravis.log")
	case KindBlackbox:
		return rotated("diagnostics.log")
	case KindKeeperAudit:
		return rotated("audit.log")
	case KindOpsAudit:
		ok := strings.HasPrefix(name, "ops-audit-") && strings.HasSuffix(name, ".jsonl") && len(name) == len("ops-audit-20060102.jsonl")
		return 0, ok
	case KindCrash:
		return 0, strings.HasPrefix(name, "crash-") && strings.HasSuffix(name, ".txt") // never .pending (raw) or .dmp
	case KindFactory:
		return 0, strings.HasSuffix(name, ".log") && len(name) > len(".log") // not index.json, the lock folder or the rotated .log.1
	case KindSetup:
		return 0, strings.HasPrefix(name, "setup-") && strings.HasSuffix(name, ".log")
	}
	return 0, false
}

// displayName is the name of a file as shown: only printable characters, so a name cannot carry a hidden character (a tag block, a
// format control) to the AI that reads the answer. The file itself is opened by its real name, kept in path (BL-1022 review F4).
func displayName(n string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return '?'
	}, n)
}
