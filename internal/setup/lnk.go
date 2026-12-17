package setup

import "api-audit-explorer/internal/shelllink"

// The shortcut writer and reader live in internal/shelllink, so the app and the installer create shortcuts with the same code.
type Shortcut = shelllink.Shortcut

var (
	ReadShortcutTarget = shelllink.ReadShortcutTarget
	ReadShortcutArgs   = shelllink.ReadShortcutArgs
)

// shortcutBytes builds every shortcut file setup writes. It is Shortcut.Bytes; only the tests off Windows swap it, because a program
// path there has no drive letter (helpers_other_test.go).
var shortcutBytes = Shortcut.Bytes
