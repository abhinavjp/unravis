# Research B-sql-deadlocks-and-plans (hub battle 23)

> Source: Runner Hub research battle 23, 8 Dec 2026. Two Claude researchers and a Claude judge, hub web evidence (search snippets, not full pages). Hub confidence: **low**. Complete: true; grounded: true. Cost about $0.168 (estimated). Treat every claim as a lead to check against the primary page; anything marked [unverified] stays unverified. Hub output is never trusted without checking (owner rule 2026-11-19).

## Question

How do comparable tools show SQL Server deadlocks, query plan changes and top statements over time? Cover SQL Server Management Studio and Query Store (regressed queries, plan changes), Extended Events system_health deadlock graphs, Redgate SQL Monitor, SolarWinds DPA, SentryOne / SQL Sentry, Datadog Database Monitoring, Azure SQL Intelligent Insights, Percona PMM (for comparison). Specifically: deadlock markers on a timeline, a Top statements panel (query hash, object name, delta per interval, plan hash changed marker), how tools avoid showing query text by default, privacy and permissions (VIEW SERVER STATE, least privilege), and how they order by delta versus by total. What do the vendor docs say about overhead of collecting these? Primary sources only (vendor docs, product docs, specs, source code); cite each claim with a URL; mark anything you cannot verify as [unverified]; give product versions and dates. Today is 2026-12-08. Context: a Windows server flight recorder called Unravis draws Perfmon-style charts (Blackbox charts) for an investigator who is a first-time reader; answer for how comparable tools do it so we can copy what works and avoid what confuses. For each tool say: what is shown, which chart type, what the first screen says in plain words, how gaps and 'no data' are shown, and one thing that confuses new users.

## Judge synthesis

# How comparable tools show SQL Server deadlocks, plan changes and top statements: final merged document for Unravis Blackbox charts

Date: 2026-12-08.

## 0. Status and evidence limits

- **The primary-sources-only bar is not met.** Across all stages, the only vendor-published page is [6], a Redgate article. Everything else is a blog, listicle or comparison page ([1]–[5], [7], [8]).
- **No Microsoft Learn page, vendor product doc, spec or source code was retrieved.** Stage 1 and Stage 2 both say this. I did not fetch any in this merge, so I can't fill the gap.
- **All product versions and doc dates are [unverified].** No source gives any.
- **Nothing is sourced for these tools:** SolarWinds DPA, Datadog DBM, Azure SQL Intelligent Insights, Percona PMM. SQL Sentry is only named, in [4].
- **Nothing is sourced for these topics:** collection overhead, `VIEW SERVER STATE` and least privilege, default sort order, and query-text handling.
- **Where the stages disagree.** Stage 2 corrected Stage 1 in three ways, and I side with Stage 2 on each:
  - [3] is a blog describing Redgate, not a Redgate doc. Its "confirmed design choice" is therefore secondary-sourced.
  - [4] is opinion, so it is not evidence of any screen.
  - The "zero / collector off / rolled off" idea is a design requirement, not a finding.
- **Dropped.** Stage 2 removed [9]–[13] (website page structure, irrelevant). I agree.
- **Origin of claims.** Each claim below is tagged with the stage and section it came from (S1 = Stage 1, S2 = Stage 2). I could only see Stage 1's closing sections 7–8 and its source list, because the rest was trimmed. Tags for Stage 1 are limited to those.

## 1. What the evidence supports

