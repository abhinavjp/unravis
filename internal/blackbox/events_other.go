//go:build !windows

package blackbox

import "errors"

// eventsSupported: the event log is read only on Windows; the factory errors
// so BuildGroups skips the group entirely.
func eventsSupported() error { return errors.New("event log is read only on Windows") }

// openEventSourceQuery is not available off Windows.
func openEventSourceQuery(uint8, eventsQueryForm) (eventSource, error) {
	return nil, errors.New("event log is read only on Windows")
}
