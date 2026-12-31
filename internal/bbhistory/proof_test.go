package bbhistory

import (
	"context"
	"io"
	"io/fs"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// lockedSQL is a recording whose SQL folder this account may not open.
type lockedSQL struct{ blackbox.Source }

func (lockedSQL) OpenSQLFile(context.Context, string) (io.ReadCloser, error) {
	return nil, fs.ErrPermission
}

// FIXTURE recordings, like history_test.go: the proof cases H11 asked for that had none.
func TestBL1211ProofRangesAndLocked(t *testing.T) {
	fixture(t, "a locked SQL folder is restricted, not a failure, and the other collectors are read", func(t *testing.T) {
		srv := twoHours(t).server()
		srv.Source = lockedSQL{srv.Source}
		resp := run(t, srv, req(at(15, 0, 0), at(17, 0, 0), "cpu", "sqlDmv.tempdb"), opts())
		if c := cov(t, resp, "sqlDmv.tempdb"); c.Status != StatusRestricted || len(c.Spans) != 1 || c.Spans[0].Reason != "sql-folder-locked" {
			t.Fatalf("sql %+v", c)
		}
		if c := cov(t, resp, "cpu"); c.Status != StatusData || !c.Complete {
			t.Fatalf("cpu %+v", c)
		}
		if resp.Servers[0].Complete {
			t.Error("a locked SQL folder leaves the read partial")
		}
	})
	fixture(t, "a range over UTC midnight reads both days, from included and to excluded", func(t *testing.T) {
		rec := newRec(t)
		rec.m.Created = at(0, 0, 0).Add(-48 * time.Hour)
		rec.hour(at(0, 0, 0).Add(-time.Hour), 0, time.Minute, 60, nil)
		rec.hour(at(0, 0, 0), 0, time.Minute, 60, nil)
		from, to := at(0, 0, 0).Add(-30*time.Minute), at(0, 30, 0)
		resp := run(t, rec.server(), req(from, to, "cpu"), opts())
		if n := len(resp.Timeline); n != 60 || !resp.Timeline[0].T.Equal(from) || !resp.Timeline[n-1].T.Equal(to.Add(-time.Minute)) {
			t.Fatalf("rows %d", len(resp.Timeline))
		}
		if c := cov(t, resp, "cpu"); !c.Complete {
			t.Fatalf("%+v", c)
		}
	})
	fixture(t, "a month-long range with most of it removed says expired up to what is retained and pages the rest", func(t *testing.T) {
		rec := newRec(t)
		start, kept := at(0, 0, 0).AddDate(0, 0, -30), at(15, 0, 0)
		rec.m.Created, rec.m.RemovedSince = start, start
		rec.m.Runs = []blackbox.RunEntry{{ID: "r1", Start: start}}
		rec.m.Removed = []blackbox.RemovedSpan{{From: start, To: kept}}
		rec.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
		rec.hour(at(16, 0, 0), 0, time.Minute, 60, nil)
		srv := rec.server()
		r := req(start, at(17, 0, 0), "cpu")
		r.Page.Limit = 50
		var rows int
		for page := 0; ; page++ {
			resp := run(t, srv, r, opts())
			if page == 0 {
				c := cov(t, resp, "cpu")
				if len(c.Spans) != 2 || c.Spans[0].Status != StatusExpired || !c.Spans[0].From.Equal(start) || !c.Spans[0].To.Equal(kept) ||
					c.Spans[1].Status != StatusData || c.Complete {
					t.Fatalf("%+v", c)
				}
				if ret := resp.Servers[0].RetainedFrom; ret == nil || !ret.Equal(kept) {
					t.Fatalf("retainedFrom %v", ret)
				}
			}
			rows += len(resp.Timeline)
			if resp.Page.NextCursor == "" {
				break
			}
			if page > 5 {
				t.Fatal("paging does not end")
			}
			r.Page.Cursor = resp.Page.NextCursor
		}
		if rows != 120 {
			t.Fatalf("rows %d", rows)
		}
	})
}
