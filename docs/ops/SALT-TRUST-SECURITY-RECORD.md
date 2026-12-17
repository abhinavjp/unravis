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

## Round 3 (hub job 108079, independent reviewer on a different model family, against v3)

Verdict of the reviewer: v3 is not safe to implement as written (2 blockers, 13 major, 3 minor). All 18 findings accepted; the answers are in `SALT-TRUST-MODEL.md` section 10 (`R3-n` = finding n below). A previous attempt of this round (job 108077) could not see the documents (they were untracked and missing from the upload); its nine findings on the current module code (signature cache, launch race, DLL side-loading, timestamp, revocation, downgrade, audit-path ancestors) were all already in v3 and are judged again in this round.

Disposition: R3-1 to R3-18 all accepted into section 10 (R3-1 and R3-2 blockers: 10.1 and 10.3). Not countered: `revocation: best_effort` stays the documented residual risk.

### Reviewer report (verbatim)

**v3 is not safe to implement as written.** I found **18 remaining findings: 2 blockers, 13 major, 3 minor**. The most serious are that the trusted Salt code itself can still arrive over the attacker-controlled share, and the per-minion checks do not prove which trust policy was applied.

References below use **M** for `docs/ops/SALT-TRUST-MODEL.md` and **U** for `tools/salt/_modules/unravis.py`.

1. **Blocker: The trusted module and sync executable have no protected delivery path.**  
   **References:** M:22, M:44-48, M:93-104.  
   **Attack:** If `_modules/unravis.py` is synchronized from the attacker-controlled Salt file share, the attacker replaces it with Python that directly executes their payload. Every subsequent hash, signature, pillar, and private-copy check is irrelevant because the minion loads the attacker's module as SYSTEM. Similarly, “built from a reviewed commit” does not authenticate the installed `trustsync` binary. Replacing that binary gives execution on the Salt master and control of the supposedly protected pillar file. V3 never explicitly prohibits either delivery path.  
   **Suggested change:** Require the execution module to come from a master-local, administrator-only module root that cannot be populated from the untrusted share. Install `trustsync` and its runtime dependencies from a pinned, reviewed package into another administrator-only master-local location. Add deployment tests that attempt replacement through every ordinary Salt file/pillar source.

2. **Blocker: `entrySeq` does not authenticate each minion’s trust list or prove policy delivery.**  
   **References:** M:49-53, M:69, M:94-97.  
   **Attack/failure:** V3 verifies rendered pillar for one test minion, then checks only `entrySeq` on the others. A targeted pillar override or another compiled pillar source can supply the same manifest sequence with an attacker-selected hash. The health check passes, and method B runs the attacker's unsigned executable as SYSTEM. Independently, a control-only or trust-policy-only update leaves `entrySeq` unchanged. A minion that still has the pre-withdrawal policy therefore reports the expected sequence while continuing to run a blocked build.  
   **Suggested change:** Have health report a canonical digest of the complete applied `unravis_trust` object, plus separate manifest, control, and trust-policy sequences. Compare those values on every minion after refresh. Define revocation delivery by successful verification of the applicable policy digest/sequence, not merely a Salt refresh or manifest sequence. Enforce the isolated pillar namespace for every minion and every pillar source, including `ext_pillar`.

3. **Major: The new trust policy lacks explicit anti-replay state.**  
   **References:** M:49-51, M:95-97.  
   **Attack:** V3 assigns separate sequence/digest state to the manifest and control file, but not to the newly introduced trust policy containing `blocked_sha256`, `exec_floor`, and `allow_unsigned_until`. After policy P2 blocks a hash, raises the floor, or ends unsigned execution, the compromised sync source replays still-unexpired P1. The old build can be reauthorized or method B extended.  
   **Suggested change:** Persist per-channel `policy_seq` and verified policy digest. Reject regressions and same-sequence changes, accept identical retries, and enforce a monotonic execution floor. Include the policy sequence in pillar, health, recovery checks, and replay tests. Consider binding manifest, control, and policy into one signed generation to prevent mix-and-match states.

4. **Major: A new or reset sync installation can be bootstrapped onto an old signed release.**  
   **References:** M:49-50, M:55-56, M:95.  
   **Attack:** After master/state loss, a new sync installation has neither last-accepted sequence state nor an existing pillar sequence to cross-check. The attacker serves an old but unexpired signed manifest, policy, control file, and app ZIP. Sync accepts them, derives the genuine old reader hash and old floor, and the downgraded reader runs. Re-deriving from signed inputs proves authenticity, not recency.  
   **Suggested change:** Define fail-closed bootstrap and disaster recovery. A sync instance without trustworthy sequence history must require an administrator-authenticated current sequence/policy anchor or restore an authenticated backup. Never initialize recency solely from network-supplied signed files. Test new-master, restored-backup, deleted-state, and empty-pillar cases.

