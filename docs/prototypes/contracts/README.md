# Build contracts

One file per approved prototype: `docs/prototypes/contracts/<slug>.md`, one page at most. Written by the author when nachi approves; handed to the builder together with the prototype file (never a text summary alone). Process: [PIPELINE.md](../PIPELINE.md) step 9.

## Template

```
# Contract: <slug>

Prototype file: <exact path, e.g. web/prototype/servers-PROTOTYPE.html>
Approved by nachi: <date>

Container: <page | modal | popover | drawer>  (fixed; a different container is a deviation)
Layout regions: <e.g. header, left list, right detail, footer actions>

| Component | Widget type | Notes |
|---|---|---|
| <name> | <radio | segmented | select | chips | toggle | button | table ...> | <label or rule> |

Key states (one screenshot each, saved next to this file or in the review folder):
1. <name>: <how to reach it, and the selector to click for fidelity.mjs>
2. ...

Primary buttons: <labels>
Reuse allowed: <real app components that match; list them>
Deviations: none so far (the builder lists any in the PR under "Deviations")
```

## Check

`node tools/prototypes/fidelity.mjs --proto <prototype.html> --built <url-or-html> --state "<name>=<selector>" --out <dir>`
