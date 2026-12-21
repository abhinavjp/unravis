Cost: about 340k tokens for three fresh Sonnet reviewers (first-time user, experienced operator, error-prone user), about 5 min each, run in parallel.

## Blockers and majors found, and what was done
| Finding (persona) | Result |
|---|---|
| Test with empty SQL login says Works (operator, error-prone) | Fixed: test blocked until user and password are typed, boxes marked |
| Next and Install work untested (all three) | Fixed: Next warns once (routine decision R1); Review shows what will be installed |
| Review omits MongoDB (first-time, operator) | Fixed: Review lists the server, login type and the Mongo address, sign-in database, encryption |
| Mongo string with several hosts rejected with a false message (error-prone, operator) | Fixed: first host used, rest listed as Not used; empty address gives its own message |
| Mongo sign-in method X.509 silently dropped (first-time) | Fixed: listed under Not allowed with the reason |
| Sign-in database shown as admin as if typed (operator) | Fixed: marked (default) |
| Greyed trust checkbox confusing (operator) | Fixed: row hidden unless it applies |
| Stale "Type the server name" after a good paste (error-prone) | Fixed: result cleared on paste |
| Login refused text names both sign-ins (all) | Fixed: text matches the chosen sign-in |
| Mongo certificate error has no link (operator) | Fixed: "Show the encryption choice" |
| Typing a remote name under On this PC gives no warning (error-prone) | Fixed: warning line under Server name |
| Header chip says Not tested after a failed test (error-prone) | Fixed: shows Failed |
| After Done no next action (all) | Fixed: Install becomes Open the Blackbox charts |
| Redis card a dead note (operator) | Fixed: says Redis keeps its own step |
| Scope text lower case, Mongo scope missing (operator) | Fixed |
| Jargon (PEM, CA, TLS, NT SERVICE, sealed) | Rejected here: kept exact where an owner must match another tool; plain words behind the ? in the build (existing app copy) |
| Yellow bar unclear, 390px layout | Rejected: prototype-only controls (R8); desktop only |
Round limit: one review round per persona, then fixed. No third round without asking.
