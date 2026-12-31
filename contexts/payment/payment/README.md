# payment

Go gRPC service for the **payment** bounded context of the Agora marketplace. It owns mock
payment transactions, refunds, seller wallets and payouts, and publishes `PaymentSettled` and `PaymentRefunded` via a
transactional outbox. Deployed in the root compose as `payment` (gRPC `:50056`).

**All money is MOCK** (root `AGENTS.md` §7, financial-safety policy): no real payment rail, bank
or card is ever contacted. `method` values (COD, MoMo, bank, card) are labels only.

## Contract

Proto: `contracts/platform/payment/v1/payment.proto`, service `platform.payment.v1.PaymentService`
(21 RPCs). Plus `grpc.health.v1.Health`, and gRPC reflection when `GRPC_REFLECTION_ENABLED=true`.

The service does not verify tokens. The gateway verifies the JWT (ADR-0006) and forwards
`x-principal-id`, `x-principal-type` (`user`/`service`/`anonymous`) and `x-principal-scopes`
(comma separated); the SDK `auth` package (installed by `grpcx.NewServer`, handlers use `auth.RequirePrincipal`) trusts them. A missing
principal, id `anonymous` and type ANONYMOUS are rejected with `Unauthenticated`.

| RPC | Authorization (as implemented) | Notes |
|---|---|---|
| `ListPaymentMethods` | None: open to visitors | Cash on delivery, then the online methods of the adapter chosen with `MOCK_DATA` (`Provider.Methods` in `internal/payment/provider.go`): `MOCK_MOMO`, `MOCK_BANK`, `MOCK_CARD` with `payment-provider`, none without it. Reads no database. |
| `CreatePayment` | Authenticated; caller must be the order's buyer as reported by `order` (`PermissionDenied` otherwise) | Calls `order.GetOrder`; order must be `PENDING`, else `FailedPrecondition`; an unreachable `order` gives `Unavailable`; an unknown order gives `NotFound`, and so does any other `GetOrder` error. An order has at most one open (non-`CANCELLED`) transaction, enforced by a unique index; the insert is conflict-safe, so concurrent calls and repeats return the one existing transaction, and only a not-found lookup counts as absent (any other lookup error is returned and nothing is inserted). The method is read from the order and the `method` of the request is ignored. Without an open transaction, cash on delivery, an order without a method and a method that the active adapter does not name are `FailedPrecondition` with reason `PAYMENT_METHOD_DISABLED`, and nothing is stored. `payment_url` is `/checkout/pay/<order_id>`. |
| `GetPayment` | Authenticated; the transaction's buyer (user principal), a user with the permission `payment.view`, or the order's seller (user principal, resolved via `order.GetOrder` only for callers who are neither); else `PermissionDenied`. A failed seller lookup is `Unavailable` when `order` is unreachable, else `NotFound`, never success | By `id` or `order_id`. Carries `refunded_amount` and `refunds` (oldest first). |
| `StartPayment` | A user who is the buyer of every order; staff or a service is `PermissionDenied` | 1 to 20 PENDING orders of one checkout with one online method, see [Payment through a provider](#payment-through-a-provider). Answers the attempt and the page of the provider; an order with a total of 0 is refused (`FailedPrecondition`), because its placement settles it |
| `GetPaymentAttempt` | The attempt's buyer or a user with `payment.view` | The only proof of a payment a page may show. A STARTED attempt past `expires_at` reads EXPIRED unless its money is being confirmed |
| `HandleProviderCallback` | Service principal with scope `payment.callback` (`auth.RequireService`); not routed at the gateway | The raw request of a provider, from `/api/payments/callback/{provider}` of the gateway. Answers the status and body the adapter builds; an unknown provider is `NotFound` |
| `CompleteMockPayment` | The attempt's buyer only | Mock provider only (`FailedPrecondition` without it). Outcomes: paid, refused, paid with a lost callback, paid with a wrong amount. Returns the signed callback query |
| `ProcessMockPayment` | Authenticated; the transaction's buyer only (`requireBuyer`, no seller read) | Served by the `payment-provider` adapter chosen with `MOCK_DATA`: without `MOCK_DATA=payment-provider` it returns `FailedPrecondition` `mock payments are disabled`. With it, `simulate_success=true` settles to PAID, `false` sets FAILED. Already PAID returns success without re-settling. A settle requires the re-read order to be `PENDING`; a cancelled order voids the transaction (`CANCELLED`) and returns `FailedPrecondition`; any other status that is not pending is `FailedPrecondition` and the transaction is left as it is. Writes no ledger entry (the seller is credited from `OrderPaidEvent`, see Events). |
| `ListProviderRefunds` | A user with `refund.view` | Money on its way back through the provider, oldest first, by status or only money that fits no order |
| `ResolveProviderRefund` | A user with `refund.decide`; audited first as `payment.refund_resolve` (target `payment/<payment id>`, or the provider transaction for money without a payment; metadata `refund_id`, `resolution`, `amount`, `order_id`) | Only a FAILED refund (`REFUND_NOT_FAILED`). RETRY sends it again under the same id. PAID_BY_HAND needs a note and asks the provider first: `REFUND_ALREADY_PAID` when it paid or is paying, `Unavailable` when it does not answer |
| `RefundPayment` | Authenticated; the order's seller (user principal, seller id resolved via `order.GetOrder`) or a user with `payment.refund` (audited), else `PermissionDenied` | `refund_id` is required (1-64 of `[A-Za-z0-9._:-]`, else `InvalidArgument`) and is the idempotency key, stored as `rpc:<refund_id>`. `amount` > 0 (`InvalidArgument`) and at most the refundable remainder (`FailedPrecondition` `refund amount exceeds the refundable remainder`); a `REFUNDED` or unpaid payment is `FailedPrecondition`; the same id with another payment or amount is `AlreadyExists`; the same id and amount again succeeds and writes nothing. See Refund model. Never blocked by balance or hold (the balance may go negative). `payment_id` may also be an order id. |
| `GetSellerWallet` | `sellerAccess`; another seller needs `wallet.view` | Balance = `SUM(wallet_ledger.amount)`, currency VND. Same data as `GetWalletBalance`. |
| `RequestPayout` | `sellerAccess`, owner only, with scope `listing.write` (`requirePayoutScope`, else `PermissionDenied`); the seller must be VERIFIED | After authz and validation, fails `FAILED_PRECONDITION` `seller verification required` (`ErrorInfo` reason `SELLER_VERIFICATION_REQUIRED`) while `GetVerificationStatus` is not VERIFIED, and `UNAVAILABLE` `verification unavailable` on any verification error (fail closed, see Consumes). Requires `bank_code`, `account_number`, `account_name`; a `bank_code` outside `contracts/testdata/payout-banks.json` (`internal/payment/bank.go`) is `InvalidArgument` before the verification gate and the debit. `idempotency_key` is required (1-64 of `[A-Za-z0-9._:-]`, else `InvalidArgument` before the verification gate or any read). One store transaction under the per-seller advisory lock checks balance and held money, debits the ledger (reference derived from seller and key) and inserts the `payout_requests` row linked by `ledger_entry_id`; a refused or failed request writes nothing and there is no compensating credit. A repeat of the same key and amount by the same seller returns the first payout and debits nothing, whatever the repeat's bank details, also for a banned seller; a new request of a banned seller is `FailedPrecondition` `seller account is banned` (reason `SELLER_BANNED`, see Banned sellers below the events table); the same key with another amount is `AlreadyExists` and writes nothing; the same key from another seller is that seller's own payout. Above the balance: `FailedPrecondition` `insufficient wallet balance` (`ErrorInfo` reason `INSUFFICIENT_BALANCE`); within the balance but above the withdrawable amount: `FailedPrecondition` `amount is held while its orders can be returned` (reason `FUNDS_ON_HOLD`, see Payout hold-back). Every reason has `ErrorInfo` domain `payment` (`internal/rpcerr`). |
| `ListPayoutHistory` | `sellerAccess`; another seller needs `payout.view` | Reads `payout_requests`, newest first; staff read the account number of a decided payout masked. A resolved payout carries `resolution_reason`, which the seller reads, and `resolved_at`. |
| `ListPayouts` | A user with `payout.view` (`internal/rpc/payout_queue.go`); any other principal gets `PermissionDenied`, no principal `Unauthenticated` | Payouts of one `status` (required, else `InvalidArgument`), oldest first, page size default 20 and max 100. The cursor names the last row seen (request time and id), so a payout resolved between two pages moves no other row; a malformed cursor is `InvalidArgument`. Each row has the payout, the seller's ledger balance and `can_complete` (PENDING, and `ResolvePayout` would accept `COMPLETED` now); one query reads the money of all payouts of a page (`PayoutFunds`), counting for each the plan fees booked after its request. `xu_income` is what the platform paid the seller for xu in the last 30 days, `xu_share_bps` its share of the seller's sales, `needs_review` that both limits of `PAYOUT_XU_REVIEW_*` are reached; the mark blocks nothing. `seller_banned` says that the account is banned (one query per page); `can_complete` speaks of the money only. The account number is complete only for a `PENDING` payout; otherwise all but the last 4 characters are masked. |
| `GetWalletBalance` | `sellerAccess`; another seller needs `wallet.view` | `balance` = `SUM(wallet_ledger.amount)`, `withdrawable` = balance less held, never below 0, `held` = held money, at most the balance and never below 0. |
| `ListLedgerEntries` | `sellerAccess`; another seller needs `wallet.view` | Ledger model, newest first, with `entry_type` and `entry_status` as enums (the text fields `type` and `status` are never set), opaque offset cursor (`o:<offset>`, base64; the page size is clamped by `pagination.Clamp`), page size default 20 and max 100. `reference_id`: the payment id for an `ORDER_SETTLEMENT` or a `COMMISSION`, the refund key (`rpc:`/`return:`/`cancel:`) for a `REFUND_DEDUCTION` or a `COMMISSION_REVERSAL`, the caller's reference for a `SUBSCRIPTION_FEE`, and a hash of seller and idempotency key (`payout:`), or `payout-reject:<payout_id>`, for a `PAYOUT`. A platform voucher clawback is listed as `WALLET_TRANSACTION_TYPE_PLATFORM_VOUCHER_CLAWBACK` with the refund key as `reference_id`. |
| `ResolvePayout` | A user with `payout.decide` (needed for `release_banned`), or a service principal with scope `payment:write`; a seller or buyer gets `PermissionDenied`, no principal `Unauthenticated`. The gateway routes it for `payout.decide` only | `payout_id` required (`InvalidArgument`), `outcome` `COMPLETED` or `REJECTED` (else `InvalidArgument`), `reason` up to 200 characters (counted in characters, not bytes), required for `REJECTED`; unknown payout `NotFound`. Only a `PENDING` payout resolves (`PROCESSING`, or a payout already resolved with the other outcome, is `FailedPrecondition` with reason `PAYOUT_NOT_PENDING`). `COMPLETED` is `FailedPrecondition` with reason `SELLER_BALANCE_SHORT` while the ledger balance plus the plan fees booked after the request is below the held money: a refund after the request has used that money, and only `REJECTED` can end the payout until the debt is covered. For a banned seller `COMPLETED` is also `FailedPrecondition` with reason `SELLER_BANNED` unless `release_banned` is set; `REJECTED` works as before. `release_banned` is accepted only from a principal of type user with scope `admin` (else `PermissionDenied`) and only with `COMPLETED` (else `InvalidArgument`). One transaction under the seller lock sets the payout status, `resolution_reason`, `resolved_by` (keyed fingerprint of the resolver, never the raw principal id) and `resolved_at` and moves its `PAYOUT` ledger entry out of `PENDING`; `REJECTED` moves exactly one `PENDING` `PAYOUT` entry linked to the payout, else `FailedPrecondition` `payout has no pending ledger entry` and nothing is written, and appends a positive `PAYOUT` entry (status `REJECTED`, reference `payout-reject:<payout_id>`) of the full amount, so the balance returns. The same outcome again is a no-op success with `already_resolved` true, checked before the balance. The answer masks the account number. Runs through the audit gate like the admin refund: a `payment.resolve_payout` event (target `payout/<id>`, metadata `outcome`, and `release_banned` `true` when set) is written first, and an audit failure returns `UNAVAILABLE` with the payout untouched. |
| `GetPayoutObligations` | Service principal holding scope `payment.internal.read` only (`auth.RequireService`); a user principal or a service without the scope gets `PermissionDenied`, no principal `Unauthenticated`. Not routed at the gateway | Internal, for `identity`'s erasure check. Empty `user_id` is `InvalidArgument`. Returns `available_balance` (withdrawable: balance minus held, never below 0), `held_balance` (proceeds of orders that can still be returned, at most the balance) and `pending_payouts` (payout requests PENDING or PROCESSING; a payout resolved by `ResolvePayout` leaves the count in the same transaction as its ledger entry) and `debt_balance` (how far the ledger sum is below 0, as a positive amount, `internal/store/wallet_debt.go`). A user with no wallet reads zeros. |
| `GetOrderSettlement` | Authenticated; the order's seller (user principal whose id is the settled seller) or a user with `wallet.view`; anyone else gets `NotFound` "settlement not found" (`GetOrderSettlement` in `internal/rpc/wallet_ledger.go`) | Read-only breakdown of a settled order: `credited`, `commission`, `commission_reversed`, `refund_deducted`, `platform_voucher_clawback` (positive VND, 0 without a platform voucher), `net` (credited, less commission, plus commission reversed, less refund deducted, less both clawbacks), `xu_credited` and `xu_clawback` (the xu part, positive VND) and `commission_rate_bps`. Empty `order_id` is `InvalidArgument`; an order with no settled payment or credit yet is `NotFound`. |
| `ChargeSellerFee` | Service principal with scope `payment:write` only (`internal/rpc/seller_fee.go`); a user or admin is `PermissionDenied`; not exposed by `gateway` | Appends one negative COMPLETED `SUBSCRIPTION_FEE` row per `reference_id` (1-64 chars, `InvalidArgument` otherwise; `seller_id` required; `amount` > 0; `kind` must be `SELLER_FEE_KIND_SUBSCRIPTION`). Balance check and debit are one atomic step under the seller lock (`AppendDebitOnce` in `internal/store/ledger.go`): a fee may use held money; above the balance `FailedPrecondition` `insufficient wallet balance`. A replay of the same reference and amount returns the existing entry with `created=false` (even after the balance dropped); the same reference with another amount is `AlreadyExists`, checked before the balance: `promotion` sends an amount no wallet can hold to learn whether a reference is booked. |

`sellerAccess` (`internal/rpc/wallet_ledger.go`) never trusts the request `seller_id` alone:

- A `user` principal may act on its own wallet; an empty `seller_id` means "my wallet".
- A user with `wallet.view` may read another seller's wallet, one with `payout.view` the payout history (read RPCs only). The scope `admin` opens nothing.
- Payout requests are owner-only: staff or a service principal cannot request one. A service principal with
  an empty `seller_id` gets `InvalidArgument`; any other mismatch gets `PermissionDenied`.

**Consumes (upstream):** `verification` `VerificationService.GetVerificationStatus` at `UPSTREAM_VERIFICATION_ADDR`, checked before `RequestPayout` (service principal `service-payment`, scope `verification.read`, single attempt bounded to 2 s, any error is `UNAVAILABLE`); `order` `OrderService.GetOrder` at `UPSTREAM_ORDER_ADDR`, used for
(1) the `PENDING` check, the payment method and amount/currency in `CreatePayment`, and (2) the seller check in
`RefundPayment` and in `GetPayment` for non-buyer callers. The settlement credit makes no call: seller and amount come from the event and
the own transaction. The
`GetOrder` call does not forward the caller's principal: `internal/upstream/order.go` sends the service principal
`service-payment` (type `service`, scopes `order.read` for `GetOrder` and `order.internal.read` for `ListOrderMoney`). Each upstream call is bounded by the SDK 2 s timeout. Audit writes go through `internal/upstream/audit.go` (SDK `auditx`).

## Events

| Direction | Topic | Type | Key | Notes |
|---|---|---|---|---|
| Produces | `payment.events` | `platform.payment.v1.PaymentSettled` in an `EventEnvelope` | `order_id` | Emitted only when a payment is settled PAID. A failed payment emits nothing. |
| Produces | `payment.events` | `platform.payment.v1.PaymentRefunded` in an `EventEnvelope` | `order_id` | One per refund with applied money or xu, whatever its source, written in the transaction of `ApplyRefund`. Event id `payment-refunded:<refund key>`. Same outbox aggregate as `PaymentSettled`, so the rows of one order leave in order. `amount` and `refunded_total` are money, `xu_amount` the xu that `promotion` returns, `requested_amount` the asked value. No buyer id and no reason. |
| Consumes | `order.events` | `platform.order.v1.OrderPaidEvent`, `platform.order.v1.OrderPlaced` (only `PAYMENT_METHOD_NOT_NEEDED`), `platform.order.v1.OrderCancelled`, `platform.order.v1.ReturnRefunded`, `platform.order.v1.OrderCompleted` (only with a platform share and not paid online), `platform.order.v1.CodPlatformShareReversed`, `platform.order.v1.OrderReturnsClosed`, `platform.order.v1.UndoDecided` (others ignored) | `order_id` | Group `payment.settlement`; poison records go to `order.events.payment-settlement.dlq`. Credits the seller; refunds the remainder of a cancelled paid order; refunds an RMA return; books a decided undo; releases the held money of an order. |
| Consumes | `identity.events` | `platform.identity.v1.UserErased` (others ignored) | `user_id` | Group `payment.erasure`; poison records (no `user_id`, undecodable) go to `identity.events.payment.dlq`. Masks `account_number` and `account_name` of every `payout_requests` row of the seller with `Đã xóa`; amounts, status and ledger rows are kept. Idempotent; logs the event id only. |
| Consumes | `identity.events` | `platform.identity.v1.UserStatusChanged`, `UserErased` (others ignored) | `user_id` | Banned sellers: group `payment.account-status`, which starts at the beginning of the topic, so a ban sent before the first start applies while the topic holds it. Stores status and `changed_at` per account in `payment_account_status`; an older event changes nothing, `UserErased` deletes the row. Both writes take the per-seller advisory lock. Poison records go to `identity.events.payment-status.dlq`. |

- `event_id` (the outbox primary key) is the envelope `event_id`. Delivery is at-least-once, so
  consumers must dedupe on it. The consumer is `order`, which parks poison records on
  `payment.events.dlq` (owned by `order`, not this service). See ADR-0009.
- The outbox row is written in the same DB transaction as `status = PAID` (`PgTxWriter.SettleTx` in `internal/store`, via the SDK `outbox` store).
- Relayer: the SDK `outbox` relayer over `payment_outbox_events` (`OUTBOX_POLL_INTERVAL`, `OUTBOX_BATCH_SIZE`,
  `OUTBOX_CLAIM_LOCK`), produced with the shared Kafka producer to `payment.events`. Published rows are purged after 7 days
  by an hourly job owned by `internal/app`. `internal/events` holds the envelope builder.
- The relayer and the consumer always run; there are no enable flags. Kafka and Postgres are required dependencies.

### Payment through a provider

ADR-0025. `internal/payment/provider.go` is the port (`Start`, `VerifyCallback`, `Ack`, `Query`), `mock_provider.go` the only adapter,
`attempt.go` and `callback.go` the flow, `internal/store/attempt.go` and `receipt.go` the storage.

1. `StartPayment` reads every order, opens one PENDING payment per order and one attempt over them. It ends after 15 minutes or at the first
   payment deadline. The same orders return the open attempt; other orders that share one mark it SUPERSEDED.
2. A callback is verified by the adapter. A paid result is committed to `provider_receipts` first, one row per provider transaction id; only then
   are the orders read again and the receipt applied in one transaction (lock order: payments by id, attempt, receipt).
3. Each item is settled with its `PaymentSettled` row when its order is still PENDING. Everything else becomes `unmatched_money` with a
   reason: `ORDER_CANCELLED`, `ORDER_NOT_PENDING`, `ALREADY_PAID`, `WRONG_AMOUNT`, `DUPLICATE_PAYMENT`, `UNKNOWN_ATTEMPT`. Settled and unmatched
   parts add up to the received amount.
4. The sweep (`PAYMENT_SWEEP_INTERVAL`) applies receipts that waited for `order` and asks the provider about attempts without a callback,
   `PAYMENT_CHECK_AFTER` after their start and until 15 minutes after they expired.

`ProcessMockPayment` runs the same path: one attempt for one payment and one signed callback. It reads the order first, so that nobody pays for a
cancelled order there.

### Nightly comparison (`internal/reconcile`)

Every night at 02:30 Vietnam time one replica compares the last 3 days with the orders (`OrderService.ListOrderMoney`) by seven rules:
`order_payment`, `payment_order`, `return_refund`, `settlement_entry`, `refund_entry`, `payout_entry`, `cod_share`. `refund_entry` covers money, xu, commission and voucher of each refund;
`cod_share` covers the platform share of orders that were not paid online.
`return_refund` looks for the refund under the undo id of each return and goodwill refund that the order lists.
A difference is open when two runs at least 15 minutes apart saw it. The job reports and never repairs. `server reconcile -from <day> -to <day>`
checks any period. Gauges `reconciliation.open_items` and `reconciliation.last_success`; see `docs/runbooks/reconciliation.md`.

### Seller settlement credit (`internal/settlement`)

- `order` writes `OrderPaidEvent` once, in the same transaction as the only `Pending -> Paid`
  compare-and-set. For each one the consumer appends one `ORDER_SETTLEMENT` (`COMPLETED`) for the
  line items' single `seller_id`, of the amount of this service's own `PAID`/`PARTIALLY_REFUNDED`/`REFUNDED` transaction
  for the order plus its `xu_amount` plus the platform voucher share of the event (a mismatch of the transaction with `total_amount` is
  logged; the transaction wins), with
  `reference_id` = the transaction id. A late payment for an order `order` already cancelled
  produces no `OrderPaidEvent`, so it never credits. The credit appears a few seconds after the
  payment (two outbox hops); the credit needs Kafka and `order`.
- An order of 0 dong (`PAYMENT_METHOD_NOT_NEEDED`) is settled by its `OrderPlaced`: one `PAID` transaction of 0 with the xu of the order and
  its `PaymentSettled` row in one transaction (`SettleFreeOrder`), only when the order has none. Its seller is credited like any other. A sum
  of 0 (a shop voucher covers the order) writes no entry.
- A completed cash-on-delivery order has no payment here. For its xu and its platform voucher share the seller gets one `COD_PLATFORM_SHARE`
  entry with the order id as reference, without a commission (`internal/store/cod_share.go`). The first of `UndoDecided` (channel `SELLER_CASH`) and `CodPlatformShareReversed` is stored per return
  and books a `COD_SHARE_REVERSAL`; under the seller lock the credit books reversals that came first, so both orders end the same.
- In the same transaction as a payment credit it books one negative `COMMISSION` row, `COMMISSION_RATE_BPS` of the items subtotal less the
  shop discount, rounded half up. A refund of the payment writes a `COMMISSION_REVERSAL` in proportion to the refunded
  value, or to the goods undone for a refund booked from `UndoDecided`, rounded down cumulatively (`undocalc.Share`). An event without the four breakdown fields credits the money and the xu of the transaction, books no commission and
  increments `payment_commission_skipped`; a negative or inconsistent breakdown goes to the DLQ.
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

A payment can be refunded several times, up to its value: `amount` (money) plus `xu_amount`. Every requested amount is a part of that
value, and each refund returns money and xu in the proportion used (`packages/go/pkg/undocalc`): after a total refunded value T the
xu are `floor(xu_amount * T / value)`, so the last refund closes both. Each refund is one `payment_refunds`
row under a deterministic key, with its source, source id, requested and applied amount and
reason. `refunded_amount` and `refunded_xu` are the sums of the applied parts. Status: `PAID` (nothing refunded),
`PARTIALLY_REFUNDED` (5: some of the value), `REFUNDED` (4: both parts fully refunded).

| Source | Stored key (= `PaymentRefund.id` = deduction `reference_id`) | `source_id` | Mode |
|---|---|---|---|
| `RefundPayment` (seller/staff) | `rpc:<refund_id>` | `refund_id` | strict |
| `UndoDecided` (`GOODWILL`, `PROVIDER`; reason `goodwill`) | `rpc:<refund_id>` (the undo id) | `refund_id` | clamp |
| `ReturnRefunded` (RMA), `UndoDecided` (`RETURN`, `PROVIDER`) | `return:<return_id>` | `return_id` | clamp |
| `OrderCancelled` from `PAID`, `UndoDecided` (`CANCEL`, `PROVIDER`) | `cancel:<order_id>` | `order_id` | remainder |

The prefixes keep a seller-chosen `refund_id` from pre-empting a return's or a cancel's refund.
RPC keys are global: reusing one on another payment is `AlreadyExists`, and an undo with such a key is parked. A goodwill refund has the
source `SELLER_OR_ADMIN`, so the RPC and `order` share the `rpc:` keys.

`order` decides an undo and sends `UndoDecided` under the same key as the older event, so whichever comes second is a replay.
A `CANCEL` with channel `NONE` voids the open payment; a `RETURN` with channel `SELLER_CASH` takes its xu and voucher part from the platform
share. A `GOODWILL` follows the same two channels. A clamp of an undo applies `min(value of the event, remaining)` and records the asked value as the requested amount. Money and xu follow
the value chain of this service; a difference to the event is logged. An event without an id, order or seller, with a negative part, with parts
that do not add up to its value, a return through the provider above its asked value or a kind and channel that do not fit is parked. So is a goodwill refund whose id is
not `rpc:<refund_id>`, whose value is 0 or above its asked value, whose channel is `NONE`, whose `return_id` is missing for `SELLER_CASH`
or set for `PROVIDER`, or that names Agora as the bearer. A refund key of another refund and a payment that can not be refunded are parked
without a retry.

`ApplyRefund` (`internal/store/refund.go`) runs in one transaction: lock the payment row
(`SELECT ... FOR UPDATE`, the serialisation point of every refund path; lock order payment row,
then seller lock); an existing key with the same payment and requested amount is a replay that
returns the current state (any amount for the remainder mode), otherwise `AlreadyExists`; then the
mode against `remaining = value - refunded_amount - refunded_xu`:

- **strict** (RPC): `PAID`/`PARTIALLY_REFUNDED` only (else `FailedPrecondition`); above
  `remaining` is refused and writes nothing.
- **clamp** (return, goodwill): applies `min(requested, remaining)` and records both. On a `REFUNDED`
  payment it records an applied 0 with no deduction.
- **remainder** (cancel): applies `remaining`; writes nothing when 0 remains or the payment is
  `REFUNDED`. For a payment with a value of 0 it writes one refund of 0, sets `REFUNDED`, and takes back the whole credit (as
  `PLATFORM_VOUCHER_CLAWBACK`) and the whole commission.

It writes the refund row, both refunded parts, the status and, when the payment was credited, one `REFUND_DEDUCTION` of the money and one
`XU_CLAWBACK` of the xu, each referencing the refund key and none for a part of 0, for the credited seller. For a refund booked from
`UndoDecided` (its sums are stored in the `undo_*` columns) the commission follows the goods undone and the voucher clawback is the sum the
event names. A direct refund that `order` had not counted (`refunded - undo_value_undone`, at most the sum of the direct refunds, which a goodwill refund of `order` is not one of) counts to
the goods, and the voucher clawback is then at least the share of those goods. An order that paid no goods is the exception: the
shipping part of its voucher follows at the next refund. For the others both follow the refunded value. A refund that completes the value of the payment takes back the rest of both, unless
vouchers paid all goods, its undo does not say that all goods are undone and no unseen direct refund is part of the refunded value: the buyer
keeps them, and only the undo that closes them takes both back. Each entry is the difference to what earlier refunds took back, never negative (`refundTargets` in `internal/store/clawback.go`). A refund
of value 0 books no entry unless it closes a free order; the next refund of a value closes the difference. Concurrent refunds never push a part above what was used.

**Over-refund rule (returns).** Two caps. `order` refuses a return above the order's
returnable remainder at request time. At refund time the payment's remainder is authoritative,
because seller and staff refunds and cancels take from the same payment: a `ReturnRefunded` refunds
`min(refund_amount, remaining)`, records requested vs applied, and with nothing left records an
applied 0. Such a fact is never dead-lettered. The RPC stays strict because its caller can retry
with a smaller amount.

### Refunds through the provider (`provider_refunds`)

A refund of a payment that a receipt settled writes one `provider_refunds` row in the transaction of `ApplyRefund`, with the refund key as its
id. Every row of `unmatched_money` gets one too (`unmatched:<id>`), without a `payment_refunds` row and without a seller entry. Under the lock of
the receipt the refunds never exceed the received amount. The seller is charged when the refund is decided; a failed transfer undoes neither the
order nor the return.

A sweep of its own (`SweepRefunds` in `internal/payment/provider_refund.go`) sends one due row at a time, so that a slow provider never delays received
money:

- The row is stored as `SENT` before the provider is called. A `SENT` row is always asked about with `QueryRefund` before it is sent again, and every
  send carries the same id. A timeout after a payment is therefore found, not paid twice.
- Waits double from `PAYMENT_SWEEP_INTERVAL` to `PAYMENT_REFUND_MAX_WAIT`. After 10 failed tries the row is `FAILED` and waits for a user with `refund.decide`.
- Mock provider: an amount that ends in `911` is refused the first 10 times; one that ends in `917` is paid, but the first answer is a timeout.

### Refund deduction

Credit and refunds serialise on the payment row, then take the seller lock payouts use. A refund
writes its `REFUND_DEDUCTION` and `XU_CLAWBACK` only when a credit for that payment exists. If refunds land first,
the credit path writes one deduction per refund row with a positive applied amount together with
the credit. Either order ends with one credit and one deduction per positive refund, and a
never-credited payment is never deducted.

### Automatic refund of a cancelled paid order

`order` writes `OrderCancelled` (with `previous_status`) through its outbox in the same
transaction as the cancel claim. The same consumer, when `previous_status` is `PAID`, refunds
whatever is still refundable on the order's payment as one refund `cancel:<order_id>` (reason
`order_cancelled`), so after the cancel the payment reads `REFUNDED`. A `REFUNDED` payment, a
redelivered cancel (its key exists) and a cancel from `PENDING` write nothing; an order with no
settled transaction goes to the DLQ. A cancel published while `payment` is down is applied
when it restarts (committed offsets).

