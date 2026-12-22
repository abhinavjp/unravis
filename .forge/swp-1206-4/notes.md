# SWP-1206-4 notes (workstream 3, external-3)

- Reserved in PR #1283 (package h3-6-iis-folder-link).
- `internal/iislog/discovery.go`: Lstat, refuse ModeSymlink|ModeIrregular as `errFolderIsLink`; `reader.go` returns at once on that error (no read of the open log through the link); `open_windows.go` `openDirShared` adds FILE_FLAG_OPEN_REPARSE_POINT and refuses a reparse point or a non-folder.
- Chose to refuse every reparse point at the site folder (as openShared does for files) rather than copy the blackbox volume-mount allowance: iislog cannot import blackbox (cycle), and opening a mount folder with OPEN_REPARSE_POINT would list the empty host folder anyway.
- Tests: `folder_link_test.go` (3, all platforms; 2 fail on the old code), `open_windows_test.go` TestSWP12064OpenDirSharedRefusesAJunction (Windows CI).
- Not done: parent folders. Not proven: live IIS.
