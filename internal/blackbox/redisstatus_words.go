package blackbox

import (
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// P5 (read-only part): the Redis status in plain words, and the read-only user script for the owner. Nothing here
// connects to Redis, reads the sealed password or runs a command: the recorder prints the script, the owner runs it
// in redis-cli (the recorder never does).

// Words of RedisWords.State: the six collector states plus four that only the words add.
const (
	RedisWordNotInstalled     = "not-installed"      // the caller knows there is no Redis on this PC
	RedisWordNoPasswordNeeded = "no-password-needed" // answering, and no password is saved because none is needed
	RedisWordTooOldForUser    = "too-old-for-user"   // Redis before version 6 has no separate users: a password only
)

// RedisAclUser is the name of the read-only user the script creates.
const RedisAclUser = "unravis-bb"

// redisAclMinMajor is the first Redis major version that has users.
const redisAclMinMajor = 6

// RedisWords is the answer of `unravis-blackbox redis-status`.
type RedisWords struct {
	State         string     `json:"state"`
	Say           string     `json:"say"`
	ShowScript    bool       `json:"showScript"`
	Version       int        `json:"version"`
	AclPossible   bool       `json:"aclPossible"`
	HasCredential bool       `json:"hasCredential"`
	LastOK        *time.Time `json:"lastOK,omitempty"`
	// RemoteAddress, Encryption and Warning are set only for a Redis on another server (BL-1196).
	RemoteAddress string `json:"remoteAddress,omitempty"`
	Encryption    string `json:"encryption,omitempty"`
	Warning       string `json:"warning,omitempty"`
}

var redisSay = map[string]string{ //nolint:gosec // sentences for the owner, not credentials
	RedisOK:                   "Redis is being recorded.",
	RedisWordNoPasswordNeeded: "Redis is being recorded. It does not ask for a password.",
	RedisPasswordNeeded:       "Redis asks for a password and the recorder has none saved. Make a read-only user for the recorder and save its password in Unravis.",
	RedisPasswordRefused:      "Redis refused the saved password. Check it, or make a read-only user for the recorder and save that one.",
	RedisDown:                 "Redis is not answering on this machine right now. The recorder will look again shortly.",
	RedisNotTrusted:           "The recorder could not confirm that the program on the Redis port is a Windows service on this machine or runs under a service account, so it sent no password to it.",
	RedisDenied:               "Redis let the recorder in, but this user may not read the Redis figures. Give it read-only rights with the script below.",
	RedisWordTooOldForUser:    "This Redis is older than version 6, which has no separate users. The recorder signs in with a password only: save the Redis password in Unravis.",
	RedisWordNotInstalled:     "Redis is not installed on this machine.",
	RedisWordUnknown:          "The recorder has not reported on Redis yet. If Redis is not on this machine, nothing is needed.",
}

// redisSayVersionUnknown replaces the sentence while the recorder has not read the Redis version: before version 6 there
// are no users, so the read-only user step is only offered once the version is known.
var redisSayVersionUnknown = map[string]string{ //nolint:gosec // sentences for the owner, not credentials
	RedisPasswordNeeded:  "Redis asks for a password and the recorder has none saved. Save the Redis password in Unravis first. The step to make a read-only user is offered once the recorder has read the Redis version.",
	RedisPasswordRefused: "Redis refused the saved password. Check it and save it again. The step to make a read-only user is offered once the recorder has read the Redis version.",
	RedisDenied:          "Redis let the recorder in, but this user may not read the Redis figures. Save a password that may read them. The step to make a read-only user is offered once the recorder has read the Redis version.",
}

// redisNeedsUser says whether the read-only user script is the useful next thing in this collector state.
func redisNeedsUser(state string) bool {
	return state == RedisPasswordNeeded || state == RedisPasswordRefused || state == RedisDenied
}

// DescribeRedis turns the public status into plain words. It is a pure function, so the whole table is testable.
// Only a fixed state word comes out: anything else reads as "unknown".
func DescribeRedis(st RedisStatus, now time.Time) RedisWords {
	w := RedisWords{
		Version: st.VersionMajor, HasCredential: st.HasCredential,
		AclPossible: st.VersionMajor >= redisAclMinMajor, // an unknown version (0) is not "possible": the script waits for the version
	}
	if st.LastOK != nil && !st.LastOK.After(now) {
		w.LastOK = st.LastOK
	}
	state := st.State
	if _, known := redisSay[state]; !known {
		state = RedisWordUnknown
	}
	wantUser := redisNeedsUser(state)
	switch {
	case state == RedisOK && !st.HasCredential:
		state = RedisWordNoPasswordNeeded
	case wantUser && st.VersionMajor > 0 && !w.AclPossible:
		state = RedisWordTooOldForUser
	}
	w.State, w.Say = state, redisSay[state]
	if say, ok := redisSayVersionUnknown[state]; ok && st.VersionMajor == 0 {
		w.Say = say
	}
	w.ShowScript = wantUser && w.AclPossible
	if st.RemoteAddress != "" {
		w.RemoteAddress, w.Encryption = st.RemoteAddress, st.Encryption
		w.Warning = RedisRemoteWarning(st.Encryption)
		if state == RedisDown {
			w.Say = redisRemoteDownSay
		}
		w.Say += " Server: " + st.RemoteAddress + ". " + w.Warning
	}
	return w
}

// redisAclShapes are the recorder's commands, in the order the script lists them. Each is tested against the
// allowlist before it is printed, so the script can never name a command the recorder may not send.
var redisAclShapes = [][]string{{"PING"}, {"INFO"}, {"SLOWLOG", "GET"}, {"LATENCY", "LATEST"}, {"CLIENT", "LIST"}, {"CLUSTER", "INFO"}}

// redisAclRules is the "+command" list of the script, built from what bbredis.Allowed permits.
func redisAclRules() []string {
	var rules []string
	for _, shape := range redisAclShapes {
		if bbredis.Allowed(shape) != nil {
			continue
		}
		rules = append(rules, "+"+strings.ToLower(strings.Join(shape, "|")))
	}
	return rules
}

// RedisAclScript is the text the owner runs in redis-cli as an administrator: make the read-only user, and the line that
// removes it again. It holds a placeholder, never a password. It is safe to run twice (BBSC-1): ACL SETUSER makes the user
// when it is missing and updates it when it is there, "reset" first clears whatever an earlier run left (so a repeat with a
// new password replaces the old one instead of adding a second), and ACL DELUSER of a missing user answers 0, not an error.
func RedisAclScript() string {
	return "Run this in redis-cli as an administrator (the recorder never runs it). First replace PASTE_A_PASSWORD with a password of your own.\n" +
		"It is safe to run twice: the user is made when it is missing and set to exactly this when it is there, and taking it away does nothing when it is already gone.\n\n" +
		"ACL SETUSER " + RedisAclUser + " reset on >PASTE_A_PASSWORD -@all " + strings.Join(redisAclRules(), " ") + "\n\n" +
		"To take the user away again:\n" +
		"ACL DELUSER " + RedisAclUser
}

const redisRemoteDownSay = "The Redis on the other server is not answering right now. Check that it is running and that its port is open to this machine. The recorder will look again shortly."

// The security warnings of a Redis on another server. The owner's decision (2026-12-17): warn, never refuse.
const (
	RedisRemoteNotice   = "This Redis is on another server, so make sure the connection to it is secured (a private network or firewall, and encryption)."
	RedisRemotePlain    = "The connection is NOT encrypted: the password and the figures cross the network as plain text."
	RedisRemoteInsecure = "The certificate is NOT checked, so Unravis cannot tell whether it reached the right server. Anyone on the network path can read the password."
)

// RedisRemoteWarning is the warning for a remote connection with the given encryption mode.
func RedisRemoteWarning(mode string) string {
	switch redisEncryption(mode) {
	case bbredis.TLSModeOff:
		return RedisRemoteNotice + " " + RedisRemotePlain
	case bbredis.TLSModeInsecure:
		return RedisRemoteNotice + " " + RedisRemoteInsecure
	}
	return RedisRemoteNotice
}
