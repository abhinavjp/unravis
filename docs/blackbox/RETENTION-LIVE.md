# Retention on a Live host (decision D8 A)

Owner decision D8 A: **30 days of history on Live hosts only. Every other host stays at 7 days.**

## What a Live host is

A Live host is an owner choice, per host: the host where customer problems are investigated. The recorder has no "Live" flag. Live means two settings:

- `keep.days 30` (the code constant `LiveKeepDays` is 30; the default for every other host stays `DefaultKeepDays`, 7)
- a `keep.maxGB` that holds 30 days (see the table and the rule below)

`DefaultKeepDays` (7) and `DefaultMaxGB` (2.0) did not change.

## The commands

On the host, as administrator:

```
unravis-blackbox config set keep.days 30
unravis-blackbox config set keep.maxGB 3
unravis-blackbox config show
```

- `keep.days` takes a whole number from 1 to 365.
- `keep.maxGB` takes a number from 0.1 to 10000, for example `3` or `3.5`. Text, negative numbers, NaN and exponents (`1e9`) are refused.
- Each change is checked, saved in the config history, and applied by restarting the recorder. The recorder is then watched for a minute and the previous settings are put back by themselves if it is not healthy. This is the same path as `sql.profile` and `probe.port`.
- `config show` prints both values on its first line ("keeps 30 days, at most 3.0 GB"); `config show --json` has `keepDays` and `maxGB`. `config history` lists the change as `keep.days 30` or `keep.maxGB 3`.

Through Salt (needs `REMOTE_MODE=write`, the target in `SALT_MINION_TARGETS`, request then approve with the hash):

```powershell
& $t -Action WriteRequest -Target <minion> -Fn blackbox.keep -Name days  -FnArgs 30
& $t -Action WriteRequest -Target <minion> -Fn blackbox.keep -Name maxGB -FnArgs 3
& $t -Action WriteApprove -Hash <12 hex> -ApprovalNote '<the owner's go>'
```

Any other `-Name` is refused. See `docs/ops/REMOTE-SALT.md`.

## Which cap wins

Housekeeping (`internal/blackbox/housekeeping.go`) applies the age rule, then the size rule, then the free-space rule. It never lets `keepDays` be turned off. If `keep.days` is set higher than `keep.maxGB` can hold, the change is allowed and the size cap wins: the oldest hours go first. The result of `keep.days` says so:

> History is also capped at <maxGB> GB; if that fills first, the oldest hours go first. Check with `unravis blackbox coverage` (retention.limitedBy).

## How to read the result

Run `unravis blackbox coverage` and read `retention`: `retention.limitedBy` says whether the age (`keep.days`) or the size (`keep.maxGB`) is what limits the history now. A new host needs 30 days to fill; until then the history is simply shorter than the setting.

## How to roll back

```
unravis-blackbox config rollback last
```

(through Salt: `-Fn blackbox.rollback -Name last`). It puts back the settings from before the last change. Run it once per change you want to undo (`keep.days` and `keep.maxGB` are two changes).

## Measured sizes

| Host | Recorder | Read | Size | Per day | 30 days |
|---|---|---|---|---|---|
| This PC (DESKTOP-QQDVSD1) | rc.79, interval 15 s, 7 days kept | measured | 169 hourly files, 144.0 MB total | 20.5 MB (daily totals 19.8 to 21.2 MB for full days) | about 614 MB |
| BG-SRV-UK-01 | rc.77 | read 2 Dec 2026 from its own status, **not measured today** | 270 MB, 153 files, 34,468 samples at 15 s (about 6 days) | about 45 MB, SQL not yet recorded | about 1.35 GB |

On this PC the `sql` and `crash` folders are empty.

The default cap `maxGB` is 2.0. On a host like UK-01, 30 days (1.35 GB) fits. Add SQL sample files and it may not: the `sql` folder shares the same `maxGB` budget (`sqlBudgetShare` in `cmd/unravis-blackbox/sqlrunner.go`). So set `keep.maxGB` to at least 1.5 times the projected 30-day size. For UK-01 that is 3.

## Footprint (BL-122)

This costs disk only. There is no extra CPU, memory or network: housekeeping already runs, and the only new cost is bytes on disk.
