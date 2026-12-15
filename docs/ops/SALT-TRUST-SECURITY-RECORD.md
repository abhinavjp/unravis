# Salt trust: security record

Design under review: `docs/ops/SALT-TRUST-MODEL.md`. Process (owner rule: independent adversarial review of the threat model before code): a fresh-context reviewer, no knowledge of the author's reasoning, was given the v1 design and the code (`unravis.py`, `manifest.go`, `keys.go`, `sigtool`, `KEYS.md`) and told to break it and to find what is missing.

## Round 1 (15 Dec 2026): reviewer verdict "implement after these fixes"

Every finding below was checked against the code by the author before acceptance: the manifest has no reader-exe hash (`internal/update/manifest.go` Assets are setup, app, blackbox, lite); `_config()` reads `__opts__` (`unravis.py`), not pillar; `sigtool` has a signed control file. v2 of the design answers each one:

| # | Finding | Disposition in v2 |
|---|---|---|
| 1 | No reader-exe hash in the manifest | Accepted. Sync derives it from the verified app zip (4.4.2); manifest format unchanged |
| 2 | Sync may run on the download host | Accepted. Master only, master-local keys file (4.3) |
| 3 | Trust read from minion opts, not pillar | Accepted. Pillar only; refuse if also in opts or grains (4.3) |
| 4 | A accepts wrong-product and all old releases, online CI key | Accepted. A requires the same synced hash entry (4.1) |
| 5 | Folder, cwd, DLL side-load, install before check | Accepted. Private copy, DACL check, `source_hash` state (4.6) |
| 6 | Subject pin is not identity on an enterprise CA | Accepted. Issuing CA dedicated, EKU present, subject non-empty, and the hash binding (4.1, 4.2) |
| 7 | Lifetime-signing claim backwards | Accepted. Short-lived leaves with the lifetime flag, stated correctly (4.2) |
| 8 | Kill-after-start runs attacker code | Accepted. Copy-and-run, hFile to WinVerifyTrust (4.6) |
| 9 | Revocation fails open, control file unused | Accepted. Block list from the signed control file (4.4.3) |
| 10 | Rollback floor local, inflatable | Accepted. Floor from signed pillar data (4.5) |
| 11 | Channel binding | Accepted (4.4.1) |
| 12 | Sync anti-replay state | Accepted (4.4.1) |
| 13 | 14-day expiry vs one-release feed | Accepted. Keep every verified release in policy (4.4.2) |
| 14 | ed25519 key rotation | Accepted. Pre-pin -1 and -2, removal step, alert (4.3, 4.4.5) |
| 15 | No-signature and catalog edge cases | Accepted (4.1.2, 4.1.3) |
| 16 | Pillar validation | Accepted (4.3) |
| 17 | Environment and clock order | Accepted (4.6, 4.7) |
| 18 | Monitoring, audit, RC-team verification | Accepted (4.4.5, 4.8) |

Next gate: round 2, a second fresh reviewer on v2 (specifically "what should exist and is missing"), then Opus review of the code and a Windows proof of the open points in section 8 of the model. This record is extended with each round; code is not merged before the final round is recorded.

## Round 2 (15 Dec 2026): reviewer verdict "implement after fixes"

A second fresh-context reviewer (a different model family) reviewed v2. The author checked the code claims it made (strict `ParseManifest`, `Judge` allowing an equal `seq`, control file fields). All 20 findings are accepted into v3 (section 9 of the model); two are narrowed: R2-10 (signature renewal) is decided as one-year leaves, a 60-day alert and a documented switch to timestamp validity, to be settled when the RC team's CA is chosen; R2-20 (Keeper `OpsReaderPath`) must be proven on Windows before copy-and-run is enabled. Open before code: round 3 (a third fresh reviewer on v3, scoped to "what is still missing", not repeating accepted findings) and Windows proofs.

