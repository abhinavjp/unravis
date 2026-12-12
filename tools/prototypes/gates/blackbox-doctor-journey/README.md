# Check this PC (doctor journey) fidelity gate

Prototype `docs/prototypes/blackbox-doctor-journey/index.html` (v2.2), contract `docs/prototypes/contracts/blackbox-doctor-journey.md`, built screen: view `doctor` of the Blackbox status pop-up.

```
FID_DIST=<folder of a web build>   # optional: serve this build instead of the files embedded in the exe
node tools/prototypes/fidelity-gate.mjs --gate blackbox-doctor-journey --built-exe <unravis-demo.exe> --out <dir> [--viewports 1440] [--themes dark] [--fixture scen=stopped,mode=ok,...]
node tools/prototypes/fidelity-gate.mjs --gate blackbox-doctor-journey --enumerate-only --out <dir>
```

Run with `GATE_WORKERS=2` and low priority on a shared PC (read `%LOCALAPPDATA%\Unravis\factory\resource\state.json` first).

## How the two sides are put in the same state

A fixture is one choice per prototype guide control: `scen` (the state of the PC), `mode` (what happens when Windows is asked: ok, refused, timeout, partial, noadmin), `win` (the answer at the Windows box: yes or no), `speed` (how the check itself behaves), `port` (found or unread), `clip`, `admin`.

- Prototype side: its own `setScen`, `openDlg` and `openDoctor` are called with the guide choices set first; its simulated clock is driven with `page.clock`, and its simulated Windows box (outside the product) is answered by the gate (`win`).
- Built side: the app's own screen, state machine and timers. The demo exe has no real recorder to break, so `/api/blackbox/this-pc/doctor*` is answered from the SAME simulated PC (`sim.mjs` loads the prototype's `src/data.js`, so the closed list of checks and sentences is not retyped). `/fixes` carries the recorder's own consent words from `internal/blackbox/doctor_fix.go`.
- Views of the existing pop-up that the prototype draws as stand-ins (overview, a card, Collect SQL data) are compared and not walked unless they hold a way into the check.

## Not exercised by this gate (documented limits)

- The real Windows approval box and the 3-minute wait: the prototype draws a simulated prompt; the built screen shows the recorder's own wait panel. Covered by `tools/e2e/specs/bb-doctor.spec.ts` (BBDOC-3, BBDOC-4).
- A live recorder, true timing and the quiet 10 s re-check (the clock is held on both sides).
