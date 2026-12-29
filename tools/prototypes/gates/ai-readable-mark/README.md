# "Let the AI agent read this" fidelity gate (BL-1007)

```
(cd web && npm run build) && go build -o <demo exe> ./cmd/audit-explorer   # then restore web/dist and the cmd/*/ui folders
node tools/prototypes/fidelity-gate.mjs --gate ai-readable-mark --built-exe <demo exe> --out <directory>
```

The built side is the demo with every `/api/ai-readable` route answered with the prototype's invented data (`built-fixtures.mjs`), at
the clock `NOW`. It is never run against a key keeper, Windows or a database. Accepted differences: `deviations.mjs` and
`docs/prototypes/contracts/ai-readable-mark.md`.

Where the two sides are made equal: the prototype toolbar and its "pretend to be Windows" box are hidden; `full` uses a limit of 2 on
both sides; the invented dates of `many` and `on` are set from their ages. The prototype is given the app's own IBM Plex font faces (it names the font but ships no file). Its hidden "pretend to be Windows" box means
Windows never answers a change a path makes, so the built side answers only the one change that leads to the fixture's step. Not compared: the header (the app keeps its own, DEV-3) and
the marks on the Connections saved list (`tools/e2e/specs/ai-readable.spec.ts`, UIT-AIR-10).

Not in the prototype and not compared: the "Turn on for this PC" states (`newStates` in `index.mjs`). They wait for the owner's approval;
words and design: `docs/prototypes/ai-readable-mark/TURN-ON-DESIGN.md`.
