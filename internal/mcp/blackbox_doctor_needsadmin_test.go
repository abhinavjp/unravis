package mcp

import (
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// A doctor run that is not elevated skips the admin-only checks. The tools must say that, not "unknown".
func TestBlackboxDoctorDescribesNeedsAdmin(t *testing.T) {
	for _, id := range []string{blackbox.CheckSQLInstallRecord, blackbox.CheckProgramFolderRights, blackbox.CheckSettings} {
		if _, ok := bbDocRegistry[bbDocRegKey{id: id, reason: blackbox.DoctorReasonNeedsAdmin}]; !ok {
			t.Errorf("%s: needs-admin is not in the registry the tools decode with", id)
		}
	}
}
