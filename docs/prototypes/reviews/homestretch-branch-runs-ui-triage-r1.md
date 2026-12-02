# Triage: UI gate review r1, Runs on a branch

| # | Verdict | Reason |
|---|---|---|
| (b)1 empty-branch wording | Fixed | A branch with no recorded run now says "No runs on develop yet. They appear here after the next push to it." instead of the generic "No run matches" line. The generic line stays for a search or filter that matches nothing. |
| (a)1 chip close x too small | Rejected, already met | The x link has a 24 x 24 px hit box (CSS `.chip a[data-clear]`, added in this slice after the first audit run flagged it); the audit no longer reports it. The reviewer judged the glyph, not the hit area. 44 px is not the project rule (WCAG 2.2 asks for 24). |
| (a)3 phone chip height | Rejected, same as the Overview chips | The switch chips use the existing pill style at 28 px; the 44 px work is logged as UIG-3. |
| (a)4, (b)2 verdict separator | Rejected | Matches the approved prototype; the link sits after a sentence with a font-weight change, and the approved copy was reviewed twice by goldfish readers. |
| (a)2, (a)5, (a)6, (b)4, (c)2 | Out of scope | Existing Runs-screen layout, placeholder width, brand link and search input targets, and approved-prototype details. |
| (c)3 r11 has no prototype pair | Noted | r11 is the empty-branch state; the prototype only shows branches with captured runs. Wording changed above is listed under Deviations in the PR. |
