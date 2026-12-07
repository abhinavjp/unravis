package blackbox

// The fixed words of the Redis password route. The helper (cmd/unravis-blackbox/redispassword.go) prints one of these reasons; what the
// person reads is taken from this table, never from the helper's own message, so nothing the program says can reach the screen.

// ReasonRedisNeedsKeeper is the reason when no key keeper is set up on this PC.
const ReasonRedisNeedsKeeper = "redis-needs-keeper"

var redisReasonWords = map[string]string{ //nolint:gosec // sentences for the owner, not credentials
	"redis-password-invalid": "The Redis password is not valid. Use 1 to 256 characters with no line break.",
	"redis-unreachable":      "Redis did not answer on this machine. Check the port in the Blackbox settings and that Redis is running. Nothing was saved.",
	"redis-password-refused": "Redis did not accept that password. Nothing was saved.",
	"redis-password-save":    "The Redis password could not be saved or removed.",
	"redis-no-password":      "This Redis does not ask for a password. Nothing was saved and nothing was sent.",
	"redis-not-trusted":      "The program on the Redis port is not an installed program or a service. The password was not sent and nothing was saved.",
	"redis-user-invalid":     "The Redis user name is not valid. Use 1 to 64 characters with no space or line break.",
	"redis-no-acl":           "This Redis is older than version 6, so it has no separate users. Use its password without a user name. Nothing was saved.",
	"login-handover":         "The password was not handed over in time, or was already used. Type it again and press Save.",
	"redis-user-cannot-read": "That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.",
}

// RedisReasonWords is the fixed sentence for one of the Redis password reasons. ok is false for any other reason.
func RedisReasonWords(reason string) (sentence string, ok bool) {
	sentence, ok = redisReasonWords[reason]
	return sentence, ok
}
