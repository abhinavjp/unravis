# Server details: build contract (BL-1325)

Approved by the owner on 2026-12-24 (cmsg_01VVUHoHEyyvssnDwyqE3iAc3xjCVwh7NCryzRNNTRjsNx) through the four-question round in
`docs/prototypes/server-details/approval-round.html`: PLACE next to "Open charts"; NAME "Server details"; SCOPE "show the current
setup and then, below, have a scalable changes section"; BUILD.

- Container: a modal pop-up over the status window. Esc and Close leave it; the status window stays.
- Head: "Server details", the Blackbox name, "Read once an hour", the time of the last reading, Refresh.
- "Show changes from": Last 24 hours (default), Last 7 days.
- A warning line when Windows is waiting for a restart.
- "Current setup": Windows, IIS, .NET, SQL Server, time zone, last restart; services; certificates; Windows updates (folded),
  and the item counts of scheduled tasks, firewall rules, DNS servers, IIS addresses and IIS app pools.
- "What changed", below it: newest first, grouped by day, filtered by kind, 20 at a time with "Show n more".
- States: loading, read failed with "Try again", no reading in the window, one reading (nothing to compare), no changes.
- Not on the screen: watched paths, certificate subjects, which scheduled task or firewall rule changed (not recorded).

Prototype file: `docs/prototypes/server-details/approval-round.html`
