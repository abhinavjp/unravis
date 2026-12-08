# E (primary pass): bulk add with a dry-run table, and the "let the AI agent read this" mark

Written 2026-12-08 by the BL-1006 / BL-1007 groomer. Every page below was fetched in full on 2026-12-08 (WebFetch, text of the page) unless marked `[unverified]`. A page that shows no date is recorded as "no date on page". This note replaces the hub note `E-bulk-import-and-access-marks.md` (low confidence, search snippets only) for decisions; the hub note stays as a record of the lead.

## 1. Verdict on the hub note

| Hub claim | Verdict | Evidence |
|---|---|---|
| "No primary source supplied; every per-tool claim is unverified." | True of the hub note. Now checked for 9 of the 14 named products (below). | this file |
| Flow is "preview, validate, then commit" [AppMaster blog] | Partly right. Only Entra and Okta show a validation step before the job runs. Postman, 1Password and Bitwarden show NO preview table in their docs. Blog not fetched: `[unverified]`. | sections 2.1 to 2.5 |
| "Refuse-all versus skip-bad-rows is conflicting / unverified" | Now answered for two products: Bitwarden rejects the whole import ("No data is added to your vault when an import is rejected"); Entra makes you fix file errors before Submit. Okta: the page does not say. | 2.1, 2.2, 2.4 |
| "Commit re-parses the same text server-side and never trusts rows from the browser" [small GitHub PR] | A sound rule, but only a small project PR backs it; no vendor page was found. Our CLI/route already does it (the handler re-checks every entry: `internal/server/sources_import.go:66` `importSourceList`, which runs `sourcelist.Check` on every entry, `internal/clisrv/sources_import.go`). Keep it. | repo |
| "Dry-run columns: no source lists columns" | Still true for vendors. Our own columns are fixed by the CLI: POS, NAME, STATUS, DETAIL (`internal/clicore/cmdtree/sources_import.go`, `importListTable`). | repo |
| "Refusing a file with a password-like field: no source covers it" | Still true. No vendor page describes it. Entra goes the other way: its template has a REQUIRED `Initial password` column. We do the opposite on purpose. | 2.1 |
| Access marks: "hypothesis: only the owner or an admin may turn access on" | Supported by GitHub (org owners, limited repo admins) and Claude Team (Owners and Primary Owners; Enterprise: custom role). | 3.1, 3.5 |
| "A badge on the list row" and "Access given by user on date" | Hypotheses only. GitHub does attribute actions: the audit log lists the user as actor with a `programmatic_access_type` value. No vendor page shows a badge. | 3.1 |

## 2. Bulk add: what the products do

### 2.1 Microsoft Entra ID, bulk create users
URL: https://learn.microsoft.com/en-us/entra/identity/users/users-bulk-add (page updated 2026-12-07).
- Download a CSV template from the page; keep the header row exactly; one user per row; extra columns "are ignored and not processed".
- Upload then Submit: "validation of the CSV file starts". "If there are errors, you must fix them before you can submit the job." After the run, a **Bulk operation results** page lets you download a results file "that contains the reason for each error".
- Required columns include `Initial password`: the file carries a secret. (Opposite of our rule.)
- Batches: split work that will not finish within the hour.
- Confuses new users: the same page says errors block Submit and also says errors can appear afterwards in a results file; two stages of checking, not explained on the first screen.

### 2.2 Bitwarden import
URL: https://bitwarden.com/help/import-data/ (no date on page; footer 2026).
- Choose a file or paste the text; pick the format first. Limits listed (40,000 items, 2,000 folders).
- A limit breach gives an "Import error"; "No data is added to your vault when an import is rejected." No preview, no dry run. "Imports don't check for duplicates": importing the same file twice creates duplicates.
- Confuses: the page does not say whether other rows import when one row's field is too long.

