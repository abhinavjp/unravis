# Instant impact matrix

Code → Dependencies → Features → User journeys → Risks → Test cases, built from the tree and checked on every change. Nothing is hand-maintained except `tools/instant/risk-map.json` (policy) and `tools/instant/matrix/baseline.json` (known gaps).

```
node tools/instant/matrix/cli.mjs build [--out file]   the matrix as byte-stable JSON
node tools/instant/matrix/cli.mjs check [--json]       exit 1 on wrong mappings or new gaps
node tools/instant/matrix/cli.mjs check --write-baseline   accept the current gaps (review the diff)
node tools/instant/matrix/cli.mjs why <files> | --base <ref>   the chain a change touches
```

Warm, build and check take about 0.6 to 0.7 s for the whole tree; the first run builds the Go index (about 3 s).

## Columns and where they come from

| Column | Source |
|---|---|
| Code | goidx declarations (kind, name, receiver, hash, line range) for every Go file |
| Dependencies | package imports from goidx, plus `tools/ci/impact-map.json` (`reads`, `wide`) |
| Features | the documented HTTP routes (API docs) joined to the handlers that register them (table form, helper form such as `methods: get(h)`, call form such as `mux.HandleFunc("GET /x", h)`), plus `entrypoints.json` |
| User journeys | the Playwright specs, linked by the route literals and URLs they call, plus the existing area map |
| Risks | `risk-map.json` rules (critical or sensitive) and the crypto-import auto tag |
| Test cases | Go `Test*` functions per package, e2e specs, tool tests |

Current develop: 168 packages, 11,089 Go tests, 354 features, 139 journeys, 622 web modules, 41,765 declarations. 70 routes have an e2e journey, 150 have a Go test; 49 of 118 specs call a known route; 59 packages carry risks (21 critical).

## Checks

Hard failures (exit 1, never baselined), all of the kind "a map names something that no longer exists":

- a risk rule whose directory is not a package any more (renamed or removed);
- `impact-map.json` naming an e2e spec, a `reads` path or a sidecar consumer package that does not exist;
- a critical package with no tests.

Ratcheted gaps (107 today, in `baseline.json`): routes documented but not registered by any handler (11), registered routes without a Go test or journey that shows the route's verb (88), packages without tests (8: cmd/homestretch, cmd/unravis-ci, cmd/unravis-perfdata, internal/capdata, internal/discover/fake, internal/mcp/envguard, internal/racedetect, internal/remote/transport). A new gap fails the check; a fixed gap must be removed from the baseline so the ratchet only tightens. `check --against <ref>` also fails when the baseline grew compared with that revision, so a hand edit cannot add a known gap instead of a test.

Route coverage needs verb evidence. A spec or Go test counts as testing `DELETE /api/x` only when the source shows DELETE next to that URL (`request.delete(...)`, `method: 'DELETE'`, `"DELETE /api/x"`, `http.MethodDelete`, a bare `"DELETE"` literal); a plain URL with no verb counts for a GET route only. The first version credited every verb of a path from one GET and hid 45 untested mutating routes. The over-approximate link (a URL may mean any verb) is kept separately for selection, where extra tests are cheap and a missed one is not.

Risk rules accept `dir/**` (the directory and everything below it), so a package added later is covered without editing the file; imports of crypto packages are matched by prefix. The "package without tests" gap ignores only a last path segment named `testdata`, `testutil` or ending in `test`.

## `why`

`why internal/server/archive_routes.go web/src/components/Pulse.svelte` prints, per changed file, the routes its handlers serve, the specs that call them, the risk tier and the packages affected. A Go file resolves to the routes its own handler declarations serve, and falls back to the package's routes.

## Limits

Names are matched without types, so the matrix over-approximates links (it may attach a route to a handler of the same name in another package) and never under-approximates them on purpose. Over-approximation costs extra tests; it cannot hide one. Dynamic route registration (routes built from runtime data) is invisible to a parser and shows up as an "unregistered" gap, not as a silent pass. See [INSTANT-DESIGN.md](INSTANT-DESIGN.md) for how selection and validation use the matrix.

Generated `.go` files that are gitignored are not indexed (the index lists `git ls-files -co --exclude-standard`); the repository has none today, and a package that needs one must keep it tracked.
