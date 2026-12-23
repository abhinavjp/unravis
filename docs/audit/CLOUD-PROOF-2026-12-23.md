# Cloud proof 2026-12-23: built, unticked backlog items

Proof work in a Linux cloud session against real database engines in containers: SQL Server 2022, MongoDB 3.4, 4.4 and 7, and Redis.
The rows in them are generated, so nothing here is live data and nothing is called live-verified.

## Claimed (another thread need not prove these)

- SQL Server, MongoDB and Redis behaviour: BL-016, BL-033, BL-039, BL-1070, BBSC-1, and the recorder's T-SQL (BL-815, BL-816, BL-819; evidence only, no tick).
- Command line, MCP and Code Mode reads of an audit source: BL-951, BL-953, BL-1047, BL-1050, BL-1052, BL-1053, BL-1054, BL-1057, BL-1058, BL-1063, BL-1065, BL-1075.
- Logic fixes waiting only for a check: BL-036, BL-042, BL-044, BL-046, BL-143, BL-146, RV-SRV-1, RV-SRV-4, RV-DAT-2, RV-DAT-4, RV-DAT-5.

## Not claimed

Everything in PR #1364 (the check on the owner's PC), and anything that needs the Windows recorder, an installer, a UAC prompt or a server.

## Result of the first batch

Ticked (CI, test and guard items only; the proof for each is on its backlog line): BL-441a, BL-441b, BL-957, BL-958, BL-CMPL-3, BL-974, RV-CI-2, BL-719, BBCK-13, FID-1, FID-2, FID-3.

FID-2 was first left open in the belief that no pull request workflow ran the sign-off check. That was wrong: ci-tools runs it through tools/ci/pr-text.mjs. The real gap, only two registered screens, is BL-1290.

BL-441a, BL-441b, BL-CMPL-3, BL-974, RV-CI-2 and BL-719 gained the `guard` tag: each is a test or CI check, not shipped product.

## Looked at and left open

- Cases and saved connections are unavailable in a Linux build, so items that need them (for example RV-SRV-1, RV-SRV-4, RV-DAT-4, RV-DAT-5) cannot be run through the product here.
- BL-033: the field probe removes the four payload and header fields on the server, but other values and copies of header maps still reach the app, so the item's "nothing leaves the server" is not fully met.
- BBMX-2: its own text says it stays open until the allow list is empty; it has 16 entries.
- Develop CI: two of the last 100 push runs (51253783560, 51215238382) were cancelled inside Go test shard 1.

## Later batches

BL-716 (four queue gaps fixed), BL-993 and BL-970 in PR 1381, then BL-996, proven by that pull request's own CI run.

## Still open with a named test (sorted by a script from each item's own wording, 2026-12-23; not individually judged)

### Waiting on a check on Windows or the owner's PC (119)

BL-001, BL-002, BL-003, BL-010, BL-016, BL-139, BL-140, BL-130, BL-131, BL-137, BL-143, BL-145, BL-146, BL-1018, BL-148, BL-033, BL-039, BL-044, BL-046, BL-1196, BL-790, BL-819, BL-1152, BL-1153, BL-1207, BL-1205, BL-1240, BL-1230, BL-101, BL-102, BL-105, BL-110, BL-118, BL-119, BL-122, BL-315, BL-323, BL-342, BL-343, BL-347, BL-348, BL-349, BL-350, BL-351, BL-353, BL-362, BL-364, BL-365, BL-366, BL-370, BL-430, BL-441, BL-492, BL-495e, BL-495f, BL-495g, BL-495h, BL-537, BL-521, BL-535, BL-621, BL-622, BL-623, RV-BB-1, RV-SRV-2, RV-SRV-1, RV-BB-10, RV-SRV-9, RV-SRV-11, RV-DAT-4, RV-DAT-8, BL-751, RV-SEC-3, BL-610, BL-710, BL-713, BL-873, BL-745, BL-880, BL-CF-05, BL-CF-06, BL-889, BBFLOW-1, BBFLOW-6, BBSC-1, BL-892, BL-961, BL-962, BL-998, BL-1000, BL-1187, BL-1019, BL-1027, BL-1028, BL-1048, BL-1049, BL-1089, BL-1102, BL-1103, BL-1104, BL-1107, BL-1108, BL-1109, BL-1111, BL-1112, BL-1115, BL-1118, BL-1113, BL-AUD-066, BL-1119, BL-1210, BL-1224, BL-1234, BL-1250, BL-1254, BL-1238, BL-1235, BL-1216, BL-1217

### Waiting on a server (23)

BL-691, BL-812, BL-813, BL-815, BL-1170, BL-1208, BL-123, BL-345, BL-495j, BL-612, BL-952, BL-963, BL-990, BL-1002, BL-1003, BL-1004, BL-1012, BL-1017, BL-1022, BL-1040, BL-1077, BL-1114, BL-1125

### Has an unbuilt part, a decision or a prototype to settle (93)

BL-036, BL-037, BL-698, BL-700, BL-792, BL-808, BL-811, BL-814, BL-1150, BL-1154, BL-1163, BL-1172, BL-1173, BL-1174, BL-1178, BL-1209, BL-1212, BL-1214, BL-1175, BL-1176, BL-1211, BL-164, BL-183, BL-574, BL-344, BL-363, BL-367, BL-369, BL-371, BL-375, BL-450, BL-475, BL-495, BL-593, RV-BB-2, RV-DAT-1, BL-650, BL-660, BL-667, BL-680, BL-753, BL-619, BL-951, BL-955, BL-1047, BL-1074, BL-1075, BL-1050, BL-1052, BL-1053, BL-1054, BL-1055, BL-1056, BL-1057, BL-1058, BL-1059, BL-1063, BL-1065, BL-1066, BL-1068, BL-1070, BL-1072, BL-630, BL-717, BL-830, BL-851, BL-CONNAI-3, BL-992, BL-994, BL-1001, BL-1005, BL-1045, BL-1088, BL-1082, BL-1083, BL-1084, BL-1090, BL-1116, BL-1110, BL-AUD-009, BL-1195, BL-AUD-058, BL-AUD-061, BL-AUD-075, BL-AUD-076, BL-AUD-077, BL-AUD-078, BL-AUD-080, BL-AUD-081, BL-AUD-083, BL-AUD-084, BL-1236, BL-1241

### No stated reason; not yet judged (46)

BL-138, BL-042, BL-802, BL-805, BL-816, BL-817, BL-113, BL-324, BL-341, BL-354, BL-393, BL-422, BL-423, BL-424, BL-429, BL-445, BL-506, BL-496, BL-538, BL-539, RV-SUP-1, RV-BB-9, RV-DAT-2, RV-SRV-3, RV-SRV-4, RV-SRV-5, RV-DAT-5, BL-662, RV-BB-5, RV-BB-6, RV-BB-11, RV-BB-12, RV-SUP-2, RV-SUP-5, RV-SUP-6, RV-SUP-7, RV-SEC-5, RV-SEC-6, BL-953, BL-CF-02, BL-CF-08, BBFLOW-16, BL-1105, BL-1106, BL-1117, BL-1180
