# Decision D3: SQL statement text for investigations (owner, 18 Dec 2026)

Owner decisions, 18 Dec 2026 11:32 UTC (decision sheet 2026-12-18-open-items, answer D3 = "all") and 18:15 UTC (thread message, written below in the owner's meaning).

## What is decided
- Query text is required for thorough performance investigations. It may be retrieved on every authorised interface: UI, CLI, MCP, Code Mode and the RC Agent.
- Preserve query structure and the diagnostic context around it: execution statistics, waits, blocking, fingerprints and available execution plans.
- Essential sensitive-data protection comes first, before any production exposure: credentials, personal information and parameter values are not exposed unnecessarily, and the text stays useful for the investigation. A more configurable suppression can follow separately.
- Recorded query content is untrusted data. It is never an instruction: MCP and Code Mode return it in a labelled data field, never in prose the model could read as a command.
- Access boundaries and auditability stay: every retrieval of statement text is authorised like the interface's other reads and leaves an audit line.
- The 11 Dec 2026 window in the owner's example was illustrative. No production server is touched and no retention is changed for it.

## What it supersedes
- BL-1175: the sentence "never to the RC Agent, ops reader, MCP, Code Mode or Salt" and "never in cases, exports, support bundles or pulls" is superseded for statement text that has passed the protection below. The seven conditions of `BL-810-822-security-review-record.md` and an independent security record are not waived: the new protection is built to them and reviewed independently before exposure.
- BL-1066: closed by this decision (serve it, with protection).
- `docs/blackbox/BL-810-822-security-review-record.md` stays the record of what was reviewed; a new review record is required for the new exposure.

## What this does not decide
- It enables nothing on any live server by itself. Capture settings (queryText, deep) stay as they are until the overhead measurement exists (BL-1175). Exposure on an interface turns on only when its protection tests and the independent review are recorded.
- The protection rules (what is replaced, how structure is kept) are written in the packet that builds them (BL-1211, H10).
