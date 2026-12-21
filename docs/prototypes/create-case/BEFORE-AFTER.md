# Create case: before and after (v1.3 to v2.0)
All pairs 1280x720, dark. Before = previous spec build, after = current. Evidence in `evidence/before-after/`.

| State | Before | After | What improved |
|---|---|---|---|
| Name, empty | evidence/before-after/name-empty-before.png | evidence/before-after/name-empty-after.png | shorter hints, key help says what it does |
| Sources list | evidence/before-after/src-list-before.png | evidence/before-after/src-list-after.png | "Pick a kind below", footer no longer contradicts the header, less chrome |
| MongoDB form | evidence/before-after/src-mongo-before.png | evidence/before-after/src-mongo-after.png | about 170 px more room for the form, sticky Add to case, no password in markup |
| Review | evidence/before-after/rev-ready-before.png | evidence/before-after/rev-ready-after.png | no nested list scroll, plain counts line, clearer history wording |

Non-visual: focus moves into forms and back, Leave dialog traps focus, Next explains itself by aria-disabled, stepper has aria-current. See SPEC section 9.
