# payment

Go gRPC service for the **payment** bounded context of the Agora marketplace. It owns mock
payment transactions, refunds, seller wallets and payouts, and publishes `PaymentSettled` via a
transactional outbox. Deployed in the root compose as `payment` (gRPC `:50056`).

**All money is MOCK** (root `AGENTS.md` §7, financial-safety policy): no real payment rail, bank
or card is ever contacted. `method` values (COD, e-wallet, bank, card) are labels only.

## Contract

Proto: `contracts/platform/payment/v1/payment.proto`, service `platform.payment.v1.PaymentService`
(25 RPCs). Plus `grpc.health.v1.Health`, and gRPC reflection when `GRPC_REFLECTION_ENABLED=true`.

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
| `ProcessMockPayment` | Authenticated; the transaction's buyer only (`requireBuyer`, no seller read) | Served by the `payment-provider` adapter chosen with `MOCK_DATA`: without `MOCK_DATA=payment-provider` it returns `FailedPrecondition` `mock payments are disabled`. With it, `simulate_success=true` settles to PAID, `false` sets FAILED. Already PAID returns success without re-settling. The response has the transaction and `success`; `message` is deprecated and empty. A settle requires the re-read order to be `PENDING`; a cancelled order voids the transaction (`CANCELLED`) and returns `FailedPrecondition`; any other status that is not pending is `FailedPrecondition` and the transaction is left as it is. Writes no ledger entry (the seller is credited from `OrderPaidEvent`, see Events). |
| `ListProviderRefunds` | A user with `refund.view` | Money on its way back through the provider, oldest first, by status, only money that fits no order, or by `order_id` (the transfers of the undos of that order and of late or second payments of it, in every status unless one is named). A failed try answers `last_error` (`NO_ANSWER`, `NO_PROVIDER`, `REFUSED`); the code of the provider stays in `provider_refunds.last_error_code` and the log |
| `ResolveProviderRefund` | A user with `refund.decide`; audited first as `payment.refund_resolve` (target `payment/<payment id>`, or the provider transaction for money without a payment; metadata `refund_id`, `resolution`, `amount`, `order_id`, and `has_bank_reference` and `reason` for PAID_BY_HAND) | Only a FAILED refund (`REFUND_NOT_FAILED`). RETRY sends it again under the same id. PAID_BY_HAND needs a `reason` (`RefundByHandReason`), a note for `OTHER`, and a `bank_reference` of 1 to 64 characters, upper-cased without spaces, that no other refund has (`BANK_REFERENCE_TAKEN`), and asks the provider first: `REFUND_ALREADY_PAID` when it paid or is paying, `Unavailable` when it does not answer |
| `GetSellerWallet` | `sellerAccess`; another seller needs `wallet.view` | Balance = the sum of the seller's entries in the balanced ledger, currency VND. Same data as `GetWalletBalance`. The seller also gets `last_account`: the account of the newest payout that was neither failed nor rejected, the number masked to its last 4 digits; staff get none. |
| `RequestPayout` | `sellerAccess`, owner only, with scope `listing.write` (`requirePayoutScope`, else `PermissionDenied`); the seller must be VERIFIED | After authz and validation, fails `FAILED_PRECONDITION` `seller verification required` (`ErrorInfo` reason `SELLER_VERIFICATION_REQUIRED`) while `GetVerificationStatus` is not VERIFIED, and `UNAVAILABLE` `verification unavailable` on any verification error (fail closed, see Consumes). Requires `bank_code`, `account_number`, `account_name`, or `account_of_payout_id` (a payout of the same seller, `NotFound` otherwise, and `PAYOUT_ACCOUNT_ERASED` when its account is empty) in their place. The account number is 6 to 19 digits (`PAYOUT_ACCOUNT_NUMBER_INVALID`); the name is stored upper-case without accents and doubled spaces, 1 to 128 characters (`PAYOUT_ACCOUNT_NAME_INVALID`); a `bank_code` outside `contracts/testdata/payout-banks.json` (`internal/payment/bank.go`) is `InvalidArgument` before the verification gate and the debit. `idempotency_key` is required (1-64 of `[A-Za-z0-9._:-]`, else `InvalidArgument` before the verification gate or any read). One store transaction under the per-seller advisory lock checks balance and held money, inserts the `payout_requests` row and writes the batch `payout:<payout_id>`, which takes the amount from the wallet; a refused or failed request writes nothing and there is no compensating credit. A repeat of the same key and amount by the same seller returns the first payout and debits nothing, whatever the repeat's bank details, also for a banned seller; a new request of a banned seller is `FailedPrecondition` `seller account is banned` (reason `SELLER_BANNED`, see Banned sellers below the events table); the same key with another amount is `AlreadyExists` and writes nothing; the same key from another seller is that seller's own payout. An erased seller is refused with `PermissionDenied` `the account is erased` (no reason) and nothing is stored, except for a repeated key. Above the balance: `FailedPrecondition` `insufficient wallet balance` (`ErrorInfo` reason `INSUFFICIENT_BALANCE`); within the balance but above the withdrawable amount: `FailedPrecondition` `amount is held while its orders can be returned` (reason `FUNDS_ON_HOLD`, see Payout hold-back). Every reason has `ErrorInfo` domain `payment` (`internal/rpcerr`). |
| `ListPayoutHistory` | `sellerAccess`; another seller needs `payout.view` | Reads `payout_requests`, newest first. Staff read the account number in full only for a payout in `PENDING` or `PROCESSING`, else masked to the last 4 characters; the seller reads it in full. A payout carries `transfer_code` once approved, `failure` or `reject_reason`, and the times of approval, transfer and decision (`approved_at`, `paid_at`, `resolved_at`); `resolution_reason` is empty. `account_erased` says that the seller is erased, and the account number and name are then empty. |
| `ListPayouts` | A user with `payout.view` (`internal/rpc/payout_queue.go`); any other principal gets `PermissionDenied`, no principal `Unauthenticated` | Exactly one filter (else `InvalidArgument`): a known `status`, a `transfer_code` (spaces trimmed, any case, `AGR` and 12 characters) or `unclaimed`. Oldest first, page size default 20 and max 100. The cursor names the last row seen (request time and id), so a payout resolved between two pages moves no other row; a malformed cursor is `InvalidArgument`. Each row, in every state and with every filter, has the payout, the seller's ledger balance, `seller_banned`, `can_approve` (`PENDING`, the account is not erased and the money covers it; it does not speak of the ban) and `money_short` (`PROCESSING` and the money no longer covers it); `can_complete` has the value of `can_approve`. One query reads the money of all payouts of a page (`PayoutFunds`), counting for each the plan fees booked after its request. `xu_income` is what the platform paid the seller for xu in the last 30 days, `xu_share_bps` its share of the seller's sales, `needs_review` that both limits of `PAYOUT_XU_REVIEW_*` are reached; the mark blocks nothing. The account number is complete only for `PENDING` and `PROCESSING`; otherwise all but the last 4 characters are masked. |
| `GetWalletBalance` | `sellerAccess`; another seller needs `wallet.view` | `balance` = the sum of the seller's entries in the balanced ledger, `withdrawable` = balance less held, never below 0, `held` = held money, at most the balance and never below 0, `held_for_rulings` = the open cash debts, at most `held`. While the balance is below 0, `debt` names cause, order and day of the open debt; without a stored debt the field is unset and the amounts are still answered. |
| `CreateAdjustment` | A user with `wallet.adjust`, never for the own wallet; a service is `PermissionDenied`. Audited first as `payment.wallet_adjust` | Corrects a wallet for a wrong booking, a repaid debt or a written-off debt: one row, one balanced batch `adjustment:<id>` and one event, in one transaction under the seller lock. A wrong booking names a batch, or an item of the nightly comparison that two runs saw, and may settle further items of the same order. `expected_balance` is required; another balance is `ADJUSTMENT_BALANCE_CHANGED`. A repeat of the key with the same content answers the first result with `already_booked`. A wrong booking above 0 that names the right debit of an open payout is `ADJUSTMENT_PAYOUT_OPEN`. A target that does not exist, or for a debt a seller without an entry in the ledger, is refused before the audit. |
| `ListAdjustments` | A user with `wallet.adjust` | Corrections, newest first, of all sellers or one; no field names who decided. |
| `ListReconciliationItems` | A user with `wallet.adjust` | Open items of `settlement_entry`, `cod_share`, `undo_batch`, `order_zero` and `payout_entry` that two runs confirmed, oldest first, by seller or order, with the amount that the wallet lacks and what the call would refuse. |
| `ListSellerDebts` | A user with `wallet.view` | Open debts, oldest first, with the amount from the ledger, peak, cause, order and open payouts. |
| `ListLedgerEntries` | `sellerAccess`; another seller needs `wallet.view` | One line per account of Agora that a batch touches, seen from the seller, so with the sign turned (`internal/store/ledger_lines.go`); the lines add up to the balance. Newest first, `entry_type` and `entry_status` as enums (the text fields `type` and `status` are never set), `id` is `<batch_id>/<TYPE>`, opaque offset cursor (`o:<offset>`, base64; the page size is clamped by `pagination.Clamp`), page size default 20 and max 100. A sale is `ORDER_SETTLEMENT` and `COMMISSION`, a cash sale `COD_PLATFORM_SHARE`, an undo `REFUND_DEDUCTION`, `XU_CLAWBACK`, `PLATFORM_VOUCHER_CLAWBACK` and `COMMISSION_REVERSAL`, a cash undo `COD_SHARE_REVERSAL`, a compensation and its return `COMPENSATION`, a payout and its return `PAYOUT`, a plan fee `SUBSCRIPTION_FEE`. `reference_id`: the order for a sale, the undo for an undo and its compensations, the payout, or the reference of the fee. A payout line has the status of its payout, every other line is `COMPLETED`. |
| `ResolvePayout` | A user with `payout.decide`; a seller, a buyer and every service, whatever its scopes, get `PermissionDenied`, as does the seller of the payout for every outcome; no principal `Unauthenticated`. The gateway routes it for `payout.decide` only | `payout_id` required, `outcome` `APPROVED`, `COMPLETED`, `FAILED` (with `failure`) or `REJECTED` (with `reject_reason`); a fact that is missing, unknown or of another outcome is `InvalidArgument`, as is `release_banned` without `APPROVED`. Unknown payout `NotFound`. The request field `reason` is not read. States: `PENDING` to `PROCESSING` (approved) or `REJECTED`; `PROCESSING` to `COMPLETED` or `FAILED`; `COMPLETED` to `FAILED` only with `RETURNED_BY_BANK`, which is accepted in no other state. Any other move is `FailedPrecondition` `PAYOUT_STATE_CHANGED`, except `COMPLETED` for a payout that `FAILED` with another code, which is `PAYOUT_MONEY_IS_BACK`. A repeat of the outcome that a payout has succeeds with `already_resolved` true, writes nothing and keeps the first facts. The approval gives the transfer code (`AGR` and 12 random characters, unique, never changed) and is refused with `PAYOUT_ACCOUNT_ERASED` for an erased seller or an empty account (such a payout can only be rejected), `SELLER_BANNED` for a banned one unless `release_banned`, and `SELLER_BALANCE_SHORT` while the ledger balance plus the plan fees booked after the request is below the held money; none of these is asked again at `COMPLETED`. `REJECTED` and `FAILED` write the batch `payout:<payout_id>:back` of the full amount, to the seller, or to `adjustment` with the payout marked `unclaimed` when he is erased, and are `PAYOUT_NOT_BOOKED` without the batch of the request. Status, way back, debt and the event `PayoutChanged` are written in one transaction under the seller lock. The answer has the account number in full only while `PENDING` or `PROCESSING`. Runs through the audit gate: a `payment.resolve_payout` event (target `payout/<id>`, metadata `outcome`, `release_banned`, `failure`, `reject_reason`, never the transfer code) is written first, and an audit failure returns `UNAVAILABLE` with the payout untouched. The payout stores the keyed fingerprint of the member, never the raw id. No error text repeats an id, an amount, an account or a transfer code. |
| `GetPayoutObligations` | Service principal holding scope `payment.internal.read` only (`auth.RequireService`); a user principal or a service without the scope gets `PermissionDenied`, no principal `Unauthenticated`. Not routed at the gateway | Internal, for `identity`'s erasure check. Empty `user_id` is `InvalidArgument`. Returns `available_balance` (withdrawable: balance minus held, never below 0), `held_balance` (proceeds of orders that can still be returned, plus open cash debts, at most the balance) and `pending_payouts` (payout requests PENDING or PROCESSING; a payout resolved by `ResolvePayout` leaves the count in the same transaction as its batch) and `debt_balance` (how far the ledger sum is below 0, as a positive amount, `internal/store/wallet_debt.go`). A user with no wallet reads zeros. |
| `GetOrderSettlement` | Authenticated; the order's seller (user principal whose id is the seller of the sale) or a user with `wallet.view`; anyone else gets `NotFound` "settlement not found" (`GetOrderSettlement` in `internal/rpc/order_settlement.go`) | Read-only breakdown built from the batches of an order: `credited`, `commission`, `commission_reversed`, `refund_deducted`, `platform_voucher_clawback` (positive VND, 0 without a platform voucher), `compensation` (what Agora paid the seller back, less what it took back), `net` (the sum of the seller's entries of the order), `xu_credited`, `xu_clawback` and `commission_rate_bps`. Empty `order_id` is `InvalidArgument`; an order without a batch of kind `sale`, also a cash order, is `NotFound`. |
| `GetOrderStatement` | A user who is named as the seller by a batch, the cash sale, the release or an undo of the order reads his statement; a user with `payment.view` who has no row of his own reads that of the seller of the cash sale, else of the release, else of the first batch, else of the first undo. The buyer, another seller, staff with `wallet.view` alone and a service get `NotFound` "statement not found", as for an order `payment` has nothing about (`internal/rpc/order_statement.go`) | Every wallet line of the order of one seller, oldest first (`entries`, the same as in `ListLedgerEntries`), one of `totals` per type, `net`, `commission_rate_bps`, `xu_credited`, `released_at` (unset while the money is held), `cash` for a completed cash order (received and given back, outside the net) and, for staff, `other_seller_ids`. Read from one read-only snapshot of `ledger_batches`, `ledger_entries`, `cod_sales`, `released_orders` and `payment_undos`, writes nothing. Empty `order_id` is `InvalidArgument`; a batch of the seller with an account that has no wallet line is `Internal` |
| `ChargeSellerFee` | Service principal with scope `payment:write` only (`internal/rpc/seller_fee.go`); a user or admin is `PermissionDenied`; not exposed by `gateway` | Writes one batch `fee:subscription:<reference_id>` per `reference_id`, whose id is `entry_id`, (1-64 chars, `InvalidArgument` otherwise; `seller_id` required; `amount` > 0; `kind` must be `SELLER_FEE_KIND_SUBSCRIPTION`). Balance check and debit are one atomic step under the seller lock (`ChargeFee` in `internal/store/ledger.go`): a fee may use held money; above the balance `FailedPrecondition` `insufficient wallet balance`. A replay of the same reference and amount returns the stored batch with `created=false` (even after the balance dropped); the same reference with another amount or seller is `AlreadyExists`, checked before the balance: `promotion` sends an amount no wallet can hold to learn whether a reference is booked. |

