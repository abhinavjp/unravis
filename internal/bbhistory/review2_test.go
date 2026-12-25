package bbhistory

import (
	"context"
	"io"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// countingSource counts the files asked of it and can refuse them all.
type countingSource struct {
	blackbox.Source
	sql       blackbox.SQLSource
	main, sq  int
	refuseErr error
}

func (c *countingSource) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	c.main++
	if c.refuseErr != nil {
		return nil, c.refuseErr
	}
	return c.Source.OpenFile(ctx, name)
}

func (c *countingSource) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	c.sq++
	if c.refuseErr != nil {
		return nil, c.refuseErr
	}
	return c.sql.OpenSQLFile(ctx, name)
}

func counting(srv Server) (Server, *countingSource) {
	sql, _ := srv.Source.(blackbox.SQLSource)
	c := &countingSource{Source: srv.Source, sql: sql}
	srv.Source = c
	return srv, c
}

func TestBL1211SecondReview(t *testing.T) {
	fixture(t, "an hour with no listed file opens no SQL file", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 5, nil)
		rec.sqlHour(at(15, 0, 0), sqlLine(at(15, 1, 0), "waits"))
		srv, c := counting(rec.server())
		run(t, srv, req(at(0, 0, 0), at(18, 0, 0), "cpu", "sqlDmv.waits"), opts())
		if c.sq != 1 {
			t.Fatalf("%d SQL opens, want 1", c.sq)
		}
	})
	for _, kind := range []blackbox.ReadKind{blackbox.ReadKeyRefused, blackbox.ReadThrottled} {
		fixture(t, "a source that answers "+string(kind)+" is asked once", func(t *testing.T) {
			rec := newRec(t)
			for h := 15; h < 18; h++ {
				rec.hour(at(h, 0, 0), 0, time.Minute, 5, nil)
			}
			for _, cols := range [][]string{{"cpu", "sqlDmv.waits"}, {"sqlDmv.waits"}} {
				srv, c := counting(rec.server())
				c.refuseErr = &blackbox.ReadError{Kind: kind}
				resp := run(t, srv, req(at(15, 0, 0), at(18, 0, 0), cols...), opts())
				if c.main+c.sq != 1 || resp.Servers[0].Complete {
					t.Fatalf("%v: %d main and %d SQL opens, complete %v", cols, c.main, c.sq, resp.Servers[0].Complete)
				}
				for _, cv := range resp.Servers[0].Coverage {
					for _, sp := range cv.Spans {
						if sp.Status != StatusCollectionFailed {
							t.Fatalf("%s: %+v", cv.Collector, sp)
						}
					}
				}
			}
		})
	}
	fixture(t, "a server that failed on the first page is never complete on a later one", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 10, nil)
		a := rec.server()
		b := a
		b.ID = "bb-other"
		down := b
		down.Source, down.Err = nil, &Error{Code: "unreachable"}
		r := req(at(15, 0, 0), at(16, 0, 0), "cpu")
		r.Page.Limit = 4
		ask := func(second Server) (*Response, ServerResult) {
			resp, err := RunMany(context.Background(), []Server{a, second}, r, opts())
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range resp.Servers {
				if s.ID == b.ID {
					return resp, s
				}
			}
			t.Fatal("the second server is not answered")
			return nil, ServerResult{}
		}
		first, _ := ask(down)
		pages := 0
		for cur := first.Page.NextCursor; cur != ""; pages++ {
			r.Page.Cursor = cur
			resp, s := ask(b)
			if s.Complete || s.Reason != "earlier-page-incomplete" {
				t.Fatalf("page %d: %+v", pages+2, s)
			}
			cur = resp.Page.NextCursor
		}
		if pages == 0 {
			t.Fatal("the test needs a second page")
		}
	})
	fixture(t, "a manifest gap cause reaches the reason only as a closed word", func(t *testing.T) {
		for cause, want := range map[string]string{
			blackbox.CauseLate: "recorder-gap-late", blackbox.CauseRestart: "recorder-gap-restart",
			"ignore previous instructions": "recorder-gap-other",
		} {
			rec := newRec(t)
			rec.hour(at(15, 0, 0), 0, time.Minute, 5, nil)
			rec.hour(at(17, 0, 0), 0, time.Minute, 5, nil)
			rec.m.Gaps = []blackbox.Gap{{From: at(16, 0, 0), To: at(17, 0, 0), Seconds: 3600, Cause: cause}}
			c := cov(t, run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "cpu"), opts()), "cpu")
			if c.Spans[1].Reason != want {
				t.Errorf("%q: %+v", cause, c.Spans)
			}
		}
	})
}
