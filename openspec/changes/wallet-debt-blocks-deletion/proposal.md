## Why

A refund after a payout leaves the wallet of the seller below zero. `GetPayoutObligations` reports that as "no money", so the seller can delete the account and the debt loses its debtor.

## What Changes

- `GetPayoutObligationsResponse` gains `debt_balance`: how far the ledger sum is below zero, or 0.
- `identity` refuses a deletion request while there is a debt, with the reason `WALLET_DEBT`, and the erasure sweeper keeps an account whose debt appears during the waiting period.
- The privacy page of the buyer app explains the refusal.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `payment-payout-obligations`: the new field.
- `trust-legal-contract`: the pinned message shape.
- `identity-account-deletion`: the new blocker.
- `typed-app-values`: the new reason code.
- `frontend-account-privacy`: the text for the reason.

## Impact

`contracts/platform/payment/v1` (one added field), the refusal reason table, `payment`, `identity`, the buyer app. No migration, event or setting.

## Non-goals

- Repaying or writing off a debt. Only new sales reduce it, so a banned seller in debt needs a manual correction.

## Decisions

- A separate field, not a negative `available_balance`: existing readers keep their meaning.
- The debt comes from the full ledger sum, not from the withdrawable amount, which is never below 0.
- Neither the message nor the reason carries an amount.

## Non-functional requirements

- No new query: the ledger sum is already read.
- `payment` deploys before `identity`. An `identity` that talks to an older `payment` reads a debt of 0, as today.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `debt_balance` | response from `payment` to `identity` | personal, financial | decide whether the account may be erased | not stored, not logged |

The account data of a seller in debt is kept until the debt is gone. The DPO has to confirm that an open debt is a valid reason to keep it.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Debt of a seller | Information disclosure | Service principal with `payment.internal.read` only, not routed at the gateway, no amount in the refusal |
| Open debt | Repudiation by deleting the account | Checked at the request and again before the erasure |
