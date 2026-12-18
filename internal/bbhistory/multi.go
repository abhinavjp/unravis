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
	for _, srv := range servers {
		if srv.Err != nil || srv.Source == nil {
			reason := "unreachable"
			if srv.Err != nil && srv.Err.Code != "" {
				reason = srv.Err.Code
			}
			out.Servers = append(out.Servers, ServerResult{Host: srv.Host, ID: srv.ID, Status: StatusCollectionFailed, Reason: reason, Evidence: EvidenceReader})
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, opt.WallCap)
		qq := *q
		e := &engine{ctx: sctx, srv: srv, key: serverKey(srv), q: &qq, opt: opt}
		err := e.run()
		cancel()
		if err != nil {
			if strict {
				return nil, err
			}
			reason := "unreachable"
			if err.Code == CodeBusy {
				reason = "busy"
			}
			out.Servers = append(out.Servers, ServerResult{Host: srv.Host, ID: srv.ID, Status: StatusCollectionFailed, Reason: reason, Evidence: EvidenceReader})
			continue
		}
		out.Servers = append(out.Servers, e.result())
		rows = append(rows, e.rows...)
		more = more || e.hasMore
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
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
	})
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
		out.Page.NextCursor = encodeCursor(cursor{Q: q.hash, T: l.T, Srv: l.Server, C: l.Collector, S: l.Seq, Run: l.Run})
	}
	return out, nil
}

// Plan checks a request on its own (contract, range, collectors, view, page and cursor shape) without reading anything, so a door can refuse
// a bad request before it spends a budget. A cursor is checked against the query only when the servers are known, at read time.
func Plan(req Request, now time.Time) *Error {
	r := req
	r.Page.Cursor = "" // a cursor belongs to a query that names its servers
	_, err := plan("-", r, normalize(Options{}), now)
	return err
}
