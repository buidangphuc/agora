## Why

When Agora rules that the seller of a cash order must pay the buyer, nothing makes him pay: the cash never passed through his wallet, and `payment` reads the state of that cash only when it ends. He can empty his wallet and ignore the ruling.
Decision D3 of `plans/money-flows/plan.md` holds the same amount of his wallet, from any order, until the buyer confirms the cash or staff close it. Step M7, sections 5 and 6.2. The shared parts are in the design of `dispute-contract`.

initiative: money-flows

## What Changes

- New table `cash_debts`: one row for each undo whose cash the seller owes by ruling, with the cash part of the undo.
- `payment` opens the row when a ruling decides the refund (`UndoDecided`), when a ruling comes for cash that was owed or said to be paid (`UndoProgressed`), and from a question of `order` when one of these was lost (`UndoMoneyRepeated`). CASH_DONE and CASH_CLOSED close it for good.
- The held money of a seller includes his open cash debts. Payouts, the payout queue and the check before an account is deleted follow without a change of their own.
- `GetWalletBalance` answers `held_for_rulings`, the part of the held money that waits for a ruling.
- The nightly comparison gets the rule `cash_debt`: an open debt exists exactly for the cash that `order` calls SELLER_OWES_RULED.

## Capabilities

### New Capabilities
- `cash-debts`: when a debt of cash opens and closes, and what it holds.

### Modified Capabilities
- `seller-payout-holdback`: the held money includes the open cash debts.
- `payment-payout-obligations`: the same for `held_balance`.
- `money-reconciliation`: the rule `cash_debt`.
- `payment-service-runtime`: the consumer reads a ruling on cash, and not only its end.

## Impact

`contexts/payment/migrations/payment` (one migration), `contexts/payment/payment/internal/{store,store/fake,settlement,reconcile,rpc}`, `README.md` and `FEATURES.yaml` of `payment`, `docs/runbooks/reconciliation.md`. No topic, no setting, no new call between services.

## Non-goals

- The ruling, the stage and the repeated question in `order` (`dispute-holds-in-order`).
- The line on the wallet page and every text (`disputes-in-apps`, `dispute-contract`).
- Paying the buyer out of the wallet: that needs his bank account and comes after logistics wave 3 (D3).
- A debt of the wallet itself, payout states and corrections (M8). A cash debt is none of them: it writes no ledger batch and never makes a balance negative.
- Splitting a payout that a debt no longer covers. Staff reject it and the seller asks again, as today after a refund.
- Stopping a payout that has passed the check of its money. That is at COMPLETED today and at the approval with M8, so with M8 a ruling does not stop an approved payout; the debt then holds what is left and what comes later, and M8 warns staff with `money_short`.

## Non-functional requirements

- The undo, its debt and its answer are one transaction. A crash leaves all or nothing.
- A refund through the provider keeps its 14 statements (`TestOneUndoStaysWithinItsStatements`); a ruling and the end of a cash add two each.
- The funds of a seller with 20,000 orders and 1,000 closed debts are read in less than 50 ms at p95, the present limit.
- No log line, metric or difference names a buyer. The ids of undo and order stand in them as today.

## Data classification

personal data: ids of order, undo and seller in the new table, as in `payment_undos`. No buyer, no bank account and no typed text. An erasure leaves the row, as it leaves the books.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| The buyer's claim | Elevation of privilege: the seller pays everything out while the ruling is booked | The debt is written under the seller lock, which every payout takes before it reads the funds, at its request and at the check before the money goes out |
| The seller's money | Denial of service: a lost or late message holds the wallet for ever | A closed row never opens again; `order` tells each start and each end a second time; the nightly rule compares every open debt, whatever its age |
| The seller's money | Tampering: a repeated message holds the amount twice | One row per undo, by primary key |
| The seller's money | Spoofing: somebody invents a debt | Only `order.events` opens one, and the amount comes from the undo that `order` decided |
| The wallet | Information disclosure: another seller reads that a ruling exists | `held_for_rulings` is in the answer that only the seller and `wallet.view` can read |

## Rollout and rollback

In the one release of the step. `payment` starts before `order`; it then finds no ruling to read. A `payment` from before this change passes over SELLER_OWES_RULED in silence, and the nightly rule names the undo after the release.
Rulings on `dev` from before this release have no debt; the nightly rule names those of the last 3 days, and `RetryUndoBooking` opens them. Faults are fixed forward; there is no production and no real data.
