# team-payment

Go gRPC service for the **payment** bounded context of the Agora marketplace. It owns mock
payment transactions, refunds, seller wallets and payouts, and publishes `PaymentSettled` via a
transactional outbox. Deployed in the root compose as `team-payment` (container
`team-payment-svc`, gRPC `:50056`).

**All money is MOCK** (root `AGENTS.md` §7, financial-safety policy): no real payment rail, bank
or card is ever contacted. `method` values (COD, MoMo, bank, card) are labels only.

## Contract

Proto: `platform-core/packages/proto/platform/payment/v1/payment.proto`, service `platform.payment.v1.PaymentService`
(14 RPCs). Plus `grpc.health.v1.Health`, and gRPC reflection when `GRPC_REFLECTION_ENABLED=true`.

The service does not verify tokens. The gateway verifies the JWT (ADR-0006) and forwards
`x-principal-id`, `x-principal-type` (`user`/`service`/`anonymous`) and `x-principal-scopes`
(comma separated); the SDK `auth` package (installed by `grpcx.NewServer`, handlers use `auth.RequirePrincipal`) trusts them. A missing
principal, id `anonymous` and type ANONYMOUS are rejected with `Unauthenticated`.

| RPC | Authorization (as implemented) | Notes |
|---|---|---|
| `CreatePayment` | Authenticated; caller must be the order's buyer as reported by team-order (`PermissionDenied` otherwise) | Calls `team-order.GetOrder`; order must be `PENDING`, else `FailedPrecondition`; unknown order gives `NotFound`. An order has at most one open (non-`CANCELLED`) transaction, enforced by a unique index (`0020`); the insert is conflict-safe, so concurrent calls and repeats return the one existing transaction, and only a not-found lookup counts as absent (any other lookup error is returned and nothing is inserted). `payment_url` is `/checkout/pay/<order_id>`. |
| `GetPayment` | Authenticated; the transaction's buyer (user principal), a principal with scope `admin`, or the order's seller (user principal, resolved via `team-order.GetOrder` only for callers who are neither); else `PermissionDenied`. A failed seller lookup is `NotFound`/`Internal`, never success | By `id` or `order_id`. Carries `refunded_amount` and `refunds` (oldest first). |
| `ProcessMockPayment` | Authenticated; the transaction's buyer or an admin (`requireBuyerOrAdmin`, no seller read) | Served by the `payment-provider` adapter chosen with `MOCK_DATA`: without `MOCK_DATA=payment-provider` it returns `FailedPrecondition` `mock payments are disabled`. With it, `simulate_success=true` settles to PAID, `false` sets FAILED. Already PAID returns success without re-settling. A settle requires the re-read order to be `PENDING`; an order that is no longer pending (paid, cancelled, shipped) is `FailedPrecondition` and the transaction is left as it is. Writes no ledger entry (the seller is credited from `OrderPaidEvent`, see Events). |
| `RefundPayment` | Authenticated; the order's seller (user principal, seller id resolved via `team-order.GetOrder`) or a principal with scope `admin`, else `PermissionDenied` | `refund_id` is required (1-64 of `[A-Za-z0-9._:-]`, else `InvalidArgument`) and is the idempotency key, stored as `rpc:<refund_id>`. `amount` > 0 (`InvalidArgument`) and at most the refundable remainder (`FailedPrecondition` `refund amount exceeds the refundable remainder`); a `REFUNDED` or unpaid payment is `FailedPrecondition`; the same id with another payment or amount is `AlreadyExists`; the same id and amount again succeeds and writes nothing. See Refund model. Never blocked by balance or hold (the balance may go negative). `payment_id` may also be an order id. |
| `GetSellerWallet` | `sellerAccess`, admin read allowed | Balance = `SUM(wallet_ledger.amount)`, currency VND. Same data as `GetWalletBalance`. |
| `RequestPayout` | `sellerAccess`, owner only; the seller must be VERIFIED | After authz and validation, fails `FAILED_PRECONDITION` `seller verification required` (`ErrorInfo` reason `SELLER_VERIFICATION_REQUIRED`) while `GetVerificationStatus` is not VERIFIED, and `UNAVAILABLE` `verification unavailable` on any verification error (fail closed, see Consumes). Requires `bank_code`, `account_number`, `account_name`. `idempotency_key` is required (1-64 of `[A-Za-z0-9._:-]`, else `InvalidArgument` before the verification gate or any read). One store transaction under the per-seller advisory lock checks balance and hold, debits the ledger (reference derived from seller and key) and inserts the `payout_requests` row linked by `ledger_entry_id`; a refused or failed request writes nothing and there is no compensating credit. A repeat of the same key and amount by the same seller returns the first payout and debits nothing, whatever the repeat's bank details; the same key with another amount is `AlreadyExists` and writes nothing; the same key from another seller is that seller's own payout. |
| `ListPayoutHistory` | `sellerAccess`, admin read allowed | Reads `payout_requests`. |
| `GetWalletBalance` | `sellerAccess`, admin read allowed | Ledger model: `SUM(wallet_ledger.amount)`. |
| `ListLedgerEntries` | `sellerAccess`, admin read allowed | Ledger model, newest first, opaque offset cursor (`o:<offset>`, base64; the page size is clamped by `pagination.Clamp`), page size default 20 and max 100. `reference_id`: the payment id for an `ORDER_SETTLEMENT`, the refund id (`rpc:`/`return:`/`cancel:`/`legacy:` key) for a `REFUND_DEDUCTION`, empty for a payout. A platform voucher clawback is listed as `WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK` with the refund key as `reference_id`. |
| `RequestWalletPayout` | `sellerAccess`, owner only; the seller must be VERIFIED | Same verification gate as `RequestPayout`. Ledger model: appends a negative PENDING `PAYOUT` row. Requires `idempotency_key` with the same format and replay rule as `RequestPayout` (a repeated key returns the first ledger entry and debits once; the same key with another amount is `AlreadyExists` and debits nothing). Balance check, hold check and debit are one atomic step (per-seller `pg_advisory_xact_lock` in one transaction). Above the balance: `FailedPrecondition` `insufficient wallet balance` (`ErrorInfo` reason `INSUFFICIENT_BALANCE`); within the balance but above the withdrawable amount: `FailedPrecondition` `amount is held until <RFC3339 UTC> (refund window)` (reason `FUNDS_ON_HOLD`, see Payout hold-back). Every reason has `ErrorInfo` domain `team-payment` (`internal/rpcerr`). |
| `ResolvePayout` | Principal with scope `admin`, or a service principal with scope `payment:write`; a seller or buyer gets `PermissionDenied`, no principal `Unauthenticated`. Not routed at the gateway | `payout_id` required (`InvalidArgument`), `outcome` `COMPLETED` or `REJECTED` (else `InvalidArgument`), `reason` up to 200 characters (counted in characters, not bytes); unknown payout `NotFound`. Only a `PENDING` payout resolves (`PROCESSING`, or a payout already resolved with the other outcome, is `FailedPrecondition`). One transaction under the seller lock sets the payout status, `resolution_reason`, `resolved_by` (keyed fingerprint of the resolver, never the raw principal id) and `resolved_at` and moves its `PAYOUT` ledger entry out of `PENDING`; `REJECTED` moves exactly one `PENDING` `PAYOUT` entry linked to the payout, else `FailedPrecondition` `payout has no pending ledger entry` and nothing is written, and appends a positive `PAYOUT` entry (status `REJECTED`, reference `payout-reject:<payout_id>`) of the full amount, so the balance returns. The same outcome again is a no-op success. Runs through the audit gate like the admin refund: a `payment.resolve_payout` event (target `payout/<id>`, metadata `outcome`) is written first, and an audit failure returns `UNAVAILABLE` with the payout untouched. |
| `GetPayoutObligations` | Service principal holding scope `payment.internal.read` only (`auth.RequireService`); a user principal or a service without the scope gets `PermissionDenied`, no principal `Unauthenticated`. Not routed at the gateway | Internal, for team-identity's erasure check. Empty `user_id` is `InvalidArgument`. Returns `available_balance` (withdrawable: balance minus held, never below 0), `held_balance` (proceeds inside the hold window, same split as payouts) and `pending_payouts` (payout requests PENDING or PROCESSING; a payout resolved by `ResolvePayout` leaves the count in the same transaction as its ledger entry). A user with no wallet reads zeros. |
| `GetOrderSettlement` | Authenticated; the order's seller (user principal whose id is the settled seller) or a principal with scope `admin`; anyone else gets `NotFound` "settlement not found" (`internal/rpc/wallet_ledger.go:115`) | Read-only breakdown of a settled order: `credited`, `commission`, `commission_reversed`, `refund_deducted`, `platform_voucher_clawback` (positive VND, 0 without a platform voucher), `net` (credited, less commission, plus commission reversed, less refund deducted, less clawback) and `commission_rate_bps`. Empty `order_id` is `InvalidArgument`; an order with no settled payment or credit yet is `NotFound`. |
| `ChargeSellerFee` | Service principal with scope `payment:write` only (`internal/rpc/seller_fee.go:18`); a user or admin is `PermissionDenied`; not exposed by `team-gateway` | Appends one negative COMPLETED `SUBSCRIPTION_FEE` row per `reference_id` (1-64 chars, `InvalidArgument` otherwise; `seller_id` required; `amount` > 0; `kind` must be `SELLER_FEE_KIND_SUBSCRIPTION`). Balance check, hold check and debit are the payout's atomic step (`AppendDebitOnce`, `internal/store/ledger.go:228`): above the balance `FailedPrecondition` `insufficient wallet balance`, above the withdrawable amount the hold refusal. A replay of the same reference and amount returns the existing entry with `created=false` (even after the balance dropped); the same reference with another amount is `AlreadyExists`, checked before the balance: team-promotion sends an amount no wallet can hold to learn whether a reference is booked. |

