package blackbox

// The fixed words of the Redis password route. The helper (cmd/unravis-blackbox/redispassword.go) prints one of these reasons; what the
// person reads is taken from this table, never from the helper's own message, so nothing the program says can reach the screen.

// ReasonRedisNeedsKeeper is the reason when no key keeper is set up on this PC.
const ReasonRedisNeedsKeeper = "redis-needs-keeper"

var redisReasonWords = map[string]string{ //nolint:gosec // sentences for the owner, not credentials
	"redis-password-invalid": "The Redis password is not valid. Use 1 to 256 characters with no line break.",
	"redis-unreachable":      "Redis did not answer on this machine. Check the port in the Blackbox settings and that Redis is running. Nothing was saved.",
	"redis-password-refused": "Redis did not accept that password. Nothing was saved.",
	"redis-password-save":    "The Redis password could not be saved or removed. Run the command again in an administrator PowerShell and check that the recordings drive has free space.",
	"redis-no-password":      "This Redis does not ask for a password. Nothing was saved and nothing was sent.",
	"redis-not-trusted":      "Unravis could not confirm that the program answering on the Redis port is a Windows service on this machine or runs under a service account. The password was not sent and nothing was saved.",
	"redis-user-invalid":     "The Redis user name is not valid. Use 1 to 64 characters with no space or line break.",
	"redis-no-acl":           "This Redis is older than version 6, so it has no separate users. Use its password without a user name. Nothing was saved.",
	"login-handover":         "The password was not handed over in time, or was already used. Type it again and press Save.",
	"redis-user-cannot-read": "That Redis user may not run the commands the recorder needs (PING and INFO). Nothing was saved.",

	// BL-1040 part 3: the TLS stages. The same text is in cmd/unravis-blackbox/redispassword.go (a test keeps the two identical).
	"redis-tls-needed":    "Redis closed the connection before it answered. This Redis may require an encrypted connection (TLS). Set Encryption to On and try again. Nothing was saved.",
	"redis-tls-name":      "The certificate does not match the name you typed. Type the server name that is on its certificate (not localhost). Nothing was saved.",
	"redis-tls-untrusted": "This machine does not trust the certificate's issuer. If your company uses its own certificate authority, give the CA file. Nothing was saved.",
	"redis-tls-invalid":   "The certificate is expired or not valid yet. Nothing was saved.",
	"redis-tls-refused":   "Redis did not accept an encrypted connection. Set Encryption to Off if this Redis does not use TLS. Nothing was saved.",
	"redis-ca-file":       "The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this machine, not on a network drive, not itself a link and not a OneDrive online-only file. Copy it to a local folder and give that path. Nothing was saved.",
	"redis-ca-key":        "This file contains a private key. Use the CA file (ca.pem), never the server's key file. Nothing was saved.",
	"redis-tls-mode":      "The encryption setting is not valid. Use off, system or custom (each with the server name on the certificate, custom also with a CA file) or insecure. Nothing was saved.",
	"redis-tls-save":      "The Redis encryption setting could not be saved or removed. Run the command again in an administrator PowerShell and check that the recordings drive has free space.",

	// BL-1196: a Redis on another server (the same text as the helper's).
	"redis-address-invalid":          "The Redis address is not valid. Use host:port, without a user name or password. Nothing was saved.",
	"redis-address-port":             "That address is this machine, but its port is not the Redis port in the Blackbox settings. Set the port there first, or leave the address out. Nothing was saved.",
	"redis-remote-warning":           "This Redis is on another server, so make sure the connection to it is secured (a private network or firewall, and encryption). Run the command again with --accept-remote to go on. Nothing was saved.",
	"redis-remote-encryption-needed": "Choose the encryption for a Redis on another server: --redis-tls system, custom or insecure, or off typed on purpose. Nothing was saved.",
	"redis-remote-unreachable":       "The Redis on the other server did not answer. Check the address, that Redis is running and that its port is open to this machine. Nothing was saved.",
	"redis-saved-remote":             "The Blackbox reads a Redis on another server, and this password came without an address, so it was not sent anywhere. Open the whole Redis form, or run set-redis-password with --redis-address (127.0.0.1 and the port for the Redis on this machine). Nothing was changed.",
	"redis-tls-remote":               "This Redis is on another server, so its encryption is saved together with its password. Run set-redis-password again with --redis-address and --redis-tls. Nothing was changed.",
}

// RedisReasonWords is the fixed sentence for one of the Redis password reasons. ok is false for any other reason.
func RedisReasonWords(reason string) (sentence string, ok bool) {
	sentence, ok = redisReasonWords[reason]
	return sentence, ok
}
