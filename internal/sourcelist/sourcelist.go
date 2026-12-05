// Package sourcelist reads and checks the list file of "unravis sources import-list" (R6, bulk source onboarding).
//
// A list file names audit sources to save: a stable source name, the name or id of a connection that is ALREADY saved in Unravis, and
// the database and collection. It carries no password and no address. secrets.go holds the credential rule; this file holds the shape
// of the file. Both the command line and the server run these checks, so a request that skips the command line is checked the same way.
//
// Nothing in this package returns or formats a value that came from the file inside an error: errors are fixed text, and a problem on
// one entry is a fixed phrase. Only a source name that passed audit.ValidateSourceID is ever echoed.
package sourcelist

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"api-audit-explorer/internal/audit"
)

const (
	// MaxEntries is the most entries one file may hold. The saved-record caps (40 connections, 64 links) are lower than it on purpose:
	// the server stops at the cap with a plain message, so a long file is read and reported, never half-trusted.
	MaxEntries = 100
	// MaxFileBytes is the most a list file may hold.
	MaxFileBytes = 256 << 10

	KindMongo = "mongodb"

	maxName       = 120 // connection reference, database, collection
	maxLabel      = 100
	maxDepth      = 6
	topLevelKey   = "sources"
	entryNotAnObj = "The entry is not an object."
)

// Entry is one source to save. Every field is text. Connection is the name or the id of a saved connection, never an address.
type Entry struct {
	Name       string `json:"name"`
	Kind       string `json:"kind,omitempty"`
	Connection string `json:"connection"`
	Database   string `json:"database"`
	Collection string `json:"collection"`
	Label      string `json:"label,omitempty"`
}

// Row is one entry with its place in the file (1 based) and the first problem found ("" when it is fine).
type Row struct {
	Pos     int
	Entry   Entry
	Problem string
}

// FileError rejects the whole file. Message is fixed text and never carries a value from the file.
type FileError struct {
	Code    string
	Message string
}

func (e *FileError) Error() string { return e.Message }

// File error codes.
const (
	CodeSecretField = "secret-field"
	CodeBadFile     = "bad-file"
	CodeTooMany     = "too-many"
	CodeEmpty       = "empty"
)

var allowedKeys = map[string]bool{"name": true, "kind": true, "connection": true, "database": true, "collection": true, "label": true}

var errBadJSON = errors.New("bad json")

type secretErr struct{ word string }

func (e secretErr) Error() string { return "secret field" }

// Parse reads a list file. The result has one Row per entry; a Row with a Problem is skipped by the importer and reported. A file
// that cannot be trusted as a whole (not JSON, a secret-like or address-like field anywhere, too many entries) is a FileError.
func Parse(data []byte) ([]Row, *FileError) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if len(data) > MaxFileBytes {
		return nil, &FileError{CodeBadFile, "The list file is larger than 256 KiB."}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	root, err := readValue(dec, 0)
	if err == nil {
		if _, e := dec.Token(); e != io.EOF {
			err = errBadJSON
		}
	}
	if err != nil {
		var s secretErr
		if errors.As(err, &s) {
			return nil, SecretFieldError(s.word)
		}
		return nil, &FileError{CodeBadFile, "The list file is not valid JSON in the documented shape: a list of entries, or an object with one key, \"sources\". Duplicate keys are refused."}
	}
	var items []any
	switch v := root.(type) {
	case []any:
		items = v
	case map[string]any:
		list, ok := v[topLevelKey].([]any)
		if len(v) != 1 || !ok {
			return nil, &FileError{CodeBadFile, "The list file object must have exactly one key, \"sources\", holding a list of entries."}
		}
		items = list
	default:
		return nil, &FileError{CodeBadFile, "The list file must be a list of entries, or an object with one key, \"sources\"."}
	}
	if len(items) == 0 {
		return nil, &FileError{CodeEmpty, "The list file has no entries."}
	}
	if len(items) > MaxEntries {
		return nil, &FileError{CodeTooMany, "The list file has more than 100 entries. Split it into files of at most 100."}
	}
	rows := make([]Row, len(items))
	for i, item := range items {
		rows[i] = Row{Pos: i + 1}
		obj, ok := item.(map[string]any)
		if !ok {
			rows[i].Problem = entryNotAnObj
			continue
		}
		rows[i].Entry, rows[i].Problem = entryFrom(obj)
	}
	Check(rows)
	return rows, nil
}

// SecretFieldError is the whole-file refusal for a secret-like or address-like key. word is the fixed word that matched.
func SecretFieldError(word string) *FileError {
	return &FileError{CodeSecretField, "The list file has a field that looks like a secret or an address (matched \"" + word + "\"). " +
		"A list file must never carry a password, a token, a key or an address. Save the connection in Unravis first and name it in \"connection\"."}
}

// entryFrom copies the allowed text fields of one object. A value that is not text, or a key that is not allowed, is a problem; the
// value of an unknown key is dropped here and never looked at again.
func entryFrom(obj map[string]any) (Entry, string) {
	var e Entry
	problem := ""
	set := func(key string, dst *string) {
		raw, present := obj[key]
		if !present {
			return
		}
		s, ok := raw.(string)
		if !ok {
			if problem == "" {
				problem = "The field " + key + " must be text."
			}
			return
		}
		*dst = s
	}
	set("name", &e.Name)
	set("kind", &e.Kind)
	set("connection", &e.Connection)
	set("database", &e.Database)
	set("collection", &e.Collection)
	set("label", &e.Label)
	for k := range obj {
		if !allowedKeys[k] && problem == "" {
			problem = "The entry has a field that is not allowed. Allowed fields: name, kind, connection, database, collection, label."
		}
	}
	return e, problem
}

