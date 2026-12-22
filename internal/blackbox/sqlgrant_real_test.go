package blackbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// FID-24 on a real SQL Server: for every name the shared table accepts, the grant script exactly as SQLGrantScriptFor writes it is run
// by an administrator, and afterwards only that login holds the two read rights it names, and no other principal gained anything. Off
// unless UNRAVIS_REAL_SQLCMD_SERVER names a SQL Server that this Windows account administers (a CI job uses LocalDB on the runner:
// "(localdb)\MSSQLLocalDB"); it creates throwaway SQL logins there. sqlcmd must be on PATH.
func TestSQLGrantScriptOnARealSQLServer(t *testing.T) {
	server := os.Getenv("UNRAVIS_REAL_SQLCMD_SERVER")
	if server == "" {
		t.Skip("set UNRAVIS_REAL_SQLCMD_SERVER to an administered SQL Server to run the grant scripts for real")
	}
	dir := t.TempDir()
	run := func(t *testing.T, name, sql string) (string, error) {
		t.Helper()
		path := filepath.Join(dir, name+".sql")
		if err := os.WriteFile(path, []byte(sql), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("sqlcmd", "-S", server, "-E", "-b", "-f", "65001", "-h", "-1", "-W", "-i", path).CombinedOutput() //nolint:gosec // sqlcmd, with the server from this test's own opt-in variable and a file this test wrote
		return strings.TrimSpace(string(out)), err
	}
	lit := func(s string) string { return "N'" + strings.ReplaceAll(s, "'", "''") + "'" }

	version, err := run(t, "version", "SET NOCOUNT ON; SELECT CAST(SERVERPROPERTY('ProductMajorVersion') AS int);")
	if err != nil {
		t.Fatalf("sqlcmd could not reach %s: %v\n%s", server, err, version)
	}
	major := strings.TrimSpace(version)
	// SQL Server 2019 and older have no VIEW SERVER PERFORMANCE STATE; the script's own comment says to use VIEW SERVER STATE there, and the
	// window swaps it on the template before the login goes in. The same swap is made here.
	old := major != "" && major < "16" && len(major) == 2
	t.Logf("SQL Server major version %s", major)

	// The catalog columns have different collations (Msg 451 on LocalDB 2019), so each part is read in one binary collation: names exactly.
	snapshot := `SET NOCOUNT ON; SELECT p.name COLLATE Latin1_General_BIN2 + N'|' + sp.permission_name COLLATE Latin1_General_BIN2 + N'|' + sp.state_desc COLLATE Latin1_General_BIN2 FROM sys.server_permissions sp JOIN sys.server_principals p ON p.principal_id = sp.grantee_principal_id ORDER BY 1;`
	for _, tc := range sqlLoginCases(t) {
		if tc.Ident == nil {
			continue
		}
		t.Run(tc.Name, func(t *testing.T) {
			name := strings.TrimRight(tc.Login, " ")
			setup := "SET NOCOUNT ON; DECLARE @n sysname = " + lit(name) + "; DECLARE @s nvarchar(max);\n" +
				"IF SUSER_ID(@n) IS NULL BEGIN SET @s = N'CREATE LOGIN ' + QUOTENAME(@n) + N' WITH PASSWORD = N''' + REPLACE(CONVERT(nvarchar(36), NEWID()), N'-', N'') + N'Aa1!'', CHECK_POLICY = OFF'; EXEC (@s); END\n" +
				"SELECT COUNT(*) FROM sys.server_principals WHERE name = @n;"
			created, err := run(t, "setup", setup)
			loginExists := err == nil && strings.TrimSpace(created) == "1"
			before, err := run(t, "before", snapshot)
			if err != nil {
				t.Fatalf("snapshot: %v\n%s", err, before)
			}

			script, ok := SQLGrantScriptFor(tc.Login)
			if !ok {
				t.Fatalf("the table accepts %q but SQLGrantScriptFor refused it", tc.Login)
			}
			perf := "VIEW SERVER PERFORMANCE STATE"
			if old {
				script = strings.ReplaceAll(script, "GRANT VIEW SERVER PERFORMANCE STATE TO ", "GRANT VIEW SERVER STATE TO ")
				perf = "VIEW SERVER STATE"
			}
			out, grantErr := run(t, "grant", script)
			after, err := run(t, "after", snapshot)
			if err != nil {
				t.Fatalf("snapshot: %v\n%s", err, after)
			}
			added := map[string]bool{}
			was := map[string]bool{}
			for _, l := range strings.Split(before, "\n") {
				was[strings.TrimSpace(l)] = true
			}
			for _, l := range strings.Split(after, "\n") {
				if l = strings.TrimSpace(l); l != "" && !was[l] {
					added[l] = true
				}
			}
			if !loginExists {
				// SQL Server refused this name as a SQL login (for example a backslash), so there is no login to grant to: the script must fail
				// and grant nothing to anyone.
				if grantErr == nil || len(added) != 0 {
					t.Fatalf("no login %q exists, yet the script ran (%v) or granted %v\n%s", name, grantErr, added, out)
				}
				t.Logf("%q is not a valid SQL login name on this server; the script failed and granted nothing", name)
				return
			}
			if grantErr != nil {
				t.Fatalf("the grant script failed for %q: %v\n%s\n%s", name, grantErr, out, script)
			}
			for _, want := range []string{name + "|" + perf + "|GRANT", name + "|VIEW ANY DATABASE|GRANT"} {
				if !strings.Contains(after, want) {
					t.Fatalf("after the script %q lacks %q", name, want)
				}
			}
			for line := range added {
				if !strings.HasPrefix(line, name+"|") {
					t.Fatalf("the script for %q gave another principal a right: %q", name, line)
				}
			}
			if len(added) > 2 {
				t.Fatalf("the script for %q added more than the two read rights: %v", name, added)
			}
			_, _ = run(t, "drop", "SET NOCOUNT ON; DECLARE @n sysname = "+lit(name)+"; DECLARE @s nvarchar(max) = N'DROP LOGIN ' + QUOTENAME(@n); EXEC (@s);")
		})
	}
}