`sellerAccess` (`internal/rpc/wallet_ledger.go`) never trusts the request `seller_id` alone:

- A `user` principal may act on its own wallet; an empty `seller_id` means "my wallet".
- A user with `wallet.view` may read another seller's wallet, one with `payout.view` the payout history (read RPCs only). The scope `admin` opens nothing.
- Payout requests are owner-only: staff or a service principal cannot request one. A service principal with
  an empty `seller_id` gets `InvalidArgument`; any other mismatch gets `PermissionDenied`.

**Consumes (upstream):** `verification` `VerificationService.GetVerificationStatus` at `UPSTREAM_VERIFICATION_ADDR`, checked before `RequestPayout` (service principal `service-payment`, scope `verification.read`, single attempt bounded to 2 s, any error is `UNAVAILABLE`); `order` `OrderService.GetOrder` at `UPSTREAM_ORDER_ADDR`, used for
(1) the `PENDING` check, the payment method and amount/currency in `CreatePayment`, and (2) the seller check in
`GetPayment` for non-buyer callers. The settlement credit makes no call: seller and amount come from the event and
the own transaction. The
`GetOrder` call does not forward the caller's principal: `internal/upstream/order.go` sends the service principal
`service-payment` (type `service`, scopes `order.read` for `GetOrder` and `order.internal.read` for `ListOrderMoney`). Each upstream call is bounded by the SDK 2 s timeout. Audit writes go through `internal/upstream/audit.go` (SDK `auditx`).

