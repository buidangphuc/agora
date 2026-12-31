# Wave 4 of money-flows: `payment` answers (M4)

Branch `feat/payment-answers`. Built 2026-12-31. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| The contract | `payment-answers-contract` | 1, approved with 4 minor findings | none | none that stayed |
| `payment` | `undo-reconciliation`, `balanced-ledger`, `undo-answers`, `transfer-answers` | 2 | 2 majors | the subject of the undo rules is `<order>/<undo>`; migrations `0008_refund_by_hand` and `0009_claim_indexes` |
| `order`, gateway, admin | `order-reads-answers` | 2 | 1 major | `ListOrderMoney` has a fourth period, the release of the order |
| The older books go | `old-books-removal` | with the merged branch | none | migration `0010_old_books`; the lock key of a seller is `seller_ledger:` |
| The merged branch | all | 4 lenses, then 1 round of fixes | 7 minors, none refuted | - |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `payment`, `order`, `gateway`, `identity`, `referral` | green, no skipped test |
| `go test` of `contracts` and `packages/go` | green; `TestServeStopsGracefullyOnCancel` failed once under load and passed alone |
| `npm run check` of `packages/web` and the four apps | green |
| `pytest --collect-only`, `tools/ci/parts.py repo` | green |
| The seam on 60000 orders (130207 undos, 380414 bookings) | no refusal, about 7 s; before the removal of the older books |
| `BookUndo` on a local Postgres, 2000 returns one after another | p50 1.9 ms, p95 2.5 ms |

Not run, and why: e2e runs on `dev` after the merge. Task 5.4 of `old-books-removal` names the features.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| A release that got lost was in no nightly comparison: the order last changed two weeks before | the lane review | the attack on the specs | the spec named the rule but not the period in which the order is read |
| The race test of settlement and cancel was red at random, and the store in memory had two faults behind it | the lane review | the builder's own run | it saw the red once, repeated the test and went on |
| The table of e2e edits in the design was ticked but not done | the lane review | the builder's report | the task named several files and one tick covered all |
| The indexes of two claims were useless once the states became parameters | an open point of the builder, then `EXPLAIN` | the guard test on SQL words | it checks the words, not the plan |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A partial index needs a literal in the query; a state that becomes a parameter can switch it off | a test reads the plan with `force_generic_plan` | `claim_plan_pg_test.go` |
| A test that is red once is a finding, not noise | the open points of a builder are closed before the review of the merged branch | this record |

## Open

- A lost `OrderReturnsClosed` is reported by the nightly comparison and sent again by hand (`docs/runbooks/reconciliation.md`).
- An undo that is wrong itself needs a release of `order` and a one-off command.
- xu and stock are not compared yet.
- `payment` starts before `order` in the release. The development data of both is reset together or not at all, on the owner's word.
- Until logistics wave 3 the seller of a lost parcel keeps the shipping fee. From M6 the seller keeps a goodwill compensation when the buyer later returns all goods without the shipping fee.
- No e2e scenario covers the release of a cancelled order, the choice of Agora in the form, or an account deletion that waits for a refund. Unit and integration tests do.
