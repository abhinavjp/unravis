//go:build !windows

package blackbox

import "errors"

// tcpTableCounts is not available off Windows.
func tcpTableCounts() (tcpStates, error) {
	return tcpStates{}, errors.New("TCP state counts are read only on Windows")
}

func tcpTableCountsIn(portRange) (tcpStates, error) { return tcpTableCounts() }

func tcp6TimeWaitCount() (uint32, bool, error) {
	return 0, false, errors.New("the IPv6 table is read only on Windows")
}

func readDynamicPortRange() (portRange, string) { return portRange{}, noRangeUnsupported }
