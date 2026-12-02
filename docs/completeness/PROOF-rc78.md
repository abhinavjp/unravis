# rc.78 completeness gate proof

`node tools/completeness/check.mjs --mode agent --base 4b6f76b2^1 --head 4b6f76b2`

The rc.78 tree predates the factory modules (PR 632), so the stubs ran here; on develop the real modules run (see REPORT.md).

```text
1. BBCHK-2 is ticked. Where is the button? What are the clicks from home? Which test starts at home and reaches it? [R1:BBCHK-2]
   Missing entry point, click path or CLI command, named test, verified tag.
   To close: Add the Path, a named test that contains the item ID, and a verified tag, or untick the item.
   factory: stub, module not landed
2. Where is the button? POST /api/blackbox/check-connection has no caller in the web app, CLI or MCP. [R3:POST /api/blackbox/check-connection]
   Registered in internal/server/blackbox_check.go.
   To close: Add a caller or factory entry, or document the intentional API-only use within two lines of the registration.
   factory: stub, module not landed
3. Which passing test proves BBCHK-2? [R4:BBCHK-2]
   name an existing Playwright spec or Go test file
   To close: Name an existing spec that contains the item ID and make its targeted run pass.
   factory: stub, module not landed
```
