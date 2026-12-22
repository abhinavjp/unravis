# Drift: servers-wizard (Servers copy and its progress)

Prototype: web/prototype/servers-wizard-copy-progress-PROTOTYPE.html (contract docs/prototypes/contracts/servers-wizard.md).
Built: the Servers wizard (web/src/components/servers/). BL-AUD-084 built the 8 strings that work on real data (Salt master address,
the trust step's compare line, the key check sentence, Commands to run, Copy a note for your IT admin, Current file progress, the slow
link note, Case window only). The app then held 91 of the prototype's 111 strings (82%, `node tools/requirements/check.mjs` rule S5,
slug `servers-wizard`, minPct 80), measured on PR 1156 (external2/integration).

Owner-Cite: cmsg_01DwkXosespyiK2P96Piv7XHASL5noKHKrfkpQJxG8RH96 (Abhinav, 22 Dec 2026 09:10 UTC, decision page R3, BL-AUD-084.rest:
"APPROVE record the 20 missing Servers copy strings as differences, each with its owning item")

## The 20 strings the app does not show, each with its owner

| Prototype text | Owner | Why it is not in the app |
|---|---|---|
| Preview controls | The prototype itself | The prototype's own preview bar, not a feature |
| Salt on Linux | The prototype itself | Preview bar button |
| Salt on Windows | The prototype itself | Preview bar button |
| Light theme | The prototype itself | The prototype's own header toggle; the app's theme toggle is in the app header |
| Dark theme | The prototype itself | As Light theme |
| Connect to the server directly in this preview. | The prototype itself | Preview-only note |
| Application, System, IIS-W3SVC-WP | The prototype itself | Example data; the app shows the server's real logs |
| Ubuntu 22.04 | The prototype itself | Example data |
| Month-end close, 18 Nov | The prototype itself | Example case name |
| Login errors, 25 Nov | The prototype itself | Example case name |
| Web requests the machine served. | The prototype itself | A `KIND[].tip` value the prototype never shows |
| Read in place and saved as a file on your PC. Nothing is saved on the server. | The prototype itself | As above |
| Always squeeze | BL-831 | No compression option on the server side yet |
| Never squeeze | BL-831 | As above |
| Everything is squeezed, zips too. That costs the server more CPU and saves almost nothing on a zip. | BL-831 | As above |
| Nothing more to fetch for the items chosen. | BL-831 | Background fill needs a new collector |
| Copy was cut at 20 minutes | BL-734 | BL-734 removed the 20-minute limit, so the words would be untrue |
| Continue to pick up where it stopped. | BL-734 | As above |
| See what it has | Direct route (parked by the owner on 26 Nov) | The prototype marks going straight to one server "later" too |
| What this server has | Direct route (parked by the owner on 26 Nov) | As above |

When an owning item builds its part, its strings come off this table and `minPct` for `servers-wizard` rises with the measured value
(the ratchet in docs/requirements/screens.json).
