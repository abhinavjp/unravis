# AI-readable switch (BL-1007): questions for you

**Answered 28 Dec 2026** (on and off both ask; none pre-ticked; one connection may allow several databases; no administrator name; words kept). The prototype now follows these; see `REVIEW.md`. The questions below are kept as asked.

Prototype: `ai-readable-mark-PROTOTYPE.html` in this folder (double-click; the list at the top picks a state). Connection names are invented.

Already decided by you, not asked again: it is a real switch, and Windows asks for administrator approval (8 Dec, D-1 B).

Not checked on a real PC: the Windows prompt, the helper behind the switch and the key keeper answers. The switch specification (packet P-10) is not written yet.

## 1. Does turning it OFF also need the administrator prompt?

- A (recommended): Yes, on and off both ask. This is what the key keeper does today.
- B: Off needs no prompt. Stopping access gets easier, but the key keeper must change and needs a security review.

Example: at 2 a.m. you see the agent hammering "Payroll audit (live)". With A you press the switch and approve one Windows prompt. With B it is off in one press, and so could anyone using your window.

## 2. Which questions are ticked when the panel opens?

- A (recommended): None. "Tick all eight" is one press.
- B: All eight.
- C: A safe starter set: totals and speed, which hours have data, how much data is stored.

Example: you allow "Orders audit (live)" in a hurry. With B the agent can also list single requests, though you only wanted totals.

## 3. One database per saved connection: acceptable for now?

- A (recommended): Yes. To allow a second database, save a second connection. Each one is its own Windows prompt.
- B: One connection can allow several databases. Key keeper change and security review, as a later item.
- C: As A, plus tick several connections and approve them all with one Windows prompt.

Example: 30 audit databases on one server mean 30 saved connections and 30 prompts with A. With C, 30 saved connections and 1 prompt. The saved connection limit is 40.

## 4. Should the screen show the administrator's name?

- A (recommended): No. Show when it was allowed and the change number. The key keeper logs who.
- B: Show the name too. Key keeper change and security review.

Example: A shows "Allowed 41 days ago, change 3". B shows "Allowed by PCNAME\admin, 41 days ago".

With either option, after you turn it off the screen can say so only until it is reloaded. The key keeper's list keeps nothing about removed entries; its log does.

## 5. Are these the words?

- A (recommended): switch "Let the AI agent read this"; labels "AI can read", "AI cannot read", "AI blocked: allow again".
- B: switch "AI access"; labels "On", "Off", "Paused".
- C: A, but "RC Agent" in place of "AI agent".

Example: someone changes the saved sign-in of "Billing audit (UK)". A says "AI blocked: allow again". B says "Paused", which does not say what to do.