## Events

| Direction | Topic | Type | Key | Notes |
|---|---|---|---|---|
| Produces | `payment.events` | `platform.payment.v1.PaymentSettled` in an `EventEnvelope` | `order_id` | Emitted only when a payment is settled PAID. A failed payment emits nothing. |
| Produces | `payment.events` | `platform.payment.v1.UndoMoneyChanged` in an `EventEnvelope` | `order_id` | The answer to an undo, with a version and a new `event_id` each time (see Undos). |
| Produces | `payment.events` | `platform.payment.v1.PayoutChanged` in an `EventEnvelope` | `seller_id` | One per step of a payout (`PROCESSING`, `COMPLETED`, `FAILED`, `REJECTED`), with `event_id` `payout-changed:<payout_id>:<version>`, written in the transaction of the step; none for an erased seller. It has the amount, status and reason, never the transfer code. |
| Produces | `payment.events` | `platform.payment.v1.SellerBalanceChanged` in an `EventEnvelope` | `seller_id` | A debt that opens or closes, also by the way back of a payout, a correction, and released money of an order, once per release. Nothing for an erased seller. |
| Produces | `payment.events` | `platform.payment.v1.UnmatchedMoneyChanged` in an `EventEnvelope` | unmatched money id | Money that fits no order, told from its arrival to its return (see Refunds through the provider). `event_id` is `unmatched-money:<id>:<version>`; nothing is written for an erased buyer. |
| Consumes | `order.events` | `platform.order.v1.OrderPaidEvent`, `platform.order.v1.OrderPlaced` (only `PAYMENT_METHOD_NOT_NEEDED`), `platform.order.v1.OrderCompleted` (only with a platform share and not paid online), `platform.order.v1.OrderReturnsClosed`, `platform.order.v1.UndoDecided`, `platform.order.v1.UndoMoneyRepeated`, `platform.order.v1.UndoProgressed` (others ignored) | `order_id` | Group `payment.settlement`; poison records go to `order.events.payment-settlement.dlq`. Credits the seller; books or refuses a decided or repeated undo and answers it; opens a cash debt for cash owed by ruling and closes it at the end of the cash; releases the held money of an order. |
| Consumes | `identity.events` | `platform.identity.v1.UserErased` (others ignored) | `user_id` | Group `payment.erasure`; poison records (no `user_id`, undecodable) go to `identity.events.payment.dlq`. In one transaction under the seller lock it stores the user in `erased_accounts` and empties `account_number` and `account_name` of every `payout_requests` row of the seller; amounts, status, transfer codes and ledger rows are kept. Idempotent; logs the event id only. |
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

