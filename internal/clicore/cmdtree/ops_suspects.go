package cmdtree

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/correlate"
	"api-audit-explorer/internal/investigate"
	"api-audit-explorer/internal/ops"
)

// `unravis ops suspects` (BL-1178): the answer of `unravis blackbox suspects` for the one recording on THIS server, read once from its
// files. It is the same engine (internal/correlate) with the same inputs as the app route; the only differences are the reader's own
// bounds (a shorter window, the caps) and the ops rule for text that the monitored host wrote.

// opsSuspectsMaxWindow bounds the incident and the comparison window: the reader has 256 MiB of memory and reads both, with the hours
// around the incident that the server facts need.
const opsSuspectsMaxWindow = 6 * time.Hour

const opsSuspectsNote = "A named suspect is a place to look, never a proven cause. ruled_out means what the suspect needs was read in full and showed nothing; missing or partial data is cannot_tell, with a reason code. links are named suspects seen in the same minute. evidence lists at most 8 readings: the first and the highest (evidenceCut, evidenceTotal)."

// A key this program shapes (a query fingerprint, a number, an event id) is printed whatever it is; a name the host wrote
// (correlate's HostKey and HostSay) needs --include-text.
var opsSuspectKeyRe = regexp.MustCompile(`^(0x[0-9A-Fa-f]{1,32}|[0-9]{1,10}|slowio|WAS [0-9]{1,5})$`)

// opsSuspectsReasons is the closed list of reason codes, in the words of the help.
var opsSuspectsReasons = strings.Join(correlate.Reasons(), ", ")

type opsSuspectEvidence struct {
	T          string    `json:"t"`
	Collection string    `json:"collection"`
	Key        string    `json:"key,omitempty"`
	KeyText    *ops.Text `json:"keyText,omitempty"`
	Say        string    `json:"say,omitempty"`
	SayText    *ops.Text `json:"sayText,omitempty"`
}

type opsSuspect struct {
	ID                string               `json:"id"`
	Title             string               `json:"title"`
	Verdict           string               `json:"verdict"`
	Why               string               `json:"why"`
	Reason            string               `json:"reason,omitempty"`
	Key               string               `json:"key,omitempty"`
	KeyText           *ops.Text            `json:"keyText,omitempty"`
	FirstSeen         string               `json:"firstSeen,omitempty"`
	AfterOnsetSeconds *int                 `json:"afterOnsetSeconds,omitempty"`
	Evidence          []opsSuspectEvidence `json:"evidence"`
	EvidenceTotal     int                  `json:"evidenceTotal"`
	EvidenceCut       bool                 `json:"evidenceCut"`
	Collections       []string             `json:"collections"`
}

type opsSuspectsData struct {
	Host          string           `json:"host"`
	Window        opsWindowOut     `json:"window"`
	CompareWindow opsWindowOut     `json:"compareWindow"`
	TimeZone      string           `json:"timeZone"`
	Onset         string           `json:"onset,omitempty"`
	Suspects      []opsSuspect     `json:"suspects"`
	Links         []correlate.Link `json:"links"`
	RuledOut      []string         `json:"ruledOut"`
	TextLeftOut   bool             `json:"textLeftOut"`
	Note          string           `json:"note"`
	Warnings      []string         `json:"warnings"`
	Truncated     bool             `json:"truncated"`
	Caps          []string         `json:"caps"`
}