`sellerAccess` (`internal/rpc/wallet_ledger.go`) never trusts the request `seller_id` alone:

- A `user` principal may act on its own wallet; an empty `seller_id` means "my wallet".
- A principal with scope `admin` may read another seller's wallet (read RPCs only).
- Payouts are owner-only: an admin or a service principal cannot pay out. A service principal with
  an empty `seller_id` gets `InvalidArgument`; any other mismatch gets `PermissionDenied`.

**Consumes (upstream):** `team-verification` `VerificationService.GetVerificationStatus` at `UPSTREAM_VERIFICATION_ADDR`, checked before `RequestPayout` and `RequestWalletPayout` (service principal `service-team-payment`, scope `verification.read`, single attempt bounded to 2 s, any error is `UNAVAILABLE`); `team-order` `OrderService.GetOrder` at `UPSTREAM_ORDER_ADDR`, used for
(1) the `PENDING` check and amount/currency in `CreatePayment`, and (2) the seller check in
`RefundPayment` and in `GetPayment` for non-buyer callers. The settlement credit makes no call: seller and amount come from the event and
the own transaction. The
call does not forward the caller's principal: `internal/upstream/order.go` sends the service principal
`service-team-payment` (type `service`, scope `order.read`), which team-order's `GetOrder` requires. Each upstream call is bounded by the SDK 2 s timeout. Audit writes go through `internal/upstream/audit.go` (SDK `auditx`).