Every night at 02:30 Vietnam time one replica compares the last 3 days with the orders (`OrderService.ListOrderMoney`) by fifteen rules:
`order_payment`, `payment_order`, `settlement_entry`, `cod_share`, `undo_booking`, `undo_transfer`, `undo_batch`, `order_zero`,
`ledger_batch`, `released_order`, `payout_entry`, `adjustment_entry`, `seller_debt`, `erased_wallet`, `cash_debt` (an open debt exists exactly for the cash that `order` calls `SELLER_OWES_RULED`; every order with an open debt is compared, whatever its age). They read the balanced ledger (`ledger_batches`, `ledger_entries`) and `payment_undos`: every
undo of an order against its booking, transfer and batch, the whole order by its sum, and the releases of both services. `cod_share` covers the
sale of orders that were not paid online.
`payout_entry` reads the payouts that changed in the period (`updated_at`) and those with an open item: each needs the batch of its amount, a `COMPLETED` one a transfer code, a `REJECTED` or `FAILED` one the way back that `unclaimed` says, and any other one none. Its texts name only the wrong part, never the status or a person.
`adjustment_entry`, `seller_debt` and `erased_wallet` compare corrections with their batches, the stored debts with the wallets, and the wallets of erased accounts with 0.
What a correction settled is left out while its texts stay the same, and the run stores for each wallet difference the amount that `ListReconciliationItems` proposes.
A difference is open when two runs at least 15 minutes apart saw it. The job reports and never repairs. `server reconcile -from <day> -to <day>`
checks any period. Gauges `reconciliation.open_items` and `reconciliation.last_success`; see `docs/runbooks/reconciliation.md`.

