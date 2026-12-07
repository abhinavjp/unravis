//go:build race

package secretscrub

import "time"

// hostileInputLimit is how long masking a few megabytes of hostile text may take. The race detector makes the
// scrubber several times slower, and a loaded shared runner more so; a quadratic scrubber would still take minutes.
const hostileInputLimit = 15 * time.Second
