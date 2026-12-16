// Package matrix builds the generated half of the Blackbox collection matrix: for every collection the code
// registries know about, which investigation doors can actually read it today. Facts only, computed from the
// registries, never typed by hand. See docs/blackbox/collection-matrix.md for the meaning of each field.
package matrix

// Matrix is the generated file's top-level shape.
type Matrix struct {
	// GeneratedBy is the exact command that regenerates this file, so a stale copy says how to fix itself.
	GeneratedBy string `json:"generatedBy"`
	Rows        []Row  `json:"rows"`
}

// Row is one collection: a recorder group, a standalone catalogue entry, a SQL service kind (served or withheld),
// or a SQL selector.
type Row struct {
	// Collection repeats ID under the key tools/ci/check-blackbox-matrix.mjs reads names from; Group is the name a door lists for this
	// collection (set for recorder groups and SQL selectors only), the second key that check reads.
	Collection  string `json:"collection"`
	Group       string `json:"group,omitempty"`
	ID          string `json:"id"`
	Kind        string `json:"kind"` // "group" | "catalogue" | "sqlkind" | "sqlselector"
	Title       string `json:"title"`
	Implemented bool   `json:"implemented"`
	Registry    string `json:"registry"`
	// EnabledBy is the catalogue config id (blackbox.json "collectors.<id>") when the catalogue names this
	// collection, else nil.
	EnabledBy *string `json:"enabledBy"`
	// DefaultOn is whether this collection runs with no configuration at all, else nil when the registries do not
	// say.
	DefaultOn *bool `json:"defaultOn"`
	// Persisted is the file kind the collection's reading ends up in: "host-sample" | "sql-sample" | "log" |
	// "other", else nil when unknown.
	Persisted *string  `json:"persisted"`
	LegacyIds []string `json:"legacyIds"`
	Doors     Doors    `json:"doors"`
	// StateWords is left empty: the shared state vocabulary is not wired to collections yet (a later work order).
	StateWords StateWords `json:"stateWords"`
	// Gaps names each door that cannot read this collection today, for a collection that is recorded: a recorder
	// group or a served SQL kind. Never set for a catalogue-only entry or a SQL selector, which are not
	// themselves "recorded" in that sense.
	Gaps []string `json:"gaps"`
}

// Doors is which investigation doors can read a collection, one DoorState per door.
type Doors struct {
	Chart     DoorState `json:"chart"`
	MCP       DoorState `json:"mcp"`
	CodeMode  DoorState `json:"codemode"`
	CLI       DoorState `json:"cli"`
	OpsReader DoorState `json:"opsReader"`
	Coverage  DoorState `json:"coverage"`
	Salt      DoorState `json:"salt"`
}

// DoorState is one door's answer for one collection. State is "yes", "no", "withheld" or "not_applicable". Yes
// means only that the door's own list names this collection — not that reading it was ever verified. Reason is
// required for withheld and not_applicable, optional otherwise.
type DoorState struct {
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// StateWords is which of the shared investigation state words a collection can report today. Always empty for
// now; a later work order wires the vocabulary to collections.
type StateWords struct {
	Words  []string `json:"words"`
	Reason string   `json:"reason"`
}

// GroupInfo is one registered recorder group, the shape Sources.Groups returns (a copy of
// blackbox.GroupRegistration, kept local so this package does not force every caller to import blackbox just to
// build a Sources value).
type GroupInfo struct {
	Name     string
	Optional bool
}
