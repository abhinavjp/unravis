# Research: capture more or less, per card (Open status screen)

Date: 2026-12-03. Read-only research. Owner question: "Can I change the recorder settings, capture more or less, for each card?" No new collector or agent is proposed.

## A. What exists today (repo)

Key: **UI** = a screen changes it. **API** = the Go settings or CLI take it, no screen. **None** = no such knob.

| Card | Knob | State | Where |
|---|---|---|---|
| Recorder | Sample interval 5/15/30/60 s (one for the whole recorder) | UI | `config.go:237,371-375`; `BlackboxSettings.svelte:24-26`; `StepRecord.svelte:22-25` |
| Recorder | Preset Recommended / Light / Custom (three tick boxes + three collector rows) | UI (wizard only) | `StepRecord.svelte:21-24`; `blackboxWizard.ts:459-466` |
| Recorder | Process list, log catalogue, log copy on snapshot | UI | `config.go:56-66`; `BlackboxSettings.svelte:28-36` |
| Recorder | Single source on/off by catalogue id, and "run every N s" (5..3600, a multiple of the interval) | API (CLI `config set <id> on\|off --every`); UI only sends `on`, never `everySec` | `catalogue.go:101-135,149`; `configchange.go:22-23`; `blackbox.ts:287` |
| Recorder | Watched app pools and services | UI | `config.go:228`; `BlackboxSettings.svelte:37-39` |
| Recorder | Self-throttle: recorder slows its optional groups 15, 30, 60 s on its own when over 1% CPU or 32 MB heap | Automatic, no knob | `budget.go:8-23` |
| SQL | Profile standard / everything / deep, extra checks, query text (deep only) and its size cap | UI in the wizard (profile, query text); extras and size cap API-only (CLI `sql.profile`, `sql.extras`, `sql.queryText`) | `config.go:160-181`; `StepSql.svelte:45-55`; `configchange.go:28-30` |
| SQL | How often SQL is read | None (fixed 15 s, 60 s when demoted; extras 30 s to daily, set in code) | `bbsql/backoff.go:18-20`; `extras.go:60-66` |
| SQL | SQL Server counters in Windows (`sql.host`), ERRORLOG (`sql.errlog`) on/off | API | `catalogue.go:69-70` |
| Redis | Profile standard / everything; Slowlog, Latency, Clients rows; slow-command arguments; port | UI in the wizard (the "Custom" choice is disabled, rows tick by hand) | `redis.go:36-48`; `StepRedis.svelte:17-29`; `blackbox.ts:283` |
| Redis | Whole source on/off, every N s | API | `catalogue.go:48` |
| MongoDB | Profile standard / everything; Ops row; Slow row; port | API only (no wizard step, no card control; the TS type lacks `profile`) | `mongo_settings.go:29-37`; `blackbox.ts:285` |
| MongoDB | Source on/off, every N s (`mongo.status`, `mongo.ops`, `mongo.slow`) | API | `catalogue.go:49-52` |
| Disk space | "Keep this much disk free" 1-50% (recorder pauses and records a `disk-low` gap below it; cannot be turned off) | UI | `config.go:240,382`; `BlackboxSettings.svelte:47`; `StepKeep.svelte:96-119`; `sample.go:162` |
| Disk space | Disk, CPU, network and memory-pressure counters | None, always on | `catalogue.go:57-58` |
| Gaps | Gap threshold (late = more than 3 intervals; restart = more than 1.5) | None, fixed in code. Only the sample interval moves it indirectly | `sample.go:15,176` |
| Time zone | Zone the recorder uses | None. Samples and files are UTC | `manifest.go:35` |
| Time zone | Server's zone is recorded as a fact (`host.facts`, hourly); can be switched off | API | `facts.go:53`; `catalogue.go:54` |
| Time zone | Zone the screens show times in (London default, Dublin, UTC, India, Sydney, this PC) | UI, per browser, not a recorder setting | `timeZone.svelte.ts:12-31` |
| Files | Keep days 1-365, size cap 0.1-10000 GB, folder (housekeeping cannot be turned off) | UI | `config.go:238-239,376-381`; `BlackboxSettings.svelte:40-53`; `StepKeep.svelte:8-119` |
| Files | Log folders (max 20), file-path list, crash-dump list, extra counters | UI (log folders), API (the rest) | `config.go:394`; `catalogue.go:55,62`; `BlackboxSettings.svelte:62` |

Plain summary: the recorder interval, keep days, size cap and free-space floor are real, validated and on a screen. SQL and Redis detail levels exist, but only inside the first-run wizard. MongoDB detail, per-source frequency and per-card editing after install are API-only. Gap threshold and recorder time zone do not exist. The screen "Apply settings on this PC" (`BlackboxPanel.svelte`, `/api/blackbox/this-pc/apply`) is the one route that saves settings after install, and it shows no SQL, Redis or Mongo choices.

## B. How similar tools do it (web)

