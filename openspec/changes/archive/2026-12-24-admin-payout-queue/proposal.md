## Why

Nobody can finish a payout. The seller screen calls `RequestWalletPayout`, which writes only a PENDING ledger debit without
bank details and without a `payout_requests` row, so `ResolvePayout` can never find it. `ResolvePayout` is not routed at the
gateway and no screen lists payouts. The money of a seller who asks for a payout leaves the balance and stays nowhere.

## What Changes

- One payout path: the seller dialog asks for the bank, the account number and the account name and calls `RequestPayout`.
- **BREAKING** `RequestWalletPayout` and its two messages are removed from the contract, payment, the gateway and the seller app.
- New admin RPC `ListPayouts(status, page)`: rows of the payout, the seller balance and `can_complete`, oldest first.
- `PayoutRequest` gains `resolution_reason` and `resolved_at`; the seller sees both in the payout history.
- `ResolvePayout` refuses COMPLETED while the seller's money does not cover the payout (`SELLER_BALANCE_SHORT`), refuses
  REJECTED without a reason, and marks "not pending" with a reason code (`PAYOUT_NOT_PENDING`).
- `ResolvePayoutResponse` gains `already_resolved`: a repeat with the same outcome stays a no-op, and the admin page says so.
- The gateway routes `ListPayouts` and `ResolvePayout` for admins only.
- The admin app gains `/admin/payouts`; the seller wallet gains the payout history.
- The audit catalogue lists `payment.resolve_payout`, which was already written.

## Capabilities

### New Capabilities
- `admin-payout-queue-ui`: the admin screen that completes and rejects payouts.

### Modified Capabilities
- `seller-payout-holdback`: one payout RPC, the balance rule of a completed payout, the list for admins.
- `payment-service-runtime`: the index migration.
- `payout-kyc-gate`, `payment-access-control`, `trust-legal-contract`: `RequestWalletPayout` is gone.
- `audit-query-contract`: catalogue of 28 actions.
- `edge-route-policy`: the two routes and their scope.
- `ui-seller`: bank details, one submission per payout, payout history.

## Impact

- `contracts`, `payment` (one index migration), `gateway`, `seller`, `admin`, `e2e`.
- `buf breaking` needs one exception for `payment.proto`, removed by the next change of `buf.yaml`.
- PENDING wallet payouts in a local database stay unresolved: reset the database.

## Non-goals

A real bank transfer, a four-eyes rule, automatic rejection when a seller is banned, a limit on seller debt, and paging of
the seller's payout history.

## Non-functional requirements

- A page of the queue costs a fixed number of queries: one for the rows, one for the total, one for the money of all its sellers.
- The rows are read through an index on status, request time and id.
- The balance rule is decided under the seller lock, in the transaction that resolves the payout. `can_complete` is only a hint.
- `ResolvePayout` is never retried by the gateway; a repeat by hand is a no-op.

## Data classification

| Field | Where | Class | Purpose | Retention |
|---|---|---|---|---|
| `bank_code`, `account_number`, `account_name` | `payout_requests` (`payment`) | personal, financial | pay the seller | existing column; number and name are masked when the account is erased |
| `resolution_reason`, `resolved_at` | `payout_requests` (`payment`) | business record | tell the seller the outcome | as the payout |
| `seller_balance` | computed by `payment` | financial | the admin sees whether money is missing | not stored |

The full account number leaves `payment` in `ListPayouts` only for a PENDING payout. No bank detail is logged, put in a URL or
written to the audit log.

## Threat model

- Asset: the platform's money and the bank details of sellers.
- Abuse: a seller resolves or lists payouts. The gateway and `payment` both require the scope `admin`.
- Abuse: a seller is refunded and paid out for the same sale. COMPLETED is refused while the balance minus the held money is
  below 0; the held part counts, or one new sale would hide the debt.
- Abuse: two admins resolve one payout with different outcomes. The seller lock and the PENDING check let one win.
- Abuse: two admins send the same transfer by hand and both complete the payout. The ledger holds one debit, and the second
  admin reads "đã được xử lý" (`already_resolved`) instead of a success.
- Abuse: a retried request creates two payouts. One key per submission, and after an attempt
  without an answer the dialog keeps its fields and key locked until the submission succeeds, also when a retry is refused.
- Disclosure: an admin collects account numbers. Resolved rows are masked by the server.
- Residual risk: `already_resolved` comes after the bank transfer, so it reveals a double transfer but does not prevent it; no
  admin claims a payout before paying. An admin who repeats an own attempt without an answer reads the same message.
- Residual risk: an admin who is also a seller can resolve an own payout. It is audited, but there is no second approval.
- Residual risk: an admin still reads full account numbers of one seller through `ListPayoutHistory`, as before.
- Residual risk: the audit event is written before the resolve, so a refused resolve also leaves an event.

## Rollout and rollback

- Nothing is in production, so the RPC is removed without a transition. Deploy `payment` before `gateway`, then the apps.
- Migration `0002` adds an index; its down file drops it. No data changes.