## Events

| Direction | Topic | Type | Key | Notes |
|---|---|---|---|---|
| Produces | `payment.events` | `platform.payment.v1.PaymentSettled` in an `EventEnvelope` | `order_id` | Emitted only when a payment is settled PAID. A failed or refunded payment emits nothing. |
| Consumes | `order.events` | `platform.order.v1.OrderPaidEvent`, `platform.order.v1.OrderCancelled`, `platform.order.v1.ReturnRefunded` (others ignored) | `order_id` | Group `team-payment.settlement`; poison records go to `order.events.payment-settlement.dlq`. Credits the seller; refunds the remainder of a cancelled paid order; refunds an RMA return. |
| Consumes | `identity.events` | `platform.identity.v1.UserErased` (others ignored) | `user_id` | Group `team-payment.erasure`; poison records (no `user_id`, undecodable) go to `identity.events.payment.dlq`. Masks `account_number` and `account_name` of every `payout_requests` row of the seller with `Đã xóa`; amounts, status and ledger rows are kept. Idempotent; logs the event id only. |

- `event_id` (the outbox primary key) is the envelope `event_id`. Delivery is at-least-once, so
  consumers must dedupe on it. The consumer is `team-order`, which parks poison records on
  `payment.events.dlq` (owned by team-order, not this service). See ADR-0009.
- The outbox row is written in the same DB transaction as `status = PAID` (`PgTxWriter.SettleTx` in `internal/store`, via the SDK `outbox` store).
- Relayer: the SDK `outbox` relayer over `payment_outbox_events` (`OUTBOX_POLL_INTERVAL`, `OUTBOX_BATCH_SIZE`,
  `OUTBOX_CLAIM_LOCK`), produced with the shared Kafka producer to `payment.events`. Published rows are purged after 7 days
  by an hourly job owned by `internal/app`. `internal/events` holds the envelope builder.
- The relayer and the consumer always run; there are no enable flags. Kafka and Postgres are required dependencies.

### Seller settlement credit (`internal/settlement`)

- `team-order` writes `OrderPaidEvent` once, in the same transaction as the only `Pending -> Paid`
  compare-and-set. For each one the consumer appends one `ORDER_SETTLEMENT` (`COMPLETED`) for the
  line items' single `seller_id`, of the amount of this service's own `PAID`/`PARTIALLY_REFUNDED`/`REFUNDED` transaction
  for the order (a mismatch with `total_amount` is logged; the transaction wins), with
  `reference_id` = the transaction id. A late payment for an order team-order already cancelled
  produces no `OrderPaidEvent`, so it never credits. The credit appears a few seconds after the
  payment (two outbox hops); the credit needs Kafka and `team-order`.
- At-least-once and idempotent: the unique `(type, reference_id)` index makes redelivery and
  replays no-ops (no dedupe table). The SDK `consume` loop retries DB errors with backoff for a 25 s budget per record (one record per poll), then the
  DLQ; malformed envelopes/payloads, missing ids, no or mixed seller and an order with no
  settled (`PAID`/`PARTIALLY_REFUNDED`/`REFUNDED`) transaction go straight to the DLQ. An offset is committed only after the
  write or a successful DLQ produce; if the DLQ produce fails the same record is retried and
  nothing later on the partition is committed. A DLQ'd record is replayed by producing it again.