| Claim | Source | Type | From |
|---|---|---|---|
| `system_health` Extended Events records detected deadlocks with graphs by default. | [1] | Secondary | S2 §1 |
| Monitoring tools commonly advertise deadlock graph capture, query and wait analysis, and a pre-tuned alert catalogue. | [2] | Secondary | S2 §1 |
| Redgate's query history graph marks a plan change on the duration timeline. | [3] | Secondary | S2 §1 |
| Redgate Monitor's Top queries tab shows the plan handle for the statements involved in a deadlock. | [6] | Vendor article | S2 §1 |
| Redgate Monitor has performance data graphs. | [6] | Vendor article | S2 §1 |
| Tools offer deadlock diagnostics, configurable alerts, a browser portal, and views of active and completed queries. | [5] | Secondary | S2 §1 |
| Some tools alert on deadlocks and let you jump from the alert to the related event details. | [8] | Secondary | S2 §1 |
| ApexSQL Monitor detects blocking and deadlocks. It is not in the requested list. | [7] | Secondary | S2 §1 |
| Redgate Monitor and SQL Sentry are named as dedicated SQL Server tools. This is opinion. | [4] | Secondary | S2 §1 |

Takeaways (S2 §1):
- A discrete marker sits on a continuous duration line [3].
- A deadlock links to the statements and plans involved [6].
- An alert links to the event details [8].

## 2. Per-tool summary

Fields: what is shown, chart type, first-screen message, gaps and "no data", one confusing thing. Everything is [unverified] unless cited. All of it is from S2 §2.

### SSMS and Query Store
- **What is shown:** "Regressed Queries" and "Top Resource Consuming Queries" reports, and per-query plan comparison. [unverified]
- **Chart type:** A bar chart of top queries by a chosen metric. A scatter or line plot of plans per query over time, one dot per plan. [unverified]
- **First screen in plain words:** "Here are the queries that got slower, ranked, and the plans they used." This is a paraphrase. [unverified]
- **Gaps and no data:** Data exists only within the retention window and capture mode. Intervals with no executions are empty. [unverified]
- **Confusing:** The metric and statistic dropdowns re-rank silently. Several plan IDs for one query look like an error. [unverified]

### Extended Events `system_health` deadlock graphs
- **What is shown:** The session captures a deadlock graph as XML by default [1]. SSMS can render it as a diagram of processes, resources and the victim. [unverified]
- **Chart type:** No timeline. An event list plus a node-and-edge diagram. [unverified]
- **First screen:** A list of XML events with no plain-language summary. [unverified]
- **Gaps:** The session writes to a ring buffer and size-limited files, so old deadlocks roll off. An empty list can't be told from "rolled off". [unverified]
- **Confusing:** The victim and the owner/waiter arrows are easy to misread. [unverified]

### Redgate SQL Monitor
- **What is shown:** A query history graph with a plan-change marker on the duration timeline [3]. Performance data graphs [6]. For deadlocks, a Top queries tab that gives the plan handle for the statements involved [6].
- **Chart type:** Duration line chart with a plan-change marker [3]. A deadlock-to-statement link via plan handle [6].
- **First screen:** [unverified]
- **Gaps and no data:** [unverified]
- **Confusing:** A plan handle is not a friendly identifier. Whether Redgate explains it is [unverified]. This is an inference from [6].

### SolarWinds DPA, SentryOne / SQL Sentry, Datadog DBM, Azure SQL Intelligent Insights, Percona PMM
- SQL Sentry is named as a dedicated SQL Server tool [4]. No source describes its screens.
- Impressions, all [unverified]:
  - **DPA:** wait-time centric, with stacked waits by statement.
  - **SQL Sentry:** a dashboard with event and deadlock markers.
  - **Datadog DBM:** query samples and normalized metrics grouped by a query signature.
  - **Intelligent Insights:** a diagnostics log of detected issues.
  - **PMM:** Query Analytics was built for MySQL and PostgreSQL. Whether it supports SQL Server at all is open.
- "First screen", "gaps" and "confusing" for these tools can't be filled honestly.

## 3. Patterns worth copying (design inferences, not findings)

