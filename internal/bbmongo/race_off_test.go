//go:build !race

package bbmongo

// raceEnabled is true when the tests run under the race detector. The detector
// changes allocation sizes and counts, so allocation budgets are not checked there.
const raceEnabled = false
