# BL-AUD-061: MongoDB server version at install/update and a driver change offer

Covering items: BL-1027 (detect the server's MongoDB version and say it), BL-1028 (a server whose MongoDB changed so that it needs the
other driver is never switched silently; the person is offered the change). Owner words: cmsg_0154i2a1DFEjyop1DCimMhQMS3kYKdtcPmEQW8Jz5kJfw5
("We still need support of old Mongo servers because some servers still do have that.").

## Goal
Know which MongoDB each server runs, read without a command (from the connection handshake), remember it per server across starts,
and when it changes so that another driver path is needed, offer the change to the person instead of switching by itself.

## Current behaviour (before)
- The adaptive handle picks the 3.4 path only when an unauthenticated isMaster probe answers wire 5. That probe used RunCommand, which
  waits on server selection; the drivers refuse wire 5 (v1 needs 6, v2 needs 9), so for a real 3.4 server the probe never answered and
  Check connection said "The server could not be reached. Check network access and the server port." (red test kept below).
- The bundled v1 driver (1.17.10, raised from 1.10.6 for GO-2026-5327, BL-460) needs MongoDB 3.6: the kept 3.4 path cannot read 3.4.
  Proven by TestBundledLegacyDriverRefusesMongo34 against a fake 3.4 wire server.
- Nothing was remembered of a server's version; nothing noticed an upgrade.

## Acceptance criteria
1. The wire version is read from the driver's first heartbeat (hello/isMaster handshake only, no command, no credentials), within 10 s.
2. Check connection on a server no path reads answers code unsupported_version (the screens' existing sentence), not "unreachable".
3. Each server (key = 16 hex of sha256 of its sorted, lower-case host list; never the link or a password) is remembered in a sealed
   per-user file (mongoversions.dat in the session folder, internal/sealedfile), at most 256 servers.
4. A change that needs another driver path is an offer that waits for the person's accept (CLI only; MCP and Code mode can read, not
   accept). A change on the same path is a notice. A server no path reads gets a notice, never a held offer.
5. With store.WithMongoDriverHold the source stays closed until accept (built and tested; off in the product until the offer screen
   prototype is approved).
6. Install/update time: the start-up reconnect of saved sources runs the same check for every MongoDB source.
7. Surfaces: GET /api/mongo-versions, POST /api/mongo-versions/accept (parity-routes, entrypoints), `unravis sources mongo-versions list`,
   `unravis sources mongo-versions accept --key KEY`, MCP tool audit_get_mongo_versions (read only, contract 27), Code mode binding.

## Failure states
- Version memory unreadable, corrupt or not writable: logged, the source opens as usual (never blocks). Only bytes the sealer says it cannot
  open (sealedfile.ErrBadData) or that do not parse start the file again; a sealer that cannot run now leaves the file and answers unavailable.
- No session folder / no user protector: memory off, list is empty with a note, accept answers 503 / ENDPOINT_UNAVAILABLE.
- Unknown or malformed key: 400 / INVALID_ARGUMENT before any call; key not remembered or nothing waiting: 404 / NOT_FOUND.
- Handshake not answered within 10 s: no version (errNoWireVersion); a heartbeat that failed on every host the address names ends the probe
  at once. The check keeps its own network answer.
- Login, certificate or network failures keep their own answers; the version is named only when nothing else failed.

## Reuse map
- internal/sealedfile (Protector, Lock, WriteAtomic): the same sealed per-user file pattern as internal/sourcelinks.
- internal/store adaptive handle and ConnectionError codes: unsupported_version reused (screens already have copy for it).
- MCP tool shape, strictArgs, cleanText, scoped refusal: copied from the other read tools (audit_get_source_coverage).
- CLI readSpec/groupHelp and clisrv InternalCall allow-list: the same as the servers write door (servers_write.go).
- Capabilities manifest, entrypoints, parity-routes and goldens: regenerated with the existing -update switches.

## Test-first record
- Red: TestWireProbeNamesMongo34ServerFromTheHandshake: `probe of a MongoDB 3.4 handshake = wire 0, error server at 127.0.0.1:... reports
  wire version 5, but this version of the Go driver requires at least 6 (MongoDB 3.6)`; 4.2: `socket was unexpectedly closed: EOF`.
