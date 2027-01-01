# Coverage fidelity gate (BL-1186)

```
(cd web && npm run build) && go build -o <demo exe> ./cmd/audit-explorer   # then restore web/dist and the cmd/*/ui folders
node tools/prototypes/fidelity-gate.mjs --gate blackbox-coverage --built-exe <demo exe> --out <directory>
```

The built side is the demo with the answer of `POST /api/blackbox/{id}/coverage` made from the prototype's own data (`built-fixtures.mjs`): the
prototype's `SNAPSHOT` and its window rule (`recordedSegments`, `windowCoverage`) are cut out of its script and run, so nothing is copied
and the windows asked on the built side are judged the way the prototype judges them. The clock is the read time of each state. A Blackbox
list answer names the demo's two Blackboxes as the prototype names its two: "web-a" (this PC) is "This PC", "web-b" is "web". It is never run
against a recorder, a case or a database. Accepted differences: `deviations.mjs` and `docs/prototypes/contracts/blackbox-coverage.md`.

Where the two sides are made equal: the prototype toolbar (Example data, theme) is hidden; the window limit is 7 days on both sides (the answer
says so); "Try again" after Read error, Read limit, Cut short or Loading shows "All fresh" on the built side too, as the prototype does.
`error` and `rate` are answered with the prototype's own sentence and marked as expected failures.

Not reached, so not compared (`notReached` in `index.mjs`): No Blackboxes, and the five case states (Case both windows, Comparison missing, Window
gap, Window too long, Changed from case). The screen reads a case's windows from the app's open case, which this gate does not set.
Not compared: the app header and the window picker's own pop-up (the prototype draws a form; the app's `WindowPicker` is a pop-up), and the prototype's "For the team" notes (hidden: they are not part of the product).

## Not enforced yet (2027-01-01)

The gate is not in `docs/prototypes/registry.json`, so CI does not require it. First full run: 363 states, 104 pass, 258 fail, 1 missing.
Passing in all states: All fresh, Clock differs, Not installed, no case. Still different: the SQL-login command box (Partly recorded and
never-recorded states), how a gap is written in a cell and in its list, the pulled-copy wording and state words, and the Read error, Loading
and Cut short states. Each is either fixed in the app or approved, then the screen is registered.
