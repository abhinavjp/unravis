// Package aireadable is the screen's way to change the AI-readable mark (BL-1007): the request the app hands to its own elevated copy, and
// what that copy does with it. The key keeper stays the only place a mark is written, and it checks everything again; this package adds the
// last look a person takes, in the elevated process, at exactly what will be stored.
package aireadable

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"unicode"

	"api-audit-explorer/internal/history"
	"api-audit-explorer/internal/keeper"
)

// Flag is the program argument that starts the elevated helper: `unravis.exe --ai-readable-helper <request>`. No MCP tool, Code mode
// function or automation runs it, and running it needs the Windows administrator prompt to do anything.
const Flag = "--ai-readable-helper"

// The actions.
const (
	ActionMark   = "mark"
	ActionUnmark = "unmark"
)

// The results of one change, the only words that travel back from the helper.
const (
	Done      = "done"
	Cancelled = "cancelled" // the person said no
	Changed   = "changed"   // the saved link or the marks are not what the screen showed
	Refused   = "refused"   // the key keeper does not let this caller change marks
	Full      = "full"
	Old       = "old"    // the key keeper is older than this program
	Failed    = "failed" // nothing was saved
	Unknown   = "unknown"
	Unsafe    = "unsafe" // this program may not be started as administrator from where it is
)

// Request is one change as the screen showed it.
type Request struct {
	Action      string   `json:"action"`
	ID          string   `json:"id"`
	Databases   []string `json:"databases,omitempty"`
	Collection  string   `json:"collection,omitempty"`
	Ops         []string `json:"ops,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"` // of the saved link, as shown
	Generation  uint64   `json:"generation"`            // of the policy, as shown
}

// Answer is what the helper writes back. It carries no text from a server.
type Answer struct {
	Result     string `json:"result"`
	Generation uint64 `json:"generation,omitempty"`
}

var reads = map[string]string{
	"analyze": "Totals and speed, compared with before", "breakdown": "Counts by result, type, hour or size", "coverage": "Which hours have data",
	"stats": "How much data is stored", "rollup": "Counts and timings per time block", "requests": "Single requests: name, result, time, size",
	"slowest": "The slowest requests", "activity": "What ran, in time order",
}

func okID(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for i, r := range s {
		alnum := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !alnum && (i == 0 || !strings.ContainsRune("._-", r)) {
			return false
		}
	}
	return true
}

// Valid checks a request with the key keeper's own name rules.
func Valid(r Request) bool {
	if !okID(r.ID) {
		return false
	}
	switch r.Action {
	case ActionUnmark:
		return len(r.Databases) == 0 && r.Collection == "" && len(r.Ops) == 0
	case ActionMark:
	default:
		return false
	}
	if len(r.Fingerprint) != 64 || len(r.Databases) == 0 || len(r.Databases) > keeper.MaxOpsDatabases || len(r.Ops) == 0 {
		return false
	}
	seen := map[string]bool{}
	for _, d := range r.Databases {
		if k := strings.ToLower(d); !keeper.OpsDatabaseNameOK(d) || seen[k] {
			return false
		} else {
			seen[k] = true
		}
	}
	asked := map[string]bool{}
	for _, o := range r.Ops {
		if !slices.Contains(keeper.OpsReadOps, o) || asked[o] {
			return false
		}
		asked[o] = true
	}
	return keeper.OpsCollectionNameOK(r.Collection)
}

