package cmdtree

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/bbhistory"
	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/ops"
)

// `unravis ops history` (BL-1211 H8): the history.v1 answer (internal/bbhistory) for the one Blackbox recording on THIS server, read from its
// files by the one-shot reader. It is the same engine and the same words as the app route POST /api/blackbox/history and the MCP tool
// blackbox_get_history; there is no server route. It stays inside the reader's boundaries (docs/ops/OPS-READER-SPEC.md): a window of at most
// 7 days that ends no later than now, the load guard, the fixed caps (the bytes the engine reads are counted by the same Budget), the audit
// line, and no recorded text: a text value of a row is left out (the figures stay), so nothing needs the untrusted marking.

const opsHistoryDefaultLimit = bbhistory.DefaultPageLimit

// opsHistoryData is the answer: the history.v1 body of one server, with the server's complete flag also at the top, so a script reads it first.
type opsHistoryData struct {
	Complete bool                `json:"complete"`
	Host     string              `json:"host"`
	TextLeft bool                `json:"textLeftOut"`
	Caps     []string            `json:"caps"`
	History  *bbhistory.Response `json:"history"`
	Limits   map[string]any      `json:"limits"`
}

func (st *state) opsHistoryCmd() *cobra.Command {
	var (
		collectors []string
		cursor     string
		limit      int
		fl         *opsFlags
	)
	spec := opsSpec{Op: "ops.history", Verb: "history", NeedsWindow: true, History: true,
		Args: func() (map[string]string, *clicore.Error) { return opsHistoryArgs(fl, collectors, cursor, limit) },
		Run:  opsHistoryRun}
	c, f := st.opsVerb(spec, "history",
		"Say what this server's Blackbox recorded in a UTC window of at most 7 days, per collector, and what it could not give, with a closed status word per stretch (one JSON answer, read only)",
		`Reads the Blackbox recording FILES on this server (you never give a path) for the window --from to --to (UTC, from included, to excluded) and prints one history.v1 answer, then exits. It is the answer of the MCP tool blackbox_get_history for this one server: for every collector, stretches of time with a status word from a closed set: data, no_events (the recorder ran and saw nothing), never_recorded (before it recorded), collector_off (the collector was not enabled), collection_failed (it should have recorded and did not), expired (retention removed it) or restricted (not served). A missing hour is never shown as healthy or as zero.

Read complete first (at the top of the data and in history.servers[0].complete): false means the recording lost or could not give part of the window, and the stretches say which part and why. A cap that cut the read is not the same thing: it gives meta.coverage "partial", the cap names in meta.truncated and exit code 7. A missing hour is data, not an exit code.

--collector (repeat) limits what is read (cpu, memory, disk, network, procs, redis, sqlDmv, sqlDmv.qhash, ...; none means all). The first page has the coverage and the timeline; a later page (--cursor, history.page.nextCursor of the last answer, with the same --from, --to and --collector) is timeline rows only, at most --limit rows (1 to 5000 and not above the row cap; default 500). The SQL collectors read the files of the SQL service, which only administrators and SYSTEM may open (run the reader as one of them, as Salt does); SQL statement text is never served (qtext is restricted). Text values of a row are left out, never printed.

The window is at most 7 days (168 hours) and must end no later than now; read a long window page by page with --cursor (each page is at most --limit rows, and the caps below count the whole read); for a longer range use 'unravis blackbox history' (up to 366 days, saved Blackboxes) on the machine that holds the dashboard. It reads only: the live recorder is never blocked. Caps (5000 rows, 256 MiB read, 2 MiB printed, 60 seconds) can only be lowered with --max-rows, --max-bytes-read, --max-bytes-out and --max-wall. No recording on this server: NOT_FOUND (exit 5). A recordings folder that is a link, or that holds case data: PERMISSION_DENIED (exit 4).`,
		"  unravis ops history --from 2026-12-11T15:00:00Z --to 2026-12-11T17:00:00Z --collector cpu --collector sqlDmv --json\n"+
			"  unravis ops history --from 2026-12-11T15:00:00Z --to 2026-12-11T17:00:00Z --limit 200 --cursor CURSOR --json")
	fl = f
	flg := c.Flags()
	flg.StringArrayVar(&collectors, "collector", nil, "a collector to read (repeat for more, at most 32; none means all): cpu, memory, disk, network, procs, redis, sqlDmv, sqlDmv.qhash, ...")
	flg.StringVar(&cursor, "cursor", "", "history.page.nextCursor of the last answer, with the same window and collectors")
	flg.IntVar(&limit, "limit", 0, "timeline rows on the page, 1 to 5000 (default 500); never above the row cap")
	return c
}

