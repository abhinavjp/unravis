# BL-CF-05: independent adversarial review

Fresh-context reviewer, read-only, over `origin/develop...HEAD` (56 paths). Verdict: **accept with fixes**. All findings below
were fixed in this branch unless the disposition says otherwise.

## Fixed

1. **MUST — the conflict sentence the item is built around was mangled into a self-contradiction.** `failure()` mapped
   `hosts-stale` / `hosts-conflict` / `hosts-precondition-required` to `reason: 'invalid'`, and `saveFailText('invalid', …)`
   wrapped the message in "The list of computers refused this. … Change it and try again." — so a person was told to reload the
   page **and** to change the value. The browser spec missed it because Playwright's `getByText` is a substring match.
   Fixed: `SaveFailReason` gains `'conflict'`, the three CAS reasons map to it, `saveFailText` returns the sentence as it is
   (`detail.message ?? HOST_CONFLICT_GUIDANCE`), and HOSTFLOW-10 now matches the whole sentence with `{ exact: true }`.
2. **SHOULD — the Sources screen never showed the guidance the Help page promises.** `SourceEdit.svelte` fell through to
   "The time zone could not be saved. Try again." for every reason but `locked` and `zone`, so the Help paragraph added by this
   item was false for the very screen it documents. Fixed: a `conflict` branch with `T.zoneChanged`, whose text is the one
   shared constant.
3. **SHOULD — the committed race evidence was a FAIL that did not contain the new concurrency test.** The whole-package
   `-race` run dies on a pre-existing `checkptr` fatal in `internal/discover/winenv_windows.go:404`. Fixed: the file is kept
   under a name that says what it is (`go-race-whole-package.log`, with a header that says so and the session path redacted),
   and the CAS tests are run under `-race` on their own (`go-race-cas.log`: `ok … 1.509s`).
4. **SHOULD — `docs/ui/computer-flows-audit.md` still described the defect this item fixed.** Finding 5 and the verification
   table are rewritten to say that a stale list is now refused and the newer list kept, and to name HOSTFLOW-01/10/11.
5. **NOTE — no test used a wrong tag of the right length**, so a length-only comparison would have passed the whole suite.
   Fixed: `right length, wrong bytes` in `TestHostsCASPreconditionPrecedenceAndNoBypass` and the same value in HOSTFLOW-01's
   `wrong` loop.
6. **NOTE — `confirmHost`'s duplicate check widened from exact label to alias and short name with no test.** Fixed: a case for
   a proposed name that is a listed alias and one that is the fully qualified form of a listed label, each asserting zero PUTs.
7. **NOTE — `getHostEntries` was dead production code** (its only `web/src` caller moved to `getHostSnapshot`). Fixed together
   with the security review's finding: it is the body-only read again, and `loadHosts` uses it.

## Accepted without change

- **Two near-identical conflict sentences, the server's unreachable.** The server's own 412 wording stays; the client owns the
  sentence it shows (`HOST_CONFLICT_GUIDANCE`, now in the copy module and used by every screen).
- **The 412 carries no `ETag`.** RFC 7232 says SHOULD; `modifyHosts` re-reads, so nothing breaks.
- **`tools/e2e/support/api.ts` `putHostList` has no retry.** Safe today: only the page's requests are intercepted.
- **`cases_test.go`'s shared helper supplies `If-Match` for every PUT.** It says so in a comment; kept so the older tests stay
  meaningful.

## What held up under attack (the reviewer's own checks)

- The ETag is over the exact bytes served (`hostsSnapshot` hashes the document with its final newline and `writeHostsSnapshot`
  writes that same document); equal maps give equal bytes and no two distinct documents share a tag.
- The compare and the persist are inside one `hostsMu` critical section; `hostsNow()` takes only `RLock` and returns an
  immutable map; nothing mutates a map in place.
- No bypass: only GET and PUT exist on `/api/hosts`, the precondition check is unconditional, and wildcards, weak tags, lists,
  repeated headers, empty and oversized values are all refused.
- The client retry is sound: it re-reads and re-applies intent, retries only a named `hosts-stale`, and stops at three attempts.
- No raw error or path reaches the person: every client-thrown message is a fixed sentence.