From S2 §3 and S1 §7.
1. **Discrete markers on a continuous line.** Plan changes are markers on a duration timeline [3]. Deadlocks can use the same pattern, as a tick that opens the graph. An alert-to-detail jump is described in [8].
2. **Deadlock-to-statement link.** Redgate links via plan handle [6]. Unravis should show query hash and object name instead, which read better to a first-time reader. This is an inference.
3. **Top statements as a table beside the chart.** Suggested columns: query hash, object name, delta per interval, plan-hash-changed flag. This is a design proposal.
4. **Query text hidden by default.** Show hash and object name first, and reveal text on click. This is a Unravis proposal. How other tools handle it is [unverified].
5. **Order by delta, with total available.** Delta shows what changed, and total shows what is big. Label the sort column plainly. The tools' real defaults are [unverified].
6. **Distinguish four "no data" states:** zero, collector off, permission missing, rolled off. This is a requirement. No source shows any tool doing it.

## 4. Things that confuse first-time readers

All are hypotheses to test with real readers. All are [unverified] (S2 §4):
- Several plan IDs or hashes per query, with no note that this is normal.
- A ranking metric that changes silently with a dropdown.
- Raw XML, or a deadlock diagram, with no sentence saying who lost.
- Empty charts with no reason given.
- Opaque identifiers such as plan handles (inference from [6]).

## 5. Privacy and permissions

From S2 §5.
- No source covers `VIEW SERVER STATE`, `VIEW DATABASE STATE` or least-privilege setups for any tool. The exact permission names for Query Store and Extended Events are [unverified]. Check Microsoft Learn before shipping.
- Query text can contain literals such as names and IDs. That is the reason to hide it by default. This is reasoning, not a cited fact.
- For Unravis:
  - Document the exact permissions.
  - Show a "permission missing" state that is distinct from "no data".

## 6. Overhead of collection

From S2 §6.
- No supplied source states collection overhead, so I give no figures.
- To verify in vendor docs: Query Store capture mode and flush interval, `system_health` session cost, and each product's polling interval.
- Until verified, Unravis should read from existing stores (Query Store and `system_health`) rather than add a new trace. This is a design preference, not a finding.

## 7. Recommendation

From S2 §7 and S1 §7. All five items are design choices. Only the marker pattern in item 1 and the deadlock link have support, and it is secondary or vendor-article support [3][6].
1. Use a duration line with discrete markers for plan change and deadlock [3], with a deadlock-to-statement link [6].
2. Put a Top statements table beside it, identified by query hash and object name, with query text behind a click.
3. Sort by delta by default, with a visible toggle for total.
4. Make the first screen one plain sentence, such as "2 deadlocks and 1 plan change in the last hour".
5. Show distinct "no data" reasons: collector off, permission missing, rolled off, or zero.

## 8. Open items before this can be called primary-sourced

From S1 §8 and S2 §8. Fetch these pages and record each product's version and doc date:
- **Microsoft Learn:** Query Store (regressed queries, plan changes, capture mode, performance impact), the `system_health` session, and the permissions pages.
- **Redgate Monitor:** versioned product docs. [6] is an article.
- **SolarWinds DPA, SQL Sentry, Datadog DBM** (SQL Server setup and permissions), **Azure SQL Intelligent Insights**, and **Percona PMM** (SQL Server support).
- **For each vendor:** the overhead statement, default sort, and query-text handling.

## Sources

[1] https://codewithsql.com/sql-tools/best-sql-server-monitoring-tools (secondary)
[2] https://chat2db.ai/resources/blog/best-sql-server-monitoring-tools-2026 (secondary)
[3] https://kerteszmihaly.com/sql-server/best-tools-for-tracking-sql-server-query-plan-regressions (secondary blog about Redgate)
[4] https://kerteszmihaly.com/sql-server/best-sql-server-monitoring-tools (secondary, opinion)
[5] https://www.dash0.com/comparisons/sql-server-monitoring-tools (secondary; Dash0 is a competing vendor)
[6] https://www.red-gate.com/products/redgate-monitor/resources/articles/monitor-sql-deadlock/ (Redgate article, the only vendor page)
[7] https://worldmetrics.org/best/deadlock-software/ (secondary)
[8] https://zipdo.co/best/deadlock-software/ (secondary)

## Sources the hub cited

