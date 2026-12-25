# BL-1040 screen part: spec for the prototype (desktop only)

Owner words (nachi, 2026-12-10): "It's better to not have any restriction. You can give warning, but don't block." Applies to the Blackbox SQL, Redis and Mongo connection steps. The Mongo server on uk-01 requires TLS with a private CA, and the dialog never sent its Encryption choice on Start recording.

## What the person sees (Blackbox status > Mongo / Redis / SQL setup dialog)

1. **Encryption** (Mongo, Redis): the same choice as "Test only" already has, now also sent on Start recording and kept with the saved login.
   - Mongo: Off (this server does not use TLS) / On, checked with this PC's trust list (default when the server needs TLS) / On, with my company's CA file / On, without checking the certificate (advanced).
   - Redis: the same four, plus "Server name on its certificate" (needed when the certificate name is not the address).
   - "With my company's CA file": one line, a path box ("Path of ca.pem on this PC", for example `C:\certs\ca.pem`). The colleague is on the server itself, so a path is enough. Hint: "Use the CA file (ca.pem) from a local disk of this PC, never the server's key file." (owner, 25 Dec 2026, SWP-1213-5)
   - "Without checking": a red-outlined plain warning, not a block: "The connection is still encrypted but Unravis cannot tell whether it reached the right server."
2. **Per-stage result text** (already written, fixed sentences, in the words tables): needs TLS / name does not match / issuer not trusted / expired / refused TLS / CA file unreadable / CA file is a key. The dialog shows the sentence for the failed stage, never "did not answer" when the server did answer. Add "Nothing was saved." to `mongo-tls-invalid`.
3. **Another server (warn, never block)**. If the address is not this machine (own name / FQDN / own IP / localhost count as this machine, no warning):
   - A plain warning box above the buttons: "This address is another server. A Blackbox records the machine it runs on, so readings from here describe this PC, not that server. Install the Blackbox on that server to record it. The certificate is still checked and the password stays sealed." with two buttons: "Save anyway" and "Cancel". The primary button is "Save anyway" only after the warning shows; no typing needed.
   - Same for SQL and Redis. The word list is shared, one sentence per source.
4. **Test only** uses the same rules, so Test and Start recording can never disagree (today they do).

## States the prototype must show (each a gate state)

this PC / own server name / another server warning x Mongo / Redis / SQL; Encryption each of the four; CA path empty, path unreadable, file is a key; each failed-stage sentence; Save anyway pressed; saved with the "accepted another server" mark.

## After saving

- The status row shows a small "Another server (accepted)" mark so the choice stays visible. It can be cleared by saving again with this machine's address.
- Audit log entry (never the password): source, address host only, "other-server warning accepted", Encryption mode.

## Parity (same pass)

- CLI: `--accept-remote` on `set-mongo-credentials`, `set-redis-password`, SQL setup; without it a remote address still stops with the text and exit code (a script cannot click "Save anyway"); with it the same warning goes to stderr and the save goes ahead. Flags `--mongo-tls`, `--mongo-ca-file`, `--redis-tls`, `--redis-ca-file`, `--redis-server-name` exist (PR 889 and the Redis PR).
- MCP / Code mode: the Blackbox credential has no MCP tool or binding (a person's action as administrator, the secret never passes an AI). Written reason, as in BL-1007.
- Help, tooltips and the user guide (`docs/user/blackbox.md`) get the same words.

## Security notes for the Opus review of the screen PR

- "Another server" never turns off the certificate check, the sealing of the password, or the local-listener owner check when the address resolves to this machine; for a genuinely remote address the recorder dials the typed address only after the person accepted the warning, and the accepted address is pinned in the sealed login (a later change of address asks again).
- Remote recording by the recorder service (LocalSystem) over the network widens its reach: add the egress note and a footprint line; the recorder never follows a redirect and sends no credentials before the TLS handshake verified (or the person chose "without checking").
