package figures

// redisErrorNames are the plain names of the Redis error counts (redis.numbers.errors_<kind>), one for every kind
// bbredis.ErrorStats keeps. The first four are the words the charts screen already uses.
var redisErrorNames = map[string]string{ //nolint:gosec // G101: words for error kinds, no credential
	"ERR": "Redis command errors", "OOM": "Redis out of memory errors", "WRONGTYPE": "Redis wrong type errors", "other": "Redis other errors",
	"NOAUTH": "Redis refusals: not signed in", "NOPERM": "Redis refusals: no permission", "WRONGPASS": "Redis refusals: wrong password",
	"BUSY": "Redis refusals: busy running a script", "BUSYKEY": "Redis errors: key already exists",
	"BUSYGROUP": "Redis errors: stream group already exists", "NOGROUP": "Redis errors: stream or group missing",
	"LOADING": "Redis refusals: still loading data", "READONLY": "Redis refusals: write sent to a read-only copy",
	"MASTERDOWN": "Redis refusals: copy has lost its main server", "MISCONF": "Redis refusals: settings or save problem",
	"NOREPLICAS": "Redis refusals: too few copies for a write", "NOSCRIPT": "Redis errors: script not found",
	"EXECABORT": "Redis errors: transaction dropped", "CROSSSLOT": "Redis errors: keys on different cluster slots",
	"MOVED": "Redis redirects: slot moved to another node", "ASK": "Redis redirects: slot is being moved",
	"CLUSTERDOWN": "Redis refusals: cluster is down", "TRYAGAIN": "Redis refusals: try again during a slot move",
	"UNBLOCKED": "Redis errors: waiting command was released", "NOTBUSY": "Redis errors: no script to stop",
}

const redisErrorKey = "redis.numbers.errors_"

func init() {
	for kind, name := range redisErrorNames {
		shortNames[redisErrorKey+kind] = name
	}
}
