package sourcelist

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// This file is the whole credential rule of the bulk list, kept small so it can be read in one go.
//
// A list file carries NAMES only: the name chosen for a source, and the name or id of a connection that is already saved in Unravis.
// The password of that saved connection stays where the saved connection keeps it (the sealed saved-connections file, or the key
// keeper). The list file never carries a password, a token, a key, or an address that could hold one.
//
// Two checks enforce it, and both run on the command line AND again on the server:
//
//  1. SecretWord: a key whose name looks like a secret or an address anywhere in the file rejects the WHOLE file. The answer names the
//     fixed word that matched (for example "password"), never the key text and never the value.
//  2. LooksLikeAddress: the "connection" value must be a saved connection's name or id. A value shaped like an address or a
//     "user:secret@host" pair is refused, so a pasted connection string is never kept or echoed.
//
// No function here returns, logs or formats a value from the file.

// secretSubstrings reject a key that contains them (after the key is folded, lowered and "_", "-", "." and spaces are dropped).
// The list is broad on purpose: no accepted field name (name, kind, connection, database, collection, label, sources) contains any of them.
var secretSubstrings = []string{"password", "passwd", "passphrase", "secret", "token", "apikey", "privatekey", "credential", "authorization", "bearer", "connectionstring",
	"uri", "pwd", "key", "user", "host", "jwt", "cookie", "cert"}

// secretExact reject a key that is exactly one of them. They are short, so a substring test would hit ordinary words.
var secretExact = []string{"pass", "url", "dsn"}

// WordNonASCII is the fixed word for a key with a character outside ASCII (after NFKC folding): a look-alike letter must not slip past the words.
const WordNonASCII = "non-ascii"

// SecretWord returns the fixed word that makes key look like a secret or an address, or "" when it does not. The key is folded with
// NFKC first (so a full-width "password" is read as "password"), and a key that still has a character outside ASCII (a Cyrillic look-alike,
// a zero-width mark) is refused with WordNonASCII: the allowed fields are plain ASCII, so nothing legitimate is lost.
func SecretWord(key string) string {
	folded := norm.NFKC.String(key)
	k := strings.Map(func(r rune) rune {
		switch r {
		case '_', '-', ' ', '.':
			return -1
		}
		return r
	}, strings.ToLower(folded))
	for _, w := range secretSubstrings {
		if strings.Contains(k, w) {
			return w
		}
	}
	for _, w := range secretExact {
		if k == w {
			return w
		}
	}
	for _, r := range k {
		if r > 0x7e {
			return WordNonASCII
		}
	}
	return ""
}

// LooksLikeAddress says whether a "connection" value is shaped like an address (a scheme, or a user:secret@host pair) instead of the
// name or id of a saved connection.
func LooksLikeAddress(v string) bool {
	return strings.Contains(v, "://") || (strings.Contains(v, "@") && strings.Contains(v, ":"))
}
