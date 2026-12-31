# Wave 1 of typed codes

PR: https://github.com/buidangphuc/agora/pull/217. Built 2026-12-31. Gated commit: `bde461db1`.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| C1 contract | typed-code-contract | 2 | 1 major: the proposal had no data classification, so the repository check was red although the report said green | `NotificationParams` has a carrier name; three codes for a refunded return. `ListListingsRequest.status_filter` is one value, not repeated |
| C2 wrong today | copilot-phrases-share-preview, one-word-per-code | 3 | 2 majors: a "không" at the end of one clause removed the stock claim of the next; a requirement without an error scenario | The voucher text stays "Hết lượt" of admin. The label tables for staff lie in `apps/admin`, their only reader |
| C4a listing status | none, no specified behaviour changes | 2 | 1 major: the guard missed `ANY`, `CASE`, casts and `COALESCE` | Three assertions of `search` changed, because held, banned and pending_review now keep their name |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| CI of `bde461db1` | green: repo, tools, go, python, web |
| `make check`: listing, search, referral, with stores | green; nothing skipped |
| ai suite | 1898 passed, 0 failed, before the two plural words; their test file: 48 passed after them |
| Web suites in the lane: buyer 2655, admin 1573, seller 1280, packages/web 1180 | 0 failed |

Not run, and why: the e2e runs on `dev` after the merge. To look at there: `seller_marketing_hub`, `seller_bulk_ship`, `ops/cockpit_metrics`, `ai/chat_copilot`, `share_links`.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| `listing` read the text field that C1 had just deprecated; the linter refuses that | `make check` and the CI of the merged tree | none: each branch was green alone | C1 deprecates a field and C4a rewrites the line that reads it |
| Two proof lines named a test that the fix above renamed | CI, jobs `repo` and `tools` | `parts.py repo` on this machine | it was not run again after the fix |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A package that deprecates a field also moves its readers, or no other lane of the wave may touch them | rule for the next plan of a wave | packages.md |
| A fix of the integrator renamed a test and broke a proof line; the repository check had run before it, not after | dropped: the rule exists, `parts.py repo` on the last commit | none |
| A full disk of Docker looks like flaky store tests and like a broken Gitea. The Go build cache had grown to 48 GB | dropped: known trap, noted on the machine | none |
| `biome` from the repository root uses other settings than the apps | dropped: each lane met it once and the CI refuses it | none |
