# Research E-bulk-import-and-access-marks (hub battle 26)

> Source: Runner Hub research battle 26, 8 Dec 2026. Two Claude researchers and a Claude judge, hub web evidence (search snippets, not full pages). Hub confidence: **low**. Complete: true; grounded: true. Cost about $0.1292 (estimated). Treat every claim as a lead to check against the primary page; anything marked [unverified] stays unverified. Hub output is never trusted without checking (owner rule 2026-11-19).

## Question

How do comparable tools do (1) bulk add of items from a pasted list or file with a dry-run result table where one bad row never stops the others (Postman collection import, 1Password and Bitwarden import, Okta and Azure AD bulk user upload, Terraform plan/apply, GitHub CSV import, Stripe CSV import), and (2) an access-mark screen that lets an owner allow an AI agent or integration to read a saved source ('Let the AI agent read this': GitHub App permissions, Google OAuth consent, Slack and Notion integration pickers, MCP server permission prompts, Claude and ChatGPT connector consent)? Specifically: dry-run table columns, how row errors are explained, refusing a file that contains a password-like field, who may turn access on, what the agent can read in plain words, the visible mark on the list, and the audit line shown afterwards. Primary sources only (vendor docs, product docs, specs, source code); cite each claim with a URL; mark anything you cannot verify as [unverified]; give product versions and dates. Today is 2026-12-08. Context: a Windows server flight recorder called Unravis draws Perfmon-style charts (Blackbox charts) for an investigator who is a first-time reader; answer for how comparable tools do it so we can copy what works and avoid what confuses. For each tool say: what is shown, which chart type, what the first screen says in plain words, how gaps and 'no data' are shown, and one thing that confuses new users.

## Judge synthesis

# Final merged document: bulk add with dry-run, and the "let the AI agent read this" access mark

**Date:** 2026-12-08. **Basis:** Stage 1 (researcher 1) and Stage 2 (validated revision). Only the Stage 2 text and the tail of Stage 1 reached me. The earlier part of Stage 1 was trimmed. No page was fetched. All sources were read from search snippets only.

## 0. Bottom line and limits

- **No primary source (vendor docs, spec or source code of a named tool) was supplied.** Every per-tool claim is [unverified]. That covers Postman, 1Password, Bitwarden, Okta, Entra/Azure AD, Terraform, GitHub CSV import, Stripe, GitHub Apps, Google OAuth, Slack, Notion, MCP, Claude and ChatGPT connectors. Versions and dates are also [unverified], because the snippets carry none. (Stage 2, §0)
- **The only evidence is secondary.** It is two blogs [1][4] and three small GitHub projects or PRs [2][3][5]. It shows a general pattern. It does not show what the named products do. (Stage 2, validation notes)
- **The chart questions cannot be answered from this evidence.** You asked for chart type, first-screen wording, gaps and "no data", and one confusing point per tool. These don't fit import or consent screens, and no source mentions charts. They are [unverified]. A Blackbox-chart comparison (for example Perfmon, Grafana or Datadog) needs its own research task. (Stage 2, §0; Stage 1, §4)
- **Where the stages disagreed, I sided with Stage 2:**
  - Stage 1 said [3] reports bad rows without halting. The snippet says only "row-level validation, resumable, exactly-once batches". Skip-versus-halt behaviour is [unverified].
  - Stage 1 implied line numbers per wrong row. [2] says only "refuses if any line is wrong". Line numbers are [unverified].
  - Stage 1 called the refuse-all confusion a grounded caution. No source reports user confusion, so it is a design risk, my inference.

## 1. Bulk add with a dry-run table

