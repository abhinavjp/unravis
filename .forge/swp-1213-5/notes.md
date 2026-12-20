# SWP-1213-5: the elevated helper opens a CA file only from a local disk

Goal: `MongoCAPathOK` accepts any `X:\...` path, so a mapped network drive or a device name (`C:\con`) passes, and the elevated
helper (`unravis-blackbox`, readCAFile for Mongo, readRedisCAFile for Redis) opened it with `os.Open`: a hang or a stalled helper,
not a leak (it reads at most 64 KB and keeps certificates only).

Change: `blackbox.OpenCAFile` (Windows): refuses a path MongoCAPathOK refuses, a drive whose root is a network drive, missing or
unknown (GetDriveType), opens with FILE_FLAG_OPEN_REPARSE_POINT (no link followed), and keeps the handle only for FILE_TYPE_DISK
that is neither a reparse point nor a folder. Off Windows: os.Open. Both helper readers use it; their regular-file check and byte
limit stay.

Tests: Windows `TestOpenCAFileOpensOnlyAFileOnALocalDisk` (local file opens; C:\con, C:\nul, a folder, a share, a missing drive and a
symlink when the run may make one are refused); `TestOpenCAFileOffWindowsIsAnOrdinaryOpen`. Not testable on CI: a real mapped
network drive (DRIVE_REMOTE); old code also refused a device after opening it (not a regular file), so the gain is not opening it.

Review (fresh, 20 Dec): 2 medium fixed: SECURITY_SQOS_PRESENT|SECURITY_IDENTIFICATION on the open (a link earlier in the path to a
named pipe let the pipe server impersonate the elevated helper; existed with os.Open too), and the real path of the handle must not
be a share (a folder link to \\server\share passed GetDriveType). Lows: FILE_SHARE_WRITE kept as os.Open had; a stream case added to
the test. Left: any reparse file (OneDrive placeholder, dedup, WOF) is refused (fails closed); the open of a folder link to a share
can still stall before the final-path check.

Contracts: none changed; same fixed reasons (reasonMongoCAFile, reasonRedisCAFile). No UI change.
