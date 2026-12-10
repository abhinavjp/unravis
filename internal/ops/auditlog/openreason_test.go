package auditlog

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"testing"
)

func TestOpenReason(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{os.ErrPermission, "access-denied"}, {os.ErrNotExist, "missing"}, {ErrLocked, "locked"}, {ErrFull, "full"}, {ErrChainBroken, "chain-broken"}, {&LineError{File: "private", Line: 1}, "chain-broken"}, {ErrNoAudit, "unavailable"}, {errors.New("private"), "other"},
	}
	cases = append(cases, struct {
		err  error
		want string
	}{errors.Join(ErrLocked, os.ErrPermission), "locked"}, struct {
		err  error
		want string
	}{errors.Join(ErrFull, os.ErrPermission), "full"}, struct {
		err  error
		want string
	}{errors.Join(&LineError{File: "private", Line: 1}, os.ErrNotExist), "chain-broken"}, struct {
		err  error
		want string
	}{syscall.ENOSPC, "full"})
	allowed := map[string]bool{"access-denied": true, "missing": true, "locked": true, "full": true, "chain-broken": true, "unavailable": true, "other": true}
	for _, tc := range cases {
		got := OpenReason(fmt.Errorf("wrapped: %w", tc.err))
		if !allowed[got] || got != tc.want {
			t.Errorf("OpenReason(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
	if got := OpenReason(nil); got != "other" {
		t.Errorf("nil: %q", got)
	}
}
