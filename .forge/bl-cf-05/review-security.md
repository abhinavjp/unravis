# BL-CF-05: separate security review

Fresh-context reviewer, read-only, different from the adversarial reviewer. Verdict: **accept with fixes**. Nothing in the diff
is a MUST.

## Fixed

1. **SHOULD — the display read hard-depended on the `ETag` header.** `readHostSnapshot` throws when a response has no tag or
   one that is not exactly `"[0-9a-f]{64}"`, and the one real read-only caller (`loadHosts`) went through it, so anything
   between the browser and the Go server that normalises or drops `ETag` would have made every read of the computer list fail
   with "The computer list could not be read. Reload the page, then try again." — an instruction that fails identically.
   Fixed: `getHostEntries` is the body-only read again, `HostsApi` gains an optional `getEntries`, `realHostsApi` implements it
   and `loadHosts` prefers it; the strict tag check stays where a writer needs the revision (`getHostSnapshot`,
   `putHostEntries`). Tests: `web/tests/import.test.cjs` (a read with no header still shows the list; a snapshot still refuses)
   and `web/tests/hostDefault.test.cjs` (`loadHosts` does not call the snapshot read).
2. **SHOULD — personal absolute paths and a session UUID were committed in the logs.** The whole-package race log carried 174
   lines of the form `C:/Users/nachi/AppData/…/0576f73fb8d1335bb03496e9/bl-cf-05/internal/server/blackbox.go:1145` plus a full
   goroutine dump. Fixed: that log is now `go-race-whole-package.log` with the session path replaced by `<session>/` and a
   header saying exactly that; the new race log is produced with `-trimpath`.

## Disclosed, not changed

- **`external/evidence/authentication.txt` names two GitHub accounts** and records that a fine-grained PAT was created and
  stored in the Windows keyring. No token value is anywhere in the tree (the reviewer scanned every added line for 32+
  character high-entropy runs and found only public toolchain digests, git SHAs and ETag hashes of synthetic test documents).
  The account names stay: they are evidence of who pushed, and the tokens the user pasted in chat must be rotated by the user.
- **The tag compare is not constant time.** The same caller is handed the tag on `GET /api/hosts`, so there is nothing to
  recover, and the length check means an oversized header is never compared.
- **The race gate is red for this package**, so `hostsMu` is not race-proven by a whole-package `-race` run: the evidence is
  `go-full.log` (whole package, ok, 272.986 s), `TestHostsCASConcurrentSingleWinner` (16 writers, exactly one 200), the e2e
  interleavings, and now `go-race-cas.log` (the CAS tests under `-race`, ok).
- **A pre-existing OS path in the `hosts_save_failed` event** (`cases.go`, unchanged by this diff) goes to the process log, not
  to the HTTP response; the 500 body is the fixed sentence.

## Checked and clean (the reviewer's own evidence)

- **Auth/authz:** `routes.go`, `security.go`, `server.go` and `httplog.go` are byte-identical to `origin/develop`; `/api/hosts`
  is not a public route and no prefix matcher covers it; the new block sits after the availability, saver, content-type and
  load checks, so nothing was reordered, relaxed or bypassed.
- **ETag as a side channel:** the tag is emitted only on responses that already carry the whole document; 428 and 412 answer
  through `writeCaseFailure` with fixed literals; the MCP and CLI host doors decode the body only and never forward headers.
- **Denial of service:** the body is capped twice (`MaxBytesReader` and `LimitReader` at `hosts.MaxFileBytes` = 64 KiB), the
  mutex is taken after the body is read, and the retry loop is hard-bounded at three attempts.
- **Injection:** `nameRE` allows no newline, quote, backslash, space or control byte; the tag is lowercase hex in quotes; new
  error strings are fixed literals; `strongHostTag` is applied to the response header and to the tag before it goes into a
  request header.
- **Cross-origin:** `PUT` with `application/json` was already non-simple, so a preflight was already required; no
  `Access-Control-Allow-*` header is emitted anywhere and `allowedOrigin` is unchanged.
- **Data loss:** compare, save and the in-memory swap are one critical section; a failed save leaves the map untouched; the
  client re-reads at the top of every attempt and never replays a previously built list; `confirmHost` re-checks against the
  fresh list, so a computer another writer added in between is not duplicated.
- **What the diff does not contain:** no guard file changed, no baseline file, no generated folder, no `go.mod` or
  `package.json`, no `docs/BACKLOG.md`, no `AGENTS.md`; the What's New fragment matches the schema and its headline is eight
  words; every host label in the specs and logs is synthetic.