- The consumer logs keys as `key_fp` (HMAC with `LOG_KEY_FP_SECRET`), never raw ids.
- **First deploy:** a new group starts at the **latest** offset, because credits written by the
  old inline binary carry no reference and re-consuming their `OrderPaidEvent`s would credit
  them again. In the seconds-wide deploy window an order credited inline by the old binary whose
  event is consumed after the group exists is credited twice; and a paid order credited by the
  old binary (unreferenced) is not deducted when it is later refunded. Local/e2e stacks are rebuilt.

### Refund model (`payment_refunds`)

A payment can be refunded several times, up to its amount. Each refund is one `payment_refunds`
row under a deterministic key, with its source, source id, requested and applied amount and
reason. `refunded_amount` is the sum of the applied amounts. Status: `PAID` (nothing refunded),
`PARTIALLY_REFUNDED` (5: `0 < refunded_amount < amount`), `REFUNDED` (4: fully refunded, or a
legacy single refund, see `0007`).

| Source | Stored key (= `PaymentRefund.id` = deduction `reference_id`) | `source_id` | Mode |
|---|---|---|---|
| `RefundPayment` (seller/admin) | `rpc:<refund_id>` | `refund_id` | strict |
| `ReturnRefunded` (RMA) | `return:<return_id>` | `return_id` | clamp |
| `OrderCancelled` from `PAID` | `cancel:<order_id>` | `order_id` | remainder |
| migration `0007` | `legacy:<payment_id>` | `payment_id` | (backfill) |

The prefixes keep a seller-chosen `refund_id` from pre-empting a return's or a cancel's refund.
RPC keys are global: reusing one on another payment is `AlreadyExists`.

`ApplyRefund` (`internal/store/refund.go`) runs in one transaction: lock the payment row
(`SELECT ... FOR UPDATE`, the serialisation point of every refund path; lock order payment row,
then seller lock); an existing key with the same payment and requested amount is a replay that
returns the current state (any amount for the remainder mode), otherwise `AlreadyExists`; then the
mode against `remaining = amount - refunded_amount`:

- **strict** (RPC): `PAID`/`PARTIALLY_REFUNDED` only (else `FailedPrecondition`); above
  `remaining` is refused and writes nothing.
- **clamp** (return): applies `min(requested, remaining)` and records both. On a `REFUNDED`
  payment it records an applied 0 with no deduction.
- **remainder** (cancel): applies `remaining`; writes nothing when 0 remains or the payment is
  `REFUNDED`.

It writes the refund row, `refunded_amount`, the status and, when the applied amount is positive
and the payment was credited, one `REFUND_DEDUCTION` of `-applied` referencing the refund key, for
the credited seller. Concurrent refunds never push `refunded_amount` above `amount`.

**Over-refund rule (returns).** Two caps. `team-order` refuses a return above the order's
returnable remainder at request time. At refund time the payment's remainder is authoritative,
because seller/admin refunds and cancels take from the same payment: a `ReturnRefunded` refunds
`min(refund_amount, remaining)`, records requested vs applied, and with nothing left records an
applied 0. Such a fact is never dead-lettered. The RPC stays strict because its caller can retry
with a smaller amount.

### Refund deduction

Credit and refunds serialise on the payment row, then take the seller lock payouts use. A refund
writes its `REFUND_DEDUCTION` only when a credit for that payment exists. If refunds land first,
the credit path writes one deduction per refund row with a positive applied amount together with
the credit. Either order ends with one credit and one deduction per positive refund, and a
never-credited payment is never deducted.

### Automatic refund of a cancelled paid order

`team-order` writes `OrderCancelled` (with `previous_status`) through its outbox in the same
transaction as the cancel claim. The same consumer, when `previous_status` is `PAID`, refunds
whatever is still refundable on the order's payment as one refund `cancel:<order_id>` (reason
`order_cancelled`), so after the cancel the payment reads `REFUNDED`. A `REFUNDED` payment, a
redelivered cancel (its key exists) and a cancel from `PENDING` write nothing; an order with no
settled transaction goes to the DLQ. A cancel published while `team-payment` is down is applied
when it restarts (committed offsets).

### Unpaid cancel (`CANCELLED`)

When `OrderCancelled` arrives with `previous_status` `PENDING`, the consumer voids the order's
`PENDING` and `FAILED` transactions by setting them to `CANCELLED` (status 6). A `PAID` payment is
never voided here; a late settle of a cancelled order is refunded with `cancel:<order_id>`.
`ProcessMockPayment` refuses a `CANCELLED` transaction with `FailedPrecondition`, and returns
`Unavailable` when team-order is unreachable to confirm the order state. Before settling, it re-reads
the order status and fails closed. A settle that still lands after the cancel is refunded once, keyed
`cancel:<order_id>`.

### RMA refund (`ReturnRefunded`)

`team-order` writes `ReturnRefunded` through its outbox in the same transaction as the return's
`APPROVED -> REFUNDED` compare-and-set, keyed by the order id, with the stored `refund_amount`.
The consumer applies it as one refund `return:<return_id>` (source `RETURN`, reason
`return_refunded`, clamp mode), whichever of the return and the credit arrives first, after an
outage, and once per return under redelivery; several returns of one order refund cumulatively.
A fact without `return_id` or `order_id`, with `refund_amount <= 0`, or whose order has no settled
payment is parked on `order.events.payment-settlement.dlq` and writes nothing. `team-order` never
calls this service to refund.

