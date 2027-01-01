Needs `seller-money-contract`. Runs beside changes 2 to 7. Work only in `apps/admin`, and run the formatter only from there. Each task is red first.

## 1. Calls

- [ ] 1.1 Red: `lib/gateway/payouts.test.ts`: one call with a status, with `unclaimed` and with a reference; the mapping of every new field; the four decisions; `names every refusal of a payout` over the contract's table, which does not wait for the rows of `refusal-reasons.json` (unit)
- [ ] 1.2 `lib/gateway/payouts.ts`
- [ ] 1.3 Red then green: `lib/gateway/{adjustments,debts}.test.ts`, the debt and the two ids of a line in `lib/gateway/wallets.test.ts` (new), `getOrderStatement` in `payments.test.ts`; `getSettlement` goes (unit)

## 2. Payouts

- [ ] 2.1 Red then green: `domain/payoutParams.test.ts` with six views; `rejectReasonError` goes
- [ ] 2.2 Red: `payoutActions.test.ts`: permission, wrong values, each answer of the table in section 5 with its text and whether the list is read again (unit)
- [ ] 2.3 Red: `PayoutsView.test.tsx`, `PayoutRowControls.test.tsx`, `PayoutSearch.test.tsx`, `payouts/page.test.tsx` (component, axe for each dialog)
- [ ] 2.4 Actions, table, dialogs, search, page. The tests `marks a payout with a high income from xu` and `names the bank in the list and in the transfer dialog` keep their names: other main specs name them

## 3. Corrections and debts

- [ ] 3.1 Red: `features/finance/domain/adjustment.test.ts`, `adjustmentActions.test.ts` (unit)
- [ ] 3.2 Red: `AdjustmentDesk.test.tsx` for the four targets, the lock after no answer and the one key (component, axe)
- [ ] 3.3 Red: `wallets/page.test.tsx`, `debts/page.test.tsx`, `adjustments/page.test.tsx`; each of the first two draws the page again with a failed read while the form is open (component, axe)
- [ ] 3.4 Desk, action, the two pages, the wallet
- [ ] 3.5 Red then green: `domain/areas.test.ts`, `middleware.areas.test.ts`, `AdminShell.test.tsx`, `PermissionFields.test.tsx` with `wallet.adjust`

## 4. Statement

- [ ] 4.1 Red: `StatementView.test.tsx`, `payments/page.test.tsx` with the five rows of section 8; the two settlement cases of `PaymentView.test.tsx` move (component, axe)
- [ ] 4.2 `StatementView.tsx`, the page; the goodwill tests of the page stay green without a change

## 5. Refusals, docs and proof

- [ ] 5.1 `refusals.contract.test.ts`: `payoutText` sends an approval; a sender `adjustmentText` for every reason that starts with `ADJUSTMENT_`; `wallet.adjust` in the scopes. Checked once with the rows of changes 2 and 3 added by hand, and not committed with them
- [ ] 5.2 `FEATURES.yaml`: one entry for each scenario of the deltas, the entries of the scenarios that go are removed; README rows of `/admin/payouts`, `/admin/payments`, `/admin/wallets` and the two new pages
- [ ] 5.3 `grep -rn "getOrderSettlement\|canComplete" apps/admin/src` is empty
- [ ] 5.4 `npm run check` and `next build` in `apps/admin`
- [ ] 5.5 `INCLUDE_UNTRACKED=1 PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`

## 6. For `seller-money-e2e-and-removals`

No e2e code is written here. That change moves these, with the texts of section 5 of the design:

- `admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`: approve, pay with a reference, reject with a reason, then the bank returns the first. It keeps its title
- `admin/payout_queue.feature` `Payout queue: The money of a banned seller`: the release stands at the approval. It keeps its title
- `admin/finance_team.feature` `Finance team: Rejects a payout`: a choice instead of a text
- new: a correction that opens a debt and a write-off that closes it; the statement of a cash order
