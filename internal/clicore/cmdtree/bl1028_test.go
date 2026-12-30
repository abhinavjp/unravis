package cmdtree

import (
	"strings"
	"testing"
)

// BL-1028: the app holds a source whose server now needs another driver path, so the accept help must not say it already opened.
func TestBL1028AcceptHelpSaysTheSourceIsHeld(t *testing.T) {
	long := mongoVersionsAcceptSpec.long
	if !strings.Contains(long, "stays closed until you take it") || strings.Contains(long, "already opens") {
		t.Fatalf("accept help: %s", long)
	}
}
