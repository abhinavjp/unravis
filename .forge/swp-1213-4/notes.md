# swp-1213-4 notes (SWP-1213-4, workstream 3)

Found:
- `internal/blackbox/elevate_proof_windows.go` (+2 more files) build only under `windows && blackboxproof`; built only by tools/blackbox-reliability/scenarios/05-consent-fixes.ps1.
- Shipped exes: build.ps1 builds dist/unravis.exe, unravis-blackbox.exe, unravis-keeper.exe, unravis-cli.exe, homestretch-app.exe, homestretch.exe, hs.exe, api-audit-explorer.exe, unravis-setup.exe, unravis-lite.exe with no -tags; release.yml then packs zips from dist.
- Existing release scans on dist: Test-NoUpx.ps1 (BL-421) and tools/ci/check-no-e2e-switch.mjs (RV-SEC-7), both steps in .github/workflows/release.yml; ci.yml runs Test-NoUpx on its dist.
- `go version -m` prints `build	-tags=a,b`; GOFLAGS=-tags=blackboxproof is recorded the same way (checked with a real GOOS=windows build of cmd/unravis-blackbox).

Did:
- tools/ci/buildtags (Go command + TestSWP12134* tests): parse `go version -m`, fail on *proof or not-allowed tags, odd output, non-Go files; exit 2 when nothing checked.
- Steps in release.yml (after the e2e-switch scan) and ci.yml (after the UPX step): `go run ./tools/ci/buildtags dist`.
- No edit under tools/release/.

Review round (2026-12-22):
- allowedTags is now empty: build.ps1 passes no -tags; tauri_sidecar is used only by CI's compile check (ci.yml/fast-gate.yml/prepush) and tools/desktop/exe-size.mjs, never for a shipped exe.
- winok markers on the two `C:\dist\...` fixture strings in main_test.go.
- The wiring test now parses the workflows with go.yaml.in/yaml/v3 (already a go.mod dependency): one step runs the check, with no if:, no continue-on-error (step or job) other than literal false, after a build.ps1 step of the same job. TestSWP12134WiringCheckRefuses feeds it synthetic bad workflows.
- Doc comment: reads loose dist/*.exe only; zips and the setup payload are byte copies (build.ps1:183-201 manifest, internal/setup/state.go:216 check).
