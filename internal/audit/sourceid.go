package audit

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Source names (BL-892, owner decision 4A). A source can be opened with a stable, readable id chosen by the caller, such as
// "norfolk-live", so the id means the same customer after a restart. It is a label the person typed: it is never derived from a
// password, a connection string, a path or a host name. A source opened without one keeps the random id it always had.

const (
	// SourceIDMin and SourceIDMax bound a chosen source id, in characters.
	SourceIDMin = 3
	SourceIDMax = 48
)

var (
	// ErrSourceIDInvalid is a chosen source id that breaks the rules in SourceIDRules. It always travels with ErrInvalidInput.
	ErrSourceIDInvalid = errors.New("invalid source name")
	// ErrSourceIDTaken is a chosen source id that another source holds, or held and was removed for a different source. It always
	// travels with ErrInvalidInput. It is deliberately not ErrDuplicate: that one means "the same collection is already open".
	ErrSourceIDTaken = errors.New("name already used by another source")
)

// SourceIDRules is the rule in plain words, for an error text and the docs.
const SourceIDRules = "A source name uses lowercase letters, digits and single hyphens, 3 to 48 characters, starts and ends with a letter or digit, and is not a reserved word."

var reservedSourceIDs = map[string]bool{
	// Words that are path segments after /api/sources/{id}, or that read as "no value" in a client.
	"schema": true, "fields": true, "coverage": true, "stats": true, "sources": true, "source": true, "api": true, "import-list": true,
	"all": true, "none": true, "null": true, "undefined": true, "new": true, "default": true, "admin": true, "system": true,
	"local": true, "demo": true,
	// Ids the tracing screen already uses for lanes that are not audit sources (the SQL Query Store lane and the black box).
	"sql-held": true, "blackbox": true,
}

// ValidateSourceID checks a chosen source id. The empty string is not valid here: callers treat "" as "no name chosen".
func ValidateSourceID(id string) error {
	if len(id) < SourceIDMin || len(id) > SourceIDMax {
		return errSourceIDInvalid()
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		letter, digit := c >= 'a' && c <= 'z', c >= '0' && c <= '9'
		if !letter && !digit && c != '-' {
			return errSourceIDInvalid()
		}
	}
	if id[0] == '-' || id[len(id)-1] == '-' || strings.Contains(id, "--") {
		return errSourceIDInvalid()
	}
	if reservedSourceIDs[id] || strings.HasPrefix(id, "demo-") || isGeneratedSourceID(id) {
		return errSourceIDInvalid()
	}
	return nil
}

func errSourceIDInvalid() error {
	return fmt.Errorf("%w: %w: %s", ErrInvalidInput, ErrSourceIDInvalid, SourceIDRules)
}

// isGeneratedSourceID is the shape of the random id a source gets when none is chosen (32 lowercase hex characters). A chosen name
// may not look like one, so a chosen name can never be mistaken for, or collide with, a generated id.
func isGeneratedSourceID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		hexLetter, digit := c >= 'a' && c <= 'f', c >= '0' && c <= '9'
		if !hexLetter && !digit {
			return false
		}
	}
	return true
}

// NewSourceIDTakenError is the error a repository returns for a taken name: ErrInvalidInput and ErrSourceIDTaken both match it.
func NewSourceIDTakenError() error {
	return fmt.Errorf("%w: %w", ErrInvalidInput, ErrSourceIDTaken)
}

// SourceDiscarder is implemented by a repository that can close a source it has only just opened, without remembering its name. A
// repository remembers the name of every source it removes, so the name cannot later be given to a different customer (the tombstone).
// A source that was opened and refused straight away (the name turned out to belong to someone else on the other side of the router)
// was never given to anybody, so it must not leave a tombstone that would also refuse the source the name does belong to.
type SourceDiscarder interface {
	DiscardSource(ctx context.Context, id string) error
}