// readValue reads one JSON value into maps, lists and text. A key that looks like a secret ends the read at once with secretErr.
func readValue(dec *json.Decoder, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errBadJSON
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, errBadJSON
	}
	d, isDelim := tok.(json.Delim)
	if !isDelim {
		if n, ok := tok.(json.Number); ok {
			return n, nil
		}
		return tok, nil
	}
	switch d {
	case '[':
		list := []any{}
		for dec.More() {
			v, err := readValue(dec, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		if _, err := dec.Token(); err != nil {
			return nil, errBadJSON
		}
		return list, nil
	case '{':
		obj := map[string]any{}
		seen := map[string]bool{}
		for dec.More() {
			kt, err := dec.Token()
			key, ok := kt.(string)
			if err != nil || !ok {
				return nil, errBadJSON
			}
			if w := SecretWord(key); w != "" {
				return nil, secretErr{w}
			}
			folded := strings.ToLower(key)
			if seen[folded] {
				return nil, errBadJSON
			}
			seen[folded] = true
			v, err := readValue(dec, depth+1)
			if err != nil {
				return nil, err
			}
			obj[key] = v
		}
		if _, err := dec.Token(); err != nil {
			return nil, errBadJSON
		}
		return obj, nil
	}
	return nil, errBadJSON
}

// databaseForbidden are the characters a database name never holds (MongoDB refuses them too); a space is among them. This also keeps a
// pasted address or "user@host" out of the field.
const databaseForbidden = "/\\.\"$*<>:|?@ "

// Problems of one entry. Fixed text: nothing from the file is copied into them.
const (
	ProblemName       = "The name is not a valid source name. " + audit.SourceIDRules
	ProblemKind       = "The kind must be mongodb (the only kind of audit source)."
	ProblemConnection = "The connection must be the name or id of a saved connection, not an address, and at most 120 characters."
	ProblemDatabase   = "The database is missing, longer than 120 characters, looks like an address, or contains a space or one of / \\ . \" $ * < > : | ? @."
	ProblemCollection = "The collection is missing, longer than 120 characters, or contains / or \\."
	ProblemLabel      = "The label is longer than 100 characters or looks like an address."
	ProblemText       = "A field contains a control character."
	ProblemDupName    = "The name is used twice in this file."
	ProblemDupTarget  = "The same connection, database and collection are listed twice in this file."
)

// ValidateEntry trims and checks one entry. It returns the entry with every field that failed blanked, and the first problem found.
func ValidateEntry(e Entry) (Entry, string) {
	e = Entry{Name: strings.TrimSpace(e.Name), Kind: strings.TrimSpace(e.Kind), Connection: strings.TrimSpace(e.Connection),
		Database: strings.TrimSpace(e.Database), Collection: strings.TrimSpace(e.Collection), Label: strings.TrimSpace(e.Label)}
	problem := ""
	fail := func(dst *string, msg string) {
		*dst = ""
		if problem == "" {
			problem = msg
		}
	}
	for _, f := range []*string{&e.Name, &e.Kind, &e.Connection, &e.Database, &e.Collection, &e.Label} {
		if hasControl(*f) {
			fail(f, ProblemText)
		}
	}
	if e.Name != "" && audit.ValidateSourceID(e.Name) != nil {
		fail(&e.Name, ProblemName)
	}
	if e.Name == "" {
		fail(&e.Name, ProblemName)
	}
	switch e.Kind {
	case "":
		e.Kind = KindMongo
	case KindMongo:
	default:
		fail(&e.Kind, ProblemKind)
	}
	if e.Connection == "" || utf8.RuneCountInString(e.Connection) > maxName || LooksLikeAddress(e.Connection) {
		fail(&e.Connection, ProblemConnection)
	}
	if e.Database == "" || utf8.RuneCountInString(e.Database) > maxName || LooksLikeAddress(e.Database) || strings.ContainsAny(e.Database, databaseForbidden) {
		fail(&e.Database, ProblemDatabase)
	}
	if e.Collection == "" || utf8.RuneCountInString(e.Collection) > maxName || strings.ContainsAny(e.Collection, `/\`) {
		fail(&e.Collection, ProblemCollection)
	}
	if utf8.RuneCountInString(e.Label) > maxLabel || LooksLikeAddress(e.Label) {
		fail(&e.Label, ProblemLabel)
	}
	return e, problem
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// Check validates every row in place and marks the second and later rows that repeat a name or a connection, database and collection.
// A row that already has a problem keeps it.
func Check(rows []Row) {
	names := map[string]bool{}
	targets := map[string]bool{}
	for i := range rows {
		cleaned, problem := ValidateEntry(rows[i].Entry)
		rows[i].Entry = cleaned
		if rows[i].Problem == "" {
			rows[i].Problem = problem
		}
		if rows[i].Problem != "" {
			continue
		}
		target := cleaned.Connection + "\x00" + cleaned.Database + "\x00" + cleaned.Collection
		switch {
		case names[cleaned.Name]:
			rows[i].Problem = ProblemDupName
		case targets[target]:
			rows[i].Problem = ProblemDupTarget
		default:
			names[cleaned.Name], targets[target] = true, true
		}
	}
}
