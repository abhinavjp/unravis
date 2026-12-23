//go:build !windows

package blackbox

func osServiceRows() ([]serviceRow, error) { return nil, errServicesUnread }
