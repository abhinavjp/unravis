//go:build !windows

package blackbox

// newHandoverPipe: there is no private pipe off Windows (the Blackbox service is Windows only).
func newHandoverPipe(string, HandoverLogin) (HandoverPipe, error) {
	return nil, ErrHandoverUnsupported
}