### Unpaid cancel (`CANCELLED`)

When `OrderCancelled` arrives with `previous_status` `PENDING`, the consumer voids the order's
`PENDING` and `FAILED` transactions by setting them to `CANCELLED` (status 6). A `PAID` payment is
never voided here; a late settle of a cancelled order is refunded with `cancel:<order_id>`.
`ProcessMockPayment` refuses a `CANCELLED` transaction with `FailedPrecondition`, and returns
`Unavailable` when `order` is unreachable to confirm the order state. Before settling, it re-reads
the order status and fails closed. A settle that still lands after the cancel is refunded once, keyed
`cancel:<order_id>`.

### RMA refund (`ReturnRefunded`)

`order` writes `ReturnRefunded` through its outbox in the same transaction as the return's
`APPROVED -> REFUNDED` compare-and-set, keyed by the order id, with the stored `refund_amount`.
The consumer applies it as one refund `return:<return_id>` (source `RETURN`, reason
`return_refunded`, clamp mode), whichever of the return and the credit arrives first, after an
outage, and once per return under redelivery; several returns of one order refund cumulatively.
A fact without `return_id` or `order_id`, with `refund_amount <= 0`, or whose order has no settled
payment is parked on `order.events.payment-settlement.dlq` and writes nothing. `order` never
calls this service to refund.

