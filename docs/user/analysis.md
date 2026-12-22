# The analysis screens

These screens help you find what was slow, and when. Some compare a current period with a reference period, and some read one time window. Keep Unravis running with a source connected. The same answers are available from the command line and from AI tools. All of them only read.

## Command line and AI tools

| On screen | Command | AI tool |
|---|---|---|
| Traffic and slowness, the ranked APIs | `unravis audit compare`, `unravis audit groups` | `audit_compare`, `audit_get_groups` |
| Operation table | `unravis audit operations` | `audit_get_operations` |
| One API's timeline | `unravis audit timeline`, `unravis audit timelines compare` | `audit_get_timeline`, `audit_compare_timelines` |
| Patterns | `unravis audit patterns` | `audit_get_patterns` |
| Patterns, minute by minute | `unravis audit stall-minutes` | `audit_get_stall_minutes` |
| Daily and hour views | `unravis audit daily`, `unravis audit hourgrid`, `unravis audit endpoint-daily` | `audit_get_daily`, `audit_get_hourgrid`, `audit_get_endpoint_daily` |
| Requests and request volume | `unravis audit requests`, `unravis audit slowest`, `unravis audit breakdown` | `audit_get_requests`, `audit_get_slowest`, `audit_get_breakdown` |
| Activity around a time | `unravis audit activity` | `audit_get_activity` |
| Slow call | `unravis call trace` | `audit_get_call_trace` |

Run `unravis audit guide` (AI tool `audit_get_guide`) first: it says how to read the numbers and what they cannot prove. `unravis glossary` explains each word. Add `--help` to a command to see what it needs.

An AI host with limited access (AI access in the app) can use only compare, groups, timeline, compare timelines and breakdown from this table, plus requests, slowest and activity if you approved evidence. The other tools are for an AI tool you run yourself on this PC. In code mode each AI tool above is a function with the same name, for example `unravis.audit_compare`.
