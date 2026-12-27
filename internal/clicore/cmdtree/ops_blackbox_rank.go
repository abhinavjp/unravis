package cmdtree

import (
	"context"
	"slices"
	"sort"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/mcp"
	"api-audit-explorer/internal/ops"
)

// opsRankFlags are --rank and the time it compares with (BL-1012).
type opsRankFlags struct {
	on       bool
	from, to string
}

// args checks the flags against the window and gives them as the reader's own words, or says in plain words why they cannot be used.
func (r opsRankFlags) args(f *opsFlags) (map[string]string, string) {
	if !r.on {
		if r.from != "" || r.to != "" {
			return nil, "--compare-from and --compare-to are for --rank only."
		}
		return nil, ""
	}
	out := map[string]string{"rank": "true"}
	if r.from == "" && r.to == "" {
		return out, ""
	}
	if r.from == "" || r.to == "" {
		return nil, "Give both --compare-from and --compare-to."
	}
	cmp, e := ops.ParseWindow(r.from, r.to, false)
	if e != nil {
		return nil, "The comparison time cannot be used. " + e.Message
	}
	w, e := ops.ParseWindow(f.from, f.to, true)
	if e != nil {
		return nil, e.Message
	}
	if words := bbrank.CheckComparison(w.From, w.To, cmp.From, cmp.To); words != "" {
		return nil, words
	}
	out["compareFrom"], out["compareTo"] = cmp.From.UTC().Format(time.RFC3339), cmp.To.UTC().Format(time.RFC3339)
	return out, ""
}

// opsRankedOnlyGaps is how many gaps the smaller answer still lists.
const opsRankedOnlyGaps = 50

// opsRankedOnly is the answer of a call with --rank or --iis-routes whose rows do not fit the output cap: the lists stay and the rows go.
func opsRankedOnly(data opsBlackboxData, b *ops.Budget) opsResult {
	data.Rows, data.Events, data.Summary = []opsBBRow{}, []opsBBEvent{}, []opsBBSummary{}
	if len(data.Gaps) > opsRankedOnlyGaps { // a long list of gaps would take the answer past the cap again; gapCount stays true
		data.Gaps = data.Gaps[:opsRankedOnlyGaps]
	}
	kept := "The ranked lists are whole. "
	if data.IISRoutes != nil {
		if data.Ranked == nil {
			kept = ""
		}
		kept += "The routes are as they were read. "
	}
	data.Warnings = append(slices.Clone(data.Warnings), "The answer was larger than the output cap, so its rows, events and summary figures, and gaps after the first 50, were left out. "+kept+
		"Use --summary, fewer groups or a shorter window for the rest.")
	sort.Strings(data.Warnings)
	data.Truncated, data.Caps = true, b.Hit()
	return opsResult{Data: data, BytesRead: b.Read()}
}

// opsRank ranks the machine figures of the window, whatever groups the call reads, and the figures of the SQL groups it does read (decision
// D-3), within what the call's budget has left.
// The second result says that the time ran out.
func opsRank(ctx context.Context, rec *opsRecording, req opsReq, sqlGroups []string) (*bbrank.Ranked, bool) {
	w := req.Window
	opt := clioffline.RankOptions{WindowOptions: clioffline.WindowOptions{From: w.From, To: w.To, AddRead: req.Budget.AddRead}, Now: opsNow(), MachineOnly: true, SQLGroups: sqlGroups,
		Key:      opsKeyName,
		RecordID: func(key string, at time.Time) string { return mcp.BlackboxRecordID(rec.host, "line", at, key) }}
	if req.Args["compareFrom"] != "" {
		opt.CompareFrom, _ = time.Parse(time.RFC3339, req.Args["compareFrom"])
		opt.CompareTo, _ = time.Parse(time.RFC3339, req.Args["compareTo"])
	}
	r, wr := clioffline.RankWindow(ctx, rec.src, rec.m, opt)
	return &r, wr.Interrupted
}