### Platform voucher clawback

A refund of a credited payment that carried a platform voucher writes one
`PLATFORM_VOUCHER_CLAWBACK` ledger row (negative, `reference_id` the refund key) in the refund
transaction: the refunded share of the platform voucher, rounded down cumulatively (`undocalc.Share`) and capped at
the voucher share, so refunds never claw back more than the share and a full refund or a cancel of
a paid order claws back exactly the share once, whoever asked for the refund. A payment without a
platform voucher writes none. A refund recorded before the
credit gets its clawback from the credit path. A replayed refund writes no second row (unique per
type and reference). Held amounts and the `GetOrderSettlement` net include it.

### Payout hold-back

Withdrawable = `max(0, balance - held)`; `held` is the unrefunded part (credit less its commission, plus the
deductions, commission reversals and voucher clawbacks of every refund of that payment, joined through `payment_refunds`, never below 0) of
every `COMPLETED` `ORDER_SETTLEMENT` and every `COD_PLATFORM_SHARE` (less its reversals) whose order has no row in
`released_orders`. The row is written from `OrderReturnsClosed`, by order id, also before the credit exists. A
refund of a held sale consumes its held amount; a refund of a released sale lowers the balance.
Computed in the payout's seller-locked transaction. `GetWalletBalance` returns the split;
`GetSellerWallet` and `ListLedgerEntries` show the full ledger sum. No setting shortens the hold, and the
refusal names neither an amount nor a date. Release order: `payment` before `ordering`, because an older
`payment` drops the event.

