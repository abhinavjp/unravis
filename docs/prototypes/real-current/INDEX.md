# Current-app baseline renders (real built app, --demo, 1440x900)

App commit: origin/develop 7dea3676b (built unpinned dev build, demo clock 2026-10-20). Every file has -dark.png and -light.png.

Harness-made (tools/screens, ids as in screens.json):
- p1-create-1: Create a case, step 1 Name
- p9-wizard-1: Place a Blackbox, Name filled (sql-prod-01)
- p9-wizard-2: Where, 'On another server' selected
- p9-wizard-3: What should it record?
- p9-wizard-4: Review with 'Build the pack'

Playwright-made against the demo (rc-*):
- rc-wiz-1-name: Blackbox wizard: Name (empty)
- rc-wiz-1b-name-filled: Blackbox wizard: Name filled
- rc-wiz-2-where-default: Where: default choice
- rc-wiz-2-where-other: Where: another server selected
- rc-wiz-2-where-pc: Where: This PC selected
- rc-wiz-result-other: Wizard (other) after "Build the pack"
- rc-wiz-s03-other--blackbox-what-should-it-recor: Wizard (other) step: ///////Blackbox/What should it record?/Zoom/Key figures/Requ
- rc-wiz-s04-other--blackbox-sql-server-figures-c: Wizard (other) step: ///////Blackbox/SQL Server figures/Check connection/Zoom/Key
- rc-wiz-s05-other--blackbox-redis-check-connecti: Wizard (other) step: ///////Blackbox/Redis/Check connection/Zoom/Key figures/Requ
- rc-wiz-s06-other--blackbox-watch-any-one-thing: Wizard (other) step: ///////Blackbox/Watch any one thing closely?/Zoom/Key figure
- rc-wiz-s07-other--blackbox-how-long-should-it-k: Wizard (other) step: ///////Blackbox/How long should it keep recordings?/Zoom/Key
- rc-wiz-s08-other--blackbox-where-should-recordi: Wizard (other) step: ///////Blackbox/Where should recordings be saved?/Zoom/Key f
- rc-wiz-s09-other--blackbox-check-it-then-finish: Wizard (other) step: ///////Blackbox/Check it, then finish/Basics/What it records

Notes: (1) In the Blackbox wizard 'This PC' (rc-wiz-2-where-pc) leaves Next disabled in this demo, so Record/SQL/Redis/Review/Result were captured on the another-server (pack) path: rc-wiz-s03..s09 and rc-wiz-result-other. This PC result screen was not reachable. (2) The wizard's SQL step (s04) and Redis step (s05) have no connect/test button in the wizard; connect/test states exist in Create a case sources: rc-create-3-add-sql*, -mongo*, -redis*. (3) rc-create-3-add-blackbox was not captured (card click blocked by a duplicate-named button). (4) Pictures are local renders, not CI reference.
