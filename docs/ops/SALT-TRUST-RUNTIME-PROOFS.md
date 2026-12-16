# Salt module trust: Windows runtime proofs (BL-1176)

Run on 2026-12-16 on a Windows 11 PC with Python 3.13, as an ordinary user, from `tools/salt/trust-proofs/runtime_proofs.py`
(ctypes only, no network, no system change; the raw result is `docs/ops/SALT-TRUST-RUNTIME-PROOFS.result.json`). The model
(`SALT-TRUST-MODEL.md`, section 10.8) says the module change may not be enabled until these proofs pass. Three of the four pass;
the fourth cannot be proven on a PC with no install.

Command: `python -I tools/salt/trust-proofs/runtime_proofs.py <unravis.exe> <empty work folder> [<embedded-signed .exe>]` (prints JSON; the third argument defaults to `node.exe`).

## 1. The reader needs no sibling files: PASS (for the command tried)
A build of `unravis.exe` was copied alone into a fresh folder as `r.exe` (the folder held exactly that one file before and after) and
run with `capabilities`: exit 0, 57,573 bytes of answer. Sampling the process's loaded modules from creation to exit saw 12
modules: the copy itself and Windows system DLLs (`ntdll`, `kernel32`, `kernelbase`, `ucrtbase`, `rpcrt4`, `secur32`, `sspicli`,
`ws2_32`, `powrprof`, `bcryptprimitives`, `umpdc`); none came from the private folder or from anywhere outside the Windows
directory. So a single file is enough for this command and the trust entry needs no sibling hashes.
Limits: this was a build that is not signed, and it ran one command that reads no recording. A reader command that reads a
recording folder opens data files, not code; the first live run through the module must repeat this module list once.

## 2. Copy-and-run with a native launch: PASS
`CreateProcessW` through ctypes with `lpApplicationName` set to the private copy, `STARTUPINFOEX` with a
mitigation-policy attribute (prefer System32 images, no remote images, no low-integrity images) and a handle-list attribute (only the
write end of the output pipe is inherited), the private folder as the working directory and a minimal environment (`SystemRoot`,
`windir`, `TEMP`, `TMP` only; no `PATH`, `COMSPEC` or `PATHEXT`). The child was created, ran, exited 0 and its output came back
through the pipe. Reading the child's own policy with `GetProcessMitigationPolicy(ProcessImageLoadPolicy)` before it ran gave
`7`: all three image-load restrictions are on. The same run without the mitigation also exits 0, so the policy does not break
the reader.
Python `subprocess.STARTUPINFO` exposes `lpAttributeList` but accepts only a `handle_list` entry, with no way to pass a mitigation policy, so the model's rule stands: the module needs its own ctypes launch and cannot use `subprocess` alone.
Pipe note for the implementation: a default anonymous pipe holds 4 KB, so the module must read the output while the child runs, or a
large answer (57 KB here) blocks the child forever.

## 3. `WINTRUST_FILE_INFO` with a held handle: PASS
With the file opened `GENERIC_READ`, `FILE_SHARE_READ`, `OPEN_EXISTING`, `FILE_FLAG_OPEN_REPARSE_POINT`:
- `GetFinalPathNameByHandleW` returns the final path (`\\?\`-prefixed, as the model says to normalize).
- `WinVerifyTrust` given the handle and the path, or the handle alone: an embedded-signature binary (`node.exe`) returns `0`
  (trusted); the unsigned reader build returns `0x800B0100` (no signature).
- Given the handle of the signed file and the path of the unsigned one, the answer is `0`: the **handle decides**, not the path.
  The reverse (handle of the unsigned file, path of the signed one) returns `0x800B0100`. So passing the held handle is what binds
  the verification to the bytes that will be copied.
- A copy of the signed binary verifies `0` through its handle; after a one-byte change it returns `0x80096010` (bad digest).
- While the handle is held with share mode read-only, opening the same file for write or for delete fails (`ERROR_SHARING_VIOLATION`
  32 on a file the user owns; `ERROR_ACCESS_DENIED` 5 under Program Files): the swap window between verification and copy is closed
  as long as the handle is held.
Limits: revocation checking was off (`WTD_REVOKE_NONE`, cache-only retrieval) on purpose; a catalog-signed file (most Windows
binaries) returns `0x800B0100` here because this proof does not look the file up in a catalog; the release reader is signed with an embedded Authenticode signature
so this does not apply, but the module must say "no embedded signature" for such a file and never fall back to a path check.

## 4. Keeper `OpsReaderPath` pin: NOT PROVEN here
`HKLM\SOFTWARE\Unravis` does not exist on this PC (no per-machine install), so the registry pin written by the installer
(`OpsReaderPath`, `OpsReaderSHA256`, `OpsReaderSigners`, item OPS-R4B-I1) could not be read or checked. It needs a real per-machine
install (one elevation prompt, the owner's step) and then: read the three values as the minion's account, compare the path with
the configured reader path, and check that a non-administrator cannot write the key. Until that is done the module may read the pin
only as a hint and must not treat it as the root of trust.

## What this changes in the plan
- Proofs 1 to 3 may be marked done in `SALT-TRUST-MODEL.md` section 8; the module change can be written, but not enabled, until proof 4
  and a fresh review round of the v4 text are done.
- The ctypes launch (proof 2) and the held-handle verification (proof 3) in `runtime_proofs.py` are the reference for the module code.
