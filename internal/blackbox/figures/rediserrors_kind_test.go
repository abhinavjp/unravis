package figures

import "testing"

// Redis error counts only grow, so they are totals, never ranked as a level.
func TestRedisErrorCountsAreTotals(t *testing.T) {
	for _, key := range []string{"redis.numbers.errors_ERR", "redis.numbers.errors_OOM", "redis.numbers.errors_other"} {
		if got := KindOf(key); got != Total {
			t.Errorf("%s: %v", key, got)
		}
	}
}
