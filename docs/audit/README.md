# Audit data

`REQUIREMENTS-TRACE.md` (read this), `requirements.jsonl` (machine-readable ledger, schema at the bottom of the trace), `owner-statements.jsonl` (every owner statement that carries an ask, approval, decision or defect: message id, time, exact quote, the judge's verdict), `owner-rules.jsonl` (durable process rules), `summary.json`.

Regenerate (token-cheap: scripts do extraction, matching and rendering; AI only judges coverage and checks weak traces):

1. Chat cache: page `read_project_chat` (limit 200) into `.audit-cache/chat/pageNNN.txt`; `tools/requirements/lib/chat.mjs` reads it. Owner messages: `author == "user"`.
2. Classify owner messages into statements (`.audit-cache/classified/*.jsonl`).
3. `node tools/requirements/match.mjs .audit-cache/classified .audit-cache/match` (TF-IDF candidates + git facts per backlog item: implementing commits, first rc, tests, prototypes).
4. Judge candidates (`judged/`), then `node tools/requirements/commit-candidates.mjs` for weak ones and verify (`verified/`).
5. `node tools/requirements/proto-coverage.mjs --exe <rc exe> --json .audit-cache/protocov.json web/prototype/*.html ...`
6. `node tools/requirements/build-trace.mjs --cache .audit-cache --out docs/audit` then `node tools/requirements/render-trace.mjs docs/audit`.

Limits, stated plainly: chat pages 004 and 006 (about 21-22 Nov) were not cached; owner messages written inside threads (not the project chat) are not covered; "shipped-unverified" means code is in an rc but nobody has run it on the live path; AI-checked verdicts are leads with cited evidence, not proof; the prototype string scan misses text built from fragments.