- {"n":1,"title":"Best SQL Server Monitoring Tools: Free and Paid (2026)","url":"https://codewithsql.com/sql-tools/best-sql-server-monitoring-tools","snippet":"The <strong>system</strong>_<strong>health Extended Events</strong> session records detected deadlocks with their graphs by default."}
- {"n":2,"title":"Top 10 SQL Server Monitoring Tools in 2026 – Chat2DB","url":"https://chat2db.ai/resources/blog/best-sql-server-monitoring-tools-2026","snippet":"…deep query and wait analysis, <strong>deadlock graph capture</strong>, and an alert catalogue that ships already tuned to things SQL Server DBAs…"}
- {"n":3,"title":"Best Tools for Tracking SQL Server Query Plan Regressions","url":"https://kerteszmihaly.com/sql-server/best-tools-for-tracking-sql-server-query-plan-regressions","snippet":"<strong>Redgate’s query</strong> history graph marks a <strong>plan change</strong> on the duration timeline."}
- {"n":4,"title":"Best SQL Server Monitoring Tools Compared - Kertesz Mihaly","url":"https://kerteszmihaly.com/sql-server/best-sql-server-monitoring-tools","snippet":"Dedicated SQL Server tools such as <strong>Redgate Monitor, SQL Sentry</strong>, IDERA SQL Diagnostic Manager, and Quest Foglight are usually the strongest fit when…"}
- {"n":5,"title":"6 Best SQL Server Monitoring Tools in 2026 · Dash0","url":"https://www.dash0.com/comparisons/sql-server-monitoring-tools","snippet":"…active and completed queries. <strong>Deadlock diagnostics</strong>, configurable alerts, and a browser portal give specialists more to work with than…"}
- {"n":6,"title":"What are SQL Server Deadlocks & How Do You Fix Them | Redgate - Redgate Software","url":"https://www.red-gate.com/products/redgate-monitor/resources/articles/monitor-sql-deadlock/","snippet":"Figure 5 – Redgate Monitor&#x27;s performance data graphs · <strong>The Top queries tab will reveal the plan handle for the statements involved in the deadlock, so</strong>…"}
- {"n":7,"title":"Best Deadlock Software (2026)","url":"https://worldmetrics.org/best/deadlock-software/","snippet":"ApexSQL Monitor detects <strong>SQL Server</strong> performance issues, blocking, and <strong>deadlocks</strong>."}
- {"n":8,"title":"Top 10 Best Deadlock Software (2026 Comparison)","url":"https://zipdo.co/best/deadlock-software/","snippet":"…locking problems, including <strong>deadlock alerting based on captured event details and the ability to jump from an alert to the related</strong>…"}
- {"n":9,"title":"You need 5 pages. Here's what they are. | Before They Buy #009","url":"https://gobofu.com/podcast/the-5-pages-you-need","snippet":"The five pages: <strong>Use case page</strong> — does this work for my situation? (e.g. &quot;for marketing agencies&quot;)"}
- {"n":10,"title":"The 5 Pages Every Website Needs - HostGator","url":"https://www.hostgator.com/blog/pages-every-website-needs/","snippet":"The Slack <strong>blog</strong> coincides with the brand’s mission to be a collaboration hub."}
- {"n":11,"title":"10 Great Examples of Comparison Blog Articles and Content","url":"https://www.impactplus.com/learn/comparison-business-blog-examples","snippet":"<strong>Comparison articles are articles</strong> that directly compare alternative products, services, or solutions to help potential customers…"}
- {"n":12,"title":"12 Pages Every Website Must Have - KnownHost","url":"https://www.knownhost.com/blog/12-pages-every-website-must-have/","snippet":"<strong>Blog</strong> Page – A website blog page is a section dedicated to publishing <strong>articles</strong>, posts, or updates on various topics related to the website…"}
- {"n":13,"title":"Which Pages Should Your 5 Page Website Have?","url":"https://www.louiswebsdale.co.uk/blog/what-pages-should-your-5-page-website-have/","snippet":"<strong>About Page and Blog Page</strong>, giving you an equal mix of content about you, your story and the products/services that you offer."}
