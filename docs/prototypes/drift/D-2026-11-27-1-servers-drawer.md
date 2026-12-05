---
id: D-2026-11-27-1
date: 2026-11-27
screen: servers
cause: no-fidelity-check
status: closed
check-added: tools/prototypes/fidelity.mjs
---

# Strike D-2026-11-27-1: Servers built as a drawer with radios; the prototype is a full page

**Found by:** the owner, 27 Nov. A comparison (`servers-and-blackbox-wizard.md`) found 24 rows, 23 differing (container, header, controls).

## Cause
No step compared the build to the prototype at all.

## Closing
Step 9 and `tools/prototypes/fidelity.mjs` were added then. That check later proved too weak (see D-2026-12-04-1); the strike with the same later cause is `sampled-advisory-check`, whose process fix is Step 13.