| Question | Answer | Status |
|---|---|---|
| Input | Pasted spreadsheet rows or a CSV export [1]. CSV upload with delimiter and encoding auto-detection that the operator can override [3]. Excel/CSV items [2]. | Sourced (secondary) |
| Flow | Preview, validate, then commit [1]. "Upload a file, check a preview of every row with its problem, then confirm" [5]. A dry-run preview before commit [2]. | Sourced (secondary) |
| Dry-run columns | No source lists columns. [5] implies each row is shown with its problem. | [unverified] |
| How row errors are explained | [5] pairs each row with its problem. Wording, codes and line numbers are not given. | Partly sourced; detail [unverified] |
| One bad row doesn't stop the others | [3] advertises row-level validation and resumable, exactly-once batches, but skip behaviour is not stated. [2] "refuses if any line is wrong", the opposite. [5] is unclear. | Conflicting; [unverified] |
| Commit safety | The commit re-parses the same text server-side and never trusts rows sent back from the browser [2]. | Sourced (small project) |
| Large files | Stream the CSV with a streaming parser and don't read the whole file [4]. Upload up to 500k rows [3]. | Sourced (secondary) |
| Refusing a file with a password-like field | No source covers it. | [unverified] |
| Postman, 1Password, Bitwarden, Okta, Entra, Terraform, GitHub, Stripe | No source covers them. Terraform's plan-then-apply resembles a dry run, but I have no evidence for that. | [unverified] |

### Design proposals (mine, untested, not sourced)

- **Columns:** row or line number, the key fields, a status (will add or will skip), and a reason in plain words. (Stage 1 §1 and Stage 2 §1, agreed)
- **State the policy on screen:** for example "12 will be added, 3 will be skipped", with an "Add the 12 valid rows" button. [2]'s refuse-all design shows the alternative exists, so the user shouldn't have to guess. (Both stages)
- **Re-validate at commit:** copy [2]'s rule. The stale-preview benefit is my inference. (Both stages)
- **Password-like field:** refuse the whole file before the preview, name the offending column header and not the values, and never echo secret values into the table or logs. (Stage 1 §1; Stage 2 §1)

## 2. Access-mark screen for AI agents and integrations

**No source covers this.** Everything about GitHub Apps, Google OAuth, Slack, Notion, MCP, Claude and ChatGPT is [unverified]. (Both stages)

| Question | Status and hypothesis |
|---|---|
| Who may turn access on | [unverified]. Hypothesis: only the owner or an admin. |
| What the agent can read, in plain words | [unverified]. Hypothesis: one sentence naming the exact source, such as "can read the saved source 'X' and nothing else". |
| Visible mark on the list | [unverified]. Hypothesis: a badge on the list row. |
| Audit line afterwards | [unverified]. Hypothesis: "Access given by <user> on <date>". |

## 3. What confuses new users

- No source names a confusing screen for any tool. All product-specific claims are [unverified]. (Stage 2, §3)
- Design risk, my inference: an all-or-nothing refusal like [2]'s may leave users unsure whether a partial import is possible. Stating the policy on screen (§1) is the fix.

## 4. Next steps

1. **Fetch primary sources**, recording version and date for each:
   - Postman import docs.
   - 1Password and Bitwarden import help.
   - Okta bulk CSV user import.
   - Entra bulk user create.
   - Terraform `plan` and `apply` docs.
   - GitHub CSV import and GitHub Apps permissions docs.
   - Stripe CSV import docs.
   - Google OAuth consent docs.
   - Slack and Notion integration docs.
   - The MCP specification's authorization and consent sections.
   - Claude and ChatGPT connector docs.
2. **Use the bulk-add shape provisionally.** Paste or file in, a per-row table with the problem beside each row, server-side re-parse at commit, and streaming for large files [1][2][3][4][5]. It is a pattern from secondary sources until vendor docs confirm it.
3. **Decide the partial-import policy.** Default to importing the valid rows and skipping the bad ones, with a visible count. This is a design choice, not a finding.
4. **Run a separate research task for the chart questions.** Name the tools to compare, for example Perfmon, Grafana and Datadog. Ask for what is shown, chart type, first-screen wording, gap and "no data" handling, and one confusing point each.

## Sources

- [1] https://appmaster.io/blog/safe-bulk-imports-preview-validate-commit (blog, secondary, undated)
- [2] https://github.com/rinormaliqi/depo/pull/92 (small project PR, undated)
- [3] https://github.com/thealirazadev/importline (small project repo, undated)
- [4] https://champlinenterprises.com/blog/bulk-data-imports-without-breaking-production (blog, undated)
- [5] https://github.com/ScalaStudios/Halo/pull/117 (small project PR, undated)

