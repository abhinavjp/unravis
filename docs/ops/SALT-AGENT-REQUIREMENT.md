# Salt Agent Requirement for Unravis

Audience: the team that owns the Salt master.
This document asks for a change on the master and the minions.
The Unravis team supplies one file and does not deploy it.

Related docs: [REMOTE-SALT-SUDOERS](REMOTE-SALT-SUDOERS.md),
[OPS-READER-SPEC](OPS-READER-SPEC.md), [REMOTE-SALT](REMOTE-SALT.md).

## 1. Purpose

Unravis is installed on each Windows server. That server is a Salt minion running as SYSTEM. The RC Agent reads what Unravis knows about one server through Salt. Salt runs as SYSTEM, and SYSTEM can do anything, so Unravis cannot limit Salt from inside the minion. The limit that works is the RC Agent's own Salt identity on the master: it may call only the `unravis` module and `test.ping` on the allowed minions. The module runs the Unravis program in a safe, read-only way and has no write function. It cannot stop a SYSTEM attacker who is not the agent. The Salt ACL is the only real control. This document is about that ACL.

## 2. What to deploy

Two things go on the Salt side: the module file and the minion config.

### Module file

The file is `tools/salt/_modules/unravis.py` in repo `abhinavjp/unravis`. On the master it must sit at the file_roots path `salt://_modules/unravis.py`. It uses the minion's own Salt Python and only the Python standard library. It has no other Python dependency.

How it is delivered:
- The Unravis team supplies the file and its SHA-256 in the pull request or release note.
- The Salt admin must review the file and pin its SHA-256 hash. A new module file needs a new review.
- The Salt admin places it under `_modules` on the master.
- The Salt admin runs `saltutil.sync_modules` for the allowed minions. This copies the module from the master to the minions.
- After the sync, check that the minion sees exactly six functions:

```
salt MINION-ID sys.list_functions unravis
```

Expected: `unravis.version`, `unravis.health`, `unravis.coverage`, `unravis.blackbox`, `unravis.audit`, `unravis.case`. Nothing else under `unravis`.

The Unravis team does NOT run `saltutil.sync_modules` and does NOT deploy. The Salt admin does both.

### Module behavior (read-only, safe by design)

- Builds the argument list itself. The caller cannot pass a raw command.
- Runs the `unravis.exe` set in the minion config. The default is `C:\Program Files\Unravis\bin\unravis.exe`.
- Never uses a shell or `cmd.run`.
- Checks the file is the signed Unravis program (Authenticode plus a pinned signer thumbprint) and sits in machine-wide Program Files.
- Refuses links in the path.
- Runs at below-normal priority.
- Caps run time and output.
- Runs one at a time per minion.
- Logs every call locally: who, time, hash of arguments, result. Never the raw values.
- Marks all data from servers as untrusted.
- Has no write function at all.

### Call surface

Six functions: `unravis.version`, `unravis.health`, `unravis.coverage`, `unravis.blackbox`, `unravis.audit`, `unravis.case`.

Parameters the agent may pass: `from_utc`, `to_utc` (UTC, form `2026-12-06T10:00:00Z`), `group` (name or list, from a fixed list, at most 4), `events`, `summary` (true/false), `source`, `live`, `action` (list, show, series, or events), `case_id`.

Window rules: at most 24 hours. For `blackbox` with `summary=true`, up to 7 days. The module checks this itself, so a too-long window is refused even if the ACL allows the call.

Example calls:

```
salt WEB01 unravis.version
salt WEB01 unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z
```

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
  log_path: 'C:\ProgramData\Unravis\salt-module\audit.log'
  max_window_hours: 24
  timeout_seconds: 120
  max_output_bytes: 2162688
  max_memory_mb: 512