func (st *state) opsSuspectsCmd() *cobra.Command {
	var (
		compareFrom, compareTo string
		includeText            bool
		fl                     *opsFlags
	)
	spec := opsSpec{Op: "ops.suspects", Verb: "suspects", NeedsWindow: true,
		Args: func() (map[string]string, *clicore.Error) {
			return opsSuspectsArgs(fl, compareFrom, compareTo, includeText)
		},
		Run: opsSuspectsRun}
	c, f := st.opsVerb(spec, "suspects",
		"Line up this server's Blackbox recording by time for an incident window and name, rule out or cannot-tell each suspect (one JSON answer, read only)",
		`Reads the Blackbox recording FILES on this server (you never give a path) around the incident --from to --to (UTC, at most 6 hours) and prints one answer, then exits. It is the answer of 'unravis blackbox suspects' for this one server, made on the server itself: processor, memory, disk, network, web requests (queued, refused or slow), one slow or failing web route, .NET garbage collection, waits for SQL Server memory, trouble in the Redis or MongoDB log, application pool, crash dump, server change, SQL blocking, plan change, query cost, deadlocks, sign-ins, error log, Redis and MongoDB (`+strconv.Itoa(len(correlate.IDs()))+` suspects), each named, ruled_out or cannot_tell with the reason and the readings behind it, plus links between named suspects seen in the same minute. A cannot_tell suspect has a reason code (`+opsSuspectsReasons+`). A suspect lists at most 8 readings, the first and the highest; evidenceCut and evidenceTotal say when there were more.

Each window is compared with the same length just before it; --compare-from and --compare-to (both, not overlapping the incident) choose another. A named suspect is a place to look, never a proven cause. A collection that was not recorded, or could not be read in full, is never ruled out. The SQL suspects read the files of the SQL service, which only administrators and SYSTEM may open (run the reader as one of them, as Salt does). Numbers, query fingerprints and fixed words are printed; names written by this server (processes, pools, dump files, services) are left out unless --include-text, and then they are scrubbed and marked untrusted.

It reads only: the live recorder is never blocked. Caps (5000 rows, 256 MiB read, 2 MiB printed, 60 seconds) can only be lowered with --max-rows, --max-bytes-read, --max-bytes-out and --max-wall; a cap that cuts the read gives meta.coverage "partial", exit code 7, and nothing is ruled out from the cut part. No recording on this server: NOT_FOUND (exit 5). A recordings folder that is a link, or that holds case data: PERMISSION_DENIED (exit 4).`,
		"  unravis ops suspects --from 2026-12-06T09:00:00Z --to 2026-12-06T09:30:00Z --json\n"+
			"  unravis ops suspects --from 2026-12-06T09:00:00Z --to 2026-12-06T09:30:00Z --compare-from 2026-12-05T09:00:00Z --compare-to 2026-12-05T09:30:00Z --include-text --json")
	fl = f
	flg := c.Flags()
	flg.StringVar(&compareFrom, "compare-from", "", "start of the window to compare with, UTC, RFC 3339; with --compare-to (default: the same length just before --from)")
	flg.StringVar(&compareTo, "compare-to", "", "end of the window to compare with, UTC, RFC 3339; with --compare-from")
	flg.BoolVar(&includeText, "include-text", false, "also print names written by this server (processes, pools, services), scrubbed and marked untrusted; off by default")
	return c
}

func opsSuspectsArgs(f *opsFlags, compareFrom, compareTo string, includeText bool) (map[string]string, *clicore.Error) {
	bad := func(words, action string) (map[string]string, *clicore.Error) {
		return nil, clicore.NewError(ops.CodeFor(ops.BadArgument), words, action)
	}
	w, e := ops.ParseWindow(f.from, f.to, false)
	if e != nil {
		return nil, e
	}
	args := map[string]string{}
	var from, to time.Time
	if compareFrom != "" || compareTo != "" {
		c, e := ops.ParseWindow(compareFrom, compareTo, false)
		if e != nil {
			return bad("--compare-from and --compare-to go together: two RFC 3339 times with a zone, the first before the second.", "Give both, or leave both out.")
		}
		from, to = c.From, c.To
		args["compareFrom"], args["compareTo"] = from.Format(time.RFC3339Nano), to.Format(time.RFC3339Nano)
	}
	if _, _, ok := correlate.Windows(w.From, w.To, from, to, opsSuspectsMaxWindow); !ok {
		return bad("Each window is at most 6 hours, and the comparison window must not overlap the incident window.",
			"Shorten the window; for up to 24 hours use 'unravis blackbox suspects' on the machine that holds the dashboard.")
	}
	if includeText {
		args["includeText"] = "true"
	}
	return args, nil
}

// opsSuspectsRead reads the host samples of the windows. partial is true when any part of them could not be read.
func opsSuspectsRead(ctx context.Context, rec *opsRecording, b *ops.Budget, windows ...investigate.Window) (samples []blackbox.Sample, partial bool, warnings []string, err *clicore.Error) {
	for _, w := range windows {
		wr, e := clioffline.ReadWindow(ctx, rec.src, rec.m, clioffline.WindowOptions{From: w.Start, To: w.End, AddRead: b.AddRead,
			Each: func(part []blackbox.Sample) bool { samples = append(samples, part...); return true }})
		if e != nil {
			return nil, false, nil, e
		}
		partial = partial || !wr.Complete()
		warnings = append(warnings, opsReadWarnings(wr)...)
		if wr.BytesCut || wr.Interrupted {
			break
		}
	}
	return correlate.SortUnique(samples), partial, warnings, nil
}