### Platform voucher clawback

A refund of a credited payment that carried a platform voucher writes one
`PLATFORM_VOUCHER_CLAWBACK` ledger row (negative, `reference_id` the refund key) in the refund
transaction: the refunded share of the platform voucher, rounded down cumulatively and capped at
the voucher share, so refunds never claw back more than the share and a full refund or a cancel of
a paid order claws back exactly the share once. A payment without a platform voucher, and a
refund by a principal that is not the order's seller, write none. A refund recorded before the
credit gets its clawback from the credit path. A replayed refund writes no second row (unique per
type and reference). Held amounts and the `GetOrderSettlement` net include it.

### Payout hold-back

Withdrawable = `max(0, balance - held)`; `held` is the unrefunded part (credit plus the
deductions of every refund of that payment, joined through `payment_refunds`, never below 0) of
every `COMPLETED` `ORDER_SETTLEMENT` created inside the window. A
refund of a held sale consumes its held amount; a refund of an older sale lowers the balance.
Computed in the payout's seller-locked transaction. The window starts at the credit's
`created_at`. `GetWalletBalance` / `GetSellerWallet` / `ListLedgerEntries` still show the full
ledger sum. The refusal message names the instant (oldest credits released first) and no amounts.

## Data

PostgreSQL database `payment_db` (compose: shared `postgres:5432`, user `payment_svc`).
Migrations in `migrations/` (golang-migrate `NNNN_name.up/down.sql`). Compose applies them with the
one-shot `team-payment-migrate` job (the service image running `server migrate up`), which the service depends on. The service never migrates at
startup.

| Migration | Tables | Used by |
|---|---|---|
| `0001_initial` | `payment_transactions` (status 1 PENDING, 2 PAID, 3 FAILED, 4 REFUNDED, 5 PARTIALLY_REFUNDED (since `0007`), 6 CANCELLED) | payment RPCs |
| `0002_seller_wallet` | `payout_requests` (bank details), plus legacy `seller_wallets` and `wallet_transactions` (no longer read or written) | `RequestPayout`, `ListPayoutHistory` |
| `0003_payment_outbox` | `payment_outbox_events` | settle + relayer |
| `0004_wallet_ledger` | `wallet_ledger` (single-entry signed rows: `type`, `amount`, `status`) | `GetSellerWallet`, `GetWalletBalance`, `ListLedgerEntries`, `RequestPayout`, `RequestWalletPayout`, settlement credit |
| `0005_payout_ledger_link` | `payout_requests.ledger_entry_id` (nullable) | links a payout request to its ledger debit |
| `0006_wallet_ledger_integrity` | `wallet_ledger.reference_id` + unique `(type, reference_id)`, type/sign CHECK, reference required for new settlement/refund rows (`NOT VALID`: legacy rows kept); `payment_transactions.refunded_amount` | settlement credit, refund deduction |
| `0007_cumulative_refunds` | `payment_refunds`; `wallet_ledger.reference_id` widened to 96; LEGACY backfill and re-pointed legacy deductions; CHECKs `status <> 4 OR refunded_amount = amount` (`NOT VALID`) and `status <> 5 OR 0 < refunded_amount < amount` | refunds, refund deduction, hold-back |
| `0008`-`0017` `outbox_v1_*` | `payment_outbox_events` gains `seq`, `topic`, `traceparent` (SDK `outbox.UpgradeSQL`, one file per step) | outbox relayer |
| `0018_wallet_ledger_subscription_fee` | `wallet_ledger` type/sign CHECK allows `SUBSCRIPTION_FEE < 0`; reference required for new `SUBSCRIPTION_FEE` rows (`NOT VALID`) | `ChargeSellerFee` |
| `0019_wallet_ledger_commission` | `wallet_ledger.commission_rate_bps` (nullable); type/sign CHECK allows `COMMISSION < 0` and `COMMISSION_REVERSAL > 0`; reference required for both (`NOT VALID`); `SUBSCRIPTION_FEE` arm kept | `CreditSettlement`, `ApplyRefund` |
| `0020_payment_transactions_open_order_uidx` | unique index `payment_transactions(order_id) WHERE status <> 6` (own single-statement file, `CREATE UNIQUE INDEX CONCURRENTLY`) | `CreatePayment` |
| `0021_payout_requests_idempotency` | `payout_requests.idempotency_key`, `resolution_reason`, `resolved_by`, `resolved_at` (nullable) | `RequestPayout`, `ResolvePayout` |
| `0022_wallet_ledger_platform_voucher_clawback` | `wallet_ledger` type/sign CHECK allows `PLATFORM_VOUCHER_CLAWBACK < 0`; reference required for it (`NOT VALID`); earlier arms kept. The down keeps existing clawback rows and re-adds the old CHECK as `NOT VALID`, so only new clawbacks are refused | `ApplyRefund`, `CreditSettlement` |
| `0023_payout_requests_seller_key_uidx` | unique index `payout_requests(seller_id, idempotency_key)` (own single-statement file, `CREATE UNIQUE INDEX CONCURRENTLY`) | `RequestPayout` |

