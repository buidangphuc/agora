# Wave 6 of money-flows: returns by line (M6)

Branch `feat/return-lines`. Built 2027-01-01 to 2027-01-02. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| Contract | `return-lines-contract` | 1, approved with 2 minor findings | none | none that stayed |
| `undocalc`, `payment` | `returns-name-their-lines` | 1, approved with 1 minor finding | none | `Decide` also refuses inputs that do not fit the lines |
| Words and shared components | `return-lines-contract` | 3 | 3 majors | `QuantityPicker` keeps a number above its limit only with `keepAboveMax` |
| `listing` | `stock-comes-back-by-part` | 1, approved with 1 minor finding | none | a return key is read over all reservations, under a lock and with its own index |
| `order` | `returns-name-their-lines` | 1 to 2 for each of 3 parts | 2 majors, both in tests | none that stayed |
| Gateway, alert, nightly comparison | `returns-name-their-lines` | 1, approved with 1 minor finding | none | none |
| `notification` | `notices-of-lines` | 1, approved | none | none |
| Buyer, seller, admin | `lines-in-the-apps` | 2 for each app | 3 majors | none that stayed |
| e2e, source test, docs | `lines-in-the-apps` | 1 for each of 3 lanes | 2 majors | the seller approves and refunds through the gateway in the browser scenario |
| The merged branch | all | 5 lenses, 1 round of fixes | 1 major, 4 minors, 1 more refuted | a goodwill refund keeps the flag of closed goods |

The specifications were attacked in three rounds before the build: 36, 10 and 9 findings. Seven questions went to the owner; two answers went against the proposal and made the rules simpler.

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `order`, `listing`, `notification`, `payment`, `gateway` | green; `order` and `payment` again after the last fix |
| `go test` of `contracts` and `packages/go` | green, 54 packages |
| `npm run check` of `packages/web` and the buyer, seller and admin app | green; 2,149, 2,734, 1,408 and 1,720 tests |
| `next build` of the buyer, seller and admin app | green |
| `pytest e2e/unit` | 88 passed |
| `pytest --collect-only`, `tools/ci/parts.py repo`, `buf breaking` against `main` | green |

On `dev`, 2027-01-02, release of `c2fa3f7ac` (M6 and M8 together): 25 of the 26 scenarios of task 4.8 green. The last one, one of two units comes back, was red because its locator took the cookie banner for the return dialog; it is green with the locator fixed. The form and the dialog were opened at 1280 and 375 px.

The release of the merge commit itself, `b068abda6`, ended green but left `order` and the three apps on their old images, because `main` had moved on. An e2e run against that state says nothing about the step.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| A cut connection did not count as a lost answer, so the buyer was not told that a repeat is safe | the review of the merged branch | the table test of the action | it listed the codes of the design, and the transport and the gateway use others |
| The seller kept Agora's compensation when a goodwill refund emptied an order whose goods vouchers had paid | two lenses of the merged branch | the attack on the specification | two requirements contradicted each other in two changes |
| The dialog of a refund was empty for a claim worth nothing | two lenses of the merged branch | the lane reviews of the apps | the case was new in the card and the notices, and the dialog was not in the design |
| A dialog higher than the screen did not scroll, so its buttons were out of reach on a phone | the look at 375 px on `dev` | the checks of the shared dialog | jsdom has no layout; the token test now compiles the height limit |
| The browser scenario was red on `dev` | the release e2e | the review of the e2e lane | it ran nowhere before the merge, and the cookie banner has the role dialog too |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A new state has to be listed with every screen that draws it, also those the step does not change | later steps put this table into the contract design | this record |
| An error is a refusal only when its code says so; every other one may have arrived | `mayHaveArrived` decides for the apps | `packages/web/contract/src/order-errors.ts` |
| A green job `automatic` does not mean that the commit is on `dev`: a newer `main` takes over the rest | compare the images of `dev` before an e2e run by hand | this record |

## Open

- `order`, `listing`, `payment`, `notification`, `gateway` and the three apps go out in one release; `listing` starts before `order`, which calls `ReturnStock`.
- A ruling that `order` refuses because another open claim holds all the goods lands in `engagement.events.order.dlq` and nobody is told. The runbook says what to do; an alert or a retry belongs to M7.
- The nightly check of a kept shipping fee comes with `order_zero` of M8.
- The seller's list of answers for payouts (`apps/seller/src/features/seller/actions.ts`) does not use `mayHaveArrived`.
