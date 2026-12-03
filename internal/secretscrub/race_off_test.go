//go:build !race

package secretscrub

import "time"

// hostileInputLimit is how long masking a few megabytes of hostile text may take (see race_on_test.go).
const hostileInputLimit = 3 * time.Second
