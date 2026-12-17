package mcp

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestLoadWarningIsOurOwnWords(t *testing.T) {
	if got := cleanSelection(BlackboxRecordSelection{LoadWarning: "from the server"}).LoadWarning; got != blackbox.SQLHeavyWarning {
		t.Fatalf("got %q", got)
	}
	if cleanSelection(BlackboxRecordSelection{}).LoadWarning != "" {
		t.Fatal("invented a warning")
	}
}
