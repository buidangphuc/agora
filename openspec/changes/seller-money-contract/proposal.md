## Why

A payout ends when staff click "done": nobody names the transfer, a transfer that failed cannot be recorded, and the seller is told nothing. Finance has no legal way to correct a wallet, a wallet below 0 has no cause and no age, and a cash order has no statement.
Step M8 "Seller's money" of `plans/money-flows/plan.md` closes findings 11 and 12, the payouts of finding 7 and payment finding 2. This is the part that the other changes of the step share. It goes first, so that they can be built side by side.

initiative: money-flows

## What Changes

- `payment.proto`: the payout status FAILED, the outcomes APPROVED and FAILED, a code for a failure and one for a rejection, the transfer code that the system makes at the approval, the flag of an erased account; a correction without a typed note that names the items it settles; `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems`, `ListSellerDebts` and `GetOrderStatement`; the events `PayoutChanged`, `SellerBalanceChanged` and `UnmatchedMoneyChanged`. The five RPCs answer `UNIMPLEMENTED` until their change.
- `notification.proto`: the codes 150 to 158 and 160 to 163 and five parameters.
- The permission `wallet.adjust` and the audit action `payment.wallet_adjust`.
- All words of the step in `packages/web/contract`. A status, a reason or a code without a text does not compile.
- The base in `payment` that three later changes stand on: migration `0012_seller_money`, the account ADJUSTMENT and four kinds of batches, the lines that a seller reads for them, the rule that opens and closes a debt, and the rows of the three events with golden files.
- A payout that failed reads as failed in the wallet, and no longer as done by default.

## Capabilities

### New Capabilities
- `seller-money-contract`: names, numbers, readers and words of payouts, corrections, debts, the statement of an order and their events.

### Modified Capabilities
- `balanced-ledger`: the account ADJUSTMENT, the new kinds and keys, and their lines in the wallet.
- `monetization-contract`: the number of wallet line types.
- `undo-words`: two notices about money that fits no order may say that money arrived.

## Impact

`contracts/platform/{payment,notification,audit}/v1`, `contracts/testdata/{staff-permissions,audit-catalogue}.json`, contract tests, `packages/go/pkg/{staffperm,auditx}`, `packages/web/contract/src/views`, `contexts/payment/migrations/payment/0012_seller_money`, `contexts/payment/payment/internal/{books,store,store/fake,store/storetest,events,rpc,app}`.
One line each in `apps/seller` (names of the payout status) and `apps/admin` (labels of the permission and the audit action), one list each in tests of `edge/gateway` and `notification`, because these stop compiling or turn red without it.

## Non-goals

- Any new behaviour of a payout, a correction, a statement or a notice (the other changes of the step, see `design.md`).
- Removing `GetOrderSettlement`, `can_complete` and the typed reason of a payout (`seller-money-e2e-and-removals`).
- `cash_debts`, holds and rulings (M7), returns by line and restock (M6), the accounts of logistics wave 3.
- A second person for corrections (D6): the two columns exist, no screen and no RPC asks for one.
- A real bank, a repayment inside the seller app, and a page for the rules of the nightly comparison that no wallet can be corrected for.

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- Migration `0012` only adds tables, columns and indexes and widens two CHECKs, so the running version of `payment` works with it.
- The rule of a debt costs one read in a transaction that wrote an entry of a seller and changed no debt, at most 6 statements with its event in one that did, and none in one that wrote no such entry.
- No number of this change is in use on `origin/main`, and none lies in the ranges of M6 and M7.

## Data classification

personal data: ids of sellers, buyers, orders and payouts, as today. The three events name their one reader in the field `seller_id` or `buyer_id`, as `PaymentSettled` and `ParcelMoved` do, and nobody else. The transfer code of a payout stays in `payment_db`. A repayment stores no reference of the bank. No event, notice, log line or audit entry has an account number, an account name, a transfer code, a bank reference or the id of a member of staff.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Seller's wallet | Elevation of privilege: a member who may read wallets also changes them | `wallet.adjust` is a permission of its own, sensitive, and needs `wallet.view`; no group holds it until the owner gives it |
| Seller's wallet | Tampering: staff correct their own wallet | `CreateAdjustment` refuses the wallet of the caller |
| Agora's money | Repudiation: a payout is marked as paid without a transfer, or a debt as repaid without one | A payout is paid only after an approval gave it its transfer code, which has to stand in the statement of the bank. A repayment rests on the member who confirmed it: the audit log names him, the list of corrections shows it and the seller is told. Nothing in the system proves the transfer |
| Agora's money | Mistake: two members each transfer one payout | Accepted by the owner with the transfer code: the second reads that the payout was handled, and both transfers carry the same code in the statement of the bank |
| Seller's wallet | Elevation of privilege: a member records that the bank returned his own payout, and gets the money a second time | `ResolvePayout` refuses the payout of the caller for every outcome |
| Agora's money | Tampering or mistake: two members book one fault or one transfer of a seller twice | A batch and an item are corrected once, with a unique index behind the batch. Every correction carries the balance that the page showed, and another one is refused. After that refusal, or from a form that was opened later, the same transfer can still be booked twice; only the list of corrections shows it |
| Agora's money | Mistake: a debt is written off while the payout behind it is still open | A write-off is refused until the payout is decided |
| Books | Repudiation: one correction silences other faults of the order | Only named items are settled, and the answer names them |
| Agora's money | Tampering: a failed transfer gives the money back twice | One key for every way back, `payout:<id>:back`, and the status read under the seller lock |
| Bank details | Information disclosure: a typed text with an account number reaches an event or a notice | Codes are enums; the descriptor test allows only the named ids as strings |
| Bank details | Information disclosure: a payout request that waited for the erasure stores them again | `RequestPayout` reads the mark of the erasure under the seller lock |
| Audit | Information disclosure: a sentence or an account number is typed as a target and stays for ever | Ids have a character set, and only a target that exists reaches the audit |
| Erased person | Information disclosure: a bank returns a payout long after the erasure, and a notice is stored under the old id | `payment` keeps the mark of an erasure and writes no event for such a reader |

## Rollout and rollback

First of the step, in one release with the others. There is no production and no real data. The tables stay empty until the later changes, except the debts that development sellers have already. A fault is fixed forward.
