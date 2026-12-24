package bbsql

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"sync/atomic"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

// lateConnector hands out connections that behave like go-mssqldb after a
// Close: IsValid stays true. Its first sampler statement answers only once the
// statement's budget has run out, with rows and no error, so the statement
// "finished" and the guarded watch closes the connection afterwards.
type lateConnector struct {
	genConnector
	lateDone atomic.Bool
}

func (c *lateConnector) Connect(ctx context.Context) (driver.Conn, error) {
	g, err := c.genConnector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return staleValidConn{genConn: g.(*genConn), parent: c}, nil
}

type staleValidConn struct {
	*genConn
	parent *lateConnector
}

func (c staleValidConn) IsValid() bool { return true } // like go-mssqldb: Close does not clear it

func (c staleValidConn) Prepare(q string) (driver.Stmt, error) {
	return c.PrepareContext(context.Background(), q)
}

func (c staleValidConn) PrepareContext(_ context.Context, q string) (driver.Stmt, error) {
	if q == Statements["bb:ceiling_role"] || q == Statements["bb:ceiling_perms"] {
		return genStmt{c: c.genConn, q: q}, nil
	}
	return lateStmt{genStmt: genStmt{c: c.genConn, q: q}, parent: c.parent}, nil
}

type lateStmt struct {
	genStmt
	parent *lateConnector
}

func (s lateStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if s.parent.lateDone.CompareAndSwap(false, true) {
		s.c.mu.Lock()
		s.c.sent = append(s.c.sent, s.q)
		s.c.mu.Unlock()
		<-ctx.Done()
		return &genRows{cols: []string{"current_tasks", "runnable_tasks"}}, nil
	}
	return s.genStmt.QueryContext(ctx, args)
}

// WO03-F03: a statement that ends exactly as its budget runs out has its
// physical connection closed by the guard. That connection must never go back
// to the pool: the next statement runs on a NEW generation that proves the
// ceiling again, instead of on a closed transport the driver still calls valid.
func TestBudgetClosedConnectionIsNotReused(t *testing.T) {
	lc := &lateConnector{}
	cc := ceilingConnector{cfg: msdsn.Config{}, inner: func(msdsn.Config, mssql.Dialer) driver.Connector { return lc }}
	db := sql.OpenDB(cc)
	applyPool(db, pool)
	t.Cleanup(func() { _ = db.Close() })
	q := DBQueryer{DB: db}

	// Whether this read reports rows or a timeout depends on when database/sql
	// sees the expired context; what matters is the connection afterwards.
	_, _ = Query(context.Background(), q, Statements["bb:schedulers"], 100*time.Millisecond)
	gens := lc.generations()
	if len(gens) != 1 || !gens[0].isClosed() {
		t.Fatalf("after the late statement: %d generations, first closed=%v; want 1, closed", len(gens), len(gens) > 0 && gens[0].isClosed())
	}
	if _, err := Query(context.Background(), q, Statements["bb:schedulers"], time.Second); err != nil {
		t.Fatalf("next statement: %v", err)
	}
	gens = lc.generations()
	if len(gens) != 2 {
		t.Fatalf("generations = %d; want 2 (the budget-closed connection was put back in the pool and reused)", len(gens))
	}
	texts := gens[1].texts()
	if len(texts) < 3 || texts[0] != Statements["bb:ceiling_role"] || texts[1] != Statements["bb:ceiling_perms"] {
		t.Fatalf("the new generation did not prove the ceiling first: %v", texts)
	}
}
