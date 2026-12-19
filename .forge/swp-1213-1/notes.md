# SWP-1213-1: believe this-pc.json only from an administrator-only folder

Goal: the public settings copy (`%ProgramData%\Unravis Blackbox\this-pc.json`) steers the SYSTEM service's last fallback, the scan of
this PC (whose settings the doctor fixes `set-sql-port` and `apply-settings` write into blackbox.json through the elevated helper), the
read-only settings reader, the doctor's settings read for a non-administrator and the `ops` reader's recordings folder. ProgramData lets
any person create that folder before the first install; PublishThisPC then fails its owner check and leaves the person's file.

Current behaviour: every reader opened the copy without looking at its folder. The log reader already checks it (BL-1022 F2).

Change: `TrustedPublicConfigPath()` returns the path only when `PublicConfigFolderCheck` passes; on Windows that is
`datadir.ReadFolderSecurity` + `datadir.CheckFolder` (owner SYSTEM/Administrators/TrustedInstaller, no link, nobody else may change
permissions, take ownership or delete or replace what is inside), the same rule as the shared data folder. Off Windows there is no
ProgramData, so the check passes (tests point the folder at a temp dir). Writers (PublishThisPC, RemovePublicThisPC) are unchanged.

Acceptance: each of the five readers ignores a copy whose folder fails the check and keeps its own error; a trusted folder works as
before. Failure states: folder missing or unreadable = not trusted; no check function = not trusted.

Tests: `TestPublicCopyIsReadOnlyFromAnAdministratorOnlyFolder` (fallback, scan, read, doctor), `TestTrustedPublicConfigPath`,
`TestOpsRecordingsFolderComesFromThePublicSettingsCopyOnly` (ops reader), Windows-only `TestPublicFolderCheckRefusesAFolderAPersonControls`
and `...AMissingFolder`. Mutation-checked: reverting any one reader to `PublicConfigPath()` fails the test.

Contracts: no route, CLI verb, MCP tool or state format changes; no UI change. Windows: the real check runs only on Windows (CI
go-tests-windows); not run on a real PC here (Linux build box).
