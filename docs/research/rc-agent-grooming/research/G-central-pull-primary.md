# G: Central pull through Salt, primary-source notes (BL-1010, R3)

Written 8 Dec 2026 by the BL-1010 groomer. Every URL below was fetched or searched on 8 Dec 2026. `[unverified]` means a primary page did not say it, or only a community post did. Nothing here was run against a real Salt master.

## 1. What Salt itself offers for moving a file off a minion

| Fact | Source (fetched 8 Dec 2026) | Effect on our design |
|---|---|---|
| `cp.get_file` gets a file FROM the master to the minion (master to minion). It has a `gzip` argument 1 to 9 and the page calls it CPU-intensive. No chunking or resume text. | [salt.modules.cp](https://docs.saltproject.io/en/latest/ref/modules/all/salt.modules.cp.html) | Wrong direction for a pull. Not used. |
| `cp.push` and `cp.push_dir` send a file from the minion UP to the master. Off by default: set `file_recv: True` in the master config and restart. Pushed files get global read permission on the master. | same page | Needs a master config change and leaves a readable copy on the master. Not used now. |
| `file_recv` default `False`; `file_recv_max_size` default `100` (megabytes); `max_event_size` default `1048576` bytes (1 MiB); `timeout` default `5`. | [master configuration](https://docs.saltproject.io/en/latest/ref/configuration/master.html) (first 100,000 characters read; `client_acl` not seen) | `cp.push` has a 100 MB per-file cap by default. A chunk of 192 KiB (`maxChunk`, `internal/remote/saltmaster/saltmaster.go:63`) is well under the 1 MiB event size; base64 adds about a third, still under. |
| `salt -t N`: "the timeout in seconds to wait for replies from the Salt minions", default 5. The page does NOT say whether the job keeps running on a minion that missed the timeout. `--async` prints the job id and exits. `--static` returns all output once. | [salt CLI](https://docs.saltproject.io/en/latest/ref/cli/salt.html) | A missed `-t` is "no answer yet", not "failed" `[unverified: does the minion keep running the job]`. Our retry must treat it that way (see the spec, REQ-040). |
| `salt -b N` (batch) runs the job on N minions at a time, rolling window, `--batch-wait` pauses between. | [batch](https://docs.saltproject.io/en/latest/topics/targeting/batch.html) | We target one exact minion per call by design (`grammar.MinionID`), so we batch in our own code, not with `-b`. |
| `file.seek_read(path, size, offset)` exists (since 2014.1.0). The page documents no return type. `file.read(path, binary=False)` since 2017.7.0. `file.get_hash` does not read the whole file into memory. | [salt.modules.file](https://docs.saltproject.io/en/latest/ref/modules/all/salt.modules.file.html) (first 100,000 characters read) | `seek_read` is a bounded, offset read without PowerShell. Whether it is binary-safe through the JSON return is `[unverified]`. Option for the security review: it could replace `cmd.run` in the ACL (a much smaller grant than "any PowerShell as SYSTEM"). Not planned for the first build. |
| Minion `id` defaults to the system hostname; it can be set by hand; it is cached in a file; `minion_id_lowercase` (default False) and `minion_id_remove_domain` (default False) change generated ids. | [minion configuration](https://docs.saltproject.io/en/latest/ref/configuration/minion.html) (first 100,000 characters read) | The id is not guaranteed to equal the Windows computer name, a fully qualified name or the case a log uses. Matching must stay `importer.HostKey` style (case, spaces, one trailing dot, short name) as BL-979 did. |

Our repo reads a file through `salt <exact id> cmd.run '<PowerShell or dd|base64>' shell=powershell`, one chunk of 128 KiB by default (`saltmaster.go:62-63, 605-629`), so the grant the pull needs is `cmd.run` on that minion. `docs/ops/REMOTE-SALT-SUDOERS.md` says in one sentence what that means: anyone who can run `salt ... cmd.run` can run any PowerShell as SYSTEM on that minion. It also lists `cp.*` under "Never grant". So `cp.push` is excluded by the owner's own rule as well.

## 2. Process priority on the server (low priority read)

[Process.PriorityClass](https://learn.microsoft.com/en-us/dotnet/api/system.diagnostics.process.priorityclass) can be set to `BelowNormal` or `Idle` for a process on the local computer. A PowerShell chunk script can lower its own priority in its first statement. Whether lowering it is allowed for the account the Salt minion runs as, and how much it helps a short-lived script, is `[unverified]` and must be measured on BG-SRV-UK-01 (see the footprint packet). Spawning one PowerShell process per 128 KiB chunk is itself the main server cost; that is a measurement to take, not a number to assume.

## 3. How comparable tools show "keep this host current" and "last pull"

| Tool | What it shows | Source | Status |
|---|---|---|---|
| Elastic Fleet | Agents list sortable by last activity; the agent page shows status, last activity and the last check-in message. Agents check in by long-polling about every 5 minutes. | [Monitor Elastic Agents](https://www.elastic.co/docs/reference/fleet/monitor-elastic-agent) (search result summary; the page itself was not opened) | the "last activity" column pattern is `[unverified]` beyond the search summary |
| Splunk deployment server | Client list with `lastPhoneHomeTime`; admins compare it to a limit (an example uses 15 minutes) to mark a client missing. | community posts found by search, for example [Splunk community thread](https://community.splunk.com/t5/Getting-Data-In/How-do-we-determine-whether-a-forwarder-phoned-home-recently/m-p/359816) | `[unverified]`: community posts, not Splunk documentation |
| Velociraptor 0.75 | An interrupted collection is "resumable": the screen shows how many upload transactions remain and a "Resume Uploads" button. The release notes warn that a resume may not match if the files changed meanwhile. | [0.75 release notes](https://docs.velociraptor.app/blog/2025/2025-08-30-release-notes-0.75) (fetched and read) | verified |

Patterns we copy: one plain "last pulled" time per host with a state word (up to date, behind, running, stopped, never); a "resume point" shown as "N of M files done" for an interrupted pull; a resume that restarts a changed file instead of half-resuming it (already how `pull.copyFile` works, `pull.go:451-454`). Patterns we do not copy: a check-in clock (we pull, nothing checks in), and anything that hides a missed run: a missed pull is shown as "behind", never as up to date.

## 4. What is still unknown and must be measured on BG-SRV-UK-01 (W2)

1. Does a chunk whose `-t` ran out still finish on the minion? (Decides how the retry treats it.)
2. Cost of one chunk on the minion: CPU time of the PowerShell process, at 64 KiB, 128 KiB, 192 KiB.
3. Whether `[System.Diagnostics.Process]::GetCurrentProcess().PriorityClass = 'BelowNormal'` is accepted for the minion's account and changes the cost.
4. Master job-cache growth after 1,000 chunks (open item in `docs/remote/LOG-TRANSFER-RESEARCH.md` section 7).
5. Whether `file.seek_read` returns binary-safe text through `--out=json` (only matters if the security review wants it).
