# Wave 4 of after-track-d

Built 2026-12-25. Base: the lanes started at db4b905df (the test rework, one commit before its end); the wave is integrated on `main` 2874733c8.
Together with [wave 4a](wave-4a.md) this closes wave 4.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| T2 | password-reset-by-email | 1 | none, 2 minor: a password over 72 bytes gave a server error, and a signed-in password change left mailed reset links valid | The request page shows one error, the same for every account, when a call is refused or fails; the reset request still looks the account up by username |
| T6 | kyc-document-pin, listing-decision-notice, listing-image-size-limit | 1 | none, 1 minor: a decision without a seller id made a notice that nobody can read | An approval compares the documents twice, before the audit event and before the update; a submission from before the change can only be rejected |
| M6 | order-visibility-fixes | 2 | 1 major: the branch reversed a specified behaviour of `order-receipt-completion` without changing its spec, test and feature entry | The seller's line total is net of the bundle discount; one e2e scenario covers the reminder and the missing tracking code |
| T8 change C | none, tooling only | 2 | 1 major: the 27 files were still there, because the guard hook refused the delete; the owner ran it | The readiness questions of the release gate moved into the release skill; `.gitleaksignore` keeps two fingerprints for the git history |

## Results

The owner limited the tests of this wave to the new and changed code on 2026-12-25.

Code commit 7c19b77a6. After it only specs, plans and this record changed.

| Check | Result (pass, fail, skip) | Time |
|---|---|---|
| `specs`, `features`, `repo`, `proto`, `tdd` on the merged tree | PASS | `tdd` over 10 min |
| `go test -race` on every changed Go package | PASS: `order`, `payment`, `analytics` and the order contract after M6, `identity`, `verification`, `listing`, `notification`, `gateway` and their contracts after T2 and T6 | |
| Web tests related to the changed files, type check, lint | PASS: buyer 126, seller 295, admin 107 tests | under 1 min |
| e2e: the 6 new scenarios and 10 that share their code, on an environment without the AI batch units | 16 passed | 2 min |

Not run, and why: the full `go`, `python`, `web` and `tests-asdlc` jobs on the merged tree, `next build` as a gate job, and the full e2e suite, by the owner's
decision. `tests-asdlc` passed on the lane of T8 change C, the only lane that changes the tools.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| The revenue property test of `analytics` expected UTC days, although days are Vietnam days since wave 4a | The `go` job of two lanes | The `go` job of the test rework | Not known; the session that owns the test fixed it in PR 170 |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| `make proto` makes only the Go stubs. After a merge that changes the contract, the web stubs of `packages/web/contract` are old, and a web app fails its type check | dropped | Rules change only between waves; proposed for `SKILL.md`, step 4 |
| The disk ran full while several sessions built, and tests failed with write errors and timeouts | dropped | Cause outside the repo; the affected tests passed when run again |
| The first start of the environment failed: Postgres had lost its network when the migrations began. The second start worked | dropped | Cause not found |
| A lane that deletes folders stops at the guard hook and uses two review rounds for it | dropped | Proposed: give the owner the delete command before the lanes start |