5. **Major: The normative sync algorithm still contradicts the v3 fixes.**  
   **References:** M:46, M:49-52, M:66, M:95-96.  
   **Failure:** M:49 still requires a strictly increasing manifest sequence, while M:95 permits identical same-sequence retries. M:51 still derives the execution floor using `minUpdateFrom` and takes `blocked_sha256`/floor from the control file, while M:96 expressly forbids those semantics. Following the base section therefore reproduces R2-4/R2-6: unchanged scheduled feeds fail until readers become stale, and an ordinary update restriction can disable working readers. Additionally, M:46/M:66 consume `notAfter`, but M:50 does not define what populates it.  
   **Suggested change:** Rewrite §§4.3-4.5 to contain the final algorithm rather than relying on §9 to override it. Specify one source for each policy field, idempotent sequence handling, and exact list/entry freshness derivation. Remove the obsolete `minUpdateFrom` execution-floor rule everywhere.

6. **Major: Security-critical version ordering is undefined.**  
   **References:** M:46, M:51, M:55-56, M:96.  
   **Attack/failure:** The design validates the presence of `version` but gives no grammar or comparison algorithm for `max(...)`, “below the floor,” and “highest version that ran.” Lexical comparison can order `10.0` below `9.0`; prerelease and channel suffixes create further ambiguities. An old authorized build can consequently satisfy the floor, or a normal release can raise it incorrectly and lock out the fleet. Windows VERSIONINFO equality with feed versions is also undefined for non-four-part versions.  
   **Suggested change:** Prefer a signed monotonic execution-floor sequence tied to `(channel, manifest seq)` rather than comparing display versions. If versions remain, define one strict canonical parser, ordering, normalization, and VERSIONINFO mapping, with boundary and prerelease tests.

7. **Major: `WinVerifyTrust` success does not enforce the required RFC 3161 timestamp.**  
   **References:** M:33, M:40, M:69, M:78; U:362-422.  
   **Failure:** A correctly signed file without a timestamp can pass `WinVerifyTrust`, including while a lifetime-signing leaf is valid. Neither the design nor the current ctypes verification specifies enumerating the selected signer’s PKCS#7 countersignatures and requiring RFC 3161. The `no_timestamp` test cannot be implemented correctly by interpreting `WinVerifyTrust` success alone.  
   **Suggested change:** Explicitly require and validate an RFC 3161 timestamp countersignature for the selected signer, including its chain and applicable revocation policy. Specify behavior for legacy countersignatures and multiple/nested signatures. Test a valid, currently unexpired signature with no timestamp and require `no_timestamp`.

8. **Major: CA rotation, compromise recovery, and minion chain trust are not an operational procedure.**  
   **References:** M:39-40, M:75, M:78, M:83, M:99.  
   **Failure:** Tests cover old/new/both pins, but deployment does not. Removing the old CA pin immediately invalidates every retained release signed by that CA, with no signed-to-unsigned fallback. Re-signing changes hashes, but there is no required republishing and fleet-migration sequence. V3 also omits distribution of the internal root/intermediate chain to minions, so pinning a CA does not itself make `WinVerifyTrust` succeed. CA loss or leakage is merely declared out of scope.  
   **Suggested change:** Add a runbook covering root deployment, overlapping pins, re-signing and feed republication, per-minion migration verification, old-pin removal, CA loss, and CA compromise. Contrary to M:83, CA-key theft alone should not defeat the design because the offline-signed hash is still required; the recovery procedure should preserve that property.

9. **Major: Deployed-signature renewal and the lifetime-signing fallback remain contradictory.**  
   **References:** M:40, M:96, M:99.  
   **Failure:** M:40 says every release in use must be re-signed or re-issued before leaf expiry, while M:99 says re-signing happens only on release. If no new release occurs within the one-year leaf lifetime, valid deployed readers expire. Re-signing old binaries changes their hashes and requires feed and deployment updates, not merely renewed CI certificates. The documented fallback of switching `lifetime_signing` off is absent from the signed policy schema in M:96.  
   **Suggested change:** Either automate re-signing, hash republication, and deployment for every retained build before expiry, or use ordinary timestamp validity with the signed kill switch. If the fallback remains, make signature mode an explicit signed, versioned policy field and test changing it during an expiry incident.