## Data

PostgreSQL database `payment_db` (compose: shared `postgres:5432`, role `payment_app`, which reads and writes rows only).
The migrations `0001_init`, `0002_released_orders` and `0003_account_status` in `contexts/payment/migrations/payment` (golang-migrate) creates the schema. Compose applies it
with the one-shot `payment-migrate` job (the image `agora-payment-migrations`), which the service depends on.
The service never migrates at startup.

| Table | Holds | Used by |
|---|---|---|
| `payment_transactions` | status 1 PENDING, 2 PAID, 3 FAILED, 4 REFUNDED, 5 PARTIALLY_REFUNDED, 6 CANCELLED; `refunded_amount` and `refunded_xu`; `xu_amount`, the part the buyer paid with xu. Unique index on `order_id` where `status <> 6`; CHECKs tie status 4 and 5 to both refunded parts | payment RPCs, `CreatePayment` |
| `payment_refunds` | one row per refund, keyed by its stored refund key | refunds, refund deduction, hold-back |
| `cod_sales`, `cod_share_reversals` | every completed cash-on-delivery order with its cash, xu and voucher part, and what each return takes back of the last two | settlement consumer, hold-back, `ListPayouts` |
| `wallet_ledger` | single-entry signed rows: `type`, `amount`, `status`, `reference_id`, `commission_rate_bps`. Unique `(type, reference_id)`; type/sign, status and reference-required CHECKs | `GetSellerWallet`, `GetWalletBalance`, `ListLedgerEntries`, `RequestPayout`, `ResolvePayout`, `ListPayouts`, `ChargeSellerFee`, settlement credit, `ApplyRefund` |
| `payout_requests` | bank details, status, `ledger_entry_id`, `idempotency_key`, `resolution_reason`, `resolved_by`, `resolved_at`. Unique `(seller_id, idempotency_key)`; index `(status, created_at, id)` | `RequestPayout`, `ResolvePayout`, `ListPayouts`, `ListPayoutHistory` |
| `released_orders` | orders that can no longer be returned: order id, seller id, time | settlement consumer, hold-back |
| `payment_account_status` | account status and the time of its change, per user | account-status consumer, `RequestPayout`, `ResolvePayout`, `ListPayouts` |
| `payment_outbox_events` | outbox rows in the SDK shape (`seq`, `topic`, `traceparent`) | settle + relayer |
| `payment_attempts`, `payment_attempt_items` | one try to pay and the payments it covers; `next_check_at` is NULL once the provider is not asked any more | `StartPayment`, `GetPaymentAttempt`, sweep |
| `provider_receipts` | received money, primary key `(provider, provider_txn_id)`, `RECEIVED` until it is applied, then `DONE`. `payment_transactions.settled_provider*` names the receipt that paid an order | callbacks, sweep |
| `unmatched_money` | received money that settled no order, with its reason | callbacks, sweep |
| `reconciliation_items`, `reconciliation_runs` | differences of the nightly comparison with first and last sighting, and the successful runs | nightly job, `server reconcile` |
| `provider_refunds` | money that goes back through the provider: `REQUESTED`, `SENT`, `SUCCEEDED`, `FAILED`, the tries and the decision of a member of the staff | `ApplyRefund`, receipts, sweep, staff RPCs |
| `mock_provider_payments`, `mock_provider_refunds` | what was paid and refunded at the mock provider; written by the mock adapter only | mock adapter |
| `seller_wallets`, `wallet_transactions` | nothing; no longer read or written | none |