// Encode is the request as one program argument (no quoting can change it).
func Encode(r Request) (string, error) {
	raw, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// Decode reads an argument made by Encode and checks it.
func Decode(s string) (Request, error) {
	var r Request
	if len(s) > 30000 {
		return r, errors.New("request too long")
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return r, err
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&r); err != nil {
		return r, err
	}
	if !Valid(r) {
		return r, errors.New("request not valid")
	}
	return r, nil
}

// Call asks the key keeper.
type Call func(ctx context.Context, op string, args, out any) error

// Confirm shows one page of what will be stored and reports whether the person said yes.
type Confirm func(title, text string) bool

// Apply does one change in the elevated process. For a mark it reads the saved link and the policy again, refuses when they are not what the
// screen showed, shows the saved link and the full database list, and only then asks the keeper, which checks both once more under its lock.
func Apply(ctx context.Context, r Request, call Call, confirm Confirm) Answer {
	if !Valid(r) {
		return Answer{Result: Failed}
	}
	var reply keeper.OpsMarkReply
	if r.Action == ActionUnmark {
		if err := call(ctx, keeper.OpOpsUnmark, keeper.IDArgs{ID: r.ID}, &reply); err != nil {
			return Answer{Result: resultOf(err)}
		}
		return Answer{Result: Done, Generation: reply.Generation}
	}
	var link history.Recent
	if err := call(ctx, keeper.OpMongoDescribe, keeper.IDArgs{ID: r.ID}, &link); err != nil {
		var we *keeper.WireError
		if errors.As(err, &we) && we.Code == keeper.CodeNotFound {
			return Answer{Result: Changed}
		}
		return Answer{Result: resultOf(err)}
	}
	var marks keeper.OpsMarksReply
	if err := call(ctx, keeper.OpOpsMarks, nil, &marks); err != nil {
		return Answer{Result: resultOf(err)}
	}
	if keeper.LinkFingerprint(link) != r.Fingerprint || marks.Generation != r.Generation {
		return Answer{Result: Changed}
	}
	databases := append([]string(nil), r.Databases...)
	sort.Strings(databases)
	for _, page := range Pages(link, r, databases) {
		if !confirm("Let the AI agent read this", page) {
			return Answer{Result: Cancelled}
		}
	}
	args := keeper.OpsMarkArgs{ID: r.ID, Collection: r.Collection, Ops: r.Ops, ExpectFingerprint: r.Fingerprint, ExpectGeneration: &r.Generation}
	if len(databases) == 1 {
		args.Database = databases[0]
	} else {
		args.Databases = databases
	}
	if err := call(ctx, keeper.OpOpsMark, args, &reply); err != nil {
		return Answer{Result: resultOf(err)}
	}
	return Answer{Result: Done, Generation: reply.Generation}
}

// The box cannot scroll, so a page is kept to boxLines lines as wrapped at boxWidth characters: no name and not the question is ever below
// the bottom of the screen.
const (
	boxLines = 34
	boxWidth = 80
)

// wrapped is how many lines s takes in the box.
func wrapped(s string) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		width := 0
		for _, c := range l {
			width++
			if c > unicode.MaxASCII { // counted as wide: too many pages is safe, a clipped box is not
				width++
			}
		}
		n += max(1, (width+boxWidth-1)/boxWidth)
	}
	return n
}

// short cuts a name that only identifies the saved connection.
func short(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most]) + "..."
	}
	return s
}

// ends cuts the middle of a server name: its end says where it is as much as its start.
func ends(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most/2]) + "..." + string(r[len(r)-most/2:])
	}
	return s
}

// Pages is the text of the boxes the helper shows: the saved link, the collection, the reads and every database, one per line. A long list
// takes several boxes, each of which needs a yes.
func Pages(link history.Recent, r Request, databases []string) []string {
	asks := make([]string, len(r.Ops))
	for i, o := range r.Ops {
		asks[i] = "  " + reads[o]
	}
	head := fmt.Sprintf("Server: %s\nSaved connection: %s\nUser: %s\nCollection: %s\n\nQuestions it may ask:\n%s\n\nDatabases it may read, %d in all",
		Plain(ends(hostsOf(link.URI), 150)), short(Plain(link.Label), 100), short(Plain(link.Username), 100), Plain(r.Collection), strings.Join(asks, "\n"), len(databases))
	// Below the names: the "(page x of y):" the heading ends with, an empty line and the question.
	room := boxLines - wrapped(head) - 3
	var chunks [][]string
	var cur []string
	used := 0
	for _, d := range databases {
		name := Plain(d)
		n := wrapped("  " + name)
		if len(cur) > 0 && used+n > room {
			chunks, cur, used = append(chunks, cur), nil, 0
		}
		cur, used = append(cur, name), used+n
	}
	chunks = append(chunks, cur)
	out := make([]string, len(chunks))
	for i, c := range chunks {
		part := ""
		if len(chunks) > 1 {
			part = fmt.Sprintf(" (page %d of %d)", i+1, len(chunks))
		}
		out[i] = fmt.Sprintf("%s%s:\n  %s\n\nAllow this?", head, part, strings.Join(c, "\n  "))
	}
	return out
}

// hostsOf is the server part of a saved address, never a user name, a password or an option.
func hostsOf(uri string) string {
	raw := uri
	if !strings.Contains(raw, "://") {
		raw = "mongodb://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "not readable"
	}
	return u.Host
}

// Plain shows a name as text that cannot hide or reorder what is around it, and cannot start a new line: invisible and blank characters
// are taken out and every run of white space is one space.
func Plain(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) || keeper.Blank(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200]) + "..."
	}
	return s
}

func resultOf(err error) string {
	var we *keeper.WireError
	if errors.As(err, &we) {
		switch we.Code {
		case keeper.CodeRefused:
			return Refused
		case keeper.CodeFull:
			return Full
		case keeper.CodeMismatch:
			return Changed
		case keeper.CodeUnknownOp, keeper.CodeVersion:
			return Old
		}
	}
	return Failed
}