| R2 id | Finding (short) | v3 location |
|---|---|---|
| R2-1 | Pillar merging lets another source shadow trust data | 9 Pillar authority |
| R2-2 | Control-file replay needs its own sequence state | 9 Sync correctness |
| R2-3 | Pillar changes do not reach minions | 9 Pillar authority (refresh, seq check, bound) |
| R2-4 | Strict higher-seq rule breaks scheduled runs; recovery | 9 Sync correctness (idempotent) |
| R2-5 | blocked_sha256 / floor missing in the signed format | 9 Signed policy format |
| R2-6 | minUpdateFrom is not an execution floor | 9 Signed policy format |
| R2-7 | B must be genuinely interim | 9 B is interim |
| R2-8 | Release history for outages and new installs | 9 Sync correctness (history store) |
| R2-9 | Signed-policy freshness | 9 Sync correctness (required policy, alert) |
| R2-10 | Deployed signatures expire with lifetime signing | 9 Signature renewal |
| R2-11 | source_hash for setup and zip roles | 9 Setup/zip hashes |
| R2-12 | Private-copy parent chain, exclusive creation | 9 Private copy |
| R2-13 | Bounded downloads, exact zip member | 9 Sync correctness |
| R2-14 | Verdict cache by hash alone | 9 Verdict cache |
| R2-15 | ACL check must test rights, not names | 9 Private copy |
| R2-16 | Future syncedAt, clock recovery | 9 Clock |
| R2-17 | GetFinalPathNameByHandle prefix, WINTRUST_FILE_INFO path | 9 Windows API contract |
| R2-18 | Mode-specific schema contradiction | 9 Pillar authority (schema) |
| R2-19 | Copy cleanup and locking | 9 Private copy |
| R2-20 | Key replenishment, Keeper path pin | 9 Key rotation, Private copy |

## Round 2 reviewer report (verbatim)

done
The design needs fixes before implementation. The most serious gap is that an attacker-controlled pillar source can replace the supposedly trusted hash list.

The code confirms that manifest parsing is strict, `Trust.Want` checks the requested channel, and `Judge` permits an equal sequence. The existing control file has its own sequence but no hash-block or floor fields. I ran a small check of the existing ACL predicate; no repository tests or Windows tests were run.

