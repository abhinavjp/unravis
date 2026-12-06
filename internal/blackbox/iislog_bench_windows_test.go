//go:build windows

package blackbox

// The cycle counter (perf_harness_windows_test.go) is exact where GetProcessTimes moves in 15.6 ms steps.
func init() {
	iisBenchSetup = calibrateCycles
	iisBenchCPU = func() float64 { return selfCPU().Seconds() }
}
