# Flow map and one consistent set-up flow (create, edit, add later)

Date: 2026-12-02. Screen type: a "where do I start" page that lists the jobs in one product, plus the same setup step reused when creating, editing and adding later.

Brief: the owner asked why two Blackbox pop-ups differ, wants one end to end flow for creating and editing a Blackbox and for what a case does, and found the SQL step looked broken.

What similar tools do (from the vendors' public documentation as known; not re-fetched on the day):

- **Grafana**: "Connections" has one "Add new connection" list; the same data source page is used to add and to edit, and "Save & test" is on that page. Editing never looks like a different screen from adding. [Grafana connections](https://grafana.com/docs/grafana/latest/datasources/)
- **Datadog integrations and Azure portal resource pages**: a left list of "what you can set up" with state (installed, not installed) and the same panel for install and configure. Remote or agentless targets show a short "what you need to do on that side" note instead of a button that does nothing.
- **Stripe and GitHub "get started" pages**: a short list of jobs as buttons, grouped (create, connect, manage), not a manual. Each job opens the real screen.
- **Notion and Linear onboarding checklists**: one line per job, a state mark, one next step. Long explanations sit behind a "?".

Principles used (low cognitive load, ADHD friendly):

- Start page = jobs, grouped, as buttons. Under 60 words. No paragraph before the first button.
- One setup step is shared by create, edit and add later. Where a place cannot do something (another server), the screen says so in one sentence on the row, never a missing button with no reason.
- A "Why you see this" line on each pop-up answers "why is this one different from the other?" in plain words and links to the rule table.
- State is a word plus a shape (tick, cross, open circle, dash), never colour alone.
- The rule table and flow map are read-first pages, not the first thing a person must read to use the screen.
- Words that mean two things (SQL Server as a case data source, SQL Server as a recorder collector) are explained once next to the tile.