1. **Critical — Isolate the compiled pillar namespace.** §4.3, lines 43–46: Salt merges pillar sources. An attacker controlling a repository that feeds pillar can override `unravis_trust` with the hash of an unsigned executable and run it through B. [Salt documents this merging](https://docs.saltproject.io/en/latest/topics/pillar/index.html). **Fix:** make the compiled namespace exclusively authoritative from the protected master-local source and test attempted overrides.

2. **High — Track control-file replay separately.** §4.4, lines 49–51: only manifest sequence state is specified. An attacker can replay an unexpired control predating a withdrawal; a later re-publication or reconstruction can then reauthorize the blocked release. `VerifyControl` does not retain sequence state. **Fix:** persist a separate per-channel control sequence and digest, reject regressions and same-sequence changes.

3. **High — Deliver pillar updates to minions.** §4.3–4.4: writing master pillar does not refresh the in-memory `__pillar__` used by the module. New builds can be refused and blocked builds can keep running. **Fix:** refresh pillar after publication, verify each minion’s applied sequence, and alert on failures. Define a revocation-delivery bound; “immediate” is not achievable during a partition.

4. **High — Permit safe, idempotent sync.** §4.4.1: requiring a strictly higher manifest sequence rejects every scheduled run against an unchanged feed. After 14 days readers become stale, and a control-only emergency update cannot propagate. A crash between updating the sequence file and pillar can also strand a release. **Fix:** accept the same sequence only with the identical verified digest, process controls independently, and make state publication recoverable.

5. **High — Define the missing signed policy.** §4.4.3: `control.go` contains blocked **versions**, but no `blocked_sha256` or control floor; its strict parser rejects added fields. **Fix:** define a compatible, separately versioned signed policy for those fields, including explicit unblock and expiry semantics.

6. **High — Do not use `minUpdateFrom` as an execution floor.** §4.4–4.5: it means the oldest version eligible to update directly to the new release, not the oldest allowed to run. A normal update restriction can disable working readers; the field is also optional. **Fix:** use a distinct signed, monotonic execution floor with explicit bootstrap behavior.

7. **High — Make B genuinely interim.** §4.1: B remains available for every authorized unsigned historical build, even after A is deployed. An old unsigned build still in policy can therefore run without Authenticode. **Fix:** provide an explicit signed-only cutover and retire or block unsigned entries after the fleet transitions.

8. **High — Preserve verifiable release history.** §4.4.2, 4.4.5: the feed names only one release. A new sync installation, or an outage spanning releases N and N+1, cannot derive N’s hash or independently verify its retained entry. **Fix:** retain an authenticated per-release manifest, signature, and artifact history, and define bootstrap and recovery from it.

9. **High — Bound signed-policy freshness.** §4.4.4: refreshing `syncedAt` does not prove the attacker has served the newest control. An unseen withdrawal can be withheld while an older control remains valid. Controls are optional today and expire within 90 days. **Fix:** require an initial signed policy, bound its signed age, alert before expiry, and document fail-closed renewal and recovery.

10. **High — Renew deployed signatures, not just the CI leaf.** §4.2: renewing the certificate does not change signatures on installed binaries. With lifetime signing, those binaries expire; re-signing changes their hashes. **Fix:** automate re-signing, signed-feed publication, and deployment before expiry, or use ordinary timestamp validity and the signed kill switch.

11. **High — Authenticate the artifact actually installed.** §4.6: reader entries contain the inner EXE hash, not the setup EXE or app ZIP hash. Using that value as `source_hash` rejects a genuine installer. **Fix:** publish separately role-bound setup and ZIP hashes from the verified manifest; never authorize those roles as readers.

12. **High — Secure the private copy through launch.** §4.6: `_secure_dir` checks the final directory, not whether an unprivileged user can replace it through a writable parent. If placed under such a parent, the checked path can be swapped before launch. **Fix:** require a protected parent chain, exclusively create each run directory and copy, and hold the verified copy against write/delete until process creation.

13. **High — Bound downloads and select the ZIP member precisely.** §4.4.2: checking size *after* download permits an attacker to stream indefinitely and fill the master’s disk. The existing `check-assets` checks the blackbox ZIP, not the reader in the app ZIP. **Fix:** enforce streaming size and time limits, verify the signed app ZIP first, then hash exactly one canonical regular reader entry without extracting paths; cap decompressed bytes. A ZIP bomb inside the verified archive requires a bad signed release, not merely a replaced download.

14. **High — Do not cache a trust verdict by hash alone.** §4.6: identical bytes can become invalid after certificate expiry, revocation, or pin removal. **Fix:** recheck dynamic time, revocation, and pin policy on every launch; cache only immutable facts.

15. **Medium — Check dangerous ACL rights, not only trustee names.** §4.6: `_dacl_is_admin_only` rejects even a Users read/execute ACE, and `_owner_ok` rejects non-SYSTEM/non-Administrators owners. Normal protected Program Files ACLs can therefore fail. **Fix:** check effective write, delete, and ownership-changing rights, while permitting trusted OS owners and read-only access.

16. **Medium — Define clock recovery and future timestamps.** §4.7: a fresh minion with a clock behind the master can treat a future `syncedAt` as a negative age. Conversely, a clock corrected backward by more than ten minutes after recording a future time can remain locked out. **Fix:** reject excessive future skew and document an authenticated clock/state recovery procedure.

17. **Medium — Correct the Windows API contract.** §4.6: a literal comparison with `GetFinalPathNameByHandleW` fails because its DOS result uses the `\\?\` prefix. `WINTRUST_FILE_INFO.pcwszFilePath` also cannot be NULL, even when `hFile` is supplied. **Fix:** compare safely normalized paths and supply both the full path and held handle. See Microsoft’s [path](https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getfinalpathnamebyhandlew) and [trust structure](https://learn.microsoft.com/en-us/windows/win32/api/wintrust/ns-wintrust-wintrust_file_info) documentation.

18. **Medium — Resolve B’s configuration contradiction.** §4.3 says missing keys, including subject and thumbprints, refuse the list, while §7 says B works before the CA exists. **Fix:** define a typed, mode-specific schema: B needs the hash policy but no CA pins; a signed file still must fail closed if A is unconfigured.

19. **Medium — Bound copy cleanup and coordinate it.** §4.6: crashes or failed deletions leave unique copies behind; repeated failures can consume disk. The existing reader run lock does not cover `health`. **Fix:** cap retained copies, report cleanup failures, and reap only verified orphan directories without racing active checks or launches.

20. **Medium — Specify rotation and compatibility recovery.** §§4.3, 4.6, 8: two pinned feed keys cover one transition, not replenishment of the next backup. Also, a random copy path may conflict with the Keeper’s `OpsReaderPath` pin; the Keeper implementation is absent here, so that remains unverified. **Fix:** document key replenishment, and prove the real reader and Keeper contract on Windows before enabling copy-and-run.

**Verdict: implement after fixes.**


## Round 1 reviewer report (verbatim)

# Adversarial review: `docs/ops/SALT-TRUST-MODEL.md`

I read the design, `unravis.py` (`_binary`, `_verify_signature`, `_execute`, `_config`), `manifest.go`, `keys.go`, `KEYS.md`, `SALT-AGENT-REQUIREMENT.md` and `sigtool/main.go`. I edited no files.

**Verdict: implement after these fixes.** The overall shape can stay: a signed feed, a sync on the master, pillar, and the minion only comparing hashes. The decision tree for signed-but-invalid files is correct. But findings 1–6 block implementation: two of them mean neither method protects what it claims to, as written.

---

## Critical

**1. Method B has no hash to pin: the signed manifest never hashes `unravis.exe`.** (§4.3; `sigtool/main.go:552-568`)
- The manifest hashes `unravis-setup-*.exe`, the app **zip**, the blackbox zip and the lite zip. The only inner-exe hash is `blackboxExeSha256`. There is no "reader asset", so the sync tool has nothing correct to write.
- The obvious shortcuts are both dangerous:
  - **Copy any asset hash into pillar.** The attacker puts the genuine, manifest-listed `unravis-setup-vX.exe` or `unravis-blackbox.exe` at `bin\unravis.exe`. Its hash is authorized, so a different program runs as SYSTEM with `ops …` arguments and the attacker's choice of files in the folder.
  - **Add a `readerExeSha256` field.** That breaks every installed updater, because `ParseManifest` uses `DisallowUnknownFields`, re-encodes and compares with `DeepEqual`, and `Validate` requires `Schema == 1` (`manifest.go:83, 345, 365`).
- **Smallest fix:** `trustsync` downloads the app zip, checks its hash against the verified manifest, then hashes the `unravis.exe` inside it. `checkAssets` already does this for blackbox (`sigtool/main.go:590-619`). Write only `{role: "reader", version, channel, seq, sha256}` to pillar, and have the module compare only `role == reader` entries.

**2. The sync tool may run on the attacker's host.** (§4.3: "run on the Salt master **or the Unravis release host**")
- The release host is the download location, which attacker A controls. Whatever runs there, and whatever carries its output into pillar (a git_pillar repo, a file share, an HTTP ext_pillar), is attacker-writable. The attacker writes their own hash into pillar and needs no ed25519 key.
- **Fix:**
  - Run the sync on the master only, and write a master-local pillar file that only admins can write.
  - Keep the pinned ed25519 public keys in a master-local file. Never read them at run time from the repo or the feed.

**3. Trust config doesn't come from pillar: the design and the code disagree.** (§3, §4.3 vs `unravis.py:167-169`, `SALT-AGENT-REQUIREMENT.md:91`)
- `_config()` reads `__opts__["unravis"]`, which is the minion's local `minion.d\unravis.conf`. The requirement doc says outright "not from pillar". The design's statement that pillar is master-side and Attacker B can't reach it doesn't hold for the code as it stands.
- Nothing checks the ACL on that conf directory. Salt-on-Windows conf directories have a history of loose ACLs.
- If the fix is a careless `config.get`, minion opts and grains (both local) take precedence over pillar.
- **Fix:** read trust data only from `__pillar__["unravis_trust"]`. Refuse if an `unravis_trust` key also appears in opts or grains. Update the requirement doc to match.

**4. Method A accepts Unravis's own wrong-product binaries, and every release ever signed, forever.** (§4.1, §4.4, §7)
- **Wrong product:** the pipeline signs `unravis-setup.exe`, `unravis-blackbox.exe` and other files with the same leaf and subject. The attacker copies a genuine signed `unravis-setup.exe` to `bin\unravis.exe`. CA, EKU, subject and timestamp all pass, so an installer runs as SYSTEM, and it loads DLLs from the folder (see finding 5). The same applies to any other tool the RC team signs under that subject.
- **Rollback:** a timestamped signature never expires. The version floor only exists after a newer version has run on that minion, and it resets on reinstall or state loss. On a fresh minion, every signed release since day one is accepted, including any with a known flaw.
- **Weaker key custody:** the "permanent" method trusts a leaf key that sits **online in CI** ("leaf renewal automatic in the pipeline"). The "interim" method trusts offline ed25519 keys (`KEYS.md`). Compromising CI, or getting a PR-triggered job to sign, defeats Method A with no admin noticing. §9 lists only theft of the CA key.
- **Smallest fix:** make Method A require the Authenticode checks **and** a match against the same synced reader-hash entries. The pins stay zero-admin. This gives product binding, a rollback window, a kill switch, and makes the offline key necessary. If that's rejected, at minimum require VERSIONINFO `OriginalFilename == unravis.exe` (it is covered by the signature) and a `min_version` floor from pillar.

**5. The install path and the program folder are unprotected (DLL side-loading, cwd).** (§5, §7 "replaced by the installer or Salt state"; `unravis.py:821`)
- The child runs with `cwd = bin\`. Windows searches the application folder first for any DLL that is not a KnownDLL, and the current folder for relative `LoadLibrary` calls. Neither method checks anything in the folder except the exe.
- Attack: the setup or Salt state pulls files from the download location. An extra DLL lands beside a perfectly valid exe and loads as SYSTEM.
- Worse: if the Salt state runs the downloaded setup as SYSTEM before checking it, the attacker wins at install time, before the module is involved at all. The design leaves install out of scope, but it is exactly attacker A's path.
- **Fix:**
  - The Salt state takes `source_hash` from pillar (the synced entries), never from the download location, and checks before it runs anything.
  - The module checks the owner and DACL of `bin\` and every parent up to `Program Files`, reusing `_dacl_is_admin_only`.
  - Launch with `cwd` set to System32 or an empty folder only admins can write.
  - Launch with the `PREFER_SYSTEM32_IMAGES` process mitigation.
  - Better still, see finding 8: copy the verified exe into a private folder and run the copy.

**6. Subject pinning is not identity on an enterprise CA.** (§4.1)
- **Who can get a matching cert:** AD CS code-signing templates are often enrollable by broad groups, and some let the requester supply the subject (ESC1-style). Even without that, any RC CA operator or other team can be issued a certificate with the same subject string.
- **What the pin actually checks:**
  - "Chain *contains* a pinned CA": if the pinned CA is the root, every sub-CA under it counts.
  - An absent EKU extension means "all purposes" in CryptoAPI, and `anyExtendedKeyUsage` also satisfies a loose check.
  - `signer_subject: ""` would match a certificate with an empty subject.
- **Fix:**
  - Pin the **issuing** CA, and require it to be dedicated to Unravis, or require a private policy/EKU OID in the leaf.
  - Require the EKU extension to be present, contain 1.3.6.1.5.5.7.3.3, and not contain anyEKU.
  - Reject an empty or missing `signer_subject`.
  - Finding 4's AND-with-hash makes this a second layer rather than the only control.

## High

**7. The lifetime-signing claim is backwards.** (§4.1, bullet 3)
- With `WTD_LIFETIME_SIGNING_FLAG` or the Lifetime Signing EKU, a signature becomes **invalid** when the leaf expires, **even if it is timestamped**. What the design describes is plain timestamping *without* lifetime signing.
- **Fix:** pick one deliberately. My recommendation: short-lived leaves plus lifetime signing gives automatic expiry of old releases (a built-in rollback window), at the cost of re-signing or renewal. Then correct the text and the tests in §8.

**8. The race fallback runs attacker code before it checks.** (§5, last bullet)
- "Re-verify after start and kill on mismatch": by the time you check, TLS callbacks and the loader have already run as SYSTEM.
- Other gaps in §5:
  - `Popen` can't launch from a handle.
  - `_verify_signature` passes a path, not `hFile` (`unravis.py:405`), so WinVerifyTrust re-opens the file by name.
  - "Stays open until `Popen` returns" is untested (the doc admits it).
- **Fix:**
  - Pass `hFile` in `WINTRUST_FILE_INFO`.
  - Preferred: copy the file from the held handle into a SYSTEM-only private folder, verify the copy, run the copy. This also fixes the folder problem in finding 5.
  - Alternative: `CREATE_SUSPENDED`, verify the mapped image, then resume. Never kill-after-start.
  - Pass `executable=` so `lpApplicationName` is set.

**9. Revocation fails open, and no kill switch exists.** (§4.1, §9)
- The current code uses `WTD_REVOKE_NONE` with cache-only retrieval (`unravis.py:406`: revocation=0, flags=0x1000).
- `best_effort` is the default. If the CRL/OCSP endpoint is unreachable, or is hosted somewhere the attacker can block or replay a stale CRL, the status is "unknown" and the file is accepted.
- So a leaked leaf can't be stopped, and nothing de-authorizes one bad release.
- `sigtool` already has a signed **control file** (`control -block V,…`, `sigtool/main.go:10, 119-139`) that the design ignores. Note: `sigtool` references `update.Control`, but that type isn't in this snapshot's `internal/update`, so I couldn't check its code.
- **Fix:** the sync verifies the control file and writes `blocked_versions` and `blocked_sha256` to pillar. The module applies them in **both** methods, before the signature checks.

**10. The rollback floor depends on local state, and §4.4's audit claim can't be implemented.**
- A deleted state file looks exactly like a first run, so "delete writes an audit line" can't be detected.
- The version source for Method A is never specified.
- Any signed build with an inflated version (a test or dev build signed by the pipeline) raises the floor permanently and locks out real releases (denial of service).
- **Fix:** take the floor from signed data via pillar (`max(manifest.minUpdateFrom, control floor)`). Keep the local state only as an extra floor. Version for A = signed VERSIONINFO, which must equal the pillar entry's version.

## Medium

**11. Channel binding is unspecified.**
- `Trust{Channel: rc}` accepts stable manifests too (`manifest.go:190`).
- The rc keys sign frequently, so they are more exposed. The design doesn't say which channel the sync wants per environment.
- **Fix:** set `Want` per minion group, store `channel` in each entry, and have the module refuse a mismatch.

**12. Anti-replay state on the sync host.**
- If the last-accepted `seq` is lost, an older manifest that hasn't expired (lifetimes can be up to 400 days, `maxLifetime`) is accepted again.
- **Fix:** keep the last seq in an admin-only file, cross-check it against the highest seq already in pillar, and alert on any regression.

**13. The 14-day expiry conflicts with a feed that names only one release.**
- The feed names only the latest release, so entries for older versions are never refreshed. Every server not upgraded within 14 days of the *next* release gets `hash_not_authorized` or `trust_stale`.
- This is either hidden admin work or pressure to raise `max_age`.
- **Fix:** keep entries for every verified release while the latest manifest is unexpired, and use the block list (finding 9) as the kill mechanism rather than expiry.

**14. Rotating the ed25519 keys.**
- `KEYS.md` rotates keys by shipping a new `trusted_keys.txt` in a release. The sync's one-time pins don't follow that.
- Result: after a rotation the sync breaks, and a leaked key stays trusted until an admin acts.
- **Fix:** pre-pin both the `-1` and `-2` keys (as the design's test list already assumes). Add a documented admin step to remove a leaked key, and an alert when a manifest is signed by the backup key.

**15. "No signature block" edge cases and catalog signing.**
- **Catalog-signed files are safe today:** WinVerifyTrust with `WTD_CHOICE_FILE` doesn't consult catalogs. A catalog-signed Microsoft binary therefore looks unsigned, goes to Method B and fails on the hash. This should be documented and tested, not left implicit.
- **Rule:** Method B only when security directory == 0 **and** the return code == `TRUST_E_NOSIGNATURE`. Every other combination refuses: `TRUST_E_SUBJECT_FORM_UNKNOWN`, `TRUST_E_BAD_DIGEST`, an exception, a malformed PE or an out-of-range `e_lfanew`.
- **PE parsing:** parse from the held handle.
- **Low:** set `EnableCertPaddingCheck`, or refuse trailing data after the certificate table.

**16. Pillar validation rules are missing.**
- **Fix:**
  - Validate the whole structure. Any malformed entry refuses the whole list: no skipping, no "allow all".
  - Each method's prerequisites are independent: hash list without CA pins → B only; CA pins without a hash list → A refuses under finding 4's fix.
  - Never treat an empty string as a match.

## Low

**17. Environment and clock handling.**
- **Environment:** the child keeps `TEMP`/`TMP`, which point to `C:\Windows\Temp`, where users can create files. Set them to a private admin-only folder and drop `COMSPEC`/`PATHEXT`. The design says nothing about the child environment.
- **Clock order:** run the `trust_clock` check *before* WinVerifyTrust, which uses system time for leaf validity.
- **Clock skew:** allow a small skew so normal NTP corrections don't trip `trust_clock`.

**18. Monitoring, audit and verification are missing.**
- **Monitoring:**
  - Alert when the sync fails, well before entries expire.
  - Alert on any `trust_failed`, `rollback` or `blocked` reason.
  - Alert when the backup key signs.
- **Audit evidence:**
  - Each pillar entry records the manifest seq and key ID.
  - The audit line records the full hash (it isn't secret, so the 12-hex prefix only makes forensics harder).
- **Health and RC-team verification:** `health` reports the method, the matching seq and the pinned CA. Give the RC team a `trustsync verify` command that recomputes pillar entries from the feed independently.

## Checked and OK
- **Caller input:** no new caller-reachable input is introduced (§10 Q6).
- **Signed-but-invalid files:** the decision tree correctly never falls back to the hash path.
- **Paths:** the existing ADS and colon checks (`_path_is_machine_wide`), together with the planned final-path, link-count and reparse checks, cover the ADS, 8.3, hard-link and junction cases.
- **Microsoft-signed exe swapped in:** wrong CA, so it's refused.
- **Replayed manifests:** refused by the seq check, provided the stored seq survives (finding 12).

---

## Ordered by severity
1. The manifest has no `unravis.exe` hash; derive it from the verified app zip and pin only the reader role (Critical).
2. The sync may run on the download host; master only (Critical).
3. The code reads the minion's local opts, not pillar (Critical).
4. Method A accepts Unravis's own wrong-product binaries and every old release, using an online CI key; require signature AND synced hash (Critical).
5. Install path and program folder unprotected (setup run before checking, DLL side-loading via cwd and app folder) (Critical).
6. Subject or root pin isn't identity on an enterprise CA (Critical).
7. Lifetime-signing claim is backwards (High).
8. "Kill after start" runs attacker code first; copy-and-run or suspended start (High).
9. Revocation fails open, and the existing control file isn't used as a kill switch (High).
10. Rollback floor depends on local state; the deletion-audit claim can't be implemented; floor can be inflated (High).
11. Channel binding unspecified (Medium).
12. Sync's anti-replay state (Medium).
13. 14-day expiry vs a single-release feed (Medium).
14. ed25519 key rotation and leaked-key path (Medium).
15. Rules for detecting "no signature" and catalog-signed files (Medium).
16. Pillar validation rules (Medium).
17. Child environment and clock ordering (Low).
18. Monitoring, audit evidence, RC-team verification (Low).

**Verdict: implement after these fixes.** Items 1–6 change what the design document says and must go into `SALT-TRUST-SECURITY-RECORD.md` before any code is written. Items 7–10 must be fixed in the design before implementation starts. The rest can be tracked as implementation requirements.
