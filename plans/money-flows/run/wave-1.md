# Wave 1 of money-flows

PR: see the branch `feat/undo-calc`. Built 2026-12-31. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| M1 one calculation | `one-refund-calculation` | 1, approved with 5 minor findings; the integrator read the fixes | none | `refundsplit` is deleted and not grown; the basis of voucher and commission stays the whole value until M2, because `payment` does not store which part was goods |

## Results

| Check | Result (pass, fail, skip) | Time |
|---|---|---|
| Random orders of `undocalc` | 200,000 pass | - |
| `make check UNIT=contexts/ordering/order` | green | 7 min on a loaded machine |
| `make check UNIT=contexts/payment/payment` | every package green except `internal/app`: 3 of 5 red broker tests pass alone; `TestServiceOutlivesABrokerThatStopsBeforeTheCommit` and `TestASettledPaymentReachesThePaymentTopicOnceAlsoAfterABrokerOutage` stay open: the disk of Docker was full (08:39, "no space left on device"), and the unchanged code could not start a container either. To be run again before the push | 7 min on a loaded machine |

Not run, and why: e2e runs on `dev` after the merge.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| A fix after the approval added a branch only for rows of the old rounding rule | the integrator | the review | an approved lane gets no second round after its fixes; the branch was reverted, because the repository keeps no compatibility code |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| Partial refunds in the dev data were rounded half up, and the nightly reconciliation reports them after the release | reset the payment data of `dev` with the release, on the owner's word | this record |
| The design needs the goods part of a payment in `payment` before commission can follow goods | the plan says so in M1 and M2 | `plans/money-flows/plan.md` |