### Balanced ledger (`internal/books`)

The wallet reads these books: balance, held money, payouts, plan fees, lists, the settlement of an order and the xu income.
Sales, undos, compensations, payouts and fees write them. `ledger_batches` and `ledger_entries` hold batches whose
entries sum to 0: `books.Write` is the one writer, it stores a batch once under a key that follows from what it is about
(`sale:`, `undo:`, `payout:`, `fee:subscription:`, `<undo_id>:compensation…`), refuses the same key with other content, and a
deferred trigger refuses a commit that leaves a batch with another sum. `payment_undos` keeps one row per undo. Migration
`0007_books` also adds the column `provider_refunds.bank_reference`; `0008_refund_by_hand` requires it for a refund paid by hand
(`NOT VALID`, so older rows stay). `0009_claim_indexes` puts the state first in the indexes of the receipt and transfer claims.
`internal/store/fake/books.go` is the same ledger in memory.

| Account | Stands for |
|---|---|
| `seller` | the wallet of one seller, the only account with an owner; its sum is the balance |
| `buyer_money` | what buyers paid and what goes back to them |
| `bank` | money that leaves for a bank account or arrives from one |
| `commission` | what Agora keeps of a sale |
| `xu_cost` | xu that Agora pays a seller for |
| `voucher_cost` | platform vouchers that Agora pays a seller for |
| `fee` | plan fees |
| `compensation` | what Agora pays a seller back for an undo |
| `adjustment` | corrections, write-offs, and payouts that came back to an erased owner |

| Key of the batch | Kind | Accounts | Wallet lines |
|---|---|---|---|
| `sale:<order_id>` | `sale`, `cod_sale` | `seller`, `buyer_money`, `commission`, `xu_cost`, `voucher_cost` | `ORDER_SETTLEMENT` and `COMMISSION`; a cash sale `COD_PLATFORM_SHARE` |
| `undo:<undo_id>` | `undo`, `cod_undo` | the same | `REFUND_DEDUCTION`, `XU_CLAWBACK`, `PLATFORM_VOUCHER_CLAWBACK`, `COMMISSION_REVERSAL`; a cash undo `COD_SHARE_REVERSAL` |
| `<undo_id>:compensation`, `…-cash`, `…-back` | `compensation`, `compensation_cash`, `compensation_back` | `seller`, `compensation` | `COMPENSATION` |
| `payout:<payout_id>` | `payout` | `seller`, `bank` | `PAYOUT` |
| `payout:<payout_id>:back` | `payout_back` | `seller`, `bank` | `PAYOUT` |
| `payout:<payout_id>:back` | `payout_unclaimed` (the owner is erased) | `adjustment`, `bank` | none |
| `fee:subscription:<reference_id>` | `fee` | `seller`, `fee` | `SUBSCRIPTION_FEE` |
| `adjustment:<id>` | `adjustment` | `seller`, `adjustment` | `ADJUSTMENT` |
| `adjustment:<id>` | `repayment` | `seller`, `bank` | `DEBT_REPAID` |
| `adjustment:<id>` | `write_off` | `seller`, `adjustment` | `DEBT_WRITTEN_OFF` |

### Seller settlement credit (`internal/settlement`)

- `order` writes `OrderPaidEvent` once, in the same transaction as the only `Pending -> Paid`
  compare-and-set. For each one the consumer appends one `ORDER_SETTLEMENT` (`COMPLETED`) for the
  line items' single `seller_id`, of the amount of this service's own `PAID`/`PARTIALLY_REFUNDED`/`REFUNDED` transaction
  for the order plus its `xu_amount` plus the platform voucher share of the event (a mismatch of the transaction with `total_amount` is
  logged; the transaction wins), with
  batch id `sale:<order_id>` and the order as its `reference_id`. A late payment for an order `order` already cancelled
  produces no `OrderPaidEvent`, so it never credits. The credit appears a few seconds after the
  payment (two outbox hops); the credit needs Kafka and `order`.
- An order of 0 dong (`PAYMENT_METHOD_NOT_NEEDED`) is settled by its `OrderPlaced`: one `PAID` transaction of 0 with the xu of the order and
  its `PaymentSettled` row in one transaction (`SettleFreeOrder`), only when the order has none. Its seller is credited like any other. A sum
  of 0 (a shop voucher covers the order) writes no entry.
- A completed cash-on-delivery order has no payment here. For its xu and its platform voucher share the seller gets the batch
  `sale:<order_id>` of kind `cod_sale`, without a commission (`internal/store/cod_share.go`).