| Tool | Pattern | Source |
|---|---|---|
| Datadog Agent | One interval per check, in that check's own config (`min_collection_interval`, default 15 s); a slow check is skipped, not queued | [write agent check](https://docs.datadoghq.com/developers/custom_checks/write_agent_check/) |
| Grafana Alloy | One `scrape_interval` per scrape job, default 60 s | [prometheus.scrape](https://grafana.com/docs/alloy/latest/reference/components/prometheus/prometheus.scrape/) |
| Netdata | Three levels: global `update every`, per plugin, per collector; a collector cannot go faster than the global floor. Its own guide says "2 s halves CPU" and suggests 5-10 s to save more | [performance guide](https://docs.netdata.cloud/docs/performance) |
| OpenTelemetry host metrics | `collection_interval` default 1 m; each scraper on or off; single metrics on or off inside a scraper | [hostmetrics receiver](https://pkg.go.dev/github.com/open-telemetry/opentelemetry-collector-contrib/receiver/hostmetricsreceiver@v0.99.0) |
| Windows Performance Monitor | Sample interval (default 15 s), stop condition, size cap on the file; the guidance is to lengthen the interval for long captures | [How often should Perfmon sample](https://learn.microsoft.com/en-us/archive/blogs/yongrhee/how-often-should-perfmon-sample) |
| Windows Event Log | Max log size plus one retention choice (overwrite oldest, overwrite older than N days, never overwrite). Warns that "never overwrite" loses new events when full | [Set log retention policy](https://technet.microsoft.com/en-us/library/cc721981) |
| Datadog cost control | The cost warning sits on volume: filtering or aggregating custom metrics at the agent to cut volume | [agent filtering](https://docs.datadoghq.com/metrics/guide/agent-filtering-for-custom-metrics/) |

Patterns that matter:
- **Two or three knobs per source, no more:** on/off and how often; sometimes a detail level. Netdata and OpenTelemetry go deeper (per metric) but only in config files.
- **Global default plus per-source override.** Global interval is the floor; a source may only be slower.
- **Default is the same everywhere** (15 s to 60 s). None of these tools asks a beginner anything first.
- **Presets are rare in the tools themselves.** The nearest are Netdata's "2, 5 or 10 s" advice and Perfmon's "longer interval for long captures". Light / Normal / Detailed is our own pattern, and our wizard already has it (Recommended / Light / Custom).
- **Warnings are about overhead and disk**, in one sentence at the control. Perfmon and Event Log both pair the interval or size with a stated disk cap.

## C. Recommendation for Unravis

**1. Knobs per card, using only what exists (no backend work):**

| Card | Knob |
|---|---|
| Recorder | Detail level preset; sample interval 5/15/30/60 s; process list on/off |
| SQL | Detail: Standard / Everything / Deep, with query text as a separate warned tick inside Deep |
| Redis | Detail: Standard / Everything; the Slowlog, Latency, Clients ticks under "Custom" |
| MongoDB | Detail: Standard / Everything (needs a screen for existing API settings; mark it "needs UI work, no backend") |
| Disk space | "Keep at least N% free" (1-50) |
| Gaps | No control. Say why: "a gap is 3 missed readings; a faster interval finds shorter gaps" |
| Time zone | Only the "show times in" picker (already exists); recorder stays UTC |
| Files | Keep days, size cap |

Needs backend work (flag, do not build): a per-source "read every N s" on the UI path (the API exists; the UI type drops `everySec`); an adjustable gap threshold; SQL read frequency (fixed in code); a recorder time zone.

**2. Presets or numbers?** Presets first, numbers behind "Custom". One recorder-level choice (Light / Normal / Detailed) sets every card's detail level together; each card shows what it chose and lets a person override only that card. Reuse the wizard's wording (Recommended = Normal).

**3. Where it sits.** On each card's detail view, a "How much to record" section under the live figures, with a "Changes apply to the whole Blackbox" line where a setting is global (interval, keep days). One Save per card detail ("Apply settings on this PC"), with the "what will change" list the Apply screen already shows.

**4. Beginner default.** Nothing to decide. Normal is on; the section is closed behind "Change how much is recorded". The card says in one line what it records now ("Every 15 seconds, standard checks, kept 7 days").

**5. Warnings when capturing more** (footprint rule: collecting stays negligible). Show a plain line at the control, not a block: "More detail uses a little more disk and server time. The Blackbox slows itself down if it ever uses more than it should." Show the estimated recordings size and days kept when interval or keep days change. Deep SQL and query text keep their existing warning. The recorder's own throttle (`budget.go`) stays as the backstop; it must never be turned off.

## Decisions for the owner (max 3)

1. **Presets vs numbers.** Recommended: one global Light / Normal / Detailed, plus a per-card override. Alternative: numbers only.
2. **Scope of the first build.** Recommended: only knobs that exist (interval, SQL/Redis/Mongo detail, free space, keep days, size). Alternative: also add per-source frequency and an adjustable gap threshold (needs backend work).
3. **Time zone card.** Recommended: keep it read-only for the recorder (UTC) and show only the "show times in" picker. Alternative: ask for a recorder-side zone (backend work, little value).