```

The example shows the defaults for `binary`, `log_path`, and the four limits. `max_window_hours` and `max_output_bytes` can only be lowered from their defaults. The ceiling is 300 seconds for `timeout_seconds` and 1024 MB for `max_memory_mb`. Values above a ceiling are cut down to it. The reader is designed to stop itself at 60 seconds. The module timeout only kills a runaway reader.

The module reads `binary` for the program path and requires `signer_thumbprints`, a list of 40-digit hexadecimal SHA-1 thumbprints.

The real signer thumbprint comes from the Unravis release certificate. Get it from the Unravis owner. Never take it from the RC Agent or the caller.

### Windows install requirement

Install Unravis machine-wide under Program Files. The module checks that the path is under Program Files, has no links or reparse points, and points to `unravis.exe` signed by a pinned signer. The Salt or Windows admin must make the Unravis folder writable only by Administrators and SYSTEM. The module cannot prove those permissions are set. Only those permissions protect the file from replacement by other users in the short gap between the check and the run.

## 3. Limit the RC Agent identity

The RC Agent must run Salt as its own non-root user. If it runs `sudo salt` as root, the ACL does NOT apply and there is no limit. The agent must run `salt` as its own user with no sudo rule for salt, or use salt-api with `external_auth`.

We recommend a new identity for the RC Agent. In this document we call it `rc-agent` (PLACEHOLDER name). Keep the existing `rcagent` identity unchanged until the owner decides. See open question 1.

The existing `rcagent` identity already has `cmd.run` and `file.read` for the `tools/remote` tool on `BG-SRV-UK-01`. That is described in [REMOTE-SALT-SUDOERS](REMOTE-SALT-SUDOERS.md). Do not give the new `rc-agent` identity any of those.

### (a) publisher_acl

Test this example in `/etc/salt/master.d/unravis-agent.conf` on your Salt version before using it.

```yaml
publisher_acl:
  rc-agent:
    - 'BG-SRV-UK-01':
        - unravis.version
        - unravis.health
        - unravis.coverage
        - unravis.blackbox
        - unravis.audit
        - unravis.case
        - test.ping
    - 'MINION-ID-2':
        - unravis.version
        - unravis.health
        - unravis.coverage
        - unravis.blackbox
        - unravis.audit
        - unravis.case
        - test.ping
```

Use exact minion ids, not globs. `rc-agent`, `BG-SRV-UK-01`, and `MINION-ID-2` are PLACEHOLDERS. Replace them with your real values. Restart the master after the change.

Note: `client_acl` is the old name of `publisher_acl`. Same setting. The examples here are for Salt 3006/3007 onedir. Check your version.

The Salt docs list functions per user and show per-minion target keys for `publisher_acl`, but we have yet to verify those keys on your version or test the older example in `REMOTE-SALT-SUDOERS.md` live. `external_auth` accepts targets. The Salt team must test `publisher_acl` on their version and share the results (question 4). [Publisher ACL docs](https://docs.saltproject.io/en/latest/ref/publisheracl.html) and [external auth docs](https://docs.saltproject.io/en/latest/topics/eauth/)

### (b) external_auth (for salt-api or `salt -a`)

With the `pam` backend:

```yaml
external_auth:
  pam:
    rc-agent:
      - 'BG-SRV-UK-01':
          - unravis.version
          - unravis.health
          - unravis.coverage
          - unravis.blackbox
          - unravis.audit
          - unravis.case
          - test.ping
      - 'MINION-ID-2':
          - unravis.version
          - unravis.health
          - unravis.coverage
          - unravis.blackbox
          - unravis.audit
          - unravis.case
          - test.ping
