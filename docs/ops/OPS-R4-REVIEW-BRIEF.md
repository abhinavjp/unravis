# OPS-R4 security review brief (for an Opus reviewer)

Status: prepared 2026-12-06. OPS-R4 is NOT built. The owner rule is: no R4 code before this review is done and its result is in this repo. Spec: `docs/ops/OPS-READER-SPEC.md` section 6 (LIVE-SOURCES A) and section 9. Residual risks already known: spec section 13a.

## What R4 would add

1. A signed **policy file** in the Keeper folder: the list of source ids an administrator marked *AI-readable*, and per source the verbs allowed. Unmarked is the default.
2. The **mark command**: `unravis sources mark-ai-readable` (CLI twin of a later UI button; owner-only, audited).
3. **Keeper operations** so that `unravis ops audit --source ID --live` can read a marked source without the reader ever holding the saved login: the reader asks the Keeper to *run a named read* on the source (the Keeper already hosts `audit.*` reads through `AuditRouter` / `AddHeldSource`), and gets rows back.
4. The Keeper's **checks**, in this order, refusing on the first failure and logging it: (1) caller SID is `S-1-5-18`, taken from the pipe token (`Identify()`), not from an argument; (2) the caller's image is the installed, Authenticode-signed `unravis.exe`, hash-matching the install manifest, checked offline (R0 U4: `WinVerifyTrust` cache-only, under a second; the spike used a PuTTY exe, not the real Unravis signature); (3) the source id is in the policy; (4) the verb is on the read-only list for the source type (MongoDB: `find`, `aggregate` without `$out`/`$merge`, `count`; SQL: only fixed Blackbox/audit read queries, never free SQL); (5) the existing `audit` class rate and concurrency limits.

## What I want reviewed (answer each, with a verdict and the code reference)

A. **Keeper-runs-the-read versus reader-unseals.** The spec chose "the Keeper runs the read": no unseal in the reader, which keeps the Keeper rule "no operation returns a password" (`internal/keeper/proto.go` header). Is that the right call? If the reader must unseal, the fallback is the one-time in-memory hand-over `sql.handover.*` (`internal/keeper/handover.go`, `handover_secret.go`). Compare the two on: what a hostile SYSTEM process gets, what a bug in the reader leaks, and the size of the new surface.
B. **Caller identity.** Does `Identify()` (`internal/keeper/server.go:300`, `internal/keeperwire`, `internal/pipesec`) give SYSTEM reliably, including for a Salt-launched process in session 0? R0 U1 proved the SID and image-path path on a normal-user pipe client; the SYSTEM leg is not run (needs one elevated run: `go test -count=1 -v -run SYSTEM ./tools/ops-spike/...`). What else can a SYSTEM caller fake (token impersonation, a copied signed binary run from another folder, DLL search-order, a debugger attached to the signed binary)? Is the image check enough to say "not an unsigned caller", and is it honest to say no more than that (the spec's own words in section 6)?
C. **Policy file.** Signed with the Keeper's own key; ACL: Administrators and the Keeper account write, SYSTEM reads. Attacks: rollback to an older signed policy, copy from another machine, a race between the Keeper reading it and an admin writing it, tampering with the policy by a SYSTEM caller (SYSTEM can write anything the ACL allows an admin): is the signature worth having then? Where does the signing key live and who can read it?
D. **Verb allow-list.** MongoDB `aggregate` without `$out`/`$merge`: are there other write-capable or expensive stages or operators (`$function`, `$accumulator`, `$lookup` into other collections, `$unionWith`, `$currentOp`, `$listSessions`, server-side JS)? SQL: confirm that only fixed queries exist and that source ids, windows and filters can never be spliced into SQL text. Read-only logins are required: how is that checked, not just asked?
E. **Resource and privacy.** Rate limits, caps (5000 rows, 2 MiB out), wall time, and concurrency when the Keeper does the work for several callers; is the Keeper itself protected against a reader flood? Scrubbing: rows from a live source go through `internal/secretscrub` and are marked untrusted; is anything in a live audit row (user ids, IP addresses, payloads) outside the allow-list of `internal/mcp`?
F. **Audit.** The local hash-chained audit log (`internal/ops/auditlog`, R1) records every call; the Keeper must log its own refusals and reads. Does a refused call leave enough to investigate without leaking the reason to the caller? Known gaps: tail deletion is not detected (spec 13a); who can delete the log?
G. **What the design cannot do**, to be written plainly in the docs: a SYSTEM caller can copy `unravis.exe` elsewhere or read the Keeper's memory; the Salt-side limit (`publisher_acl`, spec section 9) is the only control that truly limits SYSTEM and belongs to the other team. Confirm that this wording is correct and complete.

## Files to read first

- `docs/ops/OPS-READER-SPEC.md` sections 6, 9, 13a; `docs/ops/OPS-READER-R0-RESULTS.md` (U1, U4)
- `internal/keeper/proto.go`, `server.go` (`Identify`, `Handle`), `auditrepo.go` (`AuditRouter`, `AddHeldSource`, `read`), `handover.go`, `handover_secret.go`, `ratelimit.go`, `audit.go`, `auditlog.go`
- `internal/keeperwire/`, `internal/pipesec/`
- `internal/ops/` (R1 caps, scrub, untrusted), `internal/ops/auditlog/`, `internal/ops/guard/`
- `tools/ops-spike/trustspike`, `tools/ops-spike/sidspike`

## Output wanted

A numbered list of findings, each with: severity (blocker, fix before build, note), the quoted code or design line, a concrete attack or failure, and the smallest fix. End with a go / no-go for building R4 as the spec describes, and the changes to the spec you would make first. Reviewer: do not be handed a conclusion; the questions above are open.
