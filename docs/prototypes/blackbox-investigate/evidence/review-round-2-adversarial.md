# Review round 2: adversarial

Reviewer: adversarial check by the author, with a script. Not an independent reviewer.
Date: 2026-12-26
Findings: 7
Status: all fixed
html-sha256: 13e32f573f7229430c5c7b6137d03ba3ae96433eab87ffc72fc7694a91949760

Run on this version: reversed times, dragging, Stop, swapping, changing the range, going to Server details and back; every range with six kinds of recording in layouts A, B and C (90 combinations). No script error and no blank value.

- [x] A finding with only Windows events and no number would have printed "null". It says "Windows recorded stalls".
- [x] On a 7-day range the disk line ran over the top of its chart. The scale now uses the drawn values.
- [x] A typed time on a long range jumped to a two-hour step without saying so. The bottom bar says when a time was rounded.
- [x] Changing the range dropped the "SQL Server not recorded" state. It stays.
- [x] Changing the range dropped the chosen time even when it still fitted. It is kept.
- [x] The last 24 hours said "Press a time" with no times to press. That line is gone.
- [x] A crash dump or program name can carry text written by the server. It is printed as plain text, never as markup.