The **wallet ledger is the single source of truth** for seller money:

- **Ledger** (`wallet_ledger`): single-entry signed rows, never deleted or amended, except that a `PAYOUT` row's status moves from `PENDING` to `COMPLETED` or `REJECTED` when `ResolvePayout` resolves it (not double-entry, no bank
  fields). Balance is computed as `SUM(amount)`. Entry types: `ORDER_SETTLEMENT`, `PAYOUT`,
  `REFUND_DEDUCTION`, `SUBSCRIPTION_FEE` (written by `ChargeSellerFee`), `COMMISSION` and `COMMISSION_REVERSAL` (written by settlement and refund) and `PLATFORM_VOUCHER_CLAWBACK` (written by refund); statuses `PENDING`, `COMPLETED`, `REJECTED`.
  The proto enum also defines `AD_SPEND` (`contracts/platform/payment/v1/payment.proto:57`); contract only, nothing writes it.
- **`payout_requests`** only records bank details and status for a payout, linked to the ledger
  debit that funded it (`ledger_entry_id`), with the idempotency key and, once resolved, the
  reason, the resolver's fingerprint and the time. The debit and the row are written in one store transaction; there is no
  compensating credit.
- **Legacy** `seller_wallets` and `wallet_transactions` are no longer read, written or seeded.
  The tables are still created.

