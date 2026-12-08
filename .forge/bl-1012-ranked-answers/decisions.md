# BL-1012 Ranked answers: decisions for the owner

Only things that change what the owner or the agent sees. The build does not start on a decision it needs until it is answered. All four have a recommendation, and the recommended answer is what the spec and packets assume.

## D-1 What does the list put first?

The PDF asks for "what moved first" (lines 169, 192). The backlog item says "biggest deviations first". They are not the same: a small figure can start rising ten minutes before the big one.

| Option | What the agent sees first |
|---|---|
| A. Time first (recommended) | The figure that started changing earliest. Only figures that passed the size test are listed, so tiny early wobbles are not first. Each item also carries its size rank. |
| B. Size first | The figure that changed most against its own normal. Each item also carries its time rank. |
| C. Two lists | `changedFirst` and `changedMost`, each up to 10. Longer answer, two things to read. |

Recommendation: A. It is what the PDF says, it matches how the investigation engine already orders suspects (earliest onset first, `internal/investigate/evaluate.go:127-151`), and the size test keeps noise out. Both numbers stay in every item, so B or C is a one-line change later.
Blocks: the order rule REQ-004 and the golden files. Nothing else.

## D-2 What is "normal" for a figure?

A series answer has one window. "Changed" needs something to compare with.

| Option | How |
|---|---|
| A. The quiet start of the same window (recommended) | The first quarter of the window, at least 10 minutes, is "normal". The rest is "the part that may have changed". The answer says so in plain words. |
| B. A second window the caller gives | New optional input `reference start/end`. More precise, more to learn, one more read. |
| C. The same length of time just before the window | Unravis reads it itself. Doubles the read; only cheap once BL-1009 roll-ups exist. |

Recommendation: A now. It needs no new input and works on the real data path today. If the incident starts at the very start of the window, the list says "no quiet start to compare with" and lists nothing for that figure, instead of guessing. Ask for B (or C after BL-1009) when real use shows A is not enough.
Blocks: REQ-003 and REQ-005. A changes to B or C add one input to every door.

## D-3 Which figures may appear in the list?

| Option | What |
|---|---|
| A. Every figure the answer holds (recommended for series); for `ops blackbox`, the groups the caller asked for | Matches "all data types merged so the agent sees what moved first". `ranked` names the groups it looked at. |
| B. Only the groups the caller asked for, on every door | Smaller, but the agent has to guess which groups to ask for, which is the problem the PDF names. |

Recommendation: A. The series route already walks every group (`blackbox_series.go:500-530`); the MCP door only filters afterwards (`mcp/blackbox.go:631-636`). A figure from a group the caller did not ask for appears in `ranked` with its group and key, so one more call fetches the line.
Blocks: REQ-002 (the input set).

## D-4 Always on, or only when asked?

| Option | What |
|---|---|
| A. Only when asked, `rank: true` / `--rank` (recommended) | Existing callers see no change (PDF R10). The tool text tells the agent to ask for it first. |
| B. Always on in `blackbox_get_series` and `unravis blackbox series` | The agent gets it without knowing. Adds up to about 4 KB to every answer. |

Recommendation: A. R10 says upgrading must change no existing tool contract; an additive opt-in field is the safest reading. The agent guide and the tool description name it.
Blocks: REQ-010, REQ-011 and the contract text.

## Not asked, decided in the spec (say if you disagree)

- The list holds at most 10 items.
- Words are "changed first" and "changed most". The list never says "caused by".
- Both rises and falls count (free memory falling is a change).
- BL-1012 adds no screen. The charts screen is not changed here.
