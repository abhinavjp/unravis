# Brief S4a: the recorder must notice and repair a deleted recording folder / manifest while running (FM-040)

Repository root is the current directory (Go module), branch claude/bbrel-s4a. Do not commit. Edit only `internal/blackbox/store.go` and a new test file `internal/blackbox/store_folder_loss_test.go` (and `manifest.go` only if a constant is unavoidable; prefer none).

## Observed on a real Windows VM (GitHub windows-2022)
While the service ran, the recording folder was deleted with `Remove-Item -Recurse -Force`. Windows removes everything except the hour file the store holds open (the delete of that file is refused: "being used by another process"), so the folder stays, the open hour file keeps growing, but `manifest.json` is gone. The manifest is rewritten only on an hour roll, a gap, an event or every `manifestWriteEvery` (5 min), so for up to 5 minutes `unravis-blackbox status` says "No Blackbox recording is in that folder: the manifest is not there", and the person believes recording stopped. Other cases of the same family: the folder is removed entirely when no hour file is open (non-Windows, or after an hour roll); an hour file is deleted while still open on a platform that allows it (writes go to an unlinked inode and are lost silently).

I reproduced the first case in a Go test: after `os.RemoveAll(dir)` fails partially, `Append` keeps returning nil and `readManifest(dir)` returns not-exist.

## Required behaviour (store.go, `Append` / a small helper called from it)
1. Cheap check: at most once every `folderCheckEvery` (10 s of `s.now()`, a constant) do `os.Stat` of the folder, of the manifest and of the current hour file `filepath.Join(s.dir, s.curN)`. This is two or three stats per 10 s: it is the footprint budget, do not add more I/O per sample.
2. Folder missing: `os.MkdirAll(s.dir, 0o755)`, close the stale `s.cur` handle (set `s.cur, s.curN = nil, ""` so `openFileLocked` re-creates the hour file), add a visible event of the EXISTING kind `EventFileMissing` with a plain detail ("recording folder was removed; created again"), force a manifest write (`mustWrite = true`) so `status` works immediately.
3. Manifest missing but folder present: write it again from the in-memory manifest immediately, add an event of the existing kind `EventManifestRebuilt` with detail "manifest file was missing; written again from memory".
4. Current hour file missing while open (unlinked): close the handle so the next write recreates the file, add `EventFileMissing` (detail names the file), and count the lost samples as a gap (the existing gap logic will do it if the new file starts later; do not fabricate samples).
5. Each of these produces exactly one event per detection (no event storm: if the repair fails, re-check only on the next 10 s tick and throttle the event to once per minute with the same mechanism other events use, look at `s.event` and the throttled failure events in recorder.go).
6. Never panic, never block the sampling loop: all errors are returned as today (`Append` returns the error from open/write) except these checks, whose own failures are swallowed into an event `EventWriteFailed` at most once per minute.
7. No new event kinds, no changes to JSON shapes, no UI/CLI/MCP text changes (a UI change would need a prototype). No changes outside the two files.

## Tests (each must fail if the production change is reverted)
Use `Now` injection (see `StoreOptions.Now`) so the 10 s tick is deterministic; use `t.TempDir()`.
- manifest deleted while open: after the next tick `readManifest` succeeds, an `EventManifestRebuilt` is in the manifest events, samples keep appending.
- whole folder removed (skip with t.Skip on Windows if `os.RemoveAll` fails because the hour file is open: then instead delete only the manifest and the other files, leave the open hour file): folder exists again, a new hour file has the next sample, `EventFileMissing` present, manifest readable.
- hour file unlinked while open (skip on Windows where the delete is refused): later samples are in a new file, one `EventFileMissing`.
- two ticks inside 10 s do only one stat round (use a counter through an injectable `statFn` field with default `os.Stat`, keep it unexported).
- no event storm: repeated failing repair (make the folder a regular file or read-only is not portable; use an injectable `mkdirFn` returning an error) yields at most one event per minute.
- existing tests keep passing.

## Verify
`go build ./... && GOOS=linux go build ./... && go vet ./internal/blackbox/ && gofmt -l internal/blackbox` (prints nothing) `&& go test ./internal/blackbox/ -run "Store|Manifest|Folder" -count=1`. Report files changed, commands and results, and every assumption you could not verify.