func opsSuspectsRun(ctx context.Context, req opsReq) (opsResult, *clicore.Error) {
	rec, e := openRecording(ctx)
	if e != nil {
		return opsResult{}, e
	}
	b := req.Budget
	var cf, ct time.Time
	if v := req.Args["compareFrom"]; v != "" {
		cf, _ = time.Parse(time.RFC3339Nano, v)
		ct, _ = time.Parse(time.RFC3339Nano, req.Args["compareTo"])
	}
	incident, reference, _ := correlate.Windows(req.Window.From, req.Window.To, cf, ct, opsSuspectsMaxWindow)
	samples, partial, warnings, e := opsSuspectsRead(ctx, rec, b, reference, correlate.Wide(incident))
	if e != nil {
		return opsResult{}, e
	}
	in := correlate.Input{Incident: incident, Reference: reference, Samples: samples, Partial: partial, Rows: correlate.RowEvents(samples, incident),
		Host: correlate.HostInput(rec.m, samples), Config: opsReadConfig()}
	for _, part := range []struct {
		win  investigate.Window
		into *[]blackbox.SQLSample
	}{{reference, &in.SQL}, {incident, &in.SQL}, {correlate.Tail(incident), &in.SQLAfter}} {
		rd, e := clioffline.ReadSQLWindow(ctx, rec.src, clioffline.SQLWindowOptions{From: part.win.Start, To: part.win.End, AddRead: b.AddRead, Extras: map[string]bool{}},
			func(ss []blackbox.SQLSample) bool { *part.into = append(*part.into, ss...); return true })
		if e != nil {
			return opsResult{}, e
		}
		r := rd.Report
		if rd.BytesCut || rd.Interrupted || r.Dropped > 0 || r.Corrupt > 0 || r.Torn > 0 || r.Newer || r.Locked || r.Limited || r.Unsupported {
			in.PartialSQL = true
			in.SQLLocked = in.SQLLocked || r.Locked
		}
		warnings = append(warnings, opsSQLWarnings(rd, 0, false)...)
	}
	res := correlate.Run(in)
	b.Expired()
	includeText := req.Args["includeText"] == "true"
	data := opsSuspectsData{Host: rec.host, Window: opsWindowText(req.Window), TimeZone: "UTC",
		CompareWindow: opsWindowOut{From: reference.Start.Format(time.RFC3339), To: reference.End.Format(time.RFC3339)},
		Suspects:      []opsSuspect{}, Links: res.Links, RuledOut: res.RuledOut, Note: opsSuspectsNote, Warnings: []string{}}
	if res.Onset != nil {
		data.Onset = res.Onset.UTC().Format(time.RFC3339)
	}
	untrusted := false
	for _, s := range res.Suspects {
		if !b.AddRows(1) {
			break
		}
		data.Suspects = append(data.Suspects, opsSuspectOut(s, includeText, &untrusted, &data.TextLeftOut))
	}
	seen := map[string]bool{}
	for _, w := range warnings {
		if !seen[w] {
			seen[w] = true
			data.Warnings = append(data.Warnings, w)
		}
	}
	sort.Strings(data.Warnings)
	data.Caps = b.Hit()
	if data.Caps == nil {
		data.Caps = []string{}
	}
	data.Truncated = len(data.Caps) > 0
	return opsResult{Data: data, Rows: len(data.Suspects), BytesRead: b.Read(), UntrustedText: untrusted}, nil
}

// opsSuspectText splits one value into what may be printed as it is and what only --include-text prints, scrubbed and marked.
func opsSuspectText(v string, safe, includeText bool, untrusted, left *bool) (string, *ops.Text) {
	switch {
	case v == "":
		return "", nil
	case safe:
		return v, nil
	case includeText:
		*untrusted = true
		t := ops.UntrustedMasked(v)
		return "", &t
	}
	*left = true
	return "", nil
}

func opsSuspectOut(s correlate.Suspect, includeText bool, untrusted, left *bool) opsSuspect {
	o := opsSuspect{ID: s.ID, Title: s.Title, Verdict: s.Verdict, Why: s.Why, Reason: s.Reason, AfterOnsetSeconds: s.AfterOnsetSeconds,
		EvidenceTotal: s.EvidenceTotal, EvidenceCut: s.EvidenceCut,
		Evidence: []opsSuspectEvidence{}, Collections: s.Collections}
	if s.FirstSeen != nil {
		o.FirstSeen = s.FirstSeen.UTC().Format(time.RFC3339)
	}
	o.Key, o.KeyText = opsSuspectText(s.Key, !s.HostKey || opsSuspectKeyRe.MatchString(s.Key), includeText, untrusted, left)
	for _, e := range s.Evidence {
		x := opsSuspectEvidence{T: e.T.UTC().Format(time.RFC3339), Collection: e.Collection}
		x.Key, x.KeyText = opsSuspectText(e.Key, !e.HostKey || opsSuspectKeyRe.MatchString(e.Key), includeText, untrusted, left)
		// A server change quotes the old and new value, which the host wrote; every other sentence is the program's own with numbers.
		x.Say, x.SayText = opsSuspectText(e.Say, !e.HostSay, includeText, untrusted, left)
		o.Evidence = append(o.Evidence, x)
	}
	return o
}
