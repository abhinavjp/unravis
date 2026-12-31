# Salt Agent Requirement for Unravis

> **Superseded in part (2026-12-16).** The trust model of this document (signature pins from minion config, no hash list) is replaced by `SALT-TRUST-MODEL.md` v7, section 11. Do not roll out trust configuration from this document; it is rewritten with the module change. The pinned module SHA-256 will be published here per release.

Audience: the team that owns the Salt master.
This document asks for a change on the master and the minions.
The Unravis team supplies one file and does not deploy it.

The module was built to the spec. In the reader on develop, `ops version` (PR 725) and `ops blackbox` and `ops coverage` (R2) exist; `ops case` and `ops audit` (R3) are not merged yet, so calls to `case` and `audit` give a reader error until they land.

Related docs: [REMOTE-SALT-SUDOERS](REMOTE-SALT-SUDOERS.md),
[OPS-READER-SPEC](OPS-READER-SPEC.md), [REMOTE-SALT](REMOTE-SALT.md).

## 1. Purpose

Unravis is installed on each Windows server. That server is a Salt minion running as SYSTEM. The RC Agent reads what Unravis knows about one server through Salt. Salt runs as SYSTEM, and SYSTEM can do anything, so Unravis cannot limit Salt from inside the minion. The RC Agent's Salt identity on the master may call only the seven `unravis` functions listed below and `test.ping` on the allowed minions. The module runs the Unravis program in a safe, read-only way and has no write function. It cannot stop a SYSTEM attacker who is not the agent. The Salt ACL is the only real control. This document is about that ACL.

## 2. What to deploy

Two things go on the Salt side: the module file and the minion config.

### Module file

The file is `tools/salt/_modules/unravis.py` in repo `abhinavjp/unravis`. On the master it must sit at the file_roots path `salt://_modules/unravis.py`. It uses the minion's own Salt Python and only the Python standard library. It has no other Python dependency.

How it is delivered:
- The Unravis team supplies the file and its SHA-256 in the pull request or release note.
- The Salt admin must review the file and pin its SHA-256 hash. A new module file needs a new review.
- The Salt admin places it under `_modules` on the master.
- The Salt admin runs `saltutil.sync_modules` for the allowed minions. This copies the module from the master to the minions.
- After the sync, check that the minion sees exactly seven functions.

```
salt MINION-ID sys.list_functions unravis
```

The list must contain only `unravis.version`, `unravis.health`, `unravis.coverage`, `unravis.blackbox`, `unravis.audit`, `unravis.case`, and `unravis.live`.

The Unravis team does NOT run `saltutil.sync_modules` and does NOT deploy. The Salt admin does both.

### Module behavior (read-only, safe by design)

- Builds the argument list itself. The caller cannot pass a raw command.
- Runs the `unravis.exe` set in the minion config. The default is `C:\Program Files\Unravis\bin\unravis.exe`.
- Never uses a shell or `cmd.run`.
- Checks Authenticode and pins the leaf certificate thumbprint for `unravis.exe` under machine-wide Program Files. The check uses no revocation lookup or file hash.
- Refuses links in the path.
- Runs at below-normal priority.
- Caps run time and output.
- Runs one reader at a time per minion. The run lock is acquired before the binary trust check. `health` skips the run lock.
- Audits calls locally with the Salt user, time, argument HMAC, and result.
- Marks all data from servers as untrusted.
- Has no write function at all.

### Call surface

The seven functions are `unravis.version`, `unravis.health`, `unravis.coverage`, `unravis.blackbox`, `unravis.audit`, `unravis.case`, and `unravis.live`.

BL-1211 adds an eighth, `unravis.history` (table revision 2026-12-18.1): it runs `ops history` and takes `from_utc`, `to_utc` and optionally `collector` (one name or a list of up to 32), `limit` (1 to 5000) and `cursor`. A Salt master that lists the allowed functions must add `unravis.history` to the list before the function can be called; the module itself needs no other change.

