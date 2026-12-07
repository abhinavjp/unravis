## Parity

Rows 3, 33a and 41 of `docs/research/ui-parity-gaps.md`. This change is the case card "Redis connection" (Server, Port, User name, Password, Name, "Save connection").

| What the card does | Command line | MCP | Code mode |
|---|---|---|---|
| List saved Redis connections | `unravis connections list` (built, no password) | `connections_list` (built) | `unravis.connections_list` (built) |
| Save a Redis connection with a password | **By design, window only.** `unravis connections save` is a refusal (row 33a): the window owns the credential and the sealed store. | by design no | by design no |
| Add the address to a case | **Follow-up, not in this PR** (row 3): `unravis cases sources add-address --case <id> --kind redis --address host:port --yes` | by design no (they do not write to cases) | by design no |
| "Use it for recording" (set the Redis login on the recorder) | by design window only (row 41: secrets, never MCP or Code mode) | by design no | by design no |

### The follow-up command

The existing cases CLI file was not in this change, so the command is described here and not built.

```
unravis cases sources add-address --case <id> --kind redis --address host:port --yes
```

- `--kind` is `redis` or `sql` (the same kinds as the window's address step).
- `--address` is a host name or address with an optional port (default 6379 for Redis). It is checked like the window checks it: no user name, no password, no web address in it.
- No secret is taken or printed. A user name, password or name is not accepted here; a saved connection is made in the window.
- `--yes` is required, like other write commands. Without it the command prints what it would add and changes nothing.
- It runs the same reachability check and prints one line: "Reached host:port." or "Could not reach host:port. <reason>. It stays on the list, marked."
- Same limits as the window: at most 200 sources, and an address already on the case is refused.

### Not verified here

The sandbox copy has no Go or Node. The new unit tests (`web/tests/blackbox.status.redissave.test.cjs`) and the Svelte card were not run. Live steps against Memurai stay **blocked** until Memurai (and the keeper, for a Redis with a password) run on the PC.
