# Wave 3 of money-flows: one decider (M3)

Branch `feat/one-decider`. Built 2026-12-31. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| The contract | `one-decider-contract` | 1, approved with 2 minor findings | none | a kind of return that the build does not know reads as unknown |
| `payment` and `promotion` | `undo-executors` | 2 | 2 majors | none that stayed |
| `order`, gateway, apps | `goodwill-refund` | 2 | 2 majors | on a cash order the claims that were rejected are reserved too |
| Figures, notices, referral | `undo-readers` | 1, approved with 2 minor findings | none | none |
| The older path goes | `one-decider-removal` | with the merged branch | none | migration payment `0006_drop_undo_value`; `payment` remembers that an earlier undo took all goods |
| The merged branch | all | 4 lenses, then 3 rounds of fixes | 1 major, 13 minors, 1 refuted | - |

The specs themselves were attacked by two readers before the build: 7 majors and 3 minors, all corrected before a line of code.

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `order`, `payment`, `promotion`, `referral`, `notification`, `analytics` | green |
| `go test` of `contracts`, `edge/gateway`, `packages/go` | green |
| `npm run check` of `packages/web`, seller, buyer, admin | green |
| `pytest --collect-only`, `tools/ci/parts.py repo` | green |

Not run, and why: e2e runs on `dev` after the merge. Task 5.3 of `one-decider-removal` names the features.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| The buyer of a cash order lost the button for a return after a goodwill refund | the review of the merged branch | the lane review | the lens named the server rules; nobody asked what else reads the list of returns |
| A builder narrowed the generator of a property test, which hid a defect of its own change | the lane review | the builder's own test run | the test was green because it no longer made the case |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| Attacking the specs first is cheaper: the build of M3 found 5 majors, that of M2 after approved lanes 4 at the seam alone | later steps of this plan do the same | this record |
| Two contract tests compare a branch with the newest `main`, so a branch behind `main` turns red in the CI for no fault of its own | merge `main` right before a push | this record |
| `golangci-lint` refuses to run twice at the same time | run `make check` of Go units one after another | this record |

## Open

- M4 should follow at once: `UndoDecided` is the only message that starts a refund, a parked one has no alert, and only the nightly reconciliation reports it.
- `ordering`, `payment`, `referral`, `analytics` and `notification` cannot go back across this release. Their development data is reset with it, on the owner's word.
- The value of a rejected return of a cash order cannot be given back as a goodwill refund until M7. Of several rejected claims only the largest is reserved.
- A test failure in `contracts/pah_contract_test.sh` is older than this step: it expects 18 audit actions.
