package blackbox

import (
	"strings"
	"testing"
)

// R-17: a provider name that cannot be rendered on a current recording is the fixed unread code (255), never 0, which
// means an older recording; it has no name, a fixed label and a meaning that says what happened.
func TestR17_UnreadProviderIsItsOwnCodeNotOlderRecording(t *testing.T) {
	if c := renderedProviderCode(""); c != EventProviderUnread || c == 0 {
		t.Fatalf("unreadable name code %d, want %d", c, EventProviderUnread)
	}
	if renderedProviderCode("storvsc") != provMiniportFirst || renderedProviderCode("NoSuchDriver") != EventProviderUnlisted {
		t.Fatal("a readable name lost its code")
	}
	if EventProviderName(EventProviderUnread) != "" || EventProviderLabel(EventProviderUnread) != "source not read" {
		t.Fatal("the unread code must have no provider name and a fixed label")
	}
	if m := EventMeaning(EventProviderUnread, 129); m == "" || !strings.Contains(m, "not an older one") {
		t.Fatalf("unread meaning %q", m)
	}
	if EventMeaning(0, 129) != "" || EventProviderLabel(0) != "" {
		t.Fatal("code 0 (older recording) gained a meaning or label")
	}
	if EventProviderUnread == EventProviderUnlisted || int(EventProviderUnread) < int(provMiniportFirst)+len(eventMiniports) {
		t.Fatal("the unread code overlaps a table code")
	}
}
