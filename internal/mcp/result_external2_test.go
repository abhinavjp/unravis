package mcp

import (
	"slices"
	"testing"
)

// The MongoDB notice of a source holds the person's connection label, and the recorder's SQL login is a name the person typed: both are
// marked untrusted for the AI client, like the other labels of the same answers (workstream 2 parity review).
func TestExternal2NewTextFieldsAreUntrusted(t *testing.T) {
	if !slices.Contains(toolShapes["audit_list_sources"].untrusted, "sources[].mongo.notice") {
		t.Error("audit_list_sources: sources[].mongo.notice is not marked untrusted")
	}
	if !slices.Contains(toolShapes["blackbox_get_status"].untrusted, "items[].recorder.sqlLogin") {
		t.Error("blackbox_get_status: items[].recorder.sqlLogin is not marked untrusted")
	}
}
