package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The recorder prints the plain grant first and the long comment under it, so the screen's copy of the plain part (BBFLOW-8) is
// exactly the first lines of what the recorder prints.
func TestGrantScriptStartsWithThePlainText(t *testing.T) {
	if !strings.HasPrefix(grantScript, blackbox.SQLGrantScript+"\n-- VIEW ANY DATABASE is what makes") {
		t.Fatalf("grantScript no longer starts with the plain grant text")
	}
	for _, line := range []string{"CREATE LOGIN [NT SERVICE", "GRANT VIEW SERVER PERFORMANCE STATE", "VIEW SERVER STATE instead", "GRANT VIEW ANY DATABASE"} {
		if !strings.Contains(blackbox.SQLGrantScript, line) {
			t.Fatalf("the plain grant lost %q", line)
		}
	}
}
