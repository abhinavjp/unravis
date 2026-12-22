# SWP-1206-4 notes (workstream 3, external-3)

- Reserved in PR #1283 (package h3-6-iis-folder-link).
- `internal/iislog/discovery.go`: Lstat, refuse ModeSymlink|ModeIrregular as `errFolderIsLink`; `reader.go` returns at once on that error (no read of the open log through the link); `open_windows.go` `openDirShared` adds FILE_FLAG_OPEN_REPARSE_POINT and refuses a reparse point or a non-folder.
- Chose to refuse every reparse point at the site folder (as openShared does for files) rather than copy the blackbox volume-mount allowance: iislog cannot import blackbox (cycle), and opening a mount folder with OPEN_REPARSE_POINT would list the empty host folder anyway.
- Tests: `folder_link_test.go` (3, all platforms; 2 fail on the old code), `open_windows_test.go` TestSWP12064OpenDirSharedRefusesAJunction (Windows CI).
- Not done: parent folders. Not proven: live IIS.
- Review round 1: one medium (a junction swapped in between the folder check and the file open, e.g. held by an oplock, was still followed). Fixed: `openShared` on Windows re-opens the folder no-follow and compares the real paths (`fileIsInFolder`, `finalPath`); Windows test opens a log through a junction path and by the folder's 8.3 name. Lows: parents not checked (documented), every reparse folder refused (documented), the next file's size `Lstat` is by path (documented). Off Windows the file open is `os.Open` (the recorder runs on Windows only).
