//go:build !windows

package blackbox

import "errors"

// LocalSecurityNames reads the filter drivers of this computer with their placeholders.
func LocalSecurityNames() ([]SecurityName, error) {
	return nil, errors.New("filter drivers can be listed only on Windows")
}
