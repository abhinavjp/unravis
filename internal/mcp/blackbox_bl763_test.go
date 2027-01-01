package mcp

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-763: only a known self-update off code reaches the AI tools.
func TestBlackboxUpdateOffReason(t *testing.T) {
	for _, c := range []struct{ state, reason, want string }{
		{"off", blackbox.OffDevBuild, blackbox.OffDevBuild},
		{"off", blackbox.OffTooOld, blackbox.OffTooOld},
		{"off", "planted", ""},
		{"idle", blackbox.OffDevBuild, ""},
	} {
		it := BlackboxItem{Facts: &BlackboxFacts{Update: &BlackboxUpdate{State: c.state, Reason: c.reason}}}
		cleanItem(&it)
		if got := it.Facts.Update.Reason; got != c.want {
			t.Errorf("%s/%s: got %q, want %q", c.state, c.reason, got, c.want)
		}
	}
}
