# What's new and release notes

Each release has plain-word notes that the app shows on the Updates page and in the "What's new" window,
and that the GitHub release page repeats under "Highlights". They come from small note files that travel
with the pull requests, so the words are written while the change is fresh.

## For a pull request that people can see

Add one file, `docs/whatsnew/fragments/<short-name>.json` (lower case, digits and dashes):

```json
{
  "schema": 1,
  "headline": "Charts now show what happened",
  "highlights": [
    {
      "label": "Charts",
      "text": "Charts now explain what happened in plain words.",
      "alt": "The charts screen with the new summary line",
      "image": { "screen": "p9-blackbox-list" }
    }
  ],
  "changes": ["Extra lines for the full change list (optional)"]
}
```

Write for someone who has never seen the app: no jargon, no ids, short sentences.

**Rules the tools enforce** (`tools/whatsnew/lib.mjs`, checked on every fragment and again on the final entry in `notes.json` by `compile-notes.mjs`; the message names the file and the rule):

- The headline is **at most 8 words**. It is shown in full, never cut, so a longer one is refused.
- A highlight has **no command lines, flags or file names**: no `--flag`, no `unravis-...` or `unravis <command>`, no path such as `C:\...`; do not name files either (only paths are detected by the tool). Put those in the guide (the `changes` list is not checked).
- The first sentence of a highlight says what the change **means for the person** reading it.

A change nobody can see (build, tests, refactor) needs no file. Write `No visible change: <reason>` in the pull request. Start the line with those words. A pull request that changes app code (Go code or `web/src`), a revert too, without a note and without a reason is refused (`tools/ci/check-whatsnew-note.mjs`, BL-1321).

### Words or a picture (owner guideline, 9 Dec 2026)

A note is not only text. Where a screenshot or a silhouette picture explains a change better than words, add the `image` (and `before` when the old look helps). Where a sentence is enough, write the sentence: never force a picture. Ask of each note: would a first-time investigator understand it faster from a picture? If yes, picture; if no, text.

### Kinds of note

| Fragment has | Shown as |
| --- | --- |
| only `text` | a short note |
| `image` | the words and a real screenshot |
| `image` and `before` | before and after, side by side |

A picture is `{ "screen": "<id from tools/screens/screens.json>" }` or `{ "steps": [ ... ] }` (the same step
language as `tools/screens`), with optional `clip` (a selector, to picture one element), `theme`
(`dark` or `light`) and `wait` (milliseconds). Or the text `"/whatsnew/<folder>/<file>"` to reuse a picture
that is already in the app. The full format is at the top of `tools/whatsnew/lib.mjs`.

"before" is taken from the previous release's program, so it always shows what people had until now.

## At release time

When development for a release is finished, run once (from any folder; it uses temporary worktrees and leaves yours alone):

    pwsh tools/release/Prepare-WhatsNew.ps1          # -DryRun first to see the version and the waiting notes

It:

1. works out the next version from the tags,
2. builds the program from the tip of `develop`, and the previous release's program when a note asks for a "before" picture,
3. takes the screenshots from the demo build into `web/public/whatsnew/<rcNN>/`,
4. writes the entry of the new version into `web/public/releases/notes.json` (the notes, plus the commit subjects since the
   last release as the full change list) and deletes the used note files,
5. commits only those paths and opens ONE pull request into `develop` (`-NoPush` keeps it local).

Running it again for a version that is already prepared but not released yet (more note files arrived before the release slot
promoted) does NOT start over: the new notes are added to the entry that is there. The earlier highlights and change lines stay,
a new highlight that is word for word the same as one already there is not added twice, and the earlier headline and date stay.
With no new note files it changes nothing. If its temporary folder (`unravis-whatsnew-<version>` in the temp folder, kept by a
`-NoPush` run) is still there, the script stops, says whether git knows it as a worktree or it is only leftover files, and prints
the one command that removes it. It never deletes the folder itself.

The notes file and the pictures are inside the program, so the signed update carries them and the signature covers them.
The signed update list, the keys and the signing scripts are not touched.

`Promote-Develop.ps1` checks, read only, before it opens the pull request: no note file may be waiting on the commit it promotes, and
`web/public/releases/notes.json` on that commit must already hold an entry newer than the newest release tag (Prepare-WhatsNew's
pull request merged). If not, it stops and says to run Prepare-WhatsNew. The old `-SkipNotesCheck` is retired (rc.70 to rc.74 went
out without notes through it) and stops with a message. If nothing a person can see changes in the promotion, say so on purpose:
`-NoUserVisibleChange "only CI and release scripts changed"` (a real sentence, at least three words). The sentence goes into the pull request.

When there are no notes at all, the pre-flight also reads every merge since the newest release: each one that changed the app needs
a note or its `No visible change:` reason, otherwise the release fails and names the pull request (it is not skipped).

`Release.ps1` is the last gate. Preflight reads `web/dist/releases/notes.json` (the file the app actually ships) and FAILS when the
version has no entry with at least one highlight or change. The same switch declares a version with nothing visible:
`-NoUserVisibleChange "reason"`. It is ignored when the entry exists, and the reason is written to the audit log (`preflight-ok`).
The Homestretch commands take it too: `hs promote --no-user-visible-change "..."`, `hs release rc --no-user-visible-change "..."`.

Prepare-WhatsNew commits only its own paths and never a generated web file (`web/dist`, `cmd/*/ui`): git hooks are off for that
commit, nothing else may be staged, and the commit is read back and undone if it holds anything else.

`.github/workflows/release.yml` then builds the GitHub release notes with `tools/release/New-ReleaseNotes.ps1`, which puts the same
highlights (words and pictures) in front of the full change list.

Check the result: the headline and highlights are the words people read, so read them once; the commit-subject lines in the full list
are only filtered, not rewritten.

## Checks

- `node tools/ci/test-whatsnew.mjs` runs on every pull request.
- `pwsh tools/release/Test-Release.ps1` covers the release page.

## Preparing the notes early

`tools/release/Invoke-WhatsNewWatch.ps1` makes the notes as soon as note files are waiting on develop, so the slow step is not left to release time. It stops when no note file waits, when a What's new pull request is already open (it takes the waiting notes when it merges), or when a release holds the lock; otherwise it runs `Prepare-WhatsNew.ps1` at below-normal priority. It merges nothing and does not start itself: run it after merging a pull request that carries note files, or from a scheduler (`-DryRun` only says what it would do). Notes made of words only skip the build and the picture capture altogether.
