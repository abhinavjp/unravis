---
id: D-2026-12-11-1
date: 2026-12-11
screen: blackbox-status
cause: built-form-dropped-what-prototype-showed
status: closed
check-added: tools/e2e/specs/blackbox-status-mongo-encryption.spec.ts
---

# Strike D-2026-12-11-1: MongoDB Start recording ignores the Encryption choice and blames bindIp

**Found by:** the owner, 11 Dec 11:59 UTC, on the installed build (screenshot): MongoDB on uk-01 with Encryption "On: verify the certificate", Start recording says "Not saved. Mongo did not answer at that address... bindIp... type this machine's name or its own IP address instead of localhost". The owner hit the same failure before.

## What was wrong (read in code, not yet seen live)
The Encryption select is on the form and "Test only" reads it, but "Start recording" sends only the address, user, password and login database (`mongoCredentialBody`, `runMongo`). There is also no way to send a CA file. A Mongo that requires TLS with a private CA therefore can never be saved from the dialog, and the sentence shown (`mongo-unreachable`) blames the address.

## Difference from the approved design
The BL-1040 screen spec (`docs/blackbox/BL1040-SCREEN-SPEC.md`) already lists this ("the dialog never sent its Encryption choice on Start recording"), with per-stage sentences and a CA path box. It is built on the screen branch but not shipped (the fidelity gate is not green yet).

## Fix
Ship the BL-1040 screen first in rc.90 (BL-1090).

## Check to add
A gate state and an e2e for Start recording with Encryption "custom" and a CA path: the request carries tlsMode and the path; each failed stage shows its own sentence. To be added with BL-1090.

## Closed
Closed by the BL-1040 screen PR, which ships the fix in the same change: Start recording now sends the Encryption choice (tlsMode, CA file path) and each failed stage shows its own sentence. The check is `tools/e2e/specs/blackbox-status-mongo-encryption.spec.ts` (asserts the credential request carries `tlsMode` and `caCertificatePath`, and the per-stage sentences); it passes on the merged branch.
