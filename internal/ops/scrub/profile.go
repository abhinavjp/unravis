package scrub

import (
	"os"
	"regexp"
	"strings"
	"sync"
)

// The profile folder mask (WIN-1223-1). A path inside a profile folder carries the Windows user name, and a log that was not scrubbed
// when it was written (the setup logs, the recorder's log) holds it as it is. It runs at read time for every user's folder, not only the
// reader's own: a log of this PC can name anyone who has used it.

const profileMask = "%USERPROFILE%"

// reProfile finds "<drive>:\Users\<name>" in any spelling: backslash, forward slash or the doubled backslash of JSON, any case, the
// admin share (c$), the device form, and the old "Documents and Settings" root with its 8.3 name. The name is one whole segment, so a
// space or an 8.3 form (ABCDEF~1) goes with it; with no separator after it, the words that follow on the line go too, which is the safe
// side. There is no word boundary before the drive: an escaped newline in JSON ("\nC:\\Users") would defeat it. A bare "/users/" (a
// route of an API) has no drive and stays.
var reProfile = regexp.MustCompile(`(?i)(?:[a-z][:$]|[\\/]+Device[\\/]+HarddiskVolume[0-9]+)[\\/]+(?:Users|Documents and Settings|DOCUME~1)[\\/]+([^\\/:*?"<>|\r\n\t]+)`)

// maskProfiles replaces every profile folder in s with %USERPROFILE%.
func maskProfiles(s string) string {
	if !strings.ContainsAny(s, `\/`) {
		return s
	}
	s = reProfile.ReplaceAllStringFunc(s, func(m string) string {
		name := reProfile.FindStringSubmatch(m)[1]
		kept := strings.TrimRight(name, " .'")
		switch strings.ToLower(kept) {
		case "", "public", "default", "default user", "all users": // Windows' own folders: they name nobody
			return m
		}
		return profileMask + name[len(kept):]
	})
	if re := ownProfile(); re != nil {
		s = re.ReplaceAllString(s, profileMask+"${1}")
	}
	return s
}

var own struct {
	sync.Mutex
	key string
	re  *regexp.Regexp
}

// ownProfile finds the reader's own profile folder where it is not below Users (a moved profile). nil when there is none to look for.
func ownProfile() *regexp.Regexp {
	home, _ := os.UserHomeDir()
	dirs := []string{home, os.Getenv("USERPROFILE")}
	key := strings.Join(dirs, "\x00")
	own.Lock()
	defer own.Unlock()
	if key == own.key {
		return own.re
	}
	var alts []string
	for _, d := range dirs {
		parts := strings.FieldsFunc(d, func(r rune) bool { return r == '\\' || r == '/' })
		if len(parts) < 2 { // a drive or a root alone is no profile folder
			continue
		}
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		alt := strings.Join(parts, `[\\/]+`)
		if strings.HasPrefix(d, "/") {
			alt = "/" + alt
		}
		alts = append(alts, alt)
	}
	own.key, own.re = key, nil
	if len(alts) > 0 {
		own.re = regexp.MustCompile(`(?i)(?:` + strings.Join(alts, "|") + `)($|[^\pL\pN_~-])`)
	}
	return own.re
}
