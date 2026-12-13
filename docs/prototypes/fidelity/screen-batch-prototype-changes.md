# Blackbox status fidelity prototype changes

- The recorder's save bar now names the previous and selected process limits with their estimated daily disk costs, matching the app's unsaved change summary.
- Saving a recorder configuration that turns off Process list now says “Process list is now off. No programs are recorded.” because that is the effect of the saved change.
- A successful MongoDB “Check connection” now names the saved address and encryption setting and confirms that the check saved nothing, matching the facts the app reports.
- The Redis detail on another server now says “Not known from here” because that server's Blackbox does not report Redis status.
- The MongoDB detail on another server now says “Not known from here” because that server's Blackbox does not report MongoDB status.
- The Redis and MongoDB help boxes on another server now explain Windows approval and what “Test only” does, matching the app's guidance.
