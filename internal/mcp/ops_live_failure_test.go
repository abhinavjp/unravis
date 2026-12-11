package mcp

import (
	"strings"
	"testing"
)

// A refused live read must not be explained with the words of the case and audit-folder tools (OPS-R4B-F2).
func TestOpFailureWordsForALiveRefusalAreTheLiveOnes(t *testing.T) {
	e := &struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Action  string `json:"action"`
	}{Code: "PERMISSION_DENIED", Message: "That source is not available to the AI reader."}
	live := opFailure(e, true).Error()
	other := opFailure(e, false).Error()
	if !strings.Contains(live, "live read was refused") || strings.Contains(live, "sealed case") || strings.Contains(live, "audit folder") {
		t.Errorf("live refusal = %q", live)
	}
	if !strings.Contains(other, "sealed case") {
		t.Errorf("another tool's refusal changed: %q", other)
	}
}
