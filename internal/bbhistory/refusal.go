package bbhistory

import (
	"context"
	"io"

	"api-audit-explorer/internal/blackbox"
)

// refusal remembers that a source refused the read key or throttled this PC. From then on nothing more is asked of it: another request
// cannot succeed, and a wrong key asked again only lengthens the throttle.
type refusal struct{ err error }

func (r *refusal) open(open func() (io.ReadCloser, error)) (io.ReadCloser, error) {
	if r.err != nil {
		return nil, r.err
	}
	rc, err := open()
	if k := blackbox.KindOf(err); err != nil && (k == blackbox.ReadKeyRefused || k == blackbox.ReadThrottled) {
		r.err = err
	}
	return rc, err
}

// guard wraps src, keeping whether it can serve SQL files.
func (r *refusal) guard(src blackbox.Source) blackbox.Source {
	g := guardedSource{Source: src, r: r}
	if ss, ok := src.(blackbox.SQLSource); ok {
		return guardedSQLSource{guardedSource: g, sql: ss}
	}
	return g
}

type guardedSource struct {
	blackbox.Source
	r *refusal
}

func (g guardedSource) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	return g.r.open(func() (io.ReadCloser, error) { return g.Source.OpenFile(ctx, name) })
}

type guardedSQLSource struct {
	guardedSource
	sql blackbox.SQLSource
}

func (g guardedSQLSource) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	return g.r.open(func() (io.ReadCloser, error) { return g.sql.OpenSQLFile(ctx, name) })
}