The ledger store enforces: one entry per `(type, reference_id)`; `ORDER_SETTLEMENT > 0`,
`REFUND_DEDUCTION < 0`, `SUBSCRIPTION_FEE < 0`, `COMMISSION < 0`, `COMMISSION_REVERSAL > 0`, `PLATFORM_VOUCHER_CLAWBACK < 0`, `PAYOUT < 0` except the positive `REJECTED` entry that `ResolvePayout` appends when it rejects a payout; a reference
on every settlement/refund/fee row. A seller has no balance until a paid order is credited.

## Configuration

Settings are loaded by the SDK `config` package in `internal/config/config.go`; every key is also in `.env.example`
(`internal/config` tests fail when they drift). Durations are Go durations (`10s`). There are no enable flags: Postgres,
Kafka, `order`, `audit` and `verification` are required.

| Variable | Default | Purpose |
|---|---|---|
| `ENV` | required | `local`, `test`, `staging` or `prod`; staging and prod are strict |
| `LOG_LEVEL` | `info` | Log level |
| `LOG_JSON` | `true` | JSON logs, else text |
| `GRPC_HOST` | `0.0.0.0` | Bind host |
| `GRPC_PORT` | required | Bind port (`50056` in compose, the chart and `.env.example`) |
| `GRPC_REFLECTION_ENABLED` | `false` | gRPC reflection; refused unless `ENV` is local or test |
| `SHUTDOWN_GRACE` | `10s` | Graceful-stop timeout before forced stop |
| `SHUTDOWN_DRAIN_DELAY` | `0s` | Wait between going NOT_SERVING and stopping the server |
| `DATABASE_URL` | required | Postgres connection string |
| `DB_MAX_CONNS` | `10` | pgx pool size |
| `KAFKA_BROKERS` | `localhost:9092` in local and test | Comma-separated brokers; required in staging and prod |
| `LOG_KEY_FP_SECRET` | a built-in development value in local and test | HMAC secret for the `key_fp` log field and the `resolved_by` fingerprint; required in staging and prod |
| `OTEL_ENABLED` | `false` | Turns on the SDK telemetry exporter |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | OTLP endpoint |
| `OTEL_SERVICE_NAME` | `payment` | Service name in traces |
| `UPSTREAM_ORDER_ADDR` | required | `order` gRPC address |
| `UPSTREAM_VERIFICATION_ADDR` | required | `verification` gRPC address. Payouts need a VERIFIED seller; the service refuses to boot without it |
| `UPSTREAM_AUDIT_ADDR` | required | `audit` gRPC address. Every `RefundPayment` by `payment.refund` writes a `payment.admin_refund` audit event (target `payment/<id>`, metadata `order_id`, `refund_id`, `amount`) before the refund, and every `ResolvePayout` writes a `payment.resolve_payout` event (target `payout/<id>`, metadata `outcome`) before the resolve; an audit failure returns `UNAVAILABLE` and nothing is written. Seller refunds are not audited |
| `MOCK_DATA` | empty | Comma-separated mock adapters; `MOCK_DATA=payment-provider` enables the mock provider. Refused in staging and prod |
| `MOCK_PROVIDER_SECRET` | empty | HMAC key of the mock provider's callbacks, at least 16 characters; required when `MOCK_DATA` names `payment-provider` |
| `PAYMENT_SWEEP_INTERVAL` | `1m` | How often open receipts are applied and due attempts are checked |
| `PAYMENT_CHECK_AFTER` | `5m` | First status check of an attempt after its start, and the interval after that |
| `PAYMENT_REFUND_MAX_WAIT` | `6h` | Longest wait between two tries of a refund, at least `PAYMENT_SWEEP_INTERVAL` |
| `PAYOUT_XU_REVIEW_PERCENT` | `30` | Share of xu in the sales of the last 30 days, 1-100, from which a payout is marked for review |
| `PAYOUT_XU_REVIEW_MIN` | `1000000` | Xu income in VND of the last 30 days, at least 0, from which a payout is marked; both limits must be reached |
| `COMMISSION_RATE_BPS` | `500` | Platform commission in basis points (500 = 5%), 0-3000; `0` disables it. Invalid refuses startup |
| `PAYMENT_EVENTS_TOPIC` | `payment.events` | Topic the relayer produces to |
| `ORDER_EVENTS_TOPIC` | `order.events` | Topic the settlement consumer reads |
| `PAYMENT_SETTLEMENT_CONSUMER_GROUP` | `payment.settlement` | Consumer group (new group starts at the latest offset) |
| `PAYMENT_SETTLEMENT_DLQ_TOPIC` | `order.events.payment-settlement.dlq` | Dead-letter topic (not `order.events.dlq`, which is `notification`'s) |
| `PAYMENT_ERASURE_CONSUMER_GROUP` | `payment.erasure` | Consumer group of the `UserErased` consumer on `identity.events` |
| `PAYMENT_ERASURE_DLQ_TOPIC` | `identity.events.payment.dlq` | Dead-letter topic of the erasure consumer |
| `OUTBOX_POLL_INTERVAL` | `1s` | Outbox relayer poll interval |
| `OUTBOX_BATCH_SIZE` | `100` | Rows claimed per poll |
| `OUTBOX_CLAIM_LOCK` | `60s` | How long a claimed row stays locked |

The `.env.example` `DATABASE_URL` uses port `5438`, a standalone Postgres of your own, not the compose one.

## Health

`grpc.health.v1.Health` has two services. Readiness (the empty service name) reports `NOT_SERVING` while draining and
whenever the `postgres` check fails; it is the only readiness check. Kafka is not a check: the outbox retries and the
consumer reconnects. `order`, `audit` and `verification` are not checks either (the order client dials lazily, and an audit
outage must not stop seller refunds). Liveness is the service `liveness`, independent of Postgres and Kafka.

## Migrate and deploy order

The service holds no migration and never migrates at boot. The image `agora-payment-migrations` (`infra/docker/migrations.Dockerfile`)
applies `contexts/payment/migrations/payment` as the role `payment_owner`, and exits non-zero on failure or a dirty state.
Compose runs it as `payment-migrate`; gitops runs it as a PreSync Job.

A database created before the single initial migration has to be created again (`infra/compose/README.md`, "Data").

## Run locally

Root compose (from the repo root; `compose.yaml` includes `infra/compose/services.yaml`):

```bash
docker compose up -d --build payment
```

This brings up Postgres, Redpanda (`redpanda-init` creates `payment.events` and
`order.events.payment-settlement.dlq`), the
`payment-migrate` job and the service. Compose sets `UPSTREAM_ORDER_ADDR=order:50055`,
so `CreatePayment` and the wallet credit need `order` running.

Standalone (needs your own Postgres, Kafka, `order`, `audit` and `verification`, and `packages/go/gen` present). `CreatePayment` and `ProcessMockPayment` need `MOCK_DATA=payment-provider`:

```bash
cp contexts/payment/payment/.env.example contexts/payment/payment/.env     # the service does not load .env itself; export the variables
make migrate UNIT=contexts/payment/payment     # with DATABASE_URL of the login payment_migrator
MOCK_DATA=payment-provider MOCK_PROVIDER_SECRET=local-dev-mock-provider-secret make run UNIT=contexts/payment/payment
```

Before pushing, run `make check UNIT=contexts/payment/payment` (vet, lint and format, race tests, `.env.example` check).

Smoke test of the standalone run (grpcurl, reflection on; compose publishes no host port). The gateway normally sets the principal headers; set them by
hand here. Wallet calls need `x-principal-type: user`:

```bash
grpcurl -plaintext -H 'x-principal-id: buyer_1' -H 'x-principal-type: user' \
  -d '{"order_id":"<pending order id, placed with an online method>"}' \
  localhost:50056 platform.payment.v1.PaymentService/CreatePayment

grpcurl -plaintext -H 'x-principal-id: buyer_1' -H 'x-principal-type: user' -d '{"transaction_id":"<tx id>","simulate_success":true}' \
  localhost:50056 platform.payment.v1.PaymentService/ProcessMockPayment

grpcurl -plaintext -H 'x-principal-id: seller_1' -H 'x-principal-type: user' \
  -d '{}' localhost:50056 platform.payment.v1.PaymentService/GetWalletBalance

grpcurl -plaintext localhost:50056 grpc.health.v1.Health/Check
```

## Build, test and lint

```bash
make proto   # writes packages/go/gen; once, and after a proto change
make check UNIT=contexts/payment/payment              # vet, lint, race tests, .env.example check (from the repository root)
cd contexts/payment/payment && GO_SDK_REQUIRE_DOCKER=1 go test -race ./... -count=1   # Postgres-backed tests start a container; a skip fails
```

Layout (ADR-0016): `cmd/server` (`server` and `server reconcile`), `internal/app` (composition root),
`internal/config`, `internal/rpc` (gRPC handlers), `internal/payment` (domain service), `internal/settlement`
(order-event consumer handler), `internal/store` (Postgres stores; `internal/store/fake` for tests),
`internal/upstream` (order, audit and verification clients), `internal/events` (envelope builder and the `UserErased`
consumer), `internal/rpcerr` (refusal reasons).

Docker build: `infra/docker/go.Dockerfile` with `UNIT=contexts/payment/payment` (Go 1.26, static binary, distroless nonroot). It needs
`packages/go/gen` in the build context.

## Spec and verification

- Feature manifest: `FEATURES.yaml` (482 features: 26 `automated`, 456 `not-testable`), including
  `payment.mock-pay`, `payment.seller-wallet`, `payment.payout`, `payment.refund` and the wallet-access
  authz features. Automated entries carry a `covered_by` pointing at a scenario in `e2e`.
- Verify e2e coverage with `make -C e2e features-check`, and for an OpenSpec change with
  `make -C e2e spec-check CHANGE=<id>`.
- Behaviour changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC; do
  not change behaviour without a spec delta and matching e2e.

## Gotchas

- The contract is `contracts` (ADR-0021). Change it there and regenerate; `contracts/buf.gen.yaml` covers every package.
- The stubs in `packages/go/gen` are shared by every Go unit and gitignored. Run `make proto` after a clone and after a proto change;
  the build, the tests and the image build fail without them. Never hand-edit them.
- The seller credit lags the payment (outbox -> `order` -> outbox -> consumer). A seller
  cannot withdraw a sale until the returns of its order are closed.
- The status writes of a payment are compare-and-sets from `PENDING` or `FAILED` (`updatePaymentStatusTx`), so a
  racing failure call cannot overwrite `PAID`; the loser reads the row again and reports what it finds.
- `coverage.out` and `coverage.summary` in the directory are local test artifacts.

## Known gaps

- `RefundPayment` emits no event.
- A provider refund that waits for a slow provider (`RefundPending`) is asked about only every `PAYMENT_REFUND_MAX_WAIT`.
- A refund gives no xu back to the buyer, and the xu part of the seller's deduction is booked as `PLATFORM_VOUCHER_CLAWBACK`.
- The outbox payload carries ids and status only, not the amount.

## Links

- Root rules: `AGENTS.md` (§3 boundaries, §7 mock financial policy).
- ADRs (`docs/adr/`): 0001 proto distribution, 0002 async broker, 0006 RS256 JWKS auth,
  0009 payment-order event integration, 0010 service zero-trust.
