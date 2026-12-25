package bbhistory

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func serverAs(rec *recFixture, id, host string) Server {
	s := rec.server()
	s.ID, s.Host = id, host
	return s
}

func twoServers(t *testing.T) []Server {
	web := twoHours(t)
	sql := newRec(t)
	sql.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
	// 16:00 hour of the second server is missing
	return []Server{serverAs(web, "bb-0000000000000000000000a1", "UK-WEB-01"), serverAs(sql, "bb-0000000000000000000000b2", "UK-SQL-01")}
}

func TestBL1211FanOut(t *testing.T) {
	fixture(t, "two servers, 11 Dec 15:00 to 17:00 UTC: one ordered timeline, unique record ids, coverage per server", func(t *testing.T) {
		servers := twoServers(t)
		resp, err := RunMany(context.Background(), servers, req(at(15, 0, 0), at(17, 0, 0), "cpu", "procs"), opts())
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Servers) != 2 || resp.Servers[0].Status != StatusData || resp.Servers[1].Status != StatusData {
			t.Fatalf("servers %+v", resp.Servers)
		}
		ids := map[string]bool{}
		perServer := map[string]int{}
		for i, r := range resp.Timeline {
			if r.RecordID == "" || ids[r.RecordID] {
				t.Fatalf("record id %q empty or repeated", r.RecordID)
			}
			ids[r.RecordID] = true
			perServer[r.Server]++
			if i > 0 {
				p := resp.Timeline[i-1]
				if r.T.Before(p.T) || (r.T.Equal(p.T) && r.Server < p.Server) {
					t.Fatalf("not ordered at %d", i)
				}
			}
		}
		if len(perServer) != 2 {
			t.Fatalf("rows by server %v", perServer)
		}
		// UK-SQL-01 lost its 16:00 hour: partial for that server only, never data and never zero.
		web, sql := resp.Servers[0].Coverage, resp.Servers[1].Coverage
		if web[0].Collector != "cpu" || !web[0].Complete {
			t.Errorf("web cpu %+v", web[0])
		}
		if sql[0].Complete || sql[0].Spans[len(sql[0].Spans)-1].Status == StatusData {
			t.Errorf("sql cpu %+v", sql[0])
		}
		// a record id is stable: the same read gives the same ids
		again, _ := RunMany(context.Background(), servers, req(at(15, 0, 0), at(17, 0, 0), "cpu", "procs"), opts())
		if !reflect.DeepEqual(resp.Timeline, again.Timeline) {
			t.Error("the same request must give the same rows and ids")
		}
	})
	fixture(t, "one server that cannot be read does not fail the others", func(t *testing.T) {
		servers := twoServers(t)
		servers[1].Err = &Error{Code: "unreachable", Message: "no answer"}
		resp, err := RunMany(context.Background(), servers, req(at(15, 0, 0), at(17, 0, 0), "cpu"), opts())
		if err != nil {
			t.Fatal(err)
		}
		if resp.Servers[1].Status != StatusCollectionFailed || resp.Servers[1].Reason != "unreachable" || len(resp.Servers[1].Coverage) != 0 {
			t.Errorf("failed server %+v", resp.Servers[1])
		}
		if resp.Servers[0].Status != StatusData || len(resp.Timeline) != 120 {
			t.Errorf("healthy server %+v rows %d", resp.Servers[0].Status, len(resp.Timeline))
		}
	})
	fixture(t, "merged pages equal the merged whole across a cursor", func(t *testing.T) {
		servers := twoServers(t)
		whole, _ := RunMany(context.Background(), servers, req(at(15, 0, 0), at(17, 0, 0), "cpu", "memory"), opts())
		r := req(at(15, 0, 0), at(17, 0, 0), "cpu", "memory")
		r.Page.Limit = 37
		var joined []Row
		for i := 0; ; i++ {
			resp, err := RunMany(context.Background(), servers, r, opts())
			if err != nil {
				t.Fatal(err)
			}
			joined = append(joined, resp.Timeline...)
			if resp.Page.NextCursor == "" {
				break
			}
			r.Page.Cursor = resp.Page.NextCursor
			if i > 20 {
				t.Fatal("does not end")
			}
		}
		if !reflect.DeepEqual(joined, whole.Timeline) {
			t.Fatalf("paged %d rows, whole %d", len(joined), len(whole.Timeline))
		}
	})
	fixture(t, "the same server twice, no server, or too many are refused", func(t *testing.T) {
		servers := twoServers(t)
		for name, in := range map[string][]Server{"dup": {servers[0], servers[0]}, "none": nil} {
			if _, err := RunMany(context.Background(), in, req(at(15, 0, 0), at(17, 0, 0)), opts()); err == nil || err.Code != CodeBadRequest {
				t.Errorf("%s: %v", name, err)
			}
		}
		many := make([]Server, MaxServers+1)
		for i := range many {
			many[i] = Server{ID: string(rune('a' + i)), Err: &Error{Code: "x"}}
		}
		if _, err := RunMany(context.Background(), many, req(at(15, 0, 0), at(17, 0, 0)), opts()); err == nil {
			t.Error("too many servers")
		}
	})
	fixture(t, "a status word outside the closed set never appears", func(t *testing.T) {
		servers := twoServers(t)
		servers[1].Err = &Error{Code: "busy"}
		resp, _ := RunMany(context.Background(), servers, req(at(15, 0, 0), at(17, 0, 0)), opts())
		valid := map[string]bool{}
		for _, s := range Statuses() {
			valid[s] = true
		}
		for _, s := range resp.Servers {
			if !valid[s.Status] {
				t.Errorf("server status %q", s.Status)
			}
			for _, c := range s.Coverage {
				if !valid[c.Status] {
					t.Errorf("%s status %q", c.Collector, c.Status)
				}
			}
		}
	})
}

