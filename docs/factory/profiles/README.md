# Factory model and harness profiles

Purpose: one short, dated file per harness or model so agents route work from checked facts, not memory. This README is not a profile.

Format: file name `<id>.md`; line 1 title; line 2 an HTML comment `profile: kind=harness|model; id=...; verified-on=YYYY-MM-DD; max-age-days=N; [version-cmd=...; version=...;] refresh-on=...`. Sections in order: Documented, Verified here, Unknown, Effort guidance, Sources. Max 3.5 KB each (hard limit 4 KB). ASCII only.

Rules: Documented = vendor docs or source files, with their own dates. Verified here = only a probe on this PC, dated, with n. Unknown = what matters and is unproven, with the cheapest probe.

Refresh: when `profile-stale` flags a file (age over max-age-days, or version differs), re-run the cheapest probe in its Unknown section, move settled facts to Verified here, and update `verified-on`.

Check: `node tools/factory/profile-stale.mjs`
