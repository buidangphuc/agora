# Wave 5 of money-flows: feedback (M5)

Branches `feat/payment-answers-plainly` (PR 233, merged) and `feat/refund-feedback`. Built 2027-01-01. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| `payment` | `payment-plain-answers` | 2 | 1 major | migration `0011_unmatched_transaction_index` |
| Contract and words | `undo-feedback-contract` | 2 | 2 majors | none that stayed |
| `order`, gateway, `analytics` | `order-tells-the-stage` | 2 | 1 major | `UndoDecided.closes_goods` was added for an open point of logistics |
| `notification` | `notices-of-money` | 1, approved with 3 minor findings | none | parcel notices skip an erased reader |
| Buyer, seller, admin, e2e | `feedback-in-apps` | 1 to 2 for each app | 1 blocker, 2 majors | a tab shows its oldest age beside the count |
| The older way goes | `feedback-removals` | with the merged branch | none | a claim without an undo has the channel of its order |
| The merged branch | all | 4 lenses, then 3 rounds of fixes | 1 major, 11 minors, none refuted | settlement rows keep the notation of prices |

The specs were attacked by three readers before the build: 29 findings, 13 of them major, some named twice. They were then fitted to logistics step L3, which changed six facts they rested on.

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `order`, `notification`, `payment`, `analytics`, `gateway` | green |
| `go test` of `contracts` and `packages/go` | green, 54 packages |
| `npm run check` of `packages/web` and the four apps | green |
| `next build` of the buyer, seller and admin app | NEXTBUILD |
| `pytest --collect-only`, `tools/ci/parts.py repo`, `buf breaking` against `main` | green |

Not run, and why: e2e runs on `dev` after the merge. Task 5.4 of `feedback-in-apps` and task 1.9 of `feedback-removals` name the features. The screens were not opened in a browser.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| An open goodwill form lost its refund id when a read failed, so that a repeat could refund twice | the lane review | the component tests of the builder | they drew the form alone and not the page that reads again |
| A main spec still asked for a sentence that the step removed | the review of the merged branch | the fit of the specs to `main` | it compared the requirements that a delta touched, and this one had none |
| A repeat by staff did not start the age of a waiting undo again | the lane review | the test of the scenario | it covered only a refused undo |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A rule that the apps copy comes back with the next screen | the source test `no-own-rules` reads the three apps | `packages/web/contract/src/views/no-own-rules.test.ts` |
| Five lanes side by side cost no more time than two when the contract, the words and the owner of every file are fixed first | later steps do the same | this record |
| A builder ran a formatter from the wrong folder and touched 1,300 files | the brief of every lane names the folder | this record |

## Open

- `notification`, `order`, `payment`, `gateway` and the apps go out in one release; `notification` starts before `order`, `analytics` after it. Migration `0004_notice_audience` empties the development notices.
- A sale event from before the release has `closes_goods` false, so a vouchered order cancelled in that window stays in the sales figures.
- `ReturnChanged` and `UndoProgressed` have no golden file that `notification` reads. Only `UndoDecided` has one.
- Until M7 the buyer app hides the dispute button by its own list of disputes, and rulings, holds and cash debts have no notice.
- xu come back without an end date, and no line says whether a voucher came back.
