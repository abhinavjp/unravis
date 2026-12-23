# Decisions: open-charts-time-range

## D-001 Long or partial reads
- Decision: draw each day as it arrives (newest first), with progress, Stop and "Load the rest".
- Behaviour: a long read is drawn progressively; the part not yet read is marked as not loaded, never as not recorded.
- Scope: owner, any From/To longer than one read, Open charts.
- Approved by: Abhinav, 2026-12-22, "Prototype Approved with A variant" (cmsg_01VVUHoHEyyvssnDwyqE3iAcTRQTJowusqjz7q2FhFbJnv).
- Evidence: docs/prototypes/open-charts-time-range/prototype.html. Long read and stop are simulated there, so unmeasured on the live path.
- Source: P-001

## D-002 Older-than-recording warning and gap reasons
- Decision: one warning under the toolbar, plus a coverage strip under the chart.
- Behaviour: a range reaching before the oldest saved reading shows one warning under the toolbar and a strip marking saved, not loaded and not recorded time.
- Scope: owner, Open charts.
- Approved by: Abhinav, 2026-12-22, same words as D-001.
- Evidence: same prototype: the 7 saved days are real readings, the 15-day pick over them is simulated.
- Source: P-002