### 2.3 Postman import
URL: https://learning.postman.com/docs/getting-started/importing-and-exporting/importing-data/ (docs "Latest (v12)", no date).
- Paste raw text, choose a file, or give a link. For cURL, an "Imports as" summary is shown before you confirm; for OpenAPI, "View Import Settings". No table of rows. After Import, "Import Complete".
- The page does not say what happens when part of a file is invalid.

### 2.4 Okta, import users from CSV
URL: https://help.okta.com/en-us/content/topics/users-groups-profiles/usgp-import-users-csv.htm (no date on page).
- Upload triggers a format check; then a summary of new, uploaded, unchanged users and users with errors; a Download link gives an error report. Next, choose an activation option, then Import Users.
- The page does not say whether valid rows import when others fail. Support articles (search results only, titles read, pages not opened, `[unverified]`) show a bare "Failed to upload row" error and a case of 3,500 users with 177 failed, which suggests partial imports happen.
- Confuses: "Failed to upload row" with no reason.

### 2.5 1Password import
URL: https://support.1password.com/import/ (published 2026-11-04).
- Choose a file, pick the account, Import. No preview, no skip report described.

### 2.6 Stripe (CSV data import, revenue recognition)
URL: https://docs.stripe.com/revenue-recognition/data-import/error-handling (no date on page). Not the product or customer importer (that page was not found: `[unverified]`).
- Download the CSV template from the Dashboard. Errors are named: Empty file, Invalid data (a line), Invalid file, Unknown failure ("Some transactions might not have been imported"). Fix and re-import.
- Useful pattern: file-level errors and line-level errors are separate lists with a "what to do" column.

### 2.7 Not fetched
Terraform plan and apply, GitHub CSV import: `[unverified]`. The hub's remark that plan-then-apply resembles a dry run is a design analogy, not a finding.

### 2.8 What this means for Unravis
Our backend (BL-962) is already stricter and clearer than every page above: dry run by default, one line per entry with a fixed status word, one bad entry never stops the others, the same file twice changes nothing (`already-saved`), the whole file refused when a key looks like a secret. The screen must show all of that on the first look, not hide it.

| Copy | From | Why it fits |
|---|---|---|
| A downloadable example/starter file, kept valid | Entra, Stripe | A first-time investigator should not write JSON from nothing. We can fill the `connection` column from the saved connections (names only). |
| A check step before anything is saved, then a result table with the reason beside each row | Entra, Okta | This is our dry run. |
| A counts line above the table ("27 would be saved, 3 refused") | Okta summary | Gives the one number the owner scans for. |
| Fixed statuses with a "what to do" sentence | Stripe error list | Our statuses already have one sentence each. |
| Running the same list again changes nothing | (counter-example: Bitwarden duplicates) | `already-saved` is not an error. |
| A results file the person can keep | Entra, Okta error report | Copy or download the table as JSON (same as `-o json`). |

| Avoid | From | Why |
|---|---|---|
| A bare "Failed to upload row" | Okta support | Every row says why in plain words. |
| All-or-nothing with no sentence saying so | Bitwarden | We save the valid rows and say it in the button ("Save 27, skip 3"). The only whole-file refusals are a secret-like field, a file that is not valid JSON, an empty file or more than 100 entries. |
| A password column in the template | Entra | The list file never holds a secret. |
| No preview | Bitwarden, 1Password, Postman | Dry run first, always. |
| Duplicates on a second run | Bitwarden | Same name and collection again is `already-saved`. |
| Two stages of checking, explained only in the footnotes | Entra | One check step, one result, one sentence on what is checked and what is not (a dry run does not connect). |

## 3. Access marks: what the products do

### 3.1 GitHub Apps
URLs: https://docs.github.com/en/apps/using-github-apps/authorizing-github-apps and https://docs.github.com/en/apps/using-github-apps/installing-a-github-app-from-a-third-party (no date on either page).
- Authorizing lists three kinds of access: identity, accessible resources, "act on your behalf". Plain limit sentence: the app can only do what both you and the app have permission to do.
- Installing: choose All repositories or Only select repositories (picker), review the requested permissions, then Install, or Request when an organization owner must approve. Organization owners install for the organization; repository admins only within limits; others "submit a request" that notifies the owner.
- Review and revoke at any time (link to another page). Audit log: the actor is the user, with `programmatic_access_type` set to a GitHub App user-to-server token.

