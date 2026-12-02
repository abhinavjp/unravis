# Least-privilege access for the remote Salt user (`rcagent`)

Status: 2026-11-30. Derived from `tools/remote` (the exact words the tool sends). Nothing here is applied; the master admin applies it by hand. The tool never edits the master.

## What the tool sends

Every call is one `sudo -n` command (when `SALT_USE_SUDO=true`), argv-split by the shell:

| Tool action | Master command (argv) |
|---|---|
| `Keys`, `Check` | `salt-key --out=json --no-color -L` |
| `SaltRun` | `salt-run --out=json --no-color <fn>` with `<fn>` one of `manage.up`, `manage.down`, `manage.status`, `jobs.active`, `jobs.list_jobs` |
| `Salt`, `Check`, `Service` | `salt --out=json --no-color --static -t <sec> <minion> <fn> <args...>` with `<fn>` one of `test.ping`, `test.version`, `grains.items`, `grains.item`, `status.uptime`, `status.loadavg`, `status.meminfo`, `status.diskusage`, `service.status`, `service.get_all`, `file.file_exists`, `file.stats`, `file.read` |
| `Run`, `LogTail`, `LogGrep`, `LogList`, `EventLog`, `Blackbox*`, `UpdateStatus`, `LogPull`, `Update*` | the same `salt ... <minion> cmd.run '<fixed text>' shell=powershell` form |

`<sec>` varies (30, 60, 170 and longer waits), and the target is one of the 26 ids in `SALT_MINION_TARGETS`.

## Why sudoers alone cannot do this

`sudoers` can match a command line exactly, or with `*`. In sudoers `*` also matches spaces, so one wildcard lets `rcagent` add any extra argument (another module, another target). Exact lines work for `salt-key -L`, `salt-run` and `test.ping`, but a rule that allows `cmd.run` cannot say which text. The restriction on that text is in the tool (fixed recipes, allowed paths), not on the master. **Anyone who can run `salt ... cmd.run` can run any PowerShell as SYSTEM on that minion.** That is the real privilege being granted by tier 2 below; the owner decides it.

## Tier 1: no `cmd.run` (strict, exact lines, no wildcards)

`/etc/sudoers.d/unravis-remote` (edit with `visudo -f`). `-t 30` is the tool's default wait.

```
Cmnd_Alias UNRAVIS_KEYS = /usr/bin/salt-key --out=json --no-color -L
Cmnd_Alias UNRAVIS_RUN  = /usr/bin/salt-run --out=json --no-color manage.up, \
                          /usr/bin/salt-run --out=json --no-color manage.down, \
                          /usr/bin/salt-run --out=json --no-color manage.status, \
                          /usr/bin/salt-run --out=json --no-color jobs.active, \
                          /usr/bin/salt-run --out=json --no-color jobs.list_jobs
Cmnd_Alias UNRAVIS_PING = /usr/bin/salt --out=json --no-color --static -t 30 BG-SRV-UK-01 test.ping
rcagent ALL=(root) NOPASSWD: UNRAVIS_KEYS, UNRAVIS_RUN, UNRAVIS_PING
```

Add one `UNRAVIS_PING` line per minion the tool should ping (the `Check` action pings all 26). Check the paths with `command -v salt salt-key salt-run` on the master first; replace `/usr/bin` if they differ. With this tier only keys, the minion list, and pings work; logs, service state and Blackbox reads do not.

## Tier 2: the function list on the master (recommended for the read verbs)

Use Salt's own per-user function list instead of sudoers wildcards, in `/etc/salt/master.d/unravis-remote.conf`, then restart the master:

```yaml
publisher_acl:
  rcagent:
    - 'BG-SRV-UK-01':
      - test.ping
      - test.version
      - grains.items
      - grains.item
      - status.*
      - service.status
      - service.get_all
      - file.file_exists
      - file.stats
      - file.read
      - cmd.run
    - 'BG-SRV-UK-0[2-6]':
      - test.ping
      - test.version
      - grains.item
      - status.*
      - service.status
```

The `salt` calls then work without sudo: set `SALT_USE_SUDO=false` in `.env`, keep the Tier 1 `salt-key` and `salt-run` lines. Ownership needs for a non-root user: `chmod 755 /var/cache/salt /var/cache/salt/master /var/cache/salt/master/jobs /var/run/salt /var/run/salt/master` (Salt docs, "Opening the Salt API / publisher_acl").

What it limits: which functions and which minions `rcagent` can use. What it does not limit: the text given to `cmd.run` and the paths given to `file.read`. Keep `cmd.run` and `file.read` to the one server that needs them (here `BG-SRV-UK-01`); give the others no `cmd.run`.

## Never grant

`salt '*'`, `state.*`, `cp.*`, `pkg.*`, `cmd.script`, `cmd.powershell`, `service.start/stop/restart` (write mode is separate and approved per action), `salt-key -d/-a/-A`, `salt-run` anything not listed above, or `ALL`.

## Remove it

Delete `/etc/sudoers.d/unravis-remote` and `/etc/salt/master.d/unravis-remote.conf`, restart the master.