// Found on a live 7-day read of three servers: the coverage pass of the first two spent the request budget, the third was not read, and the
// first page came back with no rows and no cursor, a dead end. Now the unread server says coverageTo (the range start) and the page hands a
// cursor at the range start, from which the timeline pages reach every server.
func TestBL1211RequestBudgetFirstPageIsNotADeadEnd(t *testing.T) {
	fixture(t, "three servers, the request budget spent by the first two: a start cursor, and the third server is read on the next pages", func(t *testing.T) {
		rec := twoHours(t)
		servers := []Server{serverAs(rec, "bb-0000000000000000000000a1", "A"), serverAs(rec, "bb-0000000000000000000000b2", "B"), serverAs(rec, "bb-0000000000000000000000c3", "C")}
		o := opts()
		o.MaxReadBytes = 10 << 10 // each server's coverage is cut early ...
		o.RequestBytes = 16 << 10 // ... and two of them spend the request
		r := req(at(15, 0, 0), at(17, 0, 0), "cpu")
		first, err := RunMany(context.Background(), servers, r, o)
		if err != nil {
			t.Fatal(err)
		}
		c := first.Servers[2]
		if c.Status != StatusCollectionFailed || c.Reason != "request-budget" || c.CoverageTo == nil || !c.CoverageTo.Equal(at(15, 0, 0)) {
			t.Fatalf("unread server %+v", c)
		}
		if first.Page.NextCursor == "" {
			t.Fatalf("the first page is a dead end: %d rows and no cursor", len(first.Timeline))
		}
		seen := map[string]int{}
		r.Page.Cursor = first.Page.NextCursor
		o.MaxReadBytes, o.RequestBytes = 0, 0 // the timeline pages read little
		for i := 0; i < 50 && r.Page.Cursor != ""; i++ {
			page, err := RunMany(context.Background(), servers, r, o)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range page.Timeline {
				seen[row.Server]++
			}
			r.Page.Cursor = page.Page.NextCursor
		}
		if len(seen) != 3 || seen[servers[0].ID] != 120 || seen[servers[1].ID] != 120 || seen[servers[2].ID] != 120 {
			t.Fatalf("rows per server %v, want 120 each", seen)
		}
	})
}