### 3.2 Google OAuth, granular consent
URL: https://developers.google.com/identity/protocols/oauth2/resources/granular-permissions (no date on page).
- With more than one non-sign-in scope the user sees per-permission choices and may approve only some. The app must check which scopes were granted and switch off features for denied ones. Request only what each task needs (incremental authorization).

### 3.3 Notion
URL: https://developers.notion.com/docs/authorization (no date; examples use Notion-Version 2026-12-01).
- During authorization the user picks pages in a page picker ("Select pages"). Selecting a parent page grants its children. The user can return to the view later to change access. Each user authorizes individually.

### 3.4 MCP specification
URLs: https://modelcontextprotocol.io/specification/2025-06-18/server/tools and https://modelcontextprotocol.io/specification/2025-06-18/basic/security_best_practices (the second page, as served on 2026-12-08, links to the 2025-11-25 authorization text).
- Tools: "there SHOULD always be a human in the loop with the ability to deny tool invocations"; applications SHOULD show which tools are exposed to the model, show a clear visual indicator when a tool runs, and ask for confirmation. Clients SHOULD log tool usage.
- Consent page MUST name the requesting client, list the specific scopes, show the redirect URI, resist CSRF and clickjacking. A consent cookie that skips the screen is the confused-deputy attack.
- Scope minimization: start from minimal read scopes; avoid wildcard scopes; log elevation events.

### 3.5 Claude custom connectors
URL: https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp (no date on page; claims about plans: Team owners only; Enterprise owners and custom roles; Pro and Max add to their own account).
- Members connect individually after an owner adds the connector. Tool approval requests offer "Allow always"; the page warns to use it only for trusted servers. Tools can be disabled per conversation. Connectors are not verified; read the requested permissions.

### 3.6 Not fetched
Slack app install (the old URL redirected to a 404 page), ChatGPT connectors: `[unverified]`.

### 3.7 What this means for Unravis
| Copy | From | Why it fits |
|---|---|---|
| One plain sentence saying what the reader can and cannot do ("only the reads you tick, only this database and collection, never a password or a record's text") | GitHub "only what both can do"; MCP "show which tools are exposed" | The agent's reach is fixed by the mark. |
| Per-permission choices, nothing pre-ticked | Google granular consent; MCP scope minimization | The eight typed reads are listed one by one. |
| A scoped picker (this database, this collection) instead of "everything" | GitHub "Only select repositories", Notion page picker | The mark already binds one database and collection. |
| Only an administrator can grant | GitHub org owners; Claude Team owners | The Keeper refuses anyone else. |
| A visible state on the list and one place to see all grants | GitHub installed apps list; MCP "UI that makes clear which tools are exposed" | A chip on the connection card, one list. |
| Who and when afterwards | GitHub audit log actor | The Keeper logs the SID; the screen shows date and change number. |

| Avoid | From | Why |
|---|---|---|
| "Allow always" style one-click broad grant | Claude connector approvals | The grant is a typed, per-source decision made by an administrator. |
| Remembered consent that skips the screen | MCP confused deputy | No remembered consent: every change is a fresh administrator action. |
| Everything pre-ticked, or one wildcard | MCP scope minimization | Nothing is pre-ticked. |
| A switch the granted party can reach | (design rule of BL-1007) | The agent must not be able to set its own access. |

## 4. Gaps this pass could not close
- Terraform, GitHub CSV import, Slack, ChatGPT: not fetched.
- Okta and Stripe product/customer importers: partial-import behaviour not on a primary page.
- None of the pages shows a "dry-run table with a status column" as such; ours is a design from our own CLI, supported only in part (Entra results file, Okta summary, Stripe error list).