10. **Major: Persisted “monotonic check time” does not provide safe clock recovery.**  
    **References:** M:65-66, M:102.  
    **Failure:** Monotonic timestamps are process/boot-relative and cannot be compared across reboots. Persisting one can produce permanent `trust_clock` after reboot when the monotonic epoch resets. Separately, a fast clock followed by a legitimate backward correction can lock out the module until real time catches the erroneous stored value; M:102 names recovery but does not provide a procedure.  
    **Suggested change:** Persist an authenticated wall-clock last-seen value for rollback detection and use monotonic time only for in-process durations. Define reboot semantics and an authenticated administrative clock-state reset that does not lower the signed floor, clear blocks, or refresh stale trust.

11. **Major: The source-path ACL rule can reject the default genuine installation.**  
    **References:** M:61, M:100; U:523-531, U:593-615.  
    **Failure:** M:61 still reuses `_dacl_is_admin_only` and `_owner_ok` for `bin\` and its parents. Those helpers accept only SYSTEM/Administrators ACEs and owners. Normal Program Files directories can have TrustedInstaller ownership and non-admin read/execute ACEs. The effective-rights relaxation in M:100 applies only to the private-copy chain, so the default reader can fail `path_unsafe` before either trust method runs.  
    **Suggested change:** Apply effective-rights checks to the source chain too. Permit read/execute and trusted OS owners while denying non-admin write, delete-child, rename, DACL-change, and ownership-changing rights. Test the actual default Program Files ACLs.

12. **Major: Audit-path ancestor protection is still absent.**  
    **References:** M:100; U:489-503, U:593-664, U:1075-1080.  
    **Attack:** `_secure_dir` validates the final audit directory and reparse chain, but not dangerous rights on its ancestors. The lock, HMAC key, and log are subsequently reopened by pathname. If an ancestor grants a local user delete-child/rename rights, that user can replace the checked directory after validation and redirect `run.lock`, `audit.lock`, `hmac.key`, or the log. This can defeat mutual exclusion and divert or destroy the audit trail while the genuine reader still runs as SYSTEM.  
    **Suggested change:** Require protected effective rights on every audit-root ancestor, especially delete-child/rename. Prefer holding a verified directory handle and using handle-relative, no-reparse opens for all audit, key, and lock files. Rechecking the same pathname is not sufficient.

13. **Major: The promised native launch controls are not expressible through ordinary `subprocess.Popen`.**  
    **References:** M:60, M:91, M:100; U:817-836.  
    **Failure/attack:** `PREFER_SYSTEM32_IMAGES` is a process mitigation policy configured through `STARTUPINFOEX` and `PROC_THREAD_ATTRIBUTE_MITIGATION_POLICY`, not a normal `creationflags` bit. Python’s standard Popen interface does not expose that attribute list. An implementation can therefore claim the control while never enabling it. Also, setting `executable=copy_path` without replacing `args[0]` can leave the original path in `argv[0]`, causing a reader that derives resources from `argv[0]` to reopen the attacker-influenced original directory.  
    **Suggested change:** Specify a native `CreateProcessW` launcher using the attribute list, explicit `lpApplicationName`, and controlled handle inheritance. Pass both the private image path and `[copy_path] + args`, with the private directory as cwd. Test actual loaded modules and resource paths. This is an implementation-path requirement, not just a compatibility proof.

14. **Major: Revocation and trust verification are outside the execution deadline.**  
    **References:** M:41, M:101; U:817-823, U:1075-1080.  
    **Failure:** Dynamic verification occurs on every launch and may perform CRL/OCSP retrieval. The current global run lock surrounds `_checked_binary`, but the wall-clock deadline starts only inside `_execute`. A slow or unreachable revocation endpoint can therefore stall verification while excluding all other reader calls. A Salt-side timeout does not necessarily stop the in-process ctypes call.  
    **Suggested change:** Define one deadline covering verification, copying, and process creation, with an auditable timeout outcome. Configure and prove bounded chain retrieval, or isolate blocking verification in a safely terminable helper. Do not abandon an in-process verification thread and release the lock while it continues.

15. **Major: Attacker-controlled metadata downloads are not bounded.**  
    **References:** M:49-50, M:95.  
    **Attack/failure:** V3’s streaming size and time limits are taken from the signed manifest, so they can protect the app ZIP only after a valid manifest exists. They cannot bound the initial manifest, signature, control, or trust-policy responses. The download attacker can stream or stall those documents indefinitely, preventing sync and revocation delivery and eventually causing fleet-wide `trust_stale`.  
    **Suggested change:** Apply fixed conservative byte, decompression, connection, and total-deadline limits to every metadata object before parsing. Bound signature/policy counts and JSON nesting as well. Test endless responses, oversized metadata, slow drips, and decompression expansion.

16. **Minor: `trustsync verify` is not actually independent for retained releases.**  
    **References:** M:50, M:53, M:95.  
    **Failure:** The current feed names only one release, but pillar retains historical entries. After N advances to N+1, “recompute from the feed” cannot reconstruct N. Verification must either falsely reject the valid retained entry or trust the history store’s previously derived hash, which is not independent verification.  
    **Suggested change:** Require verification of every retained entry against its signed historical manifest and a fresh hash of the corresponding archived app ZIP. Define what happens when an artifact is unavailable, and never treat the stored derived hash as independent evidence.

17. **Minor: Unsigned-entry pruning at cutover lacks authenticated signature metadata.**  
    **References:** M:50, M:97.  
    **Failure:** Reader entries contain no signed/unsigned property, while sync must remove unsigned historical entries at `allow_unsigned_until`. Hashing the ZIP member alone does not supply that information. Implementations may retain everything, prune incorrectly, or inspect an unauthenticated installed file. The module-side cutoff still fails closed, so this is primarily a correctness and operational gap.  
    **Suggested change:** While reading the verified ZIP member, parse its PE security directory and record an authenticated `signature_status`. Prune exactly unsigned entries at cutover, while independently retaining the module rule that refuses every unsigned file after the cutoff.

18. **Minor: Release history and pillar size are unbounded unless administrators keep advancing the floor.**  
    **References:** M:50, M:73-75, M:95.  
    **Failure:** Sync retains every verified release until blocked or below the floor, and authenticated history is retained until below the floor. With frequent releases and a static floor, the history store and rendered pillar grow indefinitely. This can exhaust master storage, slow pillar rendering and refresh, and create exactly the recurring administrative cleanup the design seeks to avoid.  
    **Suggested change:** Define signed retention/floor advancement, maximum pillar entries/bytes, and bounded artifact-history quotas with alerts. Retention must preserve every deployment still supported by policy and must fail closed rather than silently dropping an in-use entry.

### Assessment of the previously accepted controls

- **Sufficient on paper:** the held-handle plus exact-private-copy answer to the signature/launch race; caching only immutable hash/PE facts; refusal of signed-to-unsigned fallback; and role separation for reader/installer/ZIP hashes.
- **Conditionally sufficient:** DLL side-loading is addressed only after the native launch contract is implemented correctly and the reader is proven to need no unverified siblings. §8.1 must be resolved before enablement, not treated as an unrelated detail.
- **Not yet sufficient:** timestamping (#7), revocation delivery (#2, #3, #5), downgrade resistance (#3, #4, #6), audit-path ancestors (#12), and module delivery over the share (#1).
- `revocation: best_effort` remains the explicitly accepted fail-open residual risk; I have not counted it again.

**Total: 18 findings. Verdict: do not implement v3 as written.** Resolve the two blockers and make the sync/policy, certificate-lifecycle, and Windows-launch requirements internally consistent first. This was a static design/code review; the required Windows runtime proofs remain outstanding.

## Round 4 (2026-12-16): fresh no-context review of v4

Static review of `SALT-TRUST-MODEL.md` v4 (section 10 normative) against `SALT-TRUST-RUNTIME-PROOFS.md`, `SALT-AGENT-REQUIREMENT.md`, the module and the Keeper pin code. **Verdict: not ready.** Three blockers and eleven major findings; the Salt trust code PR stays unstarted until a v5 of the model answers them. Findings F1 to F19 (ids as in the review):

**Blockers (need owner decisions on the threat boundary, then enforceable Salt-side preconditions)**
- **F1** A writer of the minion's own config does not need an `unravis_trust` key: `master:`, `file_client: local`, `module_dirs`/`extension_modules`, `pillarenv` and the `binary`/`log_path`/`require_signature` keys still come from `__opts__`. Either state that writing minion config is SYSTEM-equivalent (out of scope), or the module refuses (`path_unsafe`/`config_in_wrong_place`) unless the conf dir and extmods cache pass the effective-rights rule, `file_client == remote` and no `module_dirs` are set.
- **F2** Pillar isolation (10.3) has no mechanism: Salt has no per-key ownership, merge strategies let another pillar source add to `unravis_trust`, and minions refresh on their own, so the digest compare is detection after the fact. Needs: trustsync verifies the master's pillar sources against an allowlist before it publishes; the module schema rejects unknown keys and extra entries.
- **F3** Module delivery (10.1) protects `unravis.py` but not `sync_modules`/`sync_all`, which pull every extension directory from every `fileserver_backend`; a hostile root can shadow the module or run any synced extension as SYSTEM. Precondition: no attacker-writable fileserver root serves extension directories to these minions; deployment test; requirement document updated.

**Major**
- **F4** The one `generation` (10.2.1) cannot live in the manifest (the manifest format is frozen); the signed trust policy must carry the generation and the SHA-256 of the exact manifest and control files it binds.
- **F5** `execSeq` (10.2.3) vs re-signing (10.4): re-signing must not raise a build's `execSeq`; delivery of re-signed builds is unspecified (fleet-wide fail-closed at leaf expiry); otherwise drop lifetime signing for method A and rely on the kill switch.
- **F6** A frozen feed withholds the kill switch (idempotent retries refresh `syncedAt`, so `trust_stale` never fires): the signed policy needs a short mandatory expiry and freshness must be the signed issue time.
- **F7** Two fail-closed rules (retention cap, missing archive) stop publication of a block list: the block list and floor must always be published; only the affected entries are dropped or flagged.
- **F8** The Keeper pin (`OpsReaderPath`, file hash, signer thumbprints; no record for an unsigned build) already conflicts with copy-and-run from a private path and with method B; the Keeper contract needs its own decision and PR before proof 4.
- **F9** The ancestor-rights rule in 10.5 refuses every real path on default Windows ACLs (`C:\`, `C:\ProgramData`); refuse FILE_DELETE_CHILD and DELETE/WRITE_DAC/WRITE_OWNER/write-data on chain elements, allow create rights; a squatted root is a fail-closed DoS with a documented repair.
- **F10** Pinned identity (CA, EKU, subject, TSA) must come from the verified primary signer chain of the same `WinVerifyTrust` state, never from the signature's certificate bag, nested signatures or a reopened path.
- **F11** Security parameters (CA pins, subject, TSA, `allow_root_pin`, revocation mode, `max_age`, private-copy and audit roots, `binary`) have no assigned source; each must come from the signed policy or a master-local admin file, and the module refuses them in opts.
- **F12** The reason list in 4.8 is not closed (`trust_stale`, `trust_revocation_unknown`, timeout, TSA, nested signature, channel mismatch, unsigned-after-cutoff, policy expired, sharing violation); one enumerated list plus a generic `trust_failed:internal`; the requirement document's alerts (`binary_untrusted`) must follow.
- **F13** "4.3 to 4.5 are superseded by 10.2" removes controls 10.2 does not restate; list exactly what is replaced or write section 4 as the single normative text.
- **F14** The revocation helper process (10.5) is unspecified: which binary, how it gets the held handle, how its verdict returns; pass the duplicated handle, run the pinned interpreter in isolated mode from the module root, return the verdict on an inherited pipe.

**Minor** F15 the pillar backup is not an authenticated recency anchor; F16 the administrative clock reset has no channel; F17 the installer setup hardening and the byte identity of the installed reader and the hashed ZIP member; F18 stale text (8.3 `subprocess`, 10.8 proof numbering, section 5 immediacy, `SALT-AGENT-REQUIREMENT.md` still describes the old model); F19 snapshot the pillar once per call, and define cross-channel `execSeq`.

**Runtime proofs against the 10.8 claims.** Supported: a lone unsigned copy ran `capabilities` loading only Windows-directory modules (as an ordinary user); a native `CreateProcessW` with `STARTUPINFOEX`, `lpApplicationName`, handle list and private cwd works; `WinVerifyTrust` with `hFile` judges the handle, not the path; a share-read-only handle makes user-owned writers fail. Not supported or not tested: sibling-free `blackbox`/`coverage`/`case`/`live` commands, a planted DLL, a file-open trace, copy-from-handle and re-hash and deny-write hold, SYSTEM and the Salt Python, job object and kill-on-timeout, revocation, lifetime signing, the CA pin with an internal CA, timestamp and nested signatures, and the Keeper pin. The proof result records no build hash.

**Before enabling:** F1 to F3 preconditions enforced; the Keeper contract decided (F8) and proof 4 on a real install; copy-and-run re-proven as SYSTEM under the Salt Python; a method-A proof with a test CA; F4 to F7 fixed in the text; the requirement document rewritten and the reason list closed.

Next step (owner-visible decisions): F1 threat boundary (is minion-config write SYSTEM-equivalent?) and F8 Keeper contract. v5 of the model follows those two answers.

## Round 5 (2026-12-16): fresh no-context review of v5

Verdict on v5: **not ready**. Findings N1 to N12 and their answers in v6 (`SALT-TRUST-MODEL.md` section 11):
- **N1 blocker** section 3 counted "a repo that feeds pillar" as attacker A while 11.2 claimed no pillar isolation. Answered: attacker A narrowed to download locations; pillar sources and file roots the master merges or serves are the master administrator boundary, stated as a precondition (section 3, 11.2).
- **N2 blocker** the "one data set, one conformance suite" claim for the Module and the Keeper was false (the Keeper pin is an install-time self-pin of the file's own hash and leaf thumbprint; it has no block list, floor or expiry). Answered: the claim is deleted; the two are stated as independent and the residual risk recorded (11.3.6, 11.12).
- **N3** kept text contradicting section 11. Answered: 11.11 lists every removed sentence.
- **N4** the share-mode text overclaimed and the launch was not bound to the held file. Answered: precise text and a suspended start with a file-ID compare (11.3.1).
- **N5** upgrades fail under the held handle. Answered: setup and the install state take the same run lock (11.3.1).
- **N6** the 30-day expiry is an availability risk. Answered: 60-day expiry, 30-day re-issue cadence, alert at 14 days, accepted risk (11.4.2, 11.12).
- **N7** the path rule cannot be computed as effective rights. Answered: per-ACE rule, inherit-only ignored, owner rule, 8.3 aliases defined (11.3.2).
- **N8** local denial of service. Answered: listed in residual risk (11.12).
- **N9** `execSeq` source for a re-signed build. Answered: per-entry signed mapping (11.4.3).
- **N10** helper split. Answered: the helper performs only the revocation lookup (11.3.5).
- **N11** the Keeper has no block list. Answered: residual risk (11.12).
- **N12** `audit`, `logs`, `diag` Keeper-free is unproven. Answered: refused for unsigned builds until proven (11.3.6, 11.9).
Also: `clock_reset_seen` dropped (not implementable), the helper interpreter is `sys.executable`, `trust_revocation_unknown` is the single word.

## Round 6 (2026-12-16): review of v6

The verdict was "ready after the listed fixes". The fixes D1 to D13 were applied in commit `b5fc170a0` (model v7). The reviewer's report itself was not recorded here.

## Module code (2026-12-17): method B in `tools/salt/_modules/unravis.py`

Built: pillar-only trust data, validated whole; closed refusal words under `binary_untrusted`; held handle from check to end of run; hard link, stream, reparse and per-ACE folder rules; native suspended launch with image-load mitigation, file-ID compare and the job object assigned before the child runs; stored clock check; run lock for every verb; unsigned builds limited to `version`, `health`, `coverage`, `blackbox`. The module does no ed25519 check: it trusts pillar (11.2).

Not built: `trustsync`; the signed policy file; method A and its revocation helper (needs the internal CA); the fixed `%ProgramData%\Unravis\salt\run.lock` shared with setup (11.3.1; the lock is still beside the audit log, and an upgrade during a read fails with a sharing violation); the install state with `source_hash` (11.8.1); `config_warning` in health (11.2.1); the audit root held by handle (10.5).

Verified on a Windows 11 PC as an ordinary user, with folder rights faked for a scratch folder: a Go build of `unravis.exe` from this branch (SHA-256 `16bd98a051125fb5ecf5fb5135f4fb35db479621c10c64d428671ef8de36631d`) ran `version`, `coverage` and `blackbox` through the module. Still open from 11.9: everything under SYSTEM and the Salt minion's Python, a real per-machine install, the Keeper pin (P4), a planted DLL and a file-open trace.

### Code review of the module change (2026-12-17)

A fresh, no-context reviewer (Claude Opus) checked the diff against section 11. Verdict: ship for method B, four low findings. (1) A launch-time `file_changed` missed the audit line, and the line had no method or sequence: fixed. (2) The child was resumed when the job assignment failed: fixed, it is killed. (3) `health` did not report when the clock state was started: fixed (`clockStateSince`). (4) No test drove a swapped image through the launch: test added; the `hasattr(process, "resume")` guard stays as the test seam, and production always uses the native launch. The fixes were not re-reviewed.
