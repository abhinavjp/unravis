# P-08 sourcelist-file-error-detail

Item folder: `.forge/bl-1006-bulk-add-sources/` (spec.md, decisions.md, context.md). Run every Eval in Git Bash from the repository root, except lines starting `powershell`.

Wave W1 (first packet of W1, before P-02). Risk **high** (it edits the credential rule's parser). Touches credentials: YES (the parser that refuses a secret-like key). Release: rc.85. Covers `spec.md` REQ-026 and REQ-027 (review findings CLU-30 and CLU-31). Reviewed in P-06.

## Outcome

`sourcelist.FileError` carries three extra numbers and one fixed word so the screen can say "Line 12 has a field Unravis will not take (password)" and "We found 150 entries": `Line` (line of the first refused key, 1 based), `Word` (the fixed matched word, never the key's text), `Count` (how many entries a too-long list had). Every existing message, code and the command line's output stay byte for byte.

## Write scope

- `internal/sourcelist/sourcelist.go`
- `internal/sourcelist/sourcelist_test.go`

## Must not change

`internal/sourcelist/secrets.go` (the word lists), every `FileError.Message` text, the CLI (`internal/clicore/cmdtree/sources_import.go` prints `Message` as before), `internal/server`, `internal/clisrv`.

## Changes

1. `FileError` gains `Line int`, `Word string`, `Count int` (all zero when not set). `Error()` and `Message` are unchanged.
2. `secretErr` keeps the byte offset of the refused key: in `readValue` read `dec.InputOffset()` right after the key token (a JSON string key cannot hold a raw newline, so the key sits on one line). `Parse` turns the offset into a line: 1 plus the number of `\n` bytes in `data[:offset]` (data after the byte-order mark is removed). `SecretFieldError(word)` stays as it is; `Parse` sets `Line` and `Word` on the error it returns. `Word` is the value `SecretWord` returned (one of the fixed list, or `non-ascii`).
3. `CodeTooMany`: set `Count` to `len(items)`.
4. Nothing from the file other than these numbers is stored in the error.

## Proof

`go test ./internal/sourcelist -count=1` passes; the command line tests listed below pass unchanged.

## Depends on

None inside this item. Lane place (SHARED-RULES R1): `internal/sourcelist/*` is in no lane; no other packet of any item writes it (grep of `.forge/bl-10*/packets` for `internal/sourcelist` found only BL-1006 packets, run by the groomer). Prototype approval is not needed (no screen), but the packet is only worth building once P-02 is planned to use it.

## Eval

Tests created here: `TestSecretFieldErrorCarriesTheLineAndWordOnly`, `TestFileErrorCarriesTheCount`, `TestFileErrorMessagesAreUnchanged`.

1. `go test ./internal/sourcelist -run '^(TestSecretFieldErrorCarriesTheLineAndWordOnly|TestFileErrorCarriesTheCount|TestFileErrorMessagesAreUnchanged)$' -count=1 -v 2>&1 | grep -c '^--- PASS: '` prints 3. The tests, by name:
   - `TestSecretFieldErrorCarriesTheLineAndWordOnly` (a file with the key `"password"` on line 4 gives `Line` 4 and `Word` `password`; a Cyrillic look-alike key gives `Word` `non-ascii`; a file with a byte-order mark and a minified single line gives `Line` 1; a sentinel value and the key's own spelling appear in no field of the error and not in `fmt.Sprintf("%+v", err)`);
   - `TestFileErrorCarriesTheCount` (101 entries give `Count` 101 and code `too-many`; 5 entries give no error);
   - `TestFileErrorMessagesAreUnchanged` (the four messages equal the literal strings of `sourcelist.go` today, copied into the test).
2. `go test ./internal/sourcelist -count=1` exits 0 (the existing tests at `sourcelist_test.go:42,74,97,199` still pass unchanged).
3. `go test ./internal/clicore/cmdtree -run '^(TestBL962BulkSourceImport|TestSourcesImportListRefusesSecretsAndNeverEchoes)$' -count=1` exits 0 (the command line output is the same).
4. `git diff --name-only $BASE..HEAD | grep -vxF -e internal/sourcelist/sourcelist.go -e internal/sourcelist/sourcelist_test.go | wc -l` prints 0 (`$BASE` = the `Base: <sha>` line of this packet's first commit, SHARED-RULES R3).
5. `grep -c "InputOffset" internal/sourcelist/sourcelist.go` is at least 1.

## Parity

- CLI: `unravis sources import-list` (unchanged: it prints `Message` as before; the new fields are used by the screen's route only, because the person running the command has the file at hand).
- MCP: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Code mode: `no: it saves credentials-adjacent source links, an owner operation denied to MCP, Code mode and the sandbox by design (BL-962).`
- Eval: Eval 3 (the command line twin prints the same text) and P-02's `TestImportListTextSecretRefusalCarriesTheLineNumberOnly`.