The **wallet ledger is the single source of truth** for seller money:

- **Ledger** (`wallet_ledger`): single-entry signed rows, never deleted or amended, except that a `PAYOUT` row's status moves from `PENDING` to `COMPLETED` or `REJECTED` when `ResolvePayout` resolves it (not double-entry, no bank
  fields). Balance is computed as `SUM(amount)`. Entry types: `ORDER_SETTLEMENT`, `PAYOUT`,
  `REFUND_DEDUCTION`, `SUBSCRIPTION_FEE` (written by `ChargeSellerFee`), `COMMISSION` and `COMMISSION_REVERSAL` (written by settlement and refund) and `PLATFORM_VOUCHER_CLAWBACK` (written by refund); statuses `PENDING`, `COMPLETED`, `REJECTED`.
  The proto enum also defines `AD_SPEND` (`platform-core/packages/proto/platform/payment/v1/payment.proto:57`); contract only, nothing writes it.
- **`payout_requests`** only records bank details and status for a payout, linked to the ledger
  debit that funded it (`ledger_entry_id`), with the idempotency key and, once resolved, the
  reason, the resolver's fingerprint and the time. The debit and the row are written in one store transaction; there is no
  compensating credit.
- **Legacy** `seller_wallets` and `wallet_transactions` are no longer read, written or seeded.
  The tables and their data are left in place.

The ledger store enforces: one entry per `(type, reference_id)`; `ORDER_SETTLEMENT > 0`,
`REFUND_DEDUCTION < 0`, `SUBSCRIPTION_FEE < 0`, `COMMISSION < 0`, `COMMISSION_REVERSAL > 0`, `PLATFORM_VOUCHER_CLAWBACK < 0`, `PAYOUT < 0` except the positive `REJECTED` entry that `ResolvePayout` appends when it rejects a payout; a reference
on every new settlement/refund/fee row. A seller has no balance until a paid order is credited.
Before applying `0006` to a long-lived DB, run the sign pre-check in the migration header and
expect zero rows.

**`0007_cumulative_refunds`.**

- *Pre-check* (in the migration header; both must return zero rows on a long-lived DB): no
  payment already has status 5, and no `REFUND_DEDUCTION` references something that is not a
  payment.
- *Up*: each `REFUNDED` payment with `refunded_amount > 0` gains one `LEGACY` refund
  `legacy:<payment_id>` of that amount and its deduction is re-pointed to it. Status, refunded
  amount and every ledger amount stay as they were, so balances and hold-back are unchanged. A
  legacy partial refund therefore stays `REFUNDED` and closed: further refunds are refused, a
  return records an applied 0 and a replayed cancel does nothing, exactly as under the old model.
  `REFUNDED` rows with `refunded_amount = 0` (refunded before `0006`) are left untouched.
- *Down* (rollback): `PARTIALLY_REFUNDED` becomes `REFUNDED`, which closes those payments to the
  old code; legacy deductions reference the payment id again; `payment_refunds` and the CHECKs are
  dropped; `reference_id` narrows to 64 only if no value is longer. Deductions written by new
  refunds keep their `rpc:`/`return:`/`cancel:` references, which the old hold-back does not net:
  it holds more than necessary, never less.
- *Deploy order*: `team-payment` (pre-check, `0007`, new binary) before `team-gateway` and
  `team-order`; `team-order` must not emit `ReturnRefunded` to an old `team-payment`, which would
  ignore and commit it (replay by resetting the group offset; facts are idempotent). Rollback runs
  in reverse: `team-order` first, then the down migration. The new `RefundPayment` requires
  `refund_id`.

## Configuration

Settings are loaded by the SDK `config` package in `internal/config/config.go`; every key is also in `.env.example`
(`internal/config` tests fail when they drift). Durations are Go durations (`10s`). There are no enable flags: Postgres,
Kafka, `team-order`, `team-audit` and `team-verification` are required.

