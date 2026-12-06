//go:build !windows

package guard

import "context"

// Enter does nothing off Windows, so portable tests of other packages run on
// Linux. The real guard is in guard_windows.go.
func Enter(ctx context.Context, lim Limits, onParentExit func()) (rep Report, leave func(), err error) {
	if err := lim.WithDefaults().validate(); err != nil {
		return Report{Slot: -1}, nil, err
	}
	return Report{Slot: -1}, func() {}, nil
}
