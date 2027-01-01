## Why

A payout ends with one click on "done". Nobody names the transfer, a transfer that failed cannot be recorded, and the money of a payout that the bank sends back has no way into the wallet. The checks for cover and ban run at that same click, after the person has made the transfer.
Payment finds an erased bank account by comparing its number with a Vietnamese text, which a seller could also type. This is the payout part of step M8 of `plans/money-flows/plan.md`: finding 11, the payouts of finding 7, payment finding 2.

initiative: money-flows

## What Changes

- `ResolvePayout` takes a payout through PENDING, PROCESSING, COMPLETED, REJECTED and FAILED. Staff approve, which gives the payout the transfer code that they copy into the transfer, confirm the transfer, record a failure with a code, or reject with a code.
- "Not banned" and "covered" are checked at the approval, before the transfer. `release_banned` goes with the approval.
- A transfer that is recorded for a payout that had failed is refused with a reason of its own, because the money then stands in the bank of the seller and in his wallet.
- Nobody decides about his own payout, whatever the outcome.
- REJECTED and FAILED give the money back exactly once, also when the bank returns a payout weeks after it was paid. When the owner is erased, the money goes to ADJUSTMENT and the payout is marked as unclaimed.
- The full account number is readable while staff need it: in PENDING and PROCESSING.
- `ListPayouts` finds payouts by status, by transfer code, or the unclaimed ones, and says with `can_approve` whether an approval would pass the rule of the money and with `money_short` whether an approved payout still does.
- `UserErased` marks the person in `erased_accounts`, empties the bank details, and waits for a decision that is running. A payout that is asked for after the erasure is refused, so no bank details are stored again. The text "Đã xóa" leaves the service.
- Every step writes `PayoutChanged` in its transaction.
- **BREAKING**: a service with `payment:write` no longer resolves a payout; COMPLETED is refused for a payout that was not approved; a member who sells no longer decides his own payout; the typed reason is no longer read or stored; `PAYOUT_NOT_PENDING` becomes `PAYOUT_STATE_CHANGED`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `seller-payout-holdback`: the states of a payout, its way back, its event, the checks at the approval, the list.
- `payment-user-erasure`: a mark of its own instead of a text, under the seller lock.
- `payment-payout-obligations`: an approved payout still counts as pending, a failed one does not.

## Impact

`contexts/payment/migrations/payment/0013_payout_states`; `contexts/payment/payment/internal`: `store/{payout_tx,wallet,obligations,reconcile}.go`, `store/fake/{payout_tx,wallet}.go`, `payment/{payout,payout_queue}.go`, `rpc/{payout,payout_resolve,payout_queue,payout_errors}.go`, `events/user_erasure.go`, and the tests of these files; the rows `PAYOUT_*` of `contracts/testdata/refusal-reasons.json`; README, `readme_test.go` and `FEATURES.yaml` of `payment`.
Shared files, each only its own block: the lines `ReasonPayout*` of `rpcerr/rpcerr.go` (`wallet-corrections` adds a block at the end), the helper `payout` of `reconcile/money_test.go` (the rest is `wallet-corrections`), the tests of `0013` at the end of `store/schema_pg_test.go`, one case for each reason in `rpc/{refusal_reasons,error_table}_test.go`.
No topic, no setting, no synchronous call.

## Non-goals

- Contract, words, migration `0012`, the rule of a debt and the builders of the events (`seller-money-contract`).
- Corrections, the list of debts, the nightly rules except the query behind `payout_entry` (`wallet-corrections`).
- Pages (`seller-money-in-admin-app`, `seller-money-in-seller-app`), notices (`notices-of-seller-money`), e2e and the removal of `can_complete`, `reason` and `resolution_reason` from the contract (`seller-money-e2e-and-removals`).
- A second check of KYC at the approval, a second person (D6), a real bank, noticing that two members made the same transfer, and what becomes of unclaimed money (settled Q2 of `seller-money-contract`).

## Non-functional requirements

- One decision is one transaction: row, way back, debt and event. A crash leaves all or nothing.
- Of any number of calls that send one payout back, at the same time or one after another, exactly one writes a batch.
- With 100000 payouts stored, no page of a list and no nightly read of payouts scans the whole table, also with a generic plan. The count of one status reads the rows of that status, as today.
- No log line, event, error text or audit entry holds an account number, an account name, a transfer code or the id of a seller, and no error text repeats a value of the request or of a row. The audit entry names the member of staff, as today.

## Data classification

personal data: account number, account name and transfer code of a payout stay in `payment_db`. The number is readable in full for staff with `payout.view` as long as the payout is open, which now includes PROCESSING, and for the seller himself. After an erasure number and name are empty; the transfer code stays, because it finds the transfer that Agora made; it is random and names nobody. `erased_accounts` keeps the id of an erased person, as the ledger does.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Agora's money | Tampering: a failed payout is returned twice | Status read under the seller lock and the row lock, one key `payout:<id>:back` for every way back |
| Agora's money | Tampering: two people each make the transfer and both read "done" | Accepted by the owner on 2027-01-01. The second member reads that the payout was already handled, and both transfers have the same code in the statement of the bank |
| Agora's money | Tampering: a transfer was made while a colleague recorded that none was sent | COMPLETED on a failed payout is refused with `PAYOUT_MONEY_IS_BACK`, and the runbook corrects the wallet |
| Agora's money | Elevation of privilege: a step is skipped, so that ban and cover are never checked | COMPLETED is only possible from PROCESSING, and PROCESSING only through the checks |
| Agora's money | Repudiation: a payout is marked as paid without a transfer | The decision is audited first, and the transfer code that the approval made has to stand in the statement of the bank |
| Agora's money | Spoofing: a service reports a transfer | Only a person with `payout.decide` decides |
| Wallet of an erased person | Tampering: money enters a wallet that nobody owns | Erasure and decision take the same lock; after the erasure the money goes to ADJUSTMENT |
| Bank details | Information disclosure: a full number stays readable after the work is done | Masked in every final state, in the list, the answer and the history |
| A payout of the member of staff who decides | Elevation of privilege: he approves it himself, or records a return that never happened and gets the money again | `PERMISSION_DENIED` for the own payout, every outcome, before the audit. A second person for the payouts of others is D6 |
| Bank details of an erased person | Information disclosure: a request that waited for the erasure stores them again | The request asks `erased_accounts` under the seller lock |
| The audit, which is never erased | Information disclosure: typed text in an id | Only payouts that exist are audited, and no field of a decision is typed |

## Rollout and rollback

One release with the whole step, after `seller-money-contract`. `0013` drops a column that the older version reads, so the older `payment` cannot run beside it. There is no production and no real data. A fault is fixed forward; the down file exists for the migration test and for local work.
Order of the merges: `seller-money-contract`, `seller-money-in-admin-app`, this change, `wallet-corrections`. The branch takes the admin app in first: the contract test of the admin app wants a text for every refusal row of this change.