- A payment credit is one batch: the value of the payment plus the platform voucher of the event, less `COMMISSION_RATE_BPS` of the items
  subtotal less the shop discount, rounded half up. The undos booked before the credit get their batches in the same transaction. A
  repeated `OrderPaidEvent` finds the batch and computes nothing, so a changed rate changes nothing. An event without the breakdown is parked.
- At-least-once and idempotent: the batch keys and the undo rows make redelivery and
  replays no-ops (no dedupe table). The SDK `consume` loop retries DB errors with backoff for a 25 s budget per record (one record per poll), then the
  DLQ; malformed envelopes/payloads, missing ids, no or mixed seller and an order with no
  settled (`PAID`/`PARTIALLY_REFUNDED`/`REFUNDED`) transaction go straight to the DLQ. An offset is committed only after the
  write or a successful DLQ produce; if the DLQ produce fails the same record is retried and
  nothing later on the partition is committed. A DLQ'd record is replayed by producing it again.
- The consumer logs keys as `key_fp` (HMAC with `LOG_KEY_FP_SECRET`), never raw ids.

### Undos (`internal/store/undo_book.go`)

`order` decides every undo (cancel, return, goodwill refund) and announces it as `UndoDecided`; `UndoMoneyRepeated` asks again.
`payment` books it whole or refuses it whole, in one transaction, and answers with `UndoMoneyChanged`. Nothing is cut to fit.
Lock order: order (advisory lock), payment rows, receipt, transfer, undo rows, seller.

| Channel | What happens |
|---|---|
| `PROVIDER` | money and xu are added to the refunded parts of the settled payment; money goes back through the provider under the undo id |
| `SELLER_CASH` | no payment and no transfer; the seller gives back the xu and voucher part |
| `NONE` | the open payment is voided; money that settled meanwhile goes back in full |

A refusal writes the row `REFUSED` with one code, books nothing and logs one ERROR line with the undo id and the code:

| Code | When |
|---|---|
| `INVALID_UNDO` | ids, kind, channel, bearer or parts do not fit together |
| `NO_SETTLED_PAYMENT` | paid online, but no settled payment here |
| `SALE_MISMATCH` | the value of the order or its seller differs |
| `ABOVE_PAYMENT` | more money or xu than the payment has left |
| `ABOVE_RECEIPT` | the money received does not cover the transfer |

A booked undo that comes again with the same parts is only answered; with other parts it is parked (`ErrUndoDiffers`). An undo id that
has a row of another order, booked or refused, is parked the same way and the row stays. A refused one is
booked by the next body of its order under the same id. An undo borne by Agora also books a compensation of the seller, in cash once
`UndoProgressed` says `CASH_DONE`. A free order that is placed after its booked unpaid cancel gets no payment.

`GetPayment.refunds` lists the booked undos that have a payment, oldest first: id the undo id, source `ORDER_CANCEL`, `RETURN` or
`SELLER_OR_ADMIN` (goodwill).

### Refusal reasons

Every `FAILED_PRECONDITION` and `ALREADY_EXISTS` of the service, a bank that is not supported and a wrong payout account carries an `ErrorInfo` with
domain `payment` and a reason of `contracts/testdata/refusal-reasons.json`. All of them are rules of one error table
(`errorRules` in `internal/rpc/payment.go`). A caller who is not the buyer is `PERMISSION_DENIED` without a reason.

| Reason | gRPC code |
|---|---|
| `PAYMENT_DEADLINE_PASSED` | `FailedPrecondition` |
| `ORDER_NOT_AWAITING_PAYMENT` (paid, cancelled, refunded or not pending) | `FailedPrecondition` |
| `CHECKOUT_MIXED` | `FailedPrecondition` |
| `PAYMENT_METHOD_DISABLED` | `FailedPrecondition` |
| `MOCK_PAYMENTS_DISABLED`, `PAYMENT_PROVIDER_MISSING` | `FailedPrecondition` |
| `SELLER_VERIFICATION_REQUIRED`, `SELLER_BANNED`, `FUNDS_ON_HOLD`, `INSUFFICIENT_BALANCE`, `SELLER_BALANCE_SHORT` | `FailedPrecondition` |
| `PAYOUT_STATE_CHANGED`, `PAYOUT_MONEY_IS_BACK`, `PAYOUT_ACCOUNT_ERASED`, `PAYOUT_NOT_BOOKED`, `REFUND_NOT_FAILED`, `REFUND_ALREADY_PAID` | `FailedPrecondition` |
| `BANK_NOT_SUPPORTED`, `PAYOUT_ACCOUNT_NUMBER_INVALID`, `PAYOUT_ACCOUNT_NAME_INVALID` | `InvalidArgument` |
| `PAYOUT_KEY_TAKEN`, `FEE_REFERENCE_TAKEN`, `BANK_REFERENCE_TAKEN` | `AlreadyExists` |

