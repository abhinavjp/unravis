//go:build !windows

package cmdtree

// opsProgramData: there is no shared install record outside Windows, so nothing is read.
func opsProgramData() string { return "" }