- Red: Check connection on a wire 5 fake: `Code:"network_failure", Message:"The server could not be reached. Check network access and the server port."`.
- Red: TestAddSourceHoldsADriverPathChangeUntilAccepted with the observe call removed: FAIL; TestAddSourceWithoutTheHoldOpensAndKeepsTheOfferWaiting
  with the hold forced on: `add without the hold = The source was not opened. ...`.
- Green: go test ./internal/store ./internal/mongoversion (also -race), ./internal/server, ./internal/mcp, ./internal/clisrv,
  ./internal/clicore/..., ./internal/codemode/..., ./internal/capabilities, ./cmd/audit-explorer.

## Not covered (reported)
- Keeper-held sources (the keeper's store has no version memory) and the Blackbox Mongo recorder (v2 driver only).
- A real MongoDB 3.4 cannot be read by this build at all (driver needs 3.6); options for nachi in the report.
- Offer screen: prototype docs/prototypes/mongo-version-offer/mongo-version-offer-PROTOTYPE.html, waiting for approval.
- Live check against a real old MongoDB (test row 3c) not run here.

## Review fixes (review of BL-AUD-061 and BL-1057)
- MUST 1: a change is an offer only between two paths this build read the server with (Readable on both sides); a server recorded by a
  failed check (MongoDB 3.4 here) that now runs 4.4 is a notice and opens. A source opened on the 3.4 path counts as read.
  Test: TestBookServerNeverReadOnThe34PathIsNotAHeldOffer.
- MUST 2: the offer, the CLI help, the route note, the MCP description and the user doc say what this build does with the hold off (the source
  opens as before, read with the path the new version needs; the change waits to be accepted). Observe takes held so the offer's words follow
  the store's hold. Goldens regenerated; contract 27 note added (25 went to BL-1005 and 26 to BL-1178 on develop). Test: TestBookOfferWordsFollowTheHold.
- MUST 3: the memory, list, MCP output and offer hold no host: the label is the person's connection label or "connection <public id>";
  Check connection records no label. Offers name no label. MCP marks change.offer and the change versions untrusted.
  Tests: TestVersionMemoryNamesAHostOnlyConnectionWithoutItsHost, TestCheckConnectionNamesAnUnreadableOldMongoPlainly (label empty),
  TestBookChangeWordsNameNoLabelOrHost.
- MUST 4: docs/user/sources.md no longer says Check connection names 3.4 plainly; it says the screen sentence is unchanged and the list says it.
- SHOULD 5: maxFileSize 2 MiB; TestBookFileSizeFitsMaxEntriesAtTheirLargest fills 256 worst-case entries (red at 256 KiB).
- SHOULD 6: only ErrBadData means corrupt; TestBookOnlyBadDataStartsAgain.
- SHOULD 7: POST /api/mongo-versions/accept refuses the unravis-mcp and unravis-mcp-agent User-Agents (403), in the route test.
- SHOULD 8: the probe stops at a heartbeat that failed on every seed host; the closed-port test asserts it returns well inside the deadline
  (red: 10.0 s), and the 3.4 probe test asserts no OP_MSG.
- SHOULD 9: trim keeps the server just added on a tie of seen time; TestBookTrimKeepsTheNewServerOnATie.
- SHOULD 10: KeyOf adds the default port 27017; TestBookKeyAddsTheDefaultPort.
- Left: the screens' unsupported_version sentence ("Unravis reads MongoDB 3.4 and 4.4 or newer") is the develop sentence the screens show;
  changing screen words waits for an approved prototype (owner decision, see report).

## Recorded prepush=fail states
- b44e846 and fbc5f48: the factory keeps only the verdict, and the logs of those two runs are no longer on disk. The earlier session's
  record says step 1 failed because the branch was behind origin/develop then (not a code failure), and step 9 had load-dependent timing
  tests that failed under parallel load and passed alone. That account cannot be re-proved now; the gate run after these fixes (below,
  and in state.json) is the one that counts.