Some reasons carry their numbers as `ErrorInfo` metadata: `INSUFFICIENT_BALANCE`, `SELLER_BALANCE_SHORT` and
`ADJUSTMENT_BALANCE_CHANGED` `balance`, `FUNDS_ON_HOLD` `withdrawable`, `ADJUSTMENT_ABOVE_DEBT` `debt`,
`PAYMENT_DEADLINE_PASSED` `payment_due_at` (RFC 3339), the account reasons `min_digits`, `max_digits` or `max_length`. The limits
that a form needs are in `contracts/testdata/payment-limits.json`.

### Refunds through the provider (`provider_refunds`)

An undo of a payment that a receipt settled writes one `provider_refunds` row in its transaction, with the undo id as its
id. Every row of `unmatched_money` gets one too (`unmatched:<id>`), without a seller entry. Under the lock of
the receipt the refunds never exceed the received amount. The seller is charged when the refund is decided; a failed transfer undoes neither the
order nor the return.

The state of the transfer, the undo and its answer change in one transaction:

| Transfer | `transfer_state` of the undo |
|---|---|
| `REQUESTED`, `SENT` | `ON_THE_WAY` |
| `SUCCEEDED` | `PAID`, or `PAID_BY_HAND` |
| `FAILED` | `STUCK` |

A try that will be repeated changes nothing and sends no message. Money that settles for an order whose cancel had the channel `NONE`
goes back as money that fits no order, and the undo names the first of it (`late_money`, its payment and transfer), whichever of the money and
the cancel comes first. The payment stays `CANCELLED` with nothing refunded, and `GetPayment` lists the refund through the undo.

Money that fits no order is also told to its payer with `UnmatchedMoneyChanged`, written in the transaction of the change. It names
the buyer who started the payment, its method, the amount, the reason and, when the money was for one order, the order.

| Change | `state` | `version` |
|---|---|---|
| the money and its transfer are stored | `ON_THE_WAY` | 1 |
| the transfer failed for good | `STUCK` | + 1 |
| sent again, or the provider is paying it | `ON_THE_WAY` | + 1 |
| the provider confirmed it, or staff recorded it by hand | `PAID`, `PAID_BY_HAND` | + 1 |

A try that will be repeated changes no version. Nothing is written for money of an unknown payment, for the transfer of an undo, or for
the oldest `ORDER_CANCELLED` money of a payment, which its cancel tells. The age is `unmatched_money.created_at`, written with
`clock_timestamp()` under the lock of the payment, so it follows the order of the commits.

Recording a payment by hand needs a reason, a note when it is `OTHER`, and the reference of the bank transfer (1 to 64 characters,
unique). Staff with `refund.view` read the
reference; it is in no event, log line or audit entry (the audit entry has `has_bank_reference`). The gauge
`payment.unmatched_refunds_failed` counts `FAILED` transfers that no undo points to; those of an undo read `STUCK`.

A sweep of its own (`SweepRefunds` in `internal/payment/provider_refund.go`) sends one due row at a time, so that a slow provider never delays received
money:

- The row is stored as `SENT` before the provider is called. A `SENT` row is always asked about with `QueryRefund` before it is sent again, and every
  send carries the same id. A timeout after a payment is therefore found, not paid twice.
- Waits double from `PAYMENT_SWEEP_INTERVAL` to `PAYMENT_REFUND_MAX_WAIT`. After 10 failed tries the row is `FAILED` and waits for a user with `refund.decide`.
- Mock provider: an amount that ends in `911` is refused the first 10 times; one that ends in `917` is paid, but the first answer is a timeout.

### Unpaid cancel

For an `UndoDecided` of kind `CANCEL` with channel `NONE` (undo id `cancel:<order_id>`) the consumer voids the order's `PENDING` and
`FAILED` transactions by setting them to `CANCELLED` (status 6). Money that settled meanwhile goes back in full under the same id.

`ProcessMockPayment` refuses a `CANCELLED` transaction with `FailedPrecondition`, and returns `Unavailable` when `order` is
unreachable to confirm the order state. A buyer call on an order that `order` calls cancelled only voids the open payment; the undo
on its way sends settled money back.

### Payout hold-back

Withdrawable = `max(0, balance - held)`; `held` is, for each order without a row in `released_orders`, the sum of all
entries of the seller for that order, never below 0 for one order, and then the sum over the orders. No kind of entry is
named, and payouts and plan fees belong to no order. To that sum come the seller's open cash debts (`cash_debts`): the cash that a ruling says the seller owes the buyer, held from any order until `CASH_DONE` or `CASH_CLOSED`. A row of `released_orders` is written from `OrderReturnsClosed`, by order id, also
before a sale exists. Computed in the payout's seller-locked transaction. `GetWalletBalance` returns the split;
`GetSellerWallet` and `ListLedgerEntries` show the full ledger sum. No setting shortens the hold, and the
refusal names neither an amount nor a date. Release order: `payment` before `ordering`, because an older
`payment` drops the event.

## Data

PostgreSQL database `payment_db` (compose: shared `postgres:5432`, role `payment_app`, which reads and writes rows only).
The migrations `0001_init` to `0015_causes_and_codes` in `contexts/payment/migrations/payment` (golang-migrate) create the schema. Compose applies it
with the one-shot `payment-migrate` job (the image `agora-payment-migrations`), which the service depends on.
The service never migrates at startup.

