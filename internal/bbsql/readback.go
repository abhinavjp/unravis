package bbsql

// readback.go is the small public face the READER of the sample files needs. The
// samplers write; Unravis (a different process, usually a different account)
// reads the hourly files back. Both sides must agree on the same shapes, so the
// reader checks every line against the SAME rules the writer applied: the wait
// type shape (C9), the row caps (C6) and the availability-group state domain.
// Nothing here opens a connection or touches a file.

// SampleKinds are the only "kind" values a sample line may carry, mapped to the
// most rows one line of that kind may hold (the C6 caps). A line with another
// kind, or with more rows than its cap, was not written by this program.
var SampleKinds = map[string]int{
	"requests":   CapRequests,
	"waits":      CapWaits,
	"schedulers": CapSchedulers,
	"semaphores": CapSemaphores,
	"tempdb":     CapTempdb,
	"filestats":  CapFileStats,
	"ag":         CapAG,
	"health":     CapHealth,  // BL-790, an Everything-tier extra; its line is read back like the rest
	"waiting":    CapWaiting, // BL-792, Everything tier
	"locks":      CapLocks,   // BL-792, Everything tier
}

// ValidHealthEvent says whether e is a bb:health entry the writer could have stored:
// a fixed kind, a plausible time and a duration inside the writer's bound.
func ValidHealthEvent(e HealthEvent) bool {
	switch e.Kind {
	case HealthDeadlock:
		if e.Ms != 0 {
			return false
		}
	case HealthLongWait:
		if e.Ms <= healthLongWaitMs {
			return false
		}
	default:
		return false
	}
	return !e.T.IsZero() && e.Ms < healthMaxMs
}

// ValidWaitType says whether s is a wait type the writer could have stored: the
// strict C9 shape, or the fixed sentinel for running requests.
func ValidWaitType(s string) bool {
	return s == WaitTypeRunning || waitTypeRe.MatchString(s)
}

// ValidWaiting says whether w is a bb:waiting row the writer could have stored. The
// writer's own Decode calls this same function, so reader and writer cannot drift.
func ValidWaiting(w Waiting) bool { return waitTypeRe.MatchString(w.WaitType) }

// ValidLockCount says whether l is a bb:locks row the writer could have stored: the
// type, mode and status are engine enums, kept only in their strict shapes. The writer's
// own Decode calls this same function.
func ValidLockCount(l LockCount) bool {
	return lockTypeRe.MatchString(l.Type) && lockModeRe.MatchString(l.Mode) && lockTypeRe.MatchString(l.Status)
}

// ValidSyncState says whether n is inside the availability-group state domain.
func ValidSyncState(n uint8) bool { return n <= agSyncStateMax }

// SamplePrefix and SampleSuffix frame the hourly file name: bb-sql-<hour>.ndjson.
const (
	SamplePrefix = "bb-sql-"
	SampleSuffix = ".ndjson"
)

// SampleHourLayout is the hour part of the file name.
const SampleHourLayout = hourLayout