| Variable | Default | Purpose |
|---|---|---|
| `ENV` | required | `local`, `test`, `staging` or `prod`; staging and prod are strict |
| `LOG_LEVEL` | `info` | Log level |
| `LOG_JSON` | `true` | JSON logs, else text |
| `GRPC_HOST` | `0.0.0.0` | Bind host |
| `GRPC_PORT` | `50056` | Bind port |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection; refused unless `ENV` is local or test |
| `SHUTDOWN_GRACE` | `10s` | Graceful-stop timeout before forced stop |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Wait between going NOT_SERVING and stopping the server |
| `DATABASE_URL` | required | Postgres connection string |
| `DB_MAX_CONNS` | `10` | pgx pool size |
| `KAFKA_BROKERS` | `localhost:9092` in local | Comma-separated brokers; required in staging and prod |
| `LOG_KEY_FP_SECRET` | empty | HMAC secret for the `key_fp` log field; required in staging and prod |
| `OTEL_ENABLED` | `false` | Turns on the SDK telemetry exporter |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | OTLP endpoint |
| `OTEL_SERVICE_NAME` | `team-payment` | Service name in traces |
| `UPSTREAM_ORDER_ADDR` | required | team-order gRPC address |
| `UPSTREAM_VERIFICATION_ADDR` | required | team-verification gRPC address. Payouts need a VERIFIED seller; the service refuses to boot without it |
| `UPSTREAM_AUDIT_ADDR` | required | team-audit gRPC address. Every admin `RefundPayment` writes a `payment.admin_refund` audit event (target `payment/<id>`, metadata `order_id`, `refund_id`, `amount`) before the refund, and every `ResolvePayout` writes a `payment.resolve_payout` event (target `payout/<id>`, metadata `outcome`) before the resolve; an audit failure returns `UNAVAILABLE` and nothing is written. Seller refunds are not audited |
| `MOCK_DATA` | empty | Comma-separated mock adapters; `MOCK_DATA=payment-provider` enables the fixture adapter behind `ProcessMockPayment`. Refused in staging and prod |
| `PAYOUT_HOLD_DAYS` | `7` | Payout hold window in days, 0-3650; `0` disables the hold. Invalid refuses startup |
| `PAYOUT_HOLD_WINDOW` | empty | Optional Go duration (0 to 3650 days, e.g. `20s`) overriding `PAYOUT_HOLD_DAYS`; invalid refuses startup |
| `COMMISSION_RATE_BPS` | `500` | Platform commission in basis points (500 = 5%), 0-3000; `0` disables it. Invalid refuses startup |
| `PAYMENT_EVENTS_TOPIC` | `payment.events` | Topic the relayer produces to |
| `ORDER_EVENTS_TOPIC` | `order.events` | Topic the settlement consumer reads |
| `PAYMENT_SETTLEMENT_CONSUMER_GROUP` | `team-payment.settlement` | Consumer group (new group starts at the latest offset) |
| `PAYMENT_SETTLEMENT_DLQ_TOPIC` | `order.events.payment-settlement.dlq` | Dead-letter topic (not `order.events.dlq`, which is team-notification's) |
| `PAYMENT_ERASURE_CONSUMER_GROUP` | `team-payment.erasure` | Consumer group of the `UserErased` consumer on `identity.events` |
| `PAYMENT_ERASURE_DLQ_TOPIC` | `identity.events.payment.dlq` | Dead-letter topic of the erasure consumer |
| `OUTBOX_POLL_INTERVAL` | `1s` | Outbox relayer poll interval |
| `OUTBOX_BATCH_SIZE` | `100` | Rows claimed per poll |
| `OUTBOX_CLAIM_LOCK` | `60s` | How long a claimed row stays locked |

The `.env.example` `DATABASE_URL` uses port `5438`, a standalone Postgres of your own, not the compose one.

## Health

`grpc.health.v1.Health` has two services. Readiness (the empty service name) reports `NOT_SERVING` while draining and
whenever the `postgres` check fails; it is the only readiness check. Kafka is not a check: the outbox retries and the
consumer reconnects. `team-order` and `team-audit` are not checks either (the order client dials lazily, and an audit
outage must not stop seller refunds). Liveness is the service `liveness`, independent of Postgres and Kafka.

## Migrate and deploy order

`server migrate up` applies the embedded `migrations/` (SDK `migrate`) and exits. The service never migrates at boot.
Compose runs it as `team-payment-migrate`; gitops runs it as a PreSync Job.

Outbox upgrade (migrations `0008`-`0017` rebuild `payment_outbox_events` for the SDK relayer, requeue rows parked as
`failed`, and keep pending rows in order). Old and new pods must never both run a relayer, so on the first rollout:
scale the old pods to 0, run `server migrate up`, then start the new image. Never roll the new image over running old pods.

## Run locally

Root compose (from the repo root; `docker-compose.yaml` includes `docker-compose.services.yaml`):

```bash
docker compose up -d --build team-payment
```

This brings up Postgres, Redpanda (`redpanda-init` creates `payment.events` and
`order.events.payment-settlement.dlq`), the
`team-payment-migrate` job and the service. Compose sets `UPSTREAM_ORDER_ADDR=team-order-svc:50055`,
so `CreatePayment` and the wallet credit need `team-order` running. Compose leaves the hold at
its 7-day default; the e2e overlay `platform-e2e/compose/payment-ledger.override.yaml` sets
`PAYOUT_HOLD_WINDOW=20s` so payout scenarios can wait the hold out:

```bash
docker compose -f docker-compose.yaml -f platform-e2e/compose/payment-ledger.override.yaml up -d team-payment
```

Standalone (needs your own Postgres, Kafka, team-order and team-audit, and `generated/` present). `ProcessMockPayment` needs `MOCK_DATA=payment-provider`:

```bash
cp team-payment/.env.example team-payment/.env     # the service does not load .env itself; export the variables
make migrate UNIT=team-payment
MOCK_DATA=payment-provider make run UNIT=team-payment
```

Before pushing, run `make check UNIT=team-payment` (format, vet, lint, build, unit tests).

Smoke test (grpcurl, reflection on). The gateway normally sets the principal headers; set them by
hand here. Wallet calls need `x-principal-type: user`:

```bash
grpcurl -plaintext -H 'x-principal-id: buyer_1' -H 'x-principal-type: user' \
  -d '{"order_id":"<pending order id>","method":4}' \
  localhost:50056 platform.payment.v1.PaymentService/CreatePayment

grpcurl -plaintext -H 'x-principal-id: buyer_1' -H 'x-principal-type: user' -d '{"transaction_id":"<tx id>","simulate_success":true}' \
  localhost:50056 platform.payment.v1.PaymentService/ProcessMockPayment

grpcurl -plaintext -H 'x-principal-id: seller_1' -H 'x-principal-type: user' \
  -d '{}' localhost:50056 platform.payment.v1.PaymentService/GetWalletBalance

grpcurl -plaintext localhost:50056 grpc.health.v1.Health/Check
```

## Build, test and lint

```bash
make proto UNIT=team-payment   # only if generated/ is missing or the contract changed
make check UNIT=team-payment              # vet, lint, race tests, .env.example check (from the repository root)
cd team-payment && GO_SDK_REQUIRE_DOCKER=1 go test -race ./... -count=1   # Postgres-backed tests start a container; a skip fails
```

Layout (ADR-0016): `cmd/server` (`server` and `server migrate up`), `internal/app` (composition root),
`internal/config`, `internal/rpc` (gRPC handlers), `internal/payment` (domain service), `internal/settlement`
(order-event consumer handler), `internal/store` (Postgres stores; `internal/store/fake` for tests),
`internal/upstream` (order and audit clients), `internal/events` (envelope builder).

Docker build: `Dockerfile` (Go 1.26, static binary, distroless nonroot, exposes 50056). It builds
from `COPY . .`, so `generated/` must exist in the build context; the SDK module is fetched from the public proxy.

## Spec and verification

- Feature manifest: `FEATURES.yaml` (353 features: 36 `automated`, 1 `planned`, 316 `not-testable`), including
  `payment.mock-pay`, `payment.seller-wallet`, `payment.payout`, `payment.refund` and the wallet-access
  authz features. Automated entries carry a `covered_by` pointing at a scenario in `platform-e2e`.
- Verify e2e coverage with `make -C platform-e2e features-check`, and for an OpenSpec change with
  `make -C platform-e2e spec-check CHANGE=<id>`.
- Behaviour changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC; do
  not change behaviour without a spec delta and matching e2e.

## Gotchas

- The contract is `platform-core/packages/proto` (ADR-0021). Change it there and regenerate. A package this unit starts to use
  also goes in the `paths` of `buf.gen.yaml`.
- `generated/` is gitignored. Regenerate with `buf generate` (`buf.gen.yaml` uses remote plugins,
  so it needs network access).
- The seller credit lags the payment (outbox -> team-order -> outbox -> consumer). With the
  default 7-day hold a seller cannot withdraw a sale right after it settles.
- `ProcessMockPayment`'s status write is not a compare-and-set: a racing failure call can
  overwrite `PAID` with `FAILED`, and that order's credit then goes to the DLQ (no settled
  transaction).
