//go:build !windows

package setup

import (
	"strings"

	"api-audit-explorer/internal/shelllink"
)

// Off Windows the fake PC of newEnv lives under a temporary folder such as /tmp/x, which has no drive letter, and a Windows shortcut
// (.lnk) can only name a program by a drive path. So the test binary writes each shortcut with its program path moved under
// posixLinkRoot (/tmp/x/unravis.exe becomes C:\posix-link-root\tmp\x\unravis.exe) and reads that prefix back off again. The file is
// still a real shortcut written by internal/shelllink, its arguments are untouched, and a link that names any other program (a
// foreign link a test plants with a Windows path) reads back unchanged. The .lnk format itself is tested in internal/shelllink.
const posixLinkRoot = `C:\posix-link-root`

func init() {
	shortcutBytes = func(s Shortcut) ([]byte, error) {
		if strings.HasPrefix(s.Target, "/") {
			s.Target = posixLinkRoot + strings.ReplaceAll(s.Target, "/", `\`)
		}
		return s.Bytes()
	}
	ReadShortcutTarget = func(data []byte) (string, error) {
		target, err := shelllink.ReadShortcutTarget(data)
		if rest, ok := strings.CutPrefix(target, posixLinkRoot+`\`); ok && err == nil {
			target = "/" + strings.ReplaceAll(rest, `\`, "/")
		}
		return target, err
	}
}
