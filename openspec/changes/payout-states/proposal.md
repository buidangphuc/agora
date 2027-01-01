## Why

A payout ends with one click on "done". Nobody names the transfer, a transfer that failed cannot be recorded, and the money of a payout that the bank sends back has no way into the wallet. The checks for cover and ban run at that same click, after the person has made the transfer.
Payment finds an erased bank account by comparing its number with a Vietnamese text, which a seller could also type. This is the payout part of step M8 of `plans/money-flows/plan.md`: finding 11, the payouts of finding 7, payment finding 2.

initiative: money-flows

## What Changes

- `ResolvePayout` takes a payout through PENDING, PROCESSING, COMPLETED, REJECTED and FAILED. Staff approve, record the transfer with its bank reference, record a failure with a code, or reject with a code.
- "Not banned" and "covered" are checked at the approval, before the transfer. `release_banned` goes with the approval.
- REJECTED and FAILED give the money back exactly once, also when the bank returns a payout weeks after it was paid. When the owner is erased, the money goes to ADJUSTMENT and the payout is marked as unclaimed.
- The full account number is readable while staff need it: in PENDING and PROCESSING.
- `ListPayouts` finds payouts by status, by bank reference, or the unclaimed ones, and says with `can_approve` whether an approval would pass the rule of the money.
- `UserErased` marks the person in `erased_accounts`, empties the bank details and the notes of corrections, and waits for a decision that is running. The text "Đã xóa" leaves the service.
- Every step writes `PayoutChanged` in its transaction.
- **BREAKING**: a service with `payment:write` no longer resolves a payout; COMPLETED is refused for a payout that was not approved; the typed reason is no longer read or stored; `PAYOUT_NOT_PENDING` becomes `PAYOUT_STATE_CHANGED`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `seller-payout-holdback`: the states of a payout, its way back, its event, the checks at the approval, the list.
- `payment-user-erasure`: a mark of its own instead of a text, under the seller lock.
- `payment-payout-obligations`: an approved payout still counts as pending, a failed one does not.

## Impact

`contexts/payment/migrations/payment/0013_payout_states`; `contexts/payment/payment/internal`: `store/{payout_tx,wallet,obligations,reconcile}.go`, `store/fake/{payout_tx,wallet}.go`, `payment/{payout,payout_queue}.go`, `rpc/{payout,payout_resolve,payout_queue,payout_errors}.go`, `events/user_erasure.go`, the constants `ReasonPayout*` of `rpcerr/rpcerr.go`, and the tests of these files; the rows `PAYOUT_*` of `contracts/testdata/refusal-reasons.json`; README, `readme_test.go` and `FEATURES.yaml` of `payment`.
No topic, no setting, no synchronous call.

## Non-goals

- Contract, words, migration `0012`, the rule of a debt and the builders of the events (`seller-money-contract`).
- Corrections, the list of debts, the nightly rules except the query behind `payout_entry` (`wallet-corrections`).
- Pages (`seller-money-in-admin-app`, `seller-money-in-seller-app`), notices (`notices-of-seller-money`), e2e and the removal of `can_complete`, `reason` and `resolution_reason` from the contract (`seller-money-e2e-and-removals`).
- A second check of KYC at the approval, a second person (D6), a real bank, editing a bank reference that was typed wrong, and what becomes of unclaimed money (owner question Q2 of `seller-money-contract`).

## Non-functional requirements

- One decision is one transaction: row, way back, debt and event. A crash leaves all or nothing.
- Of any number of calls that send one payout back, at the same time or one after another, exactly one writes a batch.
- With 100000 payouts stored, no list and no nightly read of payouts scans the whole table, also with a generic plan.
- No log line, event, error text or audit entry holds an account number, an account name, a bank reference or the id of a seller. The audit entry names the member of staff, as today.

## Data classification

personal data: account number, account name and bank reference of a payout stay in `payment_db`. The number is readable in full for staff with `payout.view` as long as the payout is open, which now includes PROCESSING, and for the seller himself. After an erasure number and name are empty; the bank reference stays, because it is the proof of a transfer that Agora made. `erased_accounts` keeps the id of an erased person, as the ledger does.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Agora's money | Tampering: a failed payout is returned twice | Status read under the seller lock and the row lock, one key `payout:<id>:back` for every way back |
| Agora's money | Tampering: two people each make the transfer and both read "done" | COMPLETED with another reference is refused with a reason of its own |
| Agora's money | Elevation of privilege: a step is skipped, so that ban and cover are never checked | COMPLETED is only possible from PROCESSING, and PROCESSING only through the checks |
| Agora's money | Repudiation: a payout is marked as paid without a transfer | A bank reference is required by the RPC and by a CHECK; the decision is audited first |
| Agora's money | Spoofing: a service invents a reference | Only a person with `payout.decide` decides |
| Wallet of an erased person | Tampering: money enters a wallet that nobody owns | Erasure and decision take the same lock; after the erasure the money goes to ADJUSTMENT |
| Bank details | Information disclosure: a full number stays readable after the work is done | Masked in every final state, in the list, the answer and the history |
| A payout of the member of staff who decides | Elevation of privilege | Not prevented, as today; the audit entry names him. D6 brings the second person |

## Rollout and rollback

One release with the whole step, after `seller-money-contract`. `0013` drops a column that the older version reads, so the older `payment` cannot run beside it. There is no production and no real data. A fault is fixed forward; the down file exists for the migration test and for local work.
The branch merges after `seller-money-in-admin-app`, or takes it in: the contract test of the admin app wants a text for every refusal row of this change.
