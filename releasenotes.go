package explorer

import _ "embed"

// ReleaseNotesJSON is the bundled release notes file the Updates page reads (schema 1, newest or oldest first). It is embedded from the
// source folder, not from web/dist, so a build before the next promotion still carries it. Public release text only.
//
//go:embed web/public/releases/notes.json
var ReleaseNotesJSON []byte
