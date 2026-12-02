//go:build !windows

package blackbox

import "errors"

// eventsSupported: the event log is read only on Windows; the factory errors
// so BuildGroups skips the group entirely.
func eventsSupported() error { return errors.New("event log is read only on Windows") }

// openEventSource is not available off Windows.
func openEventSource(channel uint8) (eventSource, error) {
	return nil, errors.New("event log is read only on Windows")
}