Stage 2 also reviewed [6]–[10]. I did not use them. [6], [8] and [10] are off-topic. [7] and [9] only support the point that practitioner blogs are weaker evidence than primary sources, so I left them out of the list above.

## Sources the hub cited

- {"n":1,"title":"Safe bulk imports: preview, validate, then commit patterns | AppMaster","url":"https://appmaster.io/blog/safe-bulk-imports-preview-validate-commit","snippet":"Bulk operations usually start from a <strong>CSV export, pasted spreadsheet rows</strong>, selected records inside the app (mass update), or an…"}
- {"n":2,"title":"Bulk import, phase 1: items from Excel/CSV with dry-run preview, unique SKU per org, dev dataset by rinormaliqi · Pull Request #92 · rinormaliqi/depo · GitHub","url":"https://github.com/rinormaliqi/depo/pull/92","snippet":"Commit (commitItemsImport) re-parses the same text server-side (rows are <strong>never</strong> trusted <strong>from</strong> the browser), refuses if any line is wrong, and writes in…"}
- {"n":3,"title":"GitHub - thealirazadev/importline: Resumable bulk import engine for product catalogs: streaming CSV, row-level validation, exactly-once batches · GitHub","url":"https://github.com/thealirazadev/importline","snippet":"Streamed <strong>CSV upload</strong> (up to 500k rows) <strong>with</strong> automatic delimiter and encoding detection, operator-overridable."}
- {"n":4,"title":"Bulk Data Imports Without Breaking Production | Champlin Enterprises","url":"https://champlinenterprises.com/blog/bulk-data-imports-without-breaking-production","snippet":"For <strong>CSV</strong>, stream it. In Node, use a streaming parser rather than reading the full <strong>file</strong>. In Python, use generators."}
- {"n":5,"title":"feat: bulk import of people from csv, and bulk actions in the api by ohemilyy · Pull Request #117 · ScalaStudios/Halo · GitHub","url":"https://github.com/ScalaStudios/Halo/pull/117","snippet":"<strong>You upload a file, check a preview of every row with its problem, then confirm</strong>. The same endpoint, POST /api/v1/use..."}
- {"n":6,"title":"Evidence, and the First Thirty Days","url":"https://www.you-source.com/book-pages/evidence-and-the-first-thirty-days","snippet":"Every one of the <strong>five</strong> is generated by the system doing its job. Two halves. What you need to be able to show, and the order to build it…"}
- {"n":7,"title":"Practitioner–generated blog posts as evidence for software engineering research: attitudinal survey and preliminary checklist","url":"https://arxiv.org/html/2103.01845.pdf","snippet":"For the category of reading, they state, “Written materials, both informal (such as high–quality <strong>blog</strong> posts) or formal (such as scientific articles) transport insights from other parties.”"}
- {"n":8,"title":"The Quote Was Real. The Claim Went Too Far.","url":"https://substack.mark-carroll.com/p/a-fluent-slide-isnt-a-source-ai-customer-research-evidence-provenance-verify-customer-quotes","snippet":"AI can produce fluent customer voice faster than anyone can say where it came from."}
- {"n":9,"title":"(PDF) Practitioner-generated blog posts as evidence for software engineering research: attitudinal survey and preliminary checklist","url":"https://www.researchgate.net/publication/349728023_Practitioner-generated_blog_posts_as_evidence_for_software_engineering_research_attitudinal_survey_and_preliminary_checklist","snippet":"The research communit y already classiﬁes <strong>blog</strong> posts as a candidate <strong>source of evidence</strong>."}
- {"n":10,"title":"National security technology Hidden Supply Chain Claim Audit and Watchboard","url":"https://freedom250observatory.com/library/readings/04dbd3ca65c0f14ac698.html","snippet":"Negative evidence worth preserving: <strong>The American Science Cloud is visibly lab-led; open-source component names do not prove commercial vendor involvement</strong>."}
