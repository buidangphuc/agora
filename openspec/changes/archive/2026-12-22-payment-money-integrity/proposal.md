## Why

The 2026-12-17 pattern review found four money-integrity defects in `team-payment`, confirmed against the code at `bcd94c971`:

- `CreatePayment` reads the order's transaction and inserts when the read finds nothing (`internal/payment/service.go:165-169`, `if err == nil`). Two concurrent calls insert two transactions for one order, and any lookup error (not only "not found") falls through to an insert.
- A settle re-reads the order but rejects only CANCELLED (`service.go:268`). A stray transaction of an order that is already PAID or SHIPPED can still be settled.
- `RequestPayout` debits the ledger in one transaction and inserts the payout row in another (`service.go:517-543`); a failed insert is compensated by a log-only best-effort reversal. A retried call debits twice, and a crash between the two leaves a debit with no payout row. Nothing ever moves a payout out of PENDING (the only `UPDATE payout_requests` is the erasure mask, `internal/store/obligations.go:39`), so `PayoutObligations` counts every payout as pending forever and the ledger debit never settles.
- The seller is credited `paid + platform_voucher_discount` (`internal/store/commission.go:40-45`, `settlement.go:209-216,322`) but a refund deducts only the applied refund amount, so refunding a platform-voucher order leaves the seller holding the platform's money.

Decisions by the user (2026-12-18, not reopened here): one payment transaction per order enforced by a partial unique index; settle requires a PENDING order; one store transaction for a payout request; an idempotency key plus an admin/service `ResolvePayout`; a separate ledger entry type for the platform-voucher clawback; the proto additions (C2, C3, and the clawback enum value and `OrderSettlement.platform_voucher_clawback` field) are made by packet 0 outside this change.

## What Changes

- Migration `0020` (own single-statement file, `CREATE UNIQUE INDEX CONCURRENTLY`): partial unique index on `payment_transactions(order_id)` where status is not CANCELLED. `CreatePayment` inserts with `ON CONFLICT DO NOTHING` and re-reads; only `ErrTransactionNotFound` means absent, any other lookup error is returned.
- Settle (mock and real path) requires the re-read order to be PENDING; any other status is `FAILED_PRECONDITION` and the stray transaction is left as is.
- `RequestPayout`: lock, balance and hold check, ledger debit and payout row in one store transaction. The compensation path and `TestPayoutCompensationFailureLogDropsRawSellerID` are deleted. `RequestPayoutRequest.idempotency_key` (C2) is required; the debit is keyed on it inside the payout transaction; `payout_requests` stores the key (column in migration `0021`, unique per seller through the `CONCURRENTLY` index in migration `0023`) so a repeat returns the first payout.
- New RPC `ResolvePayout(payout_id, outcome COMPLETED|REJECTED, reason)` (C3): admin or `payment:write` service principal; COMPLETED moves the payout row and its `PAYOUT` ledger entry out of PENDING; REJECTED also appends one positive REJECTED `PAYOUT` entry (the existing reversal shape) in the same transaction. Same outcome twice is a no-op, the other outcome is refused. No gateway route.
- Ledger type `PLATFORM_VOUCHER_CLAWBACK` (migration `0022`, pattern of `0019`): one row per refund key in the refund's transaction, amount `round_half_up(share x refunded / paid) - already_clawed`, share = credit amount minus payment amount, total never above the share, exact on a full refund or the cancel of a paid order. Held credits (`PLATFORM_VOUCHER_CLAWBACK` joins the hold formula) and `OrderSettlement.net` include it; `ListLedgerEntries` returns the new enum value `WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK` and `GetOrderSettlement` returns `platform_voucher_clawback` (positive VND), so `net = credited - commission + commission_reversed - refund_deducted - platform_voucher_clawback` is derivable from the response. `REFUND_DEDUCTION` and its cap are unchanged.
- Spec deltas: `unpaid-order-payment` (MODIFIED settle requirement, ADDED one-open-transaction), `seller-payout-holdback` (MODIFIED hold formula, ADDED atomic request, idempotent key, ResolvePayout), `payment-payout-obligations` (ADDED), `seller-refund-deduction` (ADDED clawback and its ledger rules), `seller-commission` (MODIFIED net).

initiative: money-quota-integrity (no `plans/` folder; decisions in the coordinator scratchpad)

## Non-goals

