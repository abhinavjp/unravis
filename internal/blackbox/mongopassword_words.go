package blackbox

import "api-audit-explorer/internal/bbmongo"

// The fixed words of the Mongo credential route. The helper (cmd/unravis-blackbox/mongopassword.go) prints one of these reasons; what the
// person reads is taken from this table, never from the helper's own message, so nothing the program says can reach the screen.

// ReasonMongoNeedsKeeper is the reason when no key keeper is set up on this PC.
const ReasonMongoNeedsKeeper = "mongo-needs-keeper"

var mongoReasonWords = map[string]string{ //nolint:gosec // sentences for the owner, not credentials
	"mongo-credential-invalid":       "The Mongo user name or password is not valid. Use 1 to 128 characters for the user and 1 to 256 for the password, with no line break.",
	"mongo-user-invalid":             "The Mongo user name is not valid. Use 1 to 128 characters with no space or line break.",
	"mongo-address-invalid":          "The Mongo address is not valid. Use host:port, without a user name or password.",
	"mongo-address-not-local":        "The Mongo address was not accepted, or it is an IPv6 or special-use address the Blackbox refuses. Nothing was saved.",
	"mongo-unreachable":              "Mongo did not answer at that address. Check that Mongo is running and the port is right. If Mongo listens only on this machine's own address (bindIp), type this machine's name or its own IP address instead of localhost. Nothing was saved.",
	"mongo-auth-refused":             "Mongo did not accept that user name and password. Nothing was saved.",
	"mongo-role-too-wide":            "This MongoDB login can do more than read (for example write). Unravis only reads. On this version the login is accepted and saved; on an older version run the command again after updating.",
	"mongo-cannot-read":              "That Mongo user may not run the commands the recorder needs (serverStatus). Nothing was saved.",
	"mongo-not-trusted":              "The Mongo endpoint could not be trusted. If the accepted server's address changed, review it and accept it again. Nothing was saved.",
	"mongo-tls-needed":               "Mongo closed the connection before it answered. This Mongo may require an encrypted connection (TLS). Set Encryption to On and try again. Nothing was saved.",
	"mongo-tls-name":                 "The certificate does not match the name you typed. Type the server name that is on its certificate (for example the server's own name, not localhost). Nothing was saved.",
	"mongo-tls-untrusted":            "This machine does not trust the certificate's issuer. If your company uses its own certificate authority, give the CA file. Nothing was saved.",
	"mongo-tls-invalid":              "The certificate is expired or not valid yet. Nothing was saved.",
	"mongo-remote-warning":           bbmongo.RemoteWarning,
	"mongo-remote-encryption-needed": bbmongo.RemotePlainWarning,
	"mongo-remote-insecure-warning":  bbmongo.RemoteInsecureWarning,
	"mongo-remote-verified-warning":  bbmongo.RemoteVerifiedWarning,
	"mongo-tls-refused":              "Mongo did not accept an encrypted connection. Set Encryption to Off if this Mongo does not use TLS. Nothing was saved.",
	"mongo-ca-file":                  "The CA file could not be read or is not a certificate. It must be an ordinary file on a local disk of this PC: not on a network drive, not itself a link, and not a OneDrive online-only file. Copy it to a local folder such as C:\\certs and give that path. Nothing was saved.",
	"mongo-ca-key":                   "This file contains a private key. Use the CA file (ca.pem), never the server's key file. Nothing was saved.",
	"mongo-tls-mode":                 "The encryption setting is not valid. Use off, system, custom (with a CA file) or insecure. Nothing was saved.",
	"mongo-no-auth-needed":           "This Mongo does not ask for a login. Nothing was saved and nothing was sent.",
	"mongo-credential-save":          "The Mongo login could not be saved or removed. Run the command again in an administrator PowerShell and check that the recordings drive has free space.",
	"login-handover":                 "The password was not handed over in time, or was already used. Type it again and press Save.",
	"mongo-handover-mismatch":        "The Blackbox and Unravis disagree about this connection's settings or versions. Update both to the same version, then try again. Nothing was saved.",
	"mongo-needs-keeper":             "The key keeper is not set up on this machine, so the Mongo password cannot be handed over safely. Set it up first.",
}

// MongoReasonWords is the fixed sentence for one of the Mongo credential reasons. ok is false for any other reason.
func MongoReasonWords(reason string) (sentence string, ok bool) {
	sentence, ok = mongoReasonWords[reason]
	return sentence, ok
}