- `coverage.out` and `coverage.summary` in the directory are local test artifacts.

## Known gaps

- `RefundPayment` emits no event.
- `payment.events` per-order ordering is not guaranteed (a backed-off outbox row can be overtaken);
  harmless while it carries only `PaymentSettled`, but it must be fixed before a second event
  type is added.
- Nothing resolves a payout on its own: a ledger payout stays `PENDING` until an admin or a `payment:write` service calls `ResolvePayout`.
- The outbox payload carries ids and status only, not the amount.
- Main specs still describe a late payment after an unpaid cancel as succeeding (`PAID`):
  `openspec/specs/seller-settlement-credit/spec.md:41` and `openspec/specs/seller-refund-deduction/spec.md:57`,
  and the matching `FEATURES.yaml` acceptance lines. Since payment-unpaid-cancel
  (`openspec/changes/payment-unpaid-cancel/specs/unpaid-order-payment/spec.md:42`) the settle re-reads the
  order and refuses it with `FAILED_PRECONDITION` "payment cancelled"; the e2e scenarios assert that. The
  change carries no MODIFIED delta for those scenarios yet.

## Links

- Root rules: `AGENTS.md` (§3 boundaries, §7 mock financial policy).
- ADRs (`platform-core/docs/ADR/`): 0001 proto distribution, 0002 async broker, 0006 RS256 JWKS auth,
  0009 payment-order event integration, 0010 service zero-trust.