- Consumer `AtEnd` offset reset; negative balance reads as zero obligations (both spec-mandated today).
- Gateway route or admin screen for `ResolvePayout`; a payout provider that moves a payout to PROCESSING.
- Proto edits and stub regeneration (packet 0 of the orchestrator): `idempotency_key`, `ResolvePayout`, enum value `WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK`, field `OrderSettlement.platform_voucher_clawback`; additive only, `buf breaking` stays green. Packet 0 must also refresh every vendored copy: `team-*/proto/platform/payment/v1/payment.proto` (gateway, frontend, identity, domain, notification, order, referral), `fe-platform/packages/api-client/src/generated/platform/payment/v1/payment_{pb,connect}.ts` and `team-frontend/vendor/fe-platform-api-client.tgz`.
- `RequestWalletPayout` idempotency (C2 covers `RequestPayout` only).

## Impact

- Repos: `team-payment` (service, store, fakes, rpc, migrations 0020-0022, FEATURES.yaml, README). Callers of `RequestPayout` send a key: `team-frontend-seller` (seller wallet payout action) and `platform-e2e` (payment service client and payout steps), packet 4. `team-gateway` forwards the request message unchanged and needs no code change.
- Existing tests that change: `TestService_CreatePayment`, `TestService_RequestPayout`, `TestProcessMockPaymentRereadsCancelledOrder`, `TestFailedTransactionCanBeResettledBeforeCancel` (their order double must report PENDING), `TestReversal_FullRefundReturnsExactlyTheCommission`, `TestReversal_CancellingPaidOrderReturnsWholeCommission` (ledger sums now include the clawback), `TestPayoutObligationsBalances`; `TestPayoutCompensationFailureLogDropsRawSellerID` is deleted. `TestUniqueViolationIsAlreadyExists` keeps its meaning (the error table still maps 23505) and needs no change.
- Existing `payout-kyc-gate` scenarios call `RequestPayout` with no key; their tests add a key (their text does not name one).
- Deploy order: proto/stubs, then team-payment (migrations run through the `migrate` subcommand), then callers add the key.
- Pre-flight for migration 0020 (real environments): the migration does not dedupe old rows. Before running it, run `SELECT order_id, count(*) FROM payment_transactions WHERE status <> <CANCELLED> GROUP BY order_id HAVING count(*) > 1;` and resolve every row returned (cancel or merge the extra transactions by hand); a non-empty result makes `CREATE UNIQUE INDEX CONCURRENTLY` fail and leave an invalid index that must be dropped before a retry.

## Non-functional requirements

- Latency: `RequestPayout` p95 not worse than today by more than 5 ms (one transaction replaces two); `CreatePayment` adds one conflict check only.
- Availability: migration 0020 builds the index concurrently and takes no write lock; migration 0022 uses `NOT VALID` for the reference check like 0019.
- Consistency: a payout request, a resolve and a refund each commit or roll back as one transaction; money checks run under the existing per-seller advisory lock and payment-row lock order (payment row, then seller lock).
- Limits: idempotency key 1-64 characters; resolve `reason` at most 200 characters.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| `payout_requests.idempotency_key` | Pseudonymous client token, not personal | Dedupe a retried payout request | Legitimate interest (contract performance, no double debit) | With the payout row |
| `payout_requests.resolution_reason`, `resolved_at`, `resolved_by` | Operator free text, must not hold personal data; `resolved_by` is the resolver fingerprint, not a raw id | Audit why a payout was completed or rejected | Legitimate interest (financial audit) | With the payout row; the existing erasure mask of bank details is unchanged |
| `wallet_ledger` `PLATFORM_VOUCHER_CLAWBACK` rows | Financial record keyed by seller id | Reverse platform-funded discount on refund | Legal obligation (accounting) | Same as other ledger rows |
| Ledger reference of a payout debit | Hash of seller id and key, never the raw values | Unique debit per key | Same as above | Same as ledger |

Logs carry no raw seller id, key or reason (key fingerprint only).

## Threat model

- Assets: seller wallet balance, ledger, payout rows.
- Abuse: replaying `RequestPayout` to double-withdraw; racing two settles or creates to double-credit; refunding a voucher order to keep platform money; a seller resolving their own payout; a buyer or seller reading or reusing another seller's key.
- Authz: `ResolvePayout` admin principal or service with scope `payment:write` only (seller, buyer, unscoped service denied, anonymous unauthenticated); the idempotency key is scoped per seller; existing `sellerAccess`, `listing.write` and KYC gates stay in front of `RequestPayout`.

## Open questions

- A repeat key with other amount or bank details returns the first payout (per C2) instead of `ALREADY_EXISTS`.
