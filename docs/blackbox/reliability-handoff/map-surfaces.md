# map-surfaces (condensed from the Explore agent report; UNVERIFIED items marked)

## Message sources
- "This database is not set up yet": internal/dbcheck/result.go:113-115; dup web/src/lib/copy/blackboxCheckCopy.ts:35. One word for >=6 states: no saved id; no typed server; SQL service not installed (blackbox_check.go:230 !pc.SQLInstalled); service stopped (:234); reader "turned-off" (dbcheck/map.go:42); HTTP 404 / no recorder.
- UI SQL check sends only {kind:'sql', thisPc:true} (web/src/components/blackboxCheck/SetupCheck.svelte:41-50); checkRequest (internal/server/blackbox_check.go:38-49) has no SQL host/port/login -> typed port/login never checked.
- install-sql CLI: failSQL (cmd/unravis-blackbox/main.go:258-285) collapses everything except no-admin, not-installed, confirm-name, invalid-config, exists, folder to "other". verifySettingsFolderChain (internal/blackbox/sqlservice_windows.go:288-312), owner/ACL refusals, reparse refusals (:172-189), CreateService failures all -> "other". UI path bbPCFailure (internal/server/blackbox.go:1480-1495) keeps te.Message. Salt (tools/remote/RemoteSalt.Lib.ps1:1067-1081) inherits reason=other.
- bbsql errors.go:156-168: CodeRemoteTarget/CodeNotAllowed/CodeDiskLow all map to "other" -> UI refusedOther tells user to run the grant script (blackboxSqlCopy.ts:16).
- Mongo: web blackboxMongo.ts:86-92 mongoCredentialBody has no tlsMode/caCertificatePath; server accepts them (internal/server/blackbox_mongoaccess.go:40-43). mongopassword_words.go:16 bindIp sentence for any connect failure. Recorder Mongo states (internal/blackbox/mongo.go:88-90) cannot express TLS/name/CA -> all "down".
- Grant script served regardless of service state: statuscards/fix.go:70-95; Salt grantsql only (local) default instance.

## doctor
- `unravis doctor` (internal/clicore/cmdtree/doctor.go) = CLI<->app link only; no recorder/SQL/Mongo/Redis checks; no MCP/Code Mode twin (clicap/matrix.go:95). `unravis code doctor` promised (internal/codemode/errors.go:52) but absent. `diag status` (logread/diag.go) only log freshness. unravis-blackbox has no doctor.

## Gates
- release.yml smoke (windows-2022/2025) runs Invoke-Smoke.ps1: real silent install, UnravisBlackbox service Running, keyed /status, uninstall. NO SQL service install/enable/setup, no Mongo/Redis, no install-sql reason check.
- verify-release.yml: previous-release install, upgrade, recorder self-update (B5). No SQL.
- No test installs SQL service for real (internal/blackbox/service_windows_test.go uses fakeRecovery). BL-141, BL-140 unproven live. REALTICK tests opt-in (UNRAVIS_REALTICK=1), not in CI.
- COMPLETENESS-GATES R1 live-verified tag is human attestation.
- Hosted windows-2022/2025 runners are used (ci.yml, release.yml, verify-release.yml).

## Remote doors
- Salt verbs: blackbox.show/history/status/sqlstatus (read); installsql/enablesql/grantsql/revokesql/... (write gate). No Mongo/Redis verbs. Setup actions Gui/Windows-CLI only (matrix Human-Deny for MCP/unravis).

## Top gaps (agent ranking)
1 no real SQL-service install gate; 2 check route ignores typed host/port/login; 3 failSQL collapse; 4 not_set_up one word for 6 states; 5 Mongo Start drops TLS/CA; 6 Mongo/Redis states cannot express TLS/name/CA; 7 grant script served without service precondition; 8 refusedOther misleads; 9 no recorder doctor, no MCP/CodeMode twin; 10 setup invisible to remote tooling.
