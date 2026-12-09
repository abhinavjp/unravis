# Research note: earlier-cases-copy (copy your earlier data into a shared or new install)

Saved 2026-12-09. Reuse for 30 days. One web pass; the searches turned up how-to pages and forum threads, not usability studies, so the patterns below are what those pages show, not measured results.

## 1. Goal and real data

Start screen, card "Your cases on this computer", on a PC set up for everyone. The old dead-end note ("N cases ... are still in your own Windows folder ... Unravis here does not show or move them") becomes a way to COPY those cases into the shared list. Real API: `POST /api/cases/copy-old` returns `{copied, already, skipped, cases:[{title, status: copied|already|skipped, reason}]}`; the list call gives `oldCases` (a count, no titles). Facts: copying only reads the old folder; each person copies their own; a second run copies nothing twice; copied cases stay open; cases with their own key or a master key are skipped with a reason; Ledger theories are not copied. Failure text today is the server's `oldCasesFailedText`. Real titles for the prototype: "Payroll slowdown, 3 Dec", "Leave balance mismatch", "Gratuity run, Nov".

## 2. What similar screens do

- [Edge, "Import browser data"](https://support.microsoft.com/en-gb/help/4533249/microsoft-edge-whats-imported-from-google-chrome): pick a source profile, tick what to bring, one Import button; the source browser is left as it is.
- [Firefox Import Wizard](https://support.mozilla.org/en-US/kb/import-data-another-browser): pick browser and profile, then data types; some types (Chrome payment methods on Windows) cannot be imported at all and the page says so up front.
- [Pipedrive import](https://support.pipedrive.com/en/article/importing-errors-and-skip-files): after the run, a count of imported and skipped items and a downloadable skip file with a reason per row.
- [WooCommerce Import Export, failed-rows retry](https://www.webtoffee.com/docs/imp-exp-suite/troubleshoot-import-failures/): failures grouped by cause, a "retry failed only" action, and a "Not attempted" label for rows an early stop never reached.
- [commercetools partiallyImported state](https://docs.commercetools.com/api/releases/2026-03-10-introduced-partial-import-state-for-import-operations): "partly done" is its own state, not success and not failure.
- [Bitwarden import FAQ](https://bitwarden.com/help/import-faqs): imports do not check for duplicates, so a second run doubles everything. A warning we must avoid by design (our second run copies nothing twice).
- [Windows Installer per-user vs per-machine](https://learn.microsoft.com/windows/win32/msi/installation-context): per-user data lives in each user's profile; moving to a shared install means each person's data is moved or copied on their own. No standard "migrate everyone" step exists.

## 3. Patterns to copy

- Count in the button ("Copy 3 earlier cases"): says what happens and how much, one primary action.
- "Originals stay where they are" right beside the button: the fear with any import is losing the source; Edge and Firefox both leave it alone.
- Result as numbers first ("Copied 2 of 3"), then the rows that arrived, then only the exceptions with a plain reason each.
- A mixed result is its own state, not a green success and not a red failure (commercetools).
- Idempotent re-run: a second run adds nothing twice, so "Try again" is always safe.
- Failure keeps the one next action ("Try again") and says nothing was changed.

## 4. Patterns to avoid

- "Import successful" with no list of what did not come (Cleverence, Anaplan soft failures).
- Duplicates on re-run (Bitwarden).
- A downloadable skip file as the only place reasons live; our list is 3 items, show them inline.
- Per-item pickers and mapping steps: the user wants "bring my old work", not choices.
- Technical words in the main text (DPAPI, sealed, layout); details behind "What does this do?".

## 5. Visual style

One focal point (the panel above the list with one primary button), at most three things competing (panel, rows, dimmed neighbours), status by icon shape plus word (check, lock, warning triangle) never colour alone, "Copying" shown as a moving bar, detail (what exactly is copied and not) collapsed behind "What does this do?", calm dark theme exactly as the real card, flat bordered panel with space, no side stripes, no gradients.