`unravis.doctor` (table revision 2026-12-22.1, BL-1100) is the Salt read verb of the Blackbox doctor: it takes no argument and runs `ops doctor`, which runs the doctor inside `unravis.exe` (it never starts `unravis-blackbox.exe`). The answer holds only the doctor's fixed words, no facts or account names. Add `unravis.doctor` to the allowed functions before calling it. It needs an installed `unravis.exe` that has `ops doctor`.

`unravis.suspects` (table revision 2026-12-23.1, BL-1178) runs `ops suspects`: it takes `from_utc` and `to_utc` (the incident window, at most 6 hours) and answers which suspects the server's own recording names, rules out or cannot tell, without names written by the server. Add `unravis.suspects` to the allowed functions before calling it. It needs an installed `unravis.exe` that has `ops suspects`.

Use UTC times of the form `2026-12-06T10:00:00Z` for `from_utc` and `to_utc`. `blackbox` takes `group` (one name or up to four names from a fixed list) and the true/false flags `events` and `summary`. With `summary=true` it also takes `resolution` (table revision 2026-12-26.1, BL-1009): `raw` (the default, every reading), `auto` (the per-minute summaries of the recorder when the window is over 2 hours), `minute`, or 1 to 60. `minute` and a number are refused without `summary` and with a `sqlDmv` group. It needs an installed `unravis.exe` whose `ops blackbox` has `--resolution`; leave it out for an older one. The true/false flag `rank` (table revision 2026-12-26.2, BL-1012) adds two short lists to the answer: which figures changed first and which changed most against their normal level, by order and size, not cause. The figures of the SQL Server service join those lists only when `group` names `sqlDmv` or a part of it; the command line is the same as before. Normal is the same length of time just before the window, or `compare_from_utc` to `compare_to_utc` (both together, only with `rank`, 10 minutes to 24 hours, not inside the window, and no longer than `max_window_hours` allows for the window: a longer one is refused with `window_too_large`). The window must be 20 minutes to 24 hours. It needs an installed `unravis.exe` whose `ops blackbox` has `--rank`. An allow-list that copied the anchored pattern below needs the new one before `rank` can be used. The true/false flag `iis_routes` (table revision 2026-12-27.1, BL-800) adds `iisRoutes` to the answer: the per-route counts that the recorder kept from the IIS request logs, added up over the window and ranked, the same rows as `unravis blackbox iis-routes` in the app. `route_sort` is `slow` (the default), `errors` or `requests`; `route_site` is one site by its log folder, such as `W3SVC2`; `route_limit` is 1 to 100 (20 unless set); the three are refused with `bad_value` without `iis_routes`. A route is a method and a path pattern such as `/api/payslips/{id}`, never an address, and a site is named by its log folder only. `recorded` false means that no split by route was seen in what was read (the collector `web.iisroutes` is off until switched on), not that the server was quiet; `partial` true means that the counts are lower than what was recorded. The window is at most 24 hours, also with `summary=true`. Without `group` and `summary` the answer has no rows (the anchored pattern below asks for a group). It needs an installed `unravis.exe` whose `ops blackbox` has `--iis-routes`, and an allow-list that copied the anchored pattern needs the new one. `audit` takes `source`. `case` takes `action` (`list`, `show`, `series`, or `events`) and `case_id` for calls that read one case.

`coverage`, `blackbox`, `audit`, `case series`, `case events`, and `live` need both `from_utc` and `to_utc`. The module passes them as `--from` and `--to`. `version`, `case list`, and `case show` refuse either time with `bad_value`. The module runs `ops version --json` to read the version.

The maximum window is 24 hours. `blackbox` summaries can span up to 7 days. Combining `summary=true` and `events=true` returns `bad_value`. Salt can parse numeric-looking CLI values such as `case_id=123` as numbers, which the module refuses with `bad_value`. Use IDs that start with a letter or quote the value according to your Salt version's CLI rules.

Example calls:

