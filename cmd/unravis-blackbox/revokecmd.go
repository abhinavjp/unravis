package main

// runSQLRevokeScript is `sql-revoke-script`: it prints the text remove-sql prints, the same constant, and removes
// nothing. The script names only the fixed virtual account of the SQL service, so no login is read and none is needed;
// it can be read before or after remove-sql.
func runSQLRevokeScript(ans answer) int {
	return ans.ok(revokeScript, map[string]any{"revokeScript": revokeScript})
}
