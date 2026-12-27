package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// containerLogin makes the recorder's login with the product's own grant script and nothing more.
func containerLogin(t *testing.T, exec func(...string), user string, major float64) *bbsql.Login {
	t.Helper()
	login := &bbsql.Login{User: user, Password: "Bb!facts" + strconv.FormatInt(time.Now().UnixNano(), 16)}
	grant, ok := blackbox.SQLGrantScriptFor(login.User)
	if !ok {
		t.Fatal("no grant script")
	}
	if major < 16 { // what the script itself says to use there
		grant = strings.ReplaceAll(grant, "GRANT VIEW SERVER PERFORMANCE STATE TO", "GRANT VIEW SERVER STATE TO")
	}
	exec(`IF SUSER_ID('`+login.User+`') IS NOT NULL DROP LOGIN `+login.User, `CREATE LOGIN `+login.User+` WITH PASSWORD='`+login.Password+`'`, grant)
	return login
}

// TestContainerSQLFacts checks the daily facts (BL-1590) against the server itself: the recorder reads with the product's own grant,
// a setting is changed, and the figures change with it. Then the two server views are denied, and the figures that need them are absent
// while the rest stay. tools/blackbox/container-verify/sql.sh <report> 5m TestContainerSQLFacts; UNRAVIS_VERIFY_SQL_IMAGE names another image.
func TestContainerSQLFacts(t *testing.T) {
	port, adminPw := os.Getenv("UNRAVIS_VERIFY_SQL_PORT"), os.Getenv("UNRAVIS_VERIFY_SQL_SA_PASSWORD")
	if port == "" {
		t.Skip("needs a disposable SQL Server: tools/blackbox/container-verify/sql.sh")
	}
	portN, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	admin := containerDB(t, port, "sa", adminPw, "master")
	exec := func(stmts ...string) {
		t.Helper()
		for _, s := range stmts {
			if _, err := admin.ExecContext(ctx, s); err != nil {
				t.Fatalf("%.60s: %v", s, err)
			}
		}
	}
	number := func(q string) float64 {
		t.Helper()
		var n sql.NullFloat64
		if err := admin.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%.80s: %v", q, err)
		}
		return n.Float64
	}
	major := number(`SELECT CAST(PARSENAME(CAST(SERVERPROPERTY('ProductVersion') AS nvarchar(32)), 4) AS int)`)
	login := containerLogin(t, exec, "unravis_bb_facts", major)
	exec(`IF DB_ID('factsdb') IS NULL CREATE DATABASE factsdb`)

	read := func() map[string]float64 {
		t.Helper()
		folder := t.TempDir()
		dir := filepath.Join(folder, "sql")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		run := bbsql.NewRunner(dir, bbsql.ConnConfig{Server: "localhost", Port: portN, Login: login, TrustServerCertificate: true})
		run.EnabledExtras = []string{"facts", "factsdb", "factscfg"}
		run.Log = func(f string, a ...any) { t.Logf(f, a...) }
		now := time.Now()
		for i := range 5 { // a statement that steps down is asked again on the next tick
			if err := run.Tick(now.Add(time.Duration(i) * 15 * time.Second)); err != nil {
				t.Fatal(err)
			}
		}
		if off := run.ExtrasOff(); len(off) > 0 {
			t.Fatalf("switched off: %v", off)
		}
		files, _ := filepath.Glob(filepath.Join(dir, bbsql.SamplePrefix+"*"+bbsql.SampleSuffix))
		for _, f := range files {
			raw, err := os.ReadFile(f) //nolint:gosec // G304: a file this test had written
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.Contains(line, `"kind":"facts`) {
					t.Logf("%d bytes: %.700s", len(line), line)
				}
			}
		}
		got := map[string]float64{}
		samples, _, err := blackbox.ReadSQLSamplesFor(ctx, blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: folder}),
			now.Add(-time.Minute), now.Add(2*time.Minute), map[string]bool{"facts": true, "factsdb": true, "factscfg": true})
		if err != nil {
			t.Fatal(err)
		}
		for i := range samples {
			for _, f := range blackbox.SQLExtraFigures(&samples[i]) {
				if blackbox.SQLDailyKind(samples[i].Kind) {
					got[f.Key] = f.Val
				}
			}
		}
		return got
	}
	// The administrator's own reading of the same things.
	truth := map[string]string{
		"server.processors":       `SELECT cpu_count FROM sys.dm_os_sys_info`,
		"server.processorsUnused": `SELECT COUNT(*) FROM sys.dm_os_schedulers WHERE status = 'VISIBLE OFFLINE'`,
		"server.sockets":          `SELECT socket_count FROM sys.dm_os_sys_info`,
		"server.numaNodes":        `SELECT COUNT(*) FROM sys.dm_os_nodes WHERE node_state_desc NOT LIKE '%DAC%'`,
		"server.memoryModel":      `SELECT sql_memory_model FROM sys.dm_os_sys_info`,
		"server.memoryDumps":      `SELECT COUNT(*) FROM sys.dm_server_memory_dumps`,
		"settings.maxDop":         `SELECT CAST(value_in_use AS int) FROM sys.configurations WHERE name = 'max degree of parallelism'`,
		"settings.costThreshold":  `SELECT CAST(value_in_use AS int) FROM sys.configurations WHERE name = 'cost threshold for parallelism'`,
		"settings.optimizeAdHoc":  `SELECT CAST(value_in_use AS int) FROM sys.configurations WHERE name = 'optimize for ad hoc workloads'`,
		"settings.maxMemoryBytes": `SELECT CAST(value_in_use AS bigint) * 1048576 FROM sys.configurations WHERE name = 'max server memory (MB)'`,
		"settings.pending": `SELECT COUNT(*) FROM sys.configurations WHERE value <> value_in_use
			AND NOT (configuration_id = 1543 AND value BETWEEN 0 AND 16 AND value_in_use IN (8, 16)) AND NOT (configuration_id = 1544 AND value = 0 AND value_in_use = 2147483647)`,
		"factsDb.asyncStatsOn":        `SELECT COUNT(*) FROM sys.databases WHERE is_auto_update_stats_async_on = 1`,
		"factsDb.forcedParamOn":       `SELECT COUNT(*) FROM sys.databases WHERE is_parameterization_forced = 1`,
		"factsDb.snapshots":           `SELECT COUNT(*) FROM sys.databases WHERE source_database_id IS NOT NULL`,
		"factsDb.delayedDurability":   `SELECT COUNT(*) FROM sys.databases WHERE delayed_durability > 0`,
		"factsDb.tempdbDataFiles":     `SELECT COUNT(*) FROM sys.master_files WHERE database_id = 2 AND type = 0`,
		"factsDb.tempdbUneven":        `SELECT CASE WHEN COUNT(DISTINCT size) > 1 THEN 1 ELSE 0 END FROM tempdb.sys.database_files WHERE type = 0`,
		"factsDb.tempdbPercentGrowth": `SELECT COUNT(*) FROM sys.master_files WHERE database_id = 2 AND type = 0 AND is_percent_growth = 1`,
		"factsDb.tempdbNoGrowth":      `SELECT COUNT(*) FROM sys.master_files WHERE database_id = 2 AND type = 0 AND growth = 0`,
	}
	if major >= 15 {
		truth["factsDb.adrOn"] = `SELECT COUNT(*) FROM sys.databases WHERE is_accelerated_database_recovery_on = 1`
	}
	compare := func(when string, got map[string]float64) {
		t.Helper()
		for key, q := range truth {
			g, ok := got[key]
			if want := number(q); !ok || g != want {
				t.Errorf("%s: %s = %v (present %v), the server says %v", when, key, g, ok, want)
			}
		}
	}
	before := read()
	compare("before", before)
	if before["settings.pending"] != 0 {
		t.Errorf("a new server has %v settings waiting", before["settings.pending"])
	}
	if _, ok := before["server.instantFileInit"]; ok {
		t.Error("SQL Server on Linux lists no engine service: instant file initialization must be absent")
	}
	if _, ok := before["factsDb.adrOn"]; ok != (major >= 15) {
		t.Errorf("accelerated database recovery drawn: %v on version %v", ok, major)
	}

	// The server runs these two at a value of its own, so the configured one stays different with nothing waiting.
	exec(`EXEC sp_configure 'show advanced options', 1; RECONFIGURE; EXEC sp_configure 'min server memory (MB)', 8; EXEC sp_configure 'max server memory (MB)', 0; RECONFIGURE`)
	if n := number(`SELECT COUNT(*) FROM sys.configurations WHERE configuration_id IN (1543, 1544) AND value <> value_in_use`); n != 2 {
		t.Errorf("the server shows %v of the two memory settings as different, want 2", n)
	}
	floor := read()
	compare("with the memory settings at their floor", floor)
	if floor["settings.pending"] != 0 {
		t.Errorf("settings waiting = %v with nothing waiting", floor["settings.pending"])
	}

	exec(`ALTER DATABASE factsdb SET AUTO_UPDATE_STATISTICS_ASYNC ON`, `ALTER DATABASE factsdb SET PARAMETERIZATION FORCED`, `ALTER DATABASE factsdb SET DELAYED_DURABILITY = FORCED`,
		`EXEC sp_configure 'show advanced options', 1; RECONFIGURE; EXEC sp_configure 'max degree of parallelism', 2; RECONFIGURE;
		EXEC sp_configure 'optimize for ad hoc workloads', 1; RECONFIGURE; EXEC sp_configure 'cost threshold for parallelism', 77`, // not reconfigured: pending
		`ALTER SERVER CONFIGURATION SET PROCESS AFFINITY CPU = 0`,
		`ALTER DATABASE tempdb MODIFY FILE (NAME = tempdev, SIZE = 96MB, FILEGROWTH = 10%)`,
		`IF NOT EXISTS (SELECT 1 FROM tempdb.sys.database_files WHERE name = 'bl1590') ALTER DATABASE tempdb ADD FILE (NAME = bl1590, FILENAME = '/var/opt/mssql/data/bl1590.ndf', SIZE = 8MB, FILEGROWTH = 0)`)
	if major >= 15 {
		exec(`ALTER DATABASE factsdb SET ACCELERATED_DATABASE_RECOVERY = ON`)
	}
	after := read()
	compare("after", after)
	for key, want := range map[string]float64{"settings.pending": 1, "settings.c1538.configured": 77, "settings.c1538.inUse": before["settings.costThreshold"],
		"settings.maxDop": 2, "factsDb.asyncStatsOn": 1, "factsDb.tempdbUneven": 1, "factsDb.tempdbNoGrowth": 1, "server.processorsUnused": before["server.processors"] - 1} {
		if g, ok := after[key]; !ok || g != want {
			t.Errorf("after the change %s = %v (present %v), want %v", key, g, ok, want)
		}
	}

	if major >= 16 { // a real dump and a real database snapshot; the older image is left without them
		exec(`CREATE DATABASE factssnap ON (NAME = factsdb, FILENAME = '/var/opt/mssql/data/factssnap.ss') AS SNAPSHOT OF factsdb`, `DBCC STACKDUMP WITH NO_INFOMSGS`)
		for range 30 {
			if number(`SELECT COUNT(*) FROM sys.dm_server_memory_dumps`) > 0 {
				break
			}
			time.Sleep(2 * time.Second)
		}
		after = read()
		compare("with a dump and a snapshot", after)
		if after["server.memoryDumps"] < 1 || after["factsDb.snapshots"] != 1 {
			t.Errorf("dumps %v, snapshots %v", after["server.memoryDumps"], after["factsDb.snapshots"])
		}
		if age, ok := after["server.newestDumpAgeMin"]; ok {
			t.Errorf("SQL Server on Linux gives a dump no date, so no age, got %v", age)
		}
	}

	exec(`CREATE USER `+login.User+` FOR LOGIN `+login.User, `DENY SELECT ON sys.dm_server_services TO `+login.User)
	denied := read()
	compare("with the service list refused", denied) // everything else, the dump count too
	// The file list of tempdb is refused as well, and the dumps: the figures from before BL-1590 are all still there.
	exec(`DENY SELECT ON sys.dm_server_memory_dumps TO `+login.User, `USE tempdb; DENY SELECT ON sys.database_files TO public; USE master`)
	least := read()
	for _, key := range []string{"server.memoryDumps", "factsDb.tempdbDataFiles", "factsDb.asyncStatsOn"} {
		if v, ok := least[key]; ok {
			t.Errorf("%s = %v though its statement was refused", key, v)
		}
	}
	var kept int
	for key, want := range after {
		if g, ok := least[key]; ok {
			if kept++; g != want {
				t.Errorf("with the least rights %s = %v, want %v", key, g, want)
			}
		}
	}
	for _, key := range []string{"server.memoryModel", "server.processors", "factsDb.databases", "factsDb.queryStoreOn"} {
		if _, ok := least[key]; !ok {
			t.Errorf("%s is gone with the least rights (%d figures left)", key, kept)
		}
	}
	if out := os.Getenv("UNRAVIS_VERIFY_OUT"); out != "" {
		b, _ := json.MarshalIndent(map[string]any{"major": major, "before": before, "after": after, "denied": denied, "least": least}, "", " ")
		if err := os.WriteFile(out, b, 0o600); err != nil { //nolint:gosec // G703: the report file the harness script names
			t.Fatal(err)
		}
	}
}
