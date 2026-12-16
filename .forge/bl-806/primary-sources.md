# BL-806 pinned primary sources (not redistributed here)

Every citation in `docs/research/blackbox-sql-vs-brent-ozar.md` points at the **SQL Server First Responder Kit** at commit
`94c281ae29c042330ccf71246090bc4267caae7c`. The verifier `.forge/bl-806/verify.mjs` checks the cited line ranges against local
copies of six files from that commit.

Those copies are not in the working tree: the Kit is third-party source under the MIT licence (its own README, "License" section, says so
at this pin), and this repository does not redistribute it. They were fetched read-only and stay untracked in the worktree. They were
committed once on this branch and removed again, so the branch history still contains them (`git cat-file -e
c12e43804:.forge/bl-806/primary-sp_Blitz.sql` succeeds); nothing in the merged tree reads them.

## How to fetch them again (read-only, no authentication change)

```
gh api repos/BrentOzarULTD/SQL-Server-First-Responder-Kit/contents/<path>?ref=94c281ae29c042330ccf71246090bc4267caae7c \
  --jq .content | base64 -d > .forge/bl-806/primary-<basename>
```

| Local file | Path in the Kit at the pin | SHA-256 of the copy used for the checks |
|---|---|---|
| `primary-README.md` | `README.md` | `d10c8ef3b9a10bc4249efea674f9d7c4aabd5f86e9ef854cb4c4057205055c4f` |
| `primary-sp_Blitz.sql` | `sp_Blitz.sql` | `c2973f45287375fec321a4873d6d29c16e0adb74c31f2c7c499e82ec3ba234de` |
| `primary-sp_BlitzFirst.sql` | `sp_BlitzFirst.sql` | `10d7e6f756f18b1538a9f72f27e117c47470cd0322a527487cf8e9fbdef85021` |
| `primary-sp_BlitzFirst_Checks_by_Priority.md` | `Documentation/sp_BlitzFirst_Checks_by_Priority.md` | `4f2278907dd123c699aeabdea41793185d57d8b1b8ae33f8cf98f7eaa2255bf3` |
| `primary-sp_BlitzIndex.sql` | `sp_BlitzIndex.sql` | `765abde7ee9a7d4378b2122858a56a2c1e62b4ca1c5d9266f241118349dda97a` |
| `primary-sp_Blitz_Checks_by_Priority.md` | `Documentation/sp_Blitz_Checks_by_Priority.md` | `2f2bd4559ce9287d520180b94c767a3dfc58f0f64d5490187332e11183b73197` |

Without the six copies the verifier reports `primary cache absent: <path>` and fails; that is the intended behaviour, not a defect:
the check must not silently pass against an unseen file.

## What the copies were used for

- Bounds (the verifier checks this): every cited `#L<start>[-L<end>]` range lies inside its file, and every cited repository file exists
  with the cited line inside it. The verifier does not read the meaning of a cited line.
- Content (checked by reading, not by the verifier): each cited range was read and names the check the row describes (for example
  `BZ L303` names `Top Wait Stats | 152`).
- No live server, database or product run was involved; the catalogue's "Live proof" line stays **NLV for every numbered row and group**.
