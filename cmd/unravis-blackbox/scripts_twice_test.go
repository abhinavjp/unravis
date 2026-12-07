package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/scriptlint"
)

// BBSC-1: the grant and revoke text the program prints for install-sql, sql-status and remove-sql can be run a second time without an error. This is the
// same lint that internal/scriptlint runs over every other offered script; it reads the text and runs nothing. The live run twice on a SQL Server is a check
// owed to the owner (docs/BACKLOG.md BBSC-1).
func TestGrantAndRevokeScriptsAreSafeToRunTwice(t *testing.T) {
	for name, text := range map[string]string{"grantScript": grantScript, "revokeScript": revokeScript} {
		for _, bad := range scriptlint.SQL(text) {
			t.Errorf("%s: %s", name, bad)
		}
	}
	if !strings.Contains(grantScript, "IF NOT EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'"+blackbox.SQLServiceAccount+"')") {
		t.Error("the grant does not look for the login before it creates it")
	}
	if !strings.Contains(revokeScript, "IF EXISTS (SELECT 1 FROM sys.server_principals WHERE name = N'"+blackbox.SQLServiceAccount+"')") {
		t.Error("the revoke does not look for the login before it drops it")
	}
}