| Table | Holds | Used by |
|---|---|---|
| `payment_transactions` | status 1 PENDING, 2 PAID, 3 FAILED, 4 REFUNDED, 5 PARTIALLY_REFUNDED, 6 CANCELLED; `refunded_amount` and `refunded_xu`; `xu_amount`, the part the buyer paid with xu. Unique index on `order_id` where `status <> 6`; CHECKs tie status 4 and 5 to both refunded parts | payment RPCs, `CreatePayment` |
| `cod_sales` | every completed cash-on-delivery order with its cash, xu and voucher part | settlement consumer, `ListPayouts`, `GetOrderStatement` |
| `payout_requests` | bank details, status, `idempotency_key`, `transfer_code`, `failure`, `reject_reason`, `unclaimed`, `version`, `approved_by`/`approved_at`, `paid_at`, `resolved_by`/`resolved_at`, `updated_at`. CHECKs tie each status to its facts. Unique `(seller_id, idempotency_key)` and `transfer_code`; indexes `(status, created_at, id)`, of the unclaimed and on `updated_at` | `RequestPayout`, `ResolvePayout`, `ListPayouts`, `ListPayoutHistory`, erasure consumer, nightly job |
| `released_orders` | orders that can no longer be returned: order id, seller id, time | settlement consumer, hold-back, `GetOrderStatement` |
| `seller_debts` | one row per time a wallet was below 0: cause, peak, opened and closed; at most one open per seller | filled by `0012`, then written by `AfterEntries` at the end of an undo, of a correction and of the way back of a payout |
| `erased_accounts` | ids of erased accounts, which are told nothing, are asked for no payout and get their money that comes back on `adjustment` | erasure consumer, `RequestPayout`, `ResolvePayout`, payout reads, events of the seller's money |
| `wallet_adjustments`, `wallet_adjustment_items`, `reconciliation_amounts` | corrections of a wallet, the items they settle and the amounts of an item | `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems`, nightly job |
| `cash_debts` | one row per undo whose cash the seller owes by ruling: order, seller, cash amount, when it opened and closed | settlement consumer, hold-back, nightly comparison |
| `payment_account_status` | account status and the time of its change, per user | account-status consumer, `RequestPayout`, `ResolvePayout`, `ListPayouts` |
| `payment_outbox_events` | outbox rows in the SDK shape (`seq`, `topic`, `traceparent`) | settle + relayer |
| `payment_attempts`, `payment_attempt_items` | one try to pay and the payments it covers; `next_check_at` is NULL once the provider is not asked any more | `StartPayment`, `GetPaymentAttempt`, sweep |
| `provider_receipts` | received money, primary key `(provider, provider_txn_id)`, `RECEIVED` until it is applied, then `DONE`. `payment_transactions.settled_provider*` names the receipt that paid an order | callbacks, sweep |
| `unmatched_money` | received money that settled no order, with its reason | callbacks, sweep, `UnmatchedMoneyChanged` |
| `reconciliation_items`, `reconciliation_runs` | differences of the nightly comparison with first and last sighting, and the successful runs | nightly job, `server reconcile` |
| `provider_refunds` | money that goes back through the provider: `REQUESTED`, `SENT`, `SUCCEEDED`, `FAILED`, the tries and the decision of a member of the staff | undos, receipts, sweep, staff RPCs |
| `mock_provider_payments`, `mock_provider_refunds` | what was paid and refunded at the mock provider; written by the mock adapter only | mock adapter |
| `ledger_batches`, `ledger_entries`, `payment_undos` | the balanced ledger and one row per undo (see Balanced ledger) | `GetSellerWallet`, `GetWalletBalance`, `ListLedgerEntries`, `GetOrderSettlement`, `GetOrderStatement`, `RequestPayout`, `ResolvePayout`, `ListPayouts`, `ChargeSellerFee`, `GetPayoutObligations` |

The **balanced ledger is the single source of truth** for seller money (`ledger_batches`, `ledger_entries`; see Balanced
ledger). No entry changes and none is deleted; balance is the sum of the entries of the account `seller`.

- **`payout_requests`** records the bank details and the state of a payout, with the idempotency key, the transfer code, the
  reason codes, the fingerprints of approver and resolver and the times. The row and the batch `payout:<payout_id>` are
  written in one store transaction.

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
| `UPSTREAM_AUDIT_ADDR` | required | `audit` gRPC address. Every `ResolvePayout` writes a `payment.resolve_payout` event (target `payout/<id>`, metadata `outcome`) before the resolve, and every `ResolveProviderRefund` a `payment.refund_resolve` event; an audit failure returns `UNAVAILABLE` and nothing is written |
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

- Feature manifest: `FEATURES.yaml` (688 features: 36 `automated`, 652 `not-testable`), including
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

- A provider refund that waits for a slow provider (`RefundPending`) is asked about only every `PAYMENT_REFUND_MAX_WAIT`.
- The outbox payload carries ids and status only, not the amount.

## Links

- Root rules: `AGENTS.md` (§3 boundaries, §7 mock financial policy).
- ADRs (`docs/adr/`): 0001 proto distribution, 0002 async broker, 0006 RS256 JWKS auth,
  0009 payment-order event integration, 0010 service zero-trust.