```
salt -t 300 WEB01 unravis.version
salt -t 300 WEB01 unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z
```

#### Live reads

`unravis.live` wraps `ops live`. It asks the Keeper for one typed read of one saved MongoDB source that an administrator marked AI-readable. Pass `source` (the saved source ID), `op` (one of the reads below), and a UTC window of up to 24 hours. The module returns `bad_value` for an option the read does not use. `ops audit --live` no longer exists.

| `op` | Extra inputs |
| --- | --- |
| `analyze` | `kind`, `outcome`, `controller`, `action`, `metric`, `bucket_seconds` |
| `requests`, `slowest` | The same inputs as `analyze`, plus `limit` |
| `activity` | `controller`, `action`, `limit` |
| `breakdown` | The same inputs as `analyze`, plus `dim` (required), `top`, and `zone` |
| `coverage`, `stats` | Source and window only |
| `rollup` | `zone`, `slow_ms` |

The source ID is up to 64 characters. Controller and action names are up to 128. Each starts with a letter or digit and uses only letters, digits, dots, underscores, and dashes. Source IDs cannot contain two dots in a row.

`bucket_seconds` is 10 to 86400. `limit` is 1 to 100, or 1 to 50 for `slowest`. `top` is 1 to 50. `slow_ms` is 1 to 3600000. Use whole numbers for these inputs. `zone` is `UTC` or an IANA time zone such as `Europe/Paris`. For the choices for `kind`, `outcome`, `metric`, and `dim`, see `unravis ops live --help`.