func opsHistoryArgs(f *opsFlags, collectors []string, cursor string, limit int) (map[string]string, *clicore.Error) {
	bad := func(words, action string) (map[string]string, *clicore.Error) {
		return nil, clicore.NewError(ops.CodeFor(ops.BadArgument), words, action)
	}
	if _, e := ops.ParseHistoryWindow(f.from, f.to); e != nil {
		return nil, e // longer than 7 days, or not ending by now
	}
	if limit < 0 || limit > bbhistory.MaxPageLimit {
		return bad("--limit is outside 1 to 5000.", "Give a limit between 1 and 5000, or leave it out.")
	}
	if len(cursor) > 4096 {
		return bad("--cursor is not a cursor of this command.", "Give history.page.nextCursor of the last answer.")
	}
	clean := make([]string, 0, len(collectors))
	seen := map[string]bool{}
	for _, c := range collectors {
		if c = strings.TrimSpace(c); c == "" || seen[c] {
			continue
		}
		seen[c] = true
		clean = append(clean, c)
	}
	if len(clean) > 32 {
		return bad("Too many collectors: at most 32.", "Ask for fewer collectors, or ask for all collectors by leaving the collector flag out.")
	}
	// The same checks as the app route, before the guard: a bad collector, a cursor of another query or a range that is not allowed.
	w, _ := ops.ParseHistoryWindow(f.from, f.to)
	req := bbhistory.Request{Contract: bbhistory.Contract, Range: bbhistory.Range{From: w.From, To: w.To}, Collectors: clean, Page: bbhistory.PageReq{Limit: limit, Cursor: cursor}}
	if perr := bbhistory.Plan(req, opsNow()); perr != nil {
		return bad(perr.Message, "Valid collectors: "+strings.Join(bbhistory.AllCollectors(), ", ")+".")
	}
	args := map[string]string{"collectors": strings.Join(clean, ",")}
	if limit > 0 {
		args["limit"] = strconv.Itoa(limit)
	}
	if cursor != "" {
		args["cursor"] = cursor
	}
	return args, nil
}

func opsHistoryRun(ctx context.Context, req opsReq) (opsResult, *clicore.Error) {
	rec, e := openRecording(ctx)
	if e != nil {
		return opsResult{}, e
	}
	w, b := req.Window, req.Budget
	var collectors []string
	if s := req.Args["collectors"]; s != "" {
		collectors = strings.Split(s, ",")
	}
	limit := opsHistoryDefaultLimit
	if s := req.Args["limit"]; s != "" {
		limit, _ = strconv.Atoi(s)
	}
	limit = min(limit, b.RowsLeft())
	if limit < 1 {
		b.AddRows(1) // the row cap is spent: record it so the answer is told cut
		limit = 1
	}
	hreq := bbhistory.Request{Contract: bbhistory.Contract, Range: bbhistory.Range{From: w.From, To: w.To}, Collectors: collectors, Page: bbhistory.PageReq{Limit: limit, Cursor: req.Args["cursor"]}}
	audit := ""
	resp, herr := bbhistory.Run(ctx, bbhistory.Server{Host: rec.host, Source: rec.src, Manifest: rec.m}, hreq, bbhistory.Options{
		Now: opsNow, OnRead: b.AddRead, WallCap: min(b.Wall(), bbhistory.DefaultWallCap),
		// Statement text only through the ops door (off as shipped, BL-1211 H10). Its audit record is the runner's one line, which is written
		// before anything is printed and withholds the whole answer when it cannot be: the counts below go into that line.
		TextDoors: []bbtextgate.Door{bbtextgate.Ops},
		TextAudit: func(_ context.Context, a bbhistory.TextAudit) error {
			audit = " statementText=" + strconv.Itoa(a.Items) + " truncated=" + strconv.FormatBool(a.Truncated)
			return nil
		},
	})
	if herr != nil {
		return opsResult{}, clicore.NewError(ops.CodeFor(ops.BadArgument), herr.Message, "Check the window, the collectors and the cursor.")
	}
	b.Expired()
	data := opsHistoryData{Host: rec.host, Caps: b.Hit(), History: resp, Limits: map[string]any{"windowHours": int(ops.MaxHistoryWindow / time.Hour), "defaultLimit": opsHistoryDefaultLimit}}
	// Recorded text is left out: the figures of a row stay, a text value is dropped (the reader marks nothing untrusted because it prints none).
	untrusted := false
	for i := range resp.Timeline {
		row := &resp.Timeline[i]
		clean := make(map[string]any, len(row.Values))
		for k, v := range row.Values {
			if c, ok := opsCleanValue(k, v, false, &untrusted); ok {
				clean[opsKeyName(k)] = c
			} else if _, isText := v.(string); isText {
				data.TextLeft = true
			}
		}
		row.Values = clean
	}
	for i := range resp.Servers {
		resp.Servers[i].Host, resp.Servers[i].ID = rec.host, ""
	}
	data.Complete = len(resp.Servers) == 1 && resp.Servers[0].Complete
	rows := len(resp.Timeline)
	for range rows {
		if !b.AddRows(1) {
			break
		}
	}
	return opsResult{Data: data, Rows: rows, BytesRead: b.Read(), UntrustedText: resp.UntrustedStatementText != nil, AuditNote: audit}, nil
}
