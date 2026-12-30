//go:build !windows

package blackbox

// GuardHelper does nothing off Windows: there is no permission prompt to guard.
func GuardHelper(string) (func(), error) { return func() {}, nil }

// GuardSelf does nothing off Windows either.
func GuardSelf(program, _ string) (string, func(), error) { return program, func() {}, nil }
