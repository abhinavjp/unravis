//go:build !race

package blackbox

// raceEnabled is true when the tests run under the race detector. The detector
// changes allocation sizes and counts, so allocation budgets are not measured there.
const raceEnabled = false