```

With `pam`, `rc-agent` is a real OS user on the master, checked by PAM. Create the OS user and set a password or key. Do not run it as root. If the agent connects through salt-api, `external_auth` is the control, not `publisher_acl`. Pick one path and use only that. Tell us which (open question 3).

### (c) What to REMOVE for the rc-agent identity

- No sudoers line that lets `rc-agent` run `sudo salt`.
- No `cmd.run`, no `cmd.*`, no `file.*` on this identity.
- No other module from the deny list below.

If you choose to reuse `rcagent` instead of a new identity, you must remove `cmd.run` and `file.read` from it. That breaks the `tools/remote` log and Blackbox recipes on that identity. That is the open conflict in open question 1.

### Extra layer

`publisher_acl_blacklist` (old name `client_acl_blacklist`) can deny users and modules as well. Use it as a second layer, not as the main control.

### Functions that must stay denied for the agent

`cmd.*`, `state.*`, `file.*`, `cp.*`, `pkg.*`, `saltutil.*`, `sys.*`, `config.*`, `grains.*`, `pillar.*`, `service.*`, `salt.*`, `event.*`, `network.*`, `test.*` (except `test.ping`), `unravis.__*`, and any glob target `*`.

List each allowed function by name so Salt refuses calls to missing or future functions.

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
| `salt '*' test.ping` | Refused (glob target not allowed) |
| `salt NOT-LISTED-MINION unravis.version` | Refused (minion not on the list) |
| `salt MINION unravis.nonexistent` | Refused by ACL |

### Module checks (the ACL allows the call, the module refuses it)

The `foo=1` case tests the module's argument check. When you update the example times, keep the window lengths and time formats shown.

| Command as rc-agent | Expected result |
| --- | --- |
| `salt MINION unravis.blackbox from_utc=x to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` |
| `salt MINION unravis.blackbox from_utc=2026-12-05T10:00:00Z to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=window_too_large` |
| `salt MINION unravis.version foo=1` | `ok=false`, `error.code=unknown_argument` |
| `salt MINION unravis.blackbox from_utc=2026-12-06T10:00:00Z to_utc=2026-12-06T11:00:00Z group=unknown` | `ok=false`, `error.code=bad_value` |
| `salt MINION unravis.blackbox from_utc=2026-12-06T10:00:00+01:00 to_utc=2026-12-06T11:00:00Z` | `ok=false`, `error.code=bad_window` |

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

- `keep_jobs`: how long the job cache keeps jobs. Suggest 90 days or more.
- `master_job_cache`: where job data is stored. Default is the local job cache. Point it at your long-term store if you have one.
- `event_return`: if you use it, job and event data can be sent to a returner, for example a database. Use it if you already have one.
- Send master logs and job cache to your SIEM if you have one.

### Minion side

The module writes the audit log locally on each server as SYSTEM, at the path from `unravis.log_path` (see section 2). The admin should make `C:\ProgramData\Unravis\salt-module` writable only by SYSTEM and Administrators. By design, if the module cannot write the log, it refuses the call with `error.code=audit_unavailable`.

Each audit record has these fields.

| Field | Meaning |
| --- | --- |
| ts | Time of the call |
| fn | Function name, e.g. unravis.blackbox |
| user | Salt user who made the call |
| jid | Salt job id |
| args_sha256 | SHA-256 of the arguments. Never the raw values |
| result | ok or the error code |
| exit_code | Exit code of the Unravis program |
| duration_ms | Run time in ms |
| bytes_out | Bytes of output |

The module never logs raw argument values, only the hash.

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
5. Restart the minion only if needed.
6. Confirm with `salt MINION sys.list_functions unravis` that the functions are gone.

Nothing else is changed by this module. It has no write function and touches no other Salt state.

## 7. Error codes the agent may see

When `ok` is false, the envelope has `error.code` and `error.message`. The code is also logged as `result` when the log is writable. `notice` is fixed text that says the data is untrusted. Reader exit code 7 with valid JSON returns `ok=true` and `partial=true`.

| Code | What it means |
| --- | --- |
| unknown_argument | A parameter was passed that the module does not accept. |
| bad_window | The time window is missing or not valid. |
| window_too_large | The window is longer than max_window_hours. |
| bad_value | A parameter value is not in the allowed set. |
| binary_untrusted | The Unravis program failed the signature or path check. |
| busy | Another run is already going. Try again later. |
| timeout | The run took longer than timeout_seconds. |
| output_too_large | Output was larger than max_output_bytes and was cut. |
| not_found | The requested item, for example a case_id, was not found. |
| denied | The call was not allowed. |
| reader_usage | The Unravis reader reported a usage problem. |
| reader_failed | The Unravis reader failed to run. |
| bad_output | The reader output could not be parsed. |
| audit_unavailable | The audit log could not be written. |
| not_supported | The action or option is not supported here. |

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
- [ ] Run the ACL, module, and positive tests in section 4 and share the results.

What the Unravis team will NOT do:

- Deploy the module to the master or minions.
- Change master or minion config.
- Run any command remotely on your servers.
- Hold the signer thumbprint. The Salt admin gets it from the Unravis owner.
