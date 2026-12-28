//go:build !windows

package blackbox

// captureProgramData has no answer off Windows. A variable so a test can give one.
var captureProgramData = func() (string, error) { return "", errNoService }
