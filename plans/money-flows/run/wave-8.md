# Wave 8 of money-flows: the seller's money (M8)

Branch `feat/seller-money`. Built 2027-01-01 to 2027-01-02, side by side with M6 and M7. The gated commit is the head of the PR.

## Packages

| Package | Change ids | Review rounds | Blockers and majors found | Deviations from the design |
|---|---|---|---|---|
| Contract and words | `seller-money-contract` | 1, approved with 4 minor findings | none | none that stayed |
| `payment`: the base, payouts | `seller-money-contract`, `payout-states` | 2 | 1 major | the first INSERT of `0013` may meet rows, and a second up keeps the transfer codes |
| `payment`: corrections and debts | `wallet-corrections` | 2 | 2 majors | the checks of a target are in `store/adjustment_target.go`; ids are taken out of the logged cause of an error |
| `payment`: the statement and loose money | `order-statement-and-loose-money` | 1, approved with 3 minor findings | none | none that stayed |
| Gateway and permissions | `seller-money-access` | approved | none | none |
| `notification` | `notices-of-seller-money` | 2 | fixed | none |
| Seller and admin app | `seller-money-in-seller-app`, `seller-money-in-admin-app` | approved after fixes | fixed | the dialog to pay says what to do for an erased account |
| e2e | `seller-money-e2e-and-removals`, sections 2 and 4 | 1, approved with 3 minor findings | none | none |
| The merged branch | all | 4 lenses, each finding attacked by a second reader, then 1 round of fixes | 1 major, 9 minors, none refuted, some named twice | a right debit of an open payout is not given back; a repayment needs a seller whom the ledger knows |

## Results

| Check | Result (pass, fail, skip) |
|---|---|
| `make check` of `payment`, `notification`, `gateway` | green, no store test skipped |
| `go test` of `contracts` | green |
| `npm run check` of `packages/web`, `apps/seller`, `apps/admin` | green: 2101, 1412 and 1911 tests |
| `next build` of the seller and the admin app | green |
| compose and gitops tests, `pytest --collect-only` in `e2e` | green; 220 of 228 scenarios collected, 8 deselected |
| `openspec validate --all --strict`, `tools/ci/parts.py repo` | green |

On `dev`, 2027-01-02, release of `c2fa3f7ac` (M6 and M8 together): 209 of 211 scenarios green, and the release ended red for the other two. Both were faults of a locator, not of the product: one of M6, and the cash statement of this step. With the locators fixed every feature of task 5.3 of `seller-money-e2e-and-removals` is green on `dev`, and the statement scenario six times in a row.

Looked at on screenshots of `dev` at 1280 px: the payout queue, the dialog of a transfer with its refusal, the search by transfer code, the wallet and the debts in the admin app, the wallet with a debt and with payouts, and the statement of a cash order in the seller app. Nothing wrong in them. Not looked at: a phone, and the notices of this step in the inbox.

## Defects that got past a check

| Defect | Found by | Which earlier check should have caught it | Why it did not |
|---|---|---|---|
| The proposed amount of a FAILED payout was wrong by the whole payout | the review of the merged branch | the lane reviews | one lane added the state FAILED, the other the amounts, and each was right alone |
| A test wrote a payout in PROCESSING without the facts that `0013` asks for | `make check` after the merge | the lane | its branch had no `0013` |
| A right debit of an open payout could be given back, and came back again with the payout | the review of the merged branch | the specification | it guarded only the write-off against an open payout |
| The scenario of the cash statement was red on `dev` | the release e2e | the review of the e2e lane | it ran nowhere before the merge; while the page streams, a hidden copy outside of `main` holds each sentence a second time |

## Lessons

| Lesson | Outcome: check, rule, ADR or `AGENTS.md`, dropped | Where |
|---|---|---|
| A new state in one lane and a sum by state in another meet only after the merge | the two share one function, and a test walks a failed payout to its proposed amount | `cameBack` in `store/reconcile.go`, `TestAFailedPayoutProposesItsAmount` |
| `make check UNIT=payment`, as the tasks wrote it, names no unit | the brief of every lane names the path | this record |
| A text on a page with `loading.tsx` is found twice while it streams | look for a sentence inside `main` | `cash_sentence` in `admin_payments_page.py` |

## Open

M6 merged first, so this branch took it in on 2027-01-02: 15 files in conflict, both sides kept, no change of code in `payment`. A reader worked the cases of M6 through the nightly comparison and found nothing wrong.

For M7, which merges last:

- `payout-states` 3.6: `TestAPendingPayoutMustCoverTheCashDebt` at APPROVED with `can_approve`, `money` in the constructors of the new tests, `money_short` after a ruling.
- `wallet-corrections` 4.4 and 4.5: the requirement "The money of an order is compared undo by undo" keeps the rows of both sides, `cash_debt` included; the number of `TestOneUndoStaysWithinItsStatements`; the list of writers in `store/debt_writers_test.go`.
- `seller-money-in-admin-app` 3.6: the line for `held_for_rulings` on `/admin/wallets`.
- Payment migrations `0012` and `0013`, the audit count, the code blocks of `money_notice_contract_test.go`, and the counts in the READMEs of `gateway` and `notification`.

The rest:

- The removals, the last PR of the step, 2027-01-02: the older settlement call with its two messages, three fields of payouts that nobody filled, and the refusal that `payment` no longer sends. Neither M6 nor M7 used one of them, and no table or column goes. Its figures are tested at the statement with the same numbers. Task 5.5 of `seller-money-e2e-and-removals`, the run on `dev` after the merge, is still open.
- The owner has not decided what happens when the comparison finds that Agora still owes an erased seller. The item stays in the list, with a ticket.
- Accepted: after the balance was read again the same repayment can be booked twice; a second bank transfer for one payout is not noticed; a right debit of a COMPLETED payout can be corrected upwards.
- `TestNoDebitExceedsTheWithdrawableMoney_Property` failed twice in two lanes under load and never again. Its model compares the clock of the host with that of the database; not reproduced.
- `GoodwillRefundForm` has footer buttons without keys, so a double click confirms unread. It was so before this step.
