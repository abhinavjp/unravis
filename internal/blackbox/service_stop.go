package blackbox

import (
	"context"
	"time"
)

// ServiceStopLimit is how long a stop of a service waits for its running work to end. It is longer than the slowest SQL query is
// allowed (6 seconds) and shorter than the 30 seconds an update or setup waits for a service to stop.
const ServiceStopLimit = 20 * time.Second

// EndRun waits for run, without limit while the service works and for at most limit once ctx is done. ended is false when run did not
// end in time (BL-1551, BL-1552); the service's process exits right after, which ends it.
func EndRun(ctx context.Context, limit time.Duration, run func() error) (ended bool, err error) {
	done := make(chan error, 1)
	go func() { done <- run() }()
	select {
	case err := <-done:
		return true, err
	case <-ctx.Done():
	}
	select {
	case err := <-done:
		return true, err
	case <-time.After(limit):
		return false, nil
	}
}