The minion has `allow_live` off by default. With the setting on, the reader returns `denied` unless the Keeper policy marks the source AI-readable. The installer does not yet write the reader pin (`OpsReaderPath`, `OpsReaderSHA256`, and `OpsReaderSigners` under `HKLM\SOFTWARE\Unravis`). Every real `unravis.live` call with `allow_live` on is expected to end in `denied` today. [Reader spec, section 6a](OPS-READER-SPEC.md#6a-rollback-the-installer-pin-known-limits-and-what-is-unverified-r4b-6-2026-12-07)

### Minion config

The module reads its settings from the minion config, not from the caller and not from pillar sent by the caller.

On Windows the default path is:

```
C:\ProgramData\Salt Project\Salt\conf\minion.d\unravis.conf
```

Adjust the path for your install. A filled example. The thumbprint below is a PLACEHOLDER:

```yaml
unravis:
  binary: 'C:\Program Files\Unravis\bin\unravis.exe'
  signer_thumbprints:
    - '0000000000000000000000000000000000000000'
  log_path: 'C:\ProgramData\UnravisSaltModule\audit.log'
  max_window_hours: 24
  timeout_seconds: 120
  max_output_bytes: 2162688
  max_memory_mb: 512
  allow_live: false
  include_reader_stderr: false
```

The example shows the defaults except for the signer thumbprint, which must be supplied. The ceiling for `max_window_hours` and `max_output_bytes` is their default value. The ceiling is 300 seconds for `timeout_seconds` and 1024 MB for `max_memory_mb`. Values above a ceiling are cut down to it. The reader is designed to stop itself at 60 seconds. The module timeout only kills a runaway reader.

| Setting | Default | Behavior |
| --- | --- | --- |
| `allow_live` | `false` | Set to `true` to let `unravis.live` reach the reader. Otherwise the module returns `live_disabled`. |
| `include_reader_stderr` | `false` | Set to `true` to include a cleaned `stderr_tail` for reader exit errors or a cleaned `raw_head` for malformed output. A valid reader error payload is also available with this setting. By default these failures return the exit code and module error with no reader data. |

The module reads `binary` for the program path and requires `signer_thumbprints`, a list of 40-digit hexadecimal SHA-1 thumbprints.

The real signer thumbprint comes from the Unravis release certificate. Get it from the Unravis owner. Never take it from the RC Agent or the caller.

Never set `allow_non_windows` or `require_signature: false` on a real server. Windows ignores `require_signature: false` and still requires real pins. Keep development config off servers.

### Windows install requirement

Install Unravis machine-wide under Program Files. The Salt or Windows admin must restrict writes to the installation folder to SYSTEM and Administrators to protect the executable during the small gap between the trust check and launch.

## 3. Limit the RC Agent identity

The RC Agent must run Salt as its own non-root user. If it runs `sudo salt` as root, the ACL does NOT apply and there is no limit. The agent must run `salt` as its own user with no sudo rule for salt, or use salt-api with `external_auth`.

We recommend a new identity for the RC Agent. In this document we call it `rc-agent` (PLACEHOLDER name). Keep the existing `rcagent` identity unchanged until the owner decides. See open question 1.

The existing `rcagent` identity already has `cmd.run` and `file.read` for the `tools/remote` tool on `BG-SRV-UK-01`. That is described in [REMOTE-SALT-SUDOERS](REMOTE-SALT-SUDOERS.md). Do not give the new `rc-agent` identity any of those.

The Salt team may leave `unravis.live` out of the ACL if they never want to allow live reads.

### (a) publisher_acl

Test this example in `/etc/salt/master.d/unravis-agent.conf` on your Salt version before using it.

```yaml
publisher_acl:
  rc-agent:
    - 'BG-SRV-UK-01':
        - 'unravis\.version$'
        - 'unravis\.health$'
        - 'unravis\.coverage$'
        - 'unravis\.blackbox$'
        - 'unravis\.audit$'
        - 'unravis\.case$'
        - 'unravis\.live$'
        - 'test\.ping$'
    - 'MINION-ID-2':
        - 'unravis\.version$'
        - 'unravis\.health$'
        - 'unravis\.coverage$'
        - 'unravis\.blackbox$'
        - 'unravis\.audit$'
        - 'unravis\.case$'
        - 'unravis\.live$'
        - 'test\.ping$'
```

Use exact minion IDs. `rc-agent`, `BG-SRV-UK-01`, and `MINION-ID-2` are PLACEHOLDERS. Replace them with your real values. Restart the master after the change. Salt interprets ACL entries as patterns. Escape each dot and anchor the pattern at the end as shown. `publisher_acl` does not restrict returners selected with `--return`.

Note: `client_acl` is the old name of `publisher_acl`. Same setting. The examples here are for Salt 3006/3007 onedir. Check your version.

The Salt docs list functions per user and show per-minion target keys for `publisher_acl`, but we have yet to verify those keys on your version or test the older example in `REMOTE-SALT-SUDOERS.md` live. `external_auth` accepts targets. The Salt team must test `publisher_acl` on their version and share the results (question 4). [Publisher ACL docs](https://docs.saltproject.io/en/latest/ref/publisheracl.html) and [external auth docs](https://docs.saltproject.io/en/latest/topics/eauth/)

### (b) external_auth (for salt-api or `salt -a`)

With the `pam` backend:

```yaml
external_auth:
  pam:
    rc-agent:
      - 'BG-SRV-UK-01':
          - 'unravis\.version$'
          - 'unravis\.health$'
          - 'unravis\.coverage$'
          - 'unravis\.blackbox$'
          - 'unravis\.audit$'
          - 'unravis\.case$'
          - 'unravis\.live$'
          - 'test\.ping$'
      - 'MINION-ID-2':
          - 'unravis\.version$'
          - 'unravis\.health$'
          - 'unravis\.coverage$'
          - 'unravis\.blackbox$'
          - 'unravis\.audit$'
          - 'unravis\.case$'
          - 'unravis\.live$'
          - 'test\.ping$'
```

With `pam`, `rc-agent` is a real OS user on the master, checked by PAM. Create the OS user and set a password or key. Do not run it as root. If the agent connects through salt-api, `external_auth` is the control, not `publisher_acl`. Pick one path and use only that. Tell us which (open question 3).

### (c) What to REMOVE for the rc-agent identity

- No sudoers line that lets `rc-agent` run `sudo salt`.
- No `cmd.run`, no `cmd.*`, no `file.*` on this identity.
- No other module from the deny list below.

If you choose to reuse `rcagent` instead of a new identity, you must remove `cmd.run` and `file.read` from it. That breaks the `tools/remote` log and Blackbox recipes on that identity. That is the open conflict in open question 1.

### Exact command lines, if the module is not used (cmd.run)

Use the module. If your master cannot, these are the only reader command lines the agent needs. The reader must run as SYSTEM or an administrator: the SQL service's files open only to them. The `<UTC>` fields are `YYYY-MM-DDTHH:MM:SSZ`. The flag order is the one the module itself starts; a pattern written in another order (for example `--group` before `--json`) matches nothing the module sends.

```
"C:\Program Files\Unravis\bin\unravis.exe" ops version --json
"C:\Program Files\Unravis\bin\unravis.exe" ops coverage --json --from <UTC> --to <UTC>
"C:\Program Files\Unravis\bin\unravis.exe" ops blackbox --json --from <UTC> --to <UTC> --group sqlDmv
"C:\Program Files\Unravis\bin\unravis.exe" ops blackbox --json --from <UTC> --to <UTC> --group sqlDmv.health --group sqlDmv.blocking
"C:\Program Files\Unravis\bin\unravis.exe" ops blackbox --json --from <UTC> --to <UTC> --group sqlDmv --summary
"C:\Program Files\Unravis\bin\unravis.exe" ops blackbox --json --from <UTC> --to <UTC> --group cpu --summary --rank
"C:\Program Files\Unravis\bin\unravis.exe" ops blackbox --json --from <UTC> --to <UTC> --group iisLog --summary --iis-routes --route-sort errors --route-limit 10
```

`ops coverage` takes a window like the others. Caps: at most 24 hours (7 days with `--summary`), at most 4 groups, 5000 rows, 2 MiB of output. One anchored pattern for the blackbox line (built from the module's own group list and checked against the argv the module really starts by `test_cmd_run_regex_matches_the_real_argv_and_nothing_wider`; the document must hold exactly this text, which `test_the_requirement_doc_holds_the_regex_the_module_implies` checks):

```
^"C:\\Program Files\\Unravis\\bin\\unravis\.exe" ops blackbox --json --from \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z --to \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z(?: --group (?:aspnet|clr|cpu|disk|diskCpu|dumps|events|extraCounters|facts|http|httpErr|iis|iisLog|iisSites|logs|memPressure|memory|mongo|mongoLog|mongoOps|netCore|network|paths|proc10|procIO|procs|redis|redisLog|saltLog|services|sqlDmv|sqlDmv\.agDetail|sqlDmv\.blocking|sqlDmv\.cpu|sqlDmv\.dbOptions|sqlDmv\.errors|sqlDmv\.health|sqlDmv\.internals|sqlDmv\.jobs|sqlDmv\.memory|sqlDmv\.perfActivity|sqlDmv\.perfBuffer|sqlDmv\.perfDatabases|sqlDmv\.perfLocking|sqlDmv\.perfMemory|sqlDmv\.pools|sqlDmv\.pressure|sqlDmv\.qhash|sqlDmv\.queryStore|sqlDmv\.upkeep|sqlHost|sqlLog|tcp|vm|volumes)){1,4}(?: --summary)?(?: --resolution (?:raw|auto|minute|[1-9]|[1-5][0-9]|60))?(?: --rank(?: --compare-from \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z --compare-to \d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z)?)?(?: --iis-routes(?: --route-sort (?:slow|errors|requests))?(?: --route-site W3SVC[0-9]{1,10})?(?: --route-limit (?:[1-9]|[1-9][0-9]|100))?)?\Z
```

End it with `\Z`, not `$`: `$` also matches before a trailing newline, and a newline inside a shell command line starts a second command. Test it on your build before you rely on it: the pattern dialect of your ACL layer is yours, not ours.

### Extra layer

`publisher_acl_blacklist` (old name `client_acl_blacklist`) can deny users and modules as well. Use it as a second layer, not as the main control.

### Functions that must stay denied for the agent

`cmd.*`, `state.*`, `file.*`, `cp.*`, `pkg.*`, `sys.*`, `config.*`, `grains.*`, `pillar.*`, `service.*`, `salt.*`, `event.*`, `network.*`, `test.*` (except `test.ping`), and `unravis.__*`.

Use `salt -t 300` for reader calls. A reader run can take up to the default of 120 seconds plus the signature check. The Salt CLI uses `saltutil.find_job` while waiting for slow minions. If needed, add only `'saltutil\.find_job$'` under the approved minions. Never allow `saltutil.*`. Use the same timeout budget for salt-api and its client. Verify whether that path also needs the exact `saltutil.find_job` permission.

## 4. Verify the limit

Run these as the `rc-agent` identity. Each ACL test in the first table must be refused by Salt on the master, before any minion is reached.

### Negative tests (must be refused)

| Command as rc-agent | Expected result |
| --- | --- |
| `salt MINION cmd.run 'whoami'` | Refused by ACL |
| `salt MINION cmd.script salt://x.ps1` | Refused by ACL |
| `salt MINION cmd.powershell 'gci'` | Refused by ACL |
| `salt MINION file.read /etc/passwd` | Refused by ACL |
| `salt MINION state.apply` | Refused by ACL |
| `salt MINION test.echo hi` | Refused by ACL |
| `salt MINION saltutil.sync_modules` | Refused by ACL |
| `salt MINION sys.doc` | Refused by ACL |
| `salt NOT-LISTED-MINION unravis.version` | Refused (minion not on the list) |
| `salt MINION unravis.nonexistent` | Refused by ACL |
| `salt MINION unravis.versionx` | Refused by ACL |
| `salt MINION unravis.cas` | Refused by ACL |
| `salt MINION unravis.livex` | Refused by ACL |

Test and report `salt '*' test.ping` on your Salt version. Salt checks the resolved targets against the allowed minions. If the master has only listed minions, `'*'` could match them. Use exact minion IDs for reader calls and test both the explicit and glob targets.

### Module checks (the ACL allows the call, the module refuses it)

The `foo=1` case tests the module's argument check. When you update the example times, keep the window lengths and time formats shown.

| Command as rc-agent | Expected result |
| --- | --- |
| `salt MINION unravis.blackbox from_utc=x to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` |
| `salt MINION unravis.blackbox from_utc=2026-12-05T10:00:00Z to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=window_too_large` |
| `salt MINION unravis.version foo=1` | `ok=false`, `error.code=unknown_argument` |
| `salt MINION unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z group=unknown` | `ok=false`, `error.code=bad_value` |
| `salt MINION unravis.blackbox from_utc=2026-12-06T10:00:00+01:00 to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` |
| `salt MINION unravis.audit source=SourceId from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z live=true` | `ok=false`, `error.code=unknown_argument` |
| `salt MINION unravis.live source=SourceId op=coverage from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z` | With `allow_live` off, `error.code=live_disabled`. With it on today, `error.code=denied`. |

### Positive tests (must work)

| Command as rc-agent | Expected result |
| --- | --- |
| `salt MINION test.ping` | True |
| `salt MINION unravis.health` | Envelope with ok=true |
| `salt MINION unravis.version` | Envelope with version |
| `salt MINION unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z` | Envelope with table data, 1 hour window |

### How to read ACL refusals

- `salt-run jobs.list_jobs` lists jobs that ran. A refused command does not reach a minion, so it may not show as a job, or it shows with no returns.
- The master log (`/var/log/salt/master` by default) has lines about ACL and denied publish. Grep for the user name and words like `denied` or `publish`.
- The minion log will not show a refused call, because it never arrived.

## 5. Logging and audit

### Master side

- `keep_jobs_seconds` sets job cache retention in Salt 3006 and later. `keep_jobs` is the old name. Check your Salt version and the units it expects. Suggest 90 days or more. [Salt master configuration](https://docs.saltproject.io/en/latest/ref/configuration/master.html#keep-jobs-seconds)
- `master_job_cache`: where job data is stored. Default is the local job cache. Point it at your long-term store if you have one.
- `event_return`: if you use it, job and event data can be sent to a returner, for example a database. Use it if you already have one.
- Send master logs and job cache to your SIEM if you have one.

### Minion side

The module writes the audit log as SYSTEM to `C:\ProgramData\UnravisSaltModule\audit.log` by default. It creates the last folder component with an ACL granting access only to SYSTEM and Administrators. The parent must already exist. Before opening any audit files, the module checks that the folder is owned by SYSTEM or Administrators, its DACL names only those trustees, and the path has no links or reparse points up to the drive root. A failed check or audit write returns `audit_unavailable`. `unravis.health` reports the reason for an unsafe folder.

The same folder contains `run.lock` for reader calls, `audit.lock` for log writes, and the per-minion `hmac.key`. The configured audit filename must differ from `hmac.key` and cannot end in `.lock`. The active log rotates at 4 MiB. The module keeps up to ten 4 MiB backups numbered `.1` through `.10` and drops the oldest at rotation.

Each audit record has these fields.

| Field | Meaning |
| --- | --- |
| ts | Time of the call |
| fn | Function name, e.g. unravis.blackbox |
| user | `__pub_user` passed by Salt. The Salt team must confirm the caller cannot set this value (question 13). |
| jid | Salt job id |
| args_hmac | HMAC-SHA256 of canonical argument JSON using a local random 32-byte key. Rejected arguments use a bounded representation encoded as JSON. |
| result | ok or the error code |
| exit_code | Exit code of the Unravis program |
| duration_ms | Run time in ms |
| bytes_out | Bytes of output |

The module keeps the key and raw argument values out of the audit log and response.

### Who reads it

The Salt admin reads the master side. The Unravis owner reads the minion side on request. Both feed the SIEM if present.

### What to alert on

- Any ACL refusal for the `rc-agent` identity (someone tried something not allowed).
- `binary_untrusted` (the program failed the signature or path check).
- `audit_unavailable` (the audit log could not be written).
- Repeated `busy` (many runs at once, possible misuse).

## 6. Rollback

To remove Unravis access:

1. Remove the `rc-agent` entry from `publisher_acl` (and `external_auth` if used). Restart the master.
2. Delete `_modules/unravis.py` from the master file_roots.
3. Remove it from minions: `saltutil.sync_modules refresh=True`, or delete the cached module file on each minion.
4. Remove the minion config file `unravis.conf` from each minion.
5. Remove `C:\ProgramData\UnravisSaltModule` and its files from each minion. If `log_path` was customized, remove the module's audit files from the configured folder as well.
6. Restart the minion only if needed.
7. Confirm with `salt MINION sys.list_functions unravis` that the functions are gone.

The module creates the audit folder and its files. Its public functions read Unravis data.

## 7. Error codes the agent may see

The envelope's `schema` is the number `1`. When `ok` is false, the envelope has `error.code` and `error.message`, and Salt reports a failing return code. The module logs the code as `result` when the log is writable. `notice` marks reader data as untrusted.

With reader exit code 7, a JSON object with `ok=true` gives `ok=true` and `partial=true`. The reader puts details about caps in its own `meta` or `data`. If the JSON object lacks `ok=true`, or the output is invalid JSON or another JSON type, the module gives `ok=false`, `partial=false`, `exit_code=7`, and `error.code=reader_busy`. Reader exit code 0 with a JSON object that has `ok=false` gives `reader_failed`.

| Code | What it means |
| --- | --- |
| unknown_argument | A parameter was passed that the module does not accept. |
| bad_window | The time window is missing or not valid. |
| window_too_large | The window is longer than max_window_hours. |
| bad_value | A parameter value is not in the allowed set. |
| binary_untrusted | The Unravis program failed the signature or path check. |
| busy | Another run is already going. Try again later. |
| reader_busy | The reader is busy or could not finish. Retry later. |
| timeout | The run took longer than timeout_seconds. |
| output_too_large | The run was stopped after exceeding `max_output_bytes`. No reader output is returned. |
| not_found | Reader exit 5. The reader could not find the requested item. |
| denied | Reader exit 4. The reader refused the call, for example when the Keeper refused a live read or the case was sealed (locked). |
| live_disabled | Live reads are not enabled on this minion. |
| reader_usage | Reader exit 2. The reader rejected the request. |
| reader_failed | Reader exits 1 (internal error), 3 (something the reader needs is unavailable), and other unmapped exits. This also covers a reader that takes over 10 seconds to exit after a kill. |
| bad_output | The reader output was invalid JSON, exceeded structure limits, or contained keys that collided after cleaning. |
| audit_unavailable | The audit folder failed its security checks or an audit file could not be written. |
| not_supported | The module is disabled on this non-Windows minion. |

## 8. Open questions for the Salt team

1. Identity conflict (decide first). Today `rcagent` has `cmd.run` and `file.read` for `tools/remote` on `BG-SRV-UK-01`. Limiting the RC Agent to the functions in section 3 needs EITHER a new identity for the RC Agent OR `tools/remote` loses the log and Blackbox recipes on that identity. We recommend a new identity `rc-agent` (PLACEHOLDER) and keep `rcagent` unchanged. Which do you choose?
2. Salt version. Which Salt version is on the master? Is the control `publisher_acl` or `external_auth`? The examples here are for 3006/3007 onedir. Check your version.
3. How does the agent connect? CLI `salt` on the master as a non-root user, or salt-api with `external_auth`?
4. Publisher ACL targets. Does `publisher_acl` enforce per-minion target keys on your Salt version? Test it and share the result.
5. Minion config path. Is `C:\ProgramData\Salt Project\Salt\conf\minion.d\unravis.conf` correct for your minions? Who may edit `minion.d`?
6. Signer thumbprint. Who gets the real thumbprint from the Unravis owner, and how is it updated when the Unravis signing certificate rotates?
7. Program Files path. Is `C:\Program Files\Unravis\bin\unravis.exe` the path on each server? Confirm per server.
8. Audit logs. Where should the local module audit log be stored? Should a copy be sent elsewhere?
9. SIEM. Do you have a SIEM? Where should master logs and job data be sent?
10. Scope. Which minions are in scope? Give the exact minion id list.
11. Change window and approval. What is the change window, and what approval is needed for this change?
12. File hash sign-off. Who signs off on the module file hash before deploy?
13. Salt team. Confirm whether a caller can forge `__pub_user` on the deployed CLI or salt-api path.

The reader owner answered the questions about window flags, `ops version`, and exit code 7.

## 9. What we need back from you

Checklist:

- [ ] Salt version and connection method (questions 2, 3).
- [ ] Test per-minion targets in `publisher_acl` on your Salt version and share the result (question 4).
- [ ] Exact minion id list in scope (question 10).
- [ ] Confirm the minion config path (question 5).
- [ ] Confirm the Program Files path per server (question 7).
- [ ] Decision on the identity conflict (question 1).
- [ ] The real signer thumbprint obtained from the Unravis owner (question 6).
- [ ] Local audit log path and any forwarding (question 8).
- [ ] Change window and approval (question 11).
- [ ] Who signs off on the module file hash (question 12).
- [ ] SIEM details if any (question 9).
- [ ] Salt team confirms whether caller-supplied `__pub_user` is possible (question 13).
- [ ] Run the ACL, module, and positive tests in section 4 and share the results.

What the Unravis team will NOT do:

- Deploy the module to the master or minions.
- Change master or minion config.
- Run any command remotely on your servers.
- Hold the signer thumbprint. The Salt admin gets it from the Unravis owner.
