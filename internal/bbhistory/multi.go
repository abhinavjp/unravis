package bbhistory

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

// RunMany answers one history.v1 request over several servers (H4). Each server is read on its own, one after the other (the read slot is
// shared, so reads never pile up), under its own budgets. A server that cannot be read is answered `collection_failed` with a reason and the
// others are unaffected. The timeline is one list ordered by (t, server, collector, seq, run); its record ids are unique across servers.
// Coverage is per server and collector. Paging: every server is read for at most one page of rows after the cursor, the rows are merged, and
// the first page of the merge is returned, so the merged pages equal the merged whole.
func RunMany(ctx context.Context, servers []Server, req Request, opt Options) (*Response, *Error) {
	return runMany(ctx, servers, req, opt, false)
}

func runMany(ctx context.Context, servers []Server, req Request, opt Options, strict bool) (*Response, *Error) {
	opt = normalize(opt)
	if len(servers) == 0 {
		return nil, bad("Name at least one server.")
	}
	if len(servers) > MaxServers {
		return nil, bad("Too many servers: at most 16 in one request.")
	}
	var keys []string
	seen := map[string]bool{}
	for _, s := range servers {
		k := serverKey(s)
		if k == "" {
			return nil, bad("A server needs an id or a host.")
		}
		if seen[k] {
			return nil, bad("The same server is named twice: " + k)
		}
		seen[k] = true
		keys = append(keys, k)
	}
	sort.Strings(keys)
	q, perr := plan(strings.Join(keys, ","), req, opt, opt.Now())
	if perr != nil {
		return nil, perr
	}
	out := &Response{
		Contract: Contract,
		Range:    RangeOut{From: q.from, To: q.to, Bounds: Bounds, TimeZone: "UTC", ClippedTo: q.clipped},
	}
	var rows []Row
	more := false
	// The request budget: one wall clock and one byte allowance shared by every server, read one after the other. A server it leaves no room
	// for is answered collection_failed "request-budget" (or "cancelled" when the caller went away), never dropped silently.
	rctx, rcancel := context.WithTimeout(ctx, opt.RequestWall)
	defer rcancel()
	bytesLeft := opt.RequestBytes
	var cuts []Row // the last row of each server that stopped early
	cutNone := false
	// lost holds the servers some page, this one or an earlier one, could not read in full.
	lost := map[string]bool{}
	if q.cur != nil {
		for _, k := range q.cur.Lost {
			lost[k] = true
		}
	}
	var texts textRead
	for _, srv := range servers {
		if srv.Err == nil && srv.Source != nil && (rctx.Err() != nil || bytesLeft <= 0) {
			reason := "request-budget"
			if ctx.Err() != nil {
				reason = "cancelled"
			}
			res := ServerResult{Host: srv.Host, ID: srv.ID, Status: StatusCollectionFailed, Reason: reason, Evidence: EvidenceReader}
			if q.needCov {
				// Nothing of it was read, which says nothing about its recording: its coverage starts at the range start (ask again for it).
				from := q.from
				res.CoverageTo = &from
			}
			out.Servers = append(out.Servers, res)
			cutNone = true // its rows are unknown: no row of another server can be shown in order
			lost[serverKey(srv)] = true
			continue
		}
		if srv.Err != nil || srv.Source == nil {
			reason := "unreachable"
			if srv.Err != nil && srv.Err.Code != "" {
				reason = srv.Err.Code
			}
			lost[serverKey(srv)] = true
			out.Servers = append(out.Servers, ServerResult{Host: srv.Host, ID: srv.ID, Status: StatusCollectionFailed, Reason: reason, Evidence: EvidenceReader})
			continue
		}
		sctx, cancel := context.WithTimeout(rctx, opt.WallCap)
		qq := *q
		so := opt
		so.MaxReadBytes = min(opt.MaxReadBytes, bytesLeft)
		text := texts.source(&qq, srv)
		e := &engine{ctx: sctx, srv: srv, key: serverKey(srv), q: &qq, opt: so}
		err := e.run()
		bytesLeft -= e.bytesRead
		if err == nil && text != nil {
			bytesLeft -= texts.read(sctx, text, srv, &qq, opt, bytesLeft)
		}
		cancel()
		if err != nil {
			if strict {
				return nil, err
			}
			reason := "unreachable"
			if err.Code == CodeBusy {
				reason = "busy"
			}
			lost[serverKey(srv)] = true
			out.Servers = append(out.Servers, ServerResult{Host: srv.Host, ID: srv.ID, Status: StatusCollectionFailed, Reason: reason, Evidence: EvidenceReader})
			continue
		}
		res := e.result()
		if lost[e.key] {
			res.Complete = false
			if res.Reason == "" {
				res.Reason = "earlier-page-incomplete"
			}
		}
		if e.lost {
			lost[e.key] = true
		}
		out.Servers = append(out.Servers, res)
		rows = append(rows, e.rows...)
		more = more || e.hasMore
		if e.stopped != "" && e.stopped != "page-full" {
			// Any stop but a full page means there is more to read. Rows of the other servers after this server's last row cannot be shown yet:
			// this server's rows between that row and theirs are not read. The page is cut at its last row and the cursor continues from there.
			more = true
			if len(e.rows) == 0 {
				cutNone = true
			} else {
				cuts = append(cuts, e.rows[len(e.rows)-1])
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rowLess(rows[i], rows[j]) })
	if cutNone {
		rows = nil
	} else if len(cuts) > 0 {
		cut := cuts[0]
		for _, c := range cuts[1:] {
			if rowLess(c, cut) {
				cut = c
			}
		}
		n := sort.Search(len(rows), func(i int) bool { return rowLess(cut, rows[i]) })
		rows = rows[:n]
	}
	kept, bytes := 0, 0
	for _, r := range rows {
		b, _ := json.Marshal(r)
		if kept >= q.limit || (kept > 0 && bytes+len(b) > opt.MaxPageBytes) {
			more = true
			break
		}
		kept++
		bytes += len(b)
	}
	rows = rows[:kept]
	out.Timeline = rows
	out.Page = PageOut{Rows: kept, Bytes: bytes}
	if more && kept > 0 {
		l := rows[kept-1]
		out.Page.NextCursor = encodeCursor(cursor{Q: q.hash, T: l.T, Srv: l.Server, C: l.Collector, S: l.Seq, Run: l.Run, Lost: sortedKeys(lost)})
	} else if (more || cutNone) && kept == 0 && q.cur == nil && q.needRows {
		// A first page whose coverage spent the budget before every server could give rows in order (several servers over a long range): it
		// has no row to continue from, so it hands a cursor at the range start. It sorts before every row, so the next page (the timeline alone,
		// which reads little) starts the timeline from the beginning; no row comes before it, so no server has lost rows yet.
		out.Page.NextCursor = encodeCursor(cursor{Q: q.hash, T: q.from})
	}
	out.UntrustedStatementText = texts.release(ctx, opt)
	return out, nil
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// rowLess is the order of the merged timeline.
func rowLess(a, b Row) bool {
	switch {
	case !a.T.Equal(b.T):
		return a.T.Before(b.T)
	case a.Server != b.Server:
		return a.Server < b.Server
	case a.Collector != b.Collector:
		return a.Collector < b.Collector
	case a.Seq != b.Seq:
		return a.Seq < b.Seq
	default:
		return a.Run < b.Run
	}
}

// Plan checks a request on its own (contract, range, collectors, view, page and cursor shape) without reading anything, so a door can refuse
// a bad request before it spends a budget. A cursor is checked against the query only when the servers are known, at read time.
func Plan(req Request, now time.Time) *Error {
	r := req
	r.Page.Cursor = "" // a cursor belongs to a query that names its servers
	_, err := plan("-", r, normalize(Options{}), now)
	return err
}
