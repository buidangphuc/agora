## Context

`P` = `contexts/payment/payment/internal`. Read at `3b676138f` on 2027-01-01. The messages, the rules for who reads what, the event, the codes and the words are in the design of `seller-money-contract`, which binds this one. Here is how `payment` does it.

What the code does today:

- `GetOrderSettlement` folds the batches of an order into named sums and answers NOT_FOUND without a batch of kind `sale` (`P/store/order_settlement.go:61`). A cash order has the kind `cod_sale`, and without xu and voucher no batch at all (`P/store/undo_book.go:530`).
- `walletLines` says which line a seller reads for an account of a batch (`P/store/ledger_lines.go:19`). `ListEntries` uses it in SQL, `LineOf` in Go.
- `insertUnmatched` stores the row and asks for its transfer (`P/store/receipt.go:244`). `SaveRefundTry` and `DecideProviderRefund` are the only two places that end, fail or restart a transfer; `tellTransfer` is silent when no undo has it (`P/store/undo_progress.go:34`).
- The cancel takes the oldest ORDER_CANCELLED row of its payment (`P/store/undo.go:96`), or the first that arrives after it (`P/store/undo_progress.go:25`).

## Files

| File | What | Also changed by |
|---|---|---|
| `store/order_statement.go`, `store/fake/order_statement.go`, `rpc/order_statement.go` (new) | the statement | nobody |
| `store/settlement.go` | one method in `SettlementLedger` | nobody |
| `store/fake/settlement.go` | nothing but what the twin needs | nobody |
| `payment/settlement.go` | `Service.GetOrderStatement` | nobody |
| `store/{receipt,provider_refund,undo_progress}.go`, `store/fake/attempts.go` | the event | nobody |
| `README.md`, `FEATURES.yaml` of `payment` | own blocks | changes 2 and 3, blocks of their own |

`store/order_settlement.go` and `rpc/order_settlement.go` are not touched; they go with the removals. Only called, never edited: `walletLines`, `LineOf`, `NewWalletEntry`, `toWireLedgerEntry`, `SellerMoney.TellUnmatched`, `TransferStateOf`.

## The statement

```go
var ErrNoStatement = errors.New("payment has nothing about this order")

type BookedBatch struct {
	books.Batch
	At time.Time
}
type StatementRecord struct { // what the tables hold about one order
	OrderID    string
	Batches    []BookedBatch // by time, then id
	CashSale   *CodSale
	GivenBack  int64
	ReleasedTo string        // seller of the release
	ReleasedAt *time.Time
	UndoSeller string        // seller of the first undo
}
type StatementTotal struct { Type paymentv1.WalletTransactionType; Amount int64 }
type StatementCash struct { Received, GivenBack int64 }
type OrderStatement struct {
	OrderID, SellerID string
	Entries           []LedgerEntry
	Totals            []StatementTotal
	Net               int64
	CommissionRateBps int32
	XuCredited        int64
	ReleasedAt        *time.Time
	Cash              *StatementCash
}
func StatementOf(r StatementRecord) (OrderStatement, error)
```

Both stores read a `StatementRecord`, and the one pure function makes the statement, so they cannot differ in a rule.

| Field | Rule |
|---|---|
| seller | of the first batch, else of the cash sale, else of the release, else of the first undo with a seller. None: `ErrNoStatement`. The batch goes first because a refused undo can name another seller (`sale_mismatch`) |
| `entries` | for each batch in order: its accounts with a line, grouped by type, amount = - sum of the entries, in the order of the type number. This is the grouping of `ListEntries`, built by `NewWalletEntry`, so id, batch, order, reference, status and time are those of the wallet |
| `totals` | one per type that occurs, in the order of its first entry. It stays when it sums to 0, as a compensation that was taken back |
| `net` | sum of the entries. Every kind with an order has a line for each account of Agora, so it is also the sum of the SELLER entries of the order |
| `commission_rate_bps` | of the batch of kind `sale`; 0 without one |
| `xu_credited` | - XU_COST of the batch of kind `sale` or `cod_sale`; 0 without one |
| `released_at` | of `released_orders`, also before the credit |
| `cash` | set when there is a row in `cod_sales`: `received` = its `cash_amount`, `given_back` as below. It is no entry and not in the net |

A batch of the order whose kind and account have no line, other than SELLER, is an error that names batch and account. The call fails as INTERNAL; a statement that leaves money out would look right.

**Given back** is the sum of `money` of the booked undos of the order with `cash_state` `cash_done`. Cash that the seller still owes, that he only says he paid, or whose claim staff closed is not in it. An undo that `payment` refused counts once it is booked.

What each order answers:

| Order | `entries` | `cash` |
|---|---|---|
| paid online, credited | the lines of sale, undos, compensations and corrections | – |
| cash, completed, with xu or voucher | COD_PLATFORM_SHARE, COD_SHARE_REVERSAL | set |
| cash, completed, without both | none | set |
| cash, lost by Agora | COMPENSATION | –, nobody paid cash |
| cancelled unpaid | none | – |
| paid and not credited yet, without an undo | NOT_FOUND | |
| unknown | NOT_FOUND | |

### The two reads

Both in one transaction, REPEATABLE READ and READ ONLY as in `P/store/reconcile.go:128`, so that a sale is never shown without the undo that was booked with it.

```sql
SELECT b.batch_id, b.kind, b.seller_id, b.order_id, b.reference_id, b.commission_rate_bps, b.created_at, e.account, e.amount
FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
WHERE b.order_id = $1 AND b.order_id <> '' ORDER BY b.created_at, b.batch_id, e.account;

SELECT c.seller_id, c.cash_amount, r.seller_id, r.released_at,
    (SELECT COALESCE(SUM(u.money), 0)::BIGINT FROM payment_undos u WHERE u.order_id = o.id AND u.state = $2 AND u.cash_state = $3),
    COALESCE((SELECT u.seller_id FROM payment_undos u WHERE u.order_id = o.id AND u.seller_id <> '' ORDER BY u.seq, u.undo_id LIMIT 1), '')
FROM (SELECT $1::text AS id) o
LEFT JOIN cod_sales c ON c.order_id = o.id LEFT JOIN released_orders r ON r.order_id = o.id;
```

`b.order_id <> ''` repeats the condition of the partial index `ledger_batches_order_idx`, so that a plan without the value of `$1` can use it too. The entries come by their primary key, `cod_sales` and `released_orders` by theirs, the undos by `payment_undos_order_idx`. `$2` and `$3` are `enumtext.Of` of BOOKED and CASH_DONE. No row is locked.

### The call

1. No principal: UNAUTHENTICATED. An empty `order_id`: INVALID_ARGUMENT.
2. Read the statement. `ErrNoStatement`: NOT_FOUND "statement not found".
3. The caller is a user and has `payment.view`, or is a user whose id is the seller. Otherwise the same NOT_FOUND. That covers the buyer, another seller, staff with `wallet.view` alone and every service.

| Caller | Answer |
|---|---|
| seller of the order | the statement |
| staff with `payment.view` | the statement |
| buyer, other seller, staff without `payment.view`, service with any scope | NOT_FOUND, same code and text as for an unknown order |
| nobody signed in | UNAUTHENTICATED |

A read is not audited, as today. No refusal reason is new.

Until the apps move, `GetOrderSettlement` leaves a correction out of its `net`. Both are released together with the corrections, so nobody reads the older sum beside one.

## Money that fits no order

### Who is told

`tellLoose(ctx, tx, money, refundID)` in `P/store/undo_progress.go` reads the row, decides and calls `TellUnmatched`:

```sql
SELECT u.id, a.buyer_id, a.method, u.amount, u.reason, p.status, p.paid_by_hand, p.version,
    COALESCE(t.order_id, (SELECT MIN(x.order_id) FROM payment_attempt_items i JOIN payment_transactions x ON x.id = i.transaction_id
        WHERE i.attempt_id = a.id HAVING COUNT(*) = 1), '')
FROM provider_refunds p
JOIN unmatched_money u ON u.id = p.unmatched_id
JOIN provider_receipts r ON r.provider = u.provider AND r.provider_txn_id = u.provider_txn_id
JOIN payment_attempts a ON a.id = r.attempt_id
LEFT JOIN payment_transactions t ON t.id = u.transaction_id
WHERE p.id = $1 AND (u.reason <> $2 OR EXISTS (SELECT 1 FROM unmatched_money e
    WHERE e.transaction_id = u.transaction_id AND e.reason = $2 AND (e.created_at, e.id) < (u.created_at, u.id)));
```

No row: nothing to tell. `$2` is ORDER_CANCELLED. All joins use primary keys; the EXISTS uses `unmatched_money_transaction_idx`.

| Case | Row of the query | Event |
|---|---|---|
| transfer of an undo | none, it has no `unmatched_id` | – ; `tellTransfer` tells it |
| UNKNOWN_ATTEMPT | none, no attempt joins | – |
| oldest ORDER_CANCELLED of its payment | none | – ; the cancel tells it |
| later ORDER_CANCELLED | yes | with the order |
| ORDER_NOT_PENDING, ALREADY_PAID | yes | with the order |
| WRONG_AMOUNT, DUPLICATE_PAYMENT | yes | with the order when the attempt has one item, else without |

**Why the oldest, and not "no undo has it".** When money arrives, its cancel may not have been read yet, so "no undo" would tell it here and the cancel would tell it again. The age of the row does not change, so the answer at the insert is the answer at every later state. It is also the rule by which the cancel chooses: `LateMoney` takes the oldest, and after the cancel `WithLateMoney` takes the first that comes.
For this the age must follow the order of the commits. `insertUnmatched` writes `created_at` as `clock_timestamp()`; the default `now()` is the start of the transaction, and a receipt that waited for the lock could then look older than the one it waited for. Both receipts lock the payment row before they write (`lockAttempt`), so the second one reads its clock after the first has committed.

### States

| Place | From | To | Guard | `version` | Event |
|---|---|---|---|---|---|
| `SettleReceipt`, `insertUnmatched` | – | ON_THE_WAY | the receipt is applied once | 1 | yes |
| `MarkRefundSent` | REQUESTED | SENT | – | same | – |
| `SaveRefundTry`, tried again | REQUESTED, SENT | SENT | transfer open | same | – |
| `SaveRefundTry`, tenth failure | SENT | STUCK | transfer open | + 1 | yes |
| `SaveRefundTry`, confirmed | SENT | PAID | transfer open | + 1 | yes |
| `DecideProviderRefund`, retry, or the provider is paying it | STUCK | ON_THE_WAY | transfer FAILED | + 1 | yes |
| `DecideProviderRefund`, by hand with a reference | STUCK | PAID_BY_HAND | transfer FAILED | + 1 | yes |

No batch is written in any of them: this money was never credited to a seller.

`SaveRefundTry` starts only from an open transfer, which is ON_THE_WAY, and `DecideProviderRefund` only from a failed one. So whether the announced state changes follows from the new status alone: in the first, `TransferStateOf(t.Status, false)` is not ON_THE_WAY; in the second, always. Both UPDATEs add 1 to `version` in that case, for the transfers of undos too; those do not use it. `tellLoose` runs after the UPDATE and only when the state changed.

The event has the id `unmatched-money:<id>:<version>` and the key `<id>`, both built by change 1. `changed_at` is the time of the change. Its fields come from the row above, with `state` = `TransferStateOf(status, paid_by_hand)`. Version 1 is always the first ON_THE_WAY and version 2 the first end or delay, which `notification` relies on.

| Event | Notice |
|---|---|
| ON_THE_WAY, version 1 | 160 |
| STUCK, version 2 | 163 |
| PAID | 161 |
| PAID_BY_HAND | 162 |
| ON_THE_WAY or STUCK with a higher version | none |

Reader, parameters and texts are in the contract.

## Transactions and locks

| Transaction | Steps; new ones in **bold** |
|---|---|
| `SettleReceipt` | payments of the attempt, attempt, receipt `FOR UPDATE`; settle, void; for each loose row: insert **with `clock_timestamp()`**, transfer, `tellLateMoney` for ORDER_CANCELLED, **`tellLoose`**; attempt, receipt done; commit |
| `SaveRefundTry` | UPDATE transfer **with version**; 0 rows: end; `tellTransfer`; **`tellLoose` when the state changed**; commit |
| `DecideProviderRefund` | the same, always told |
| `GetOrderStatement` | one read-only snapshot, no lock |

`tellLoose` and `TellUnmatched` take no lock but that of their outbox row, so the order of locks stays: payment row, receipt, transfer, undo.

| Race | What decides |
|---|---|
| Two receipts of one cancelled order | the payment row; the later one is told here, the earlier by the cancel |
| A receipt and its cancel | the payment row; the age of the row does not depend on who wins |
| A sweep against staff | the status in the WHERE of both |
| The buyer is erased while an event is written | an event that commits first went out before the erasure; `notification` has its own list for the minutes between |

## In-memory twins

- `InMemorySettlementLedger.OrderStatement` fills a `StatementRecord` under `s.mu` and then `ledger.mu` from `books.ofOrder` with `books.at`, `cashSales`, `undos` and the release, and calls `StatementOf`. The release needs its seller and its time; today the twin keeps a boolean. `seller-money-contract` moves `ReleaseOrder` of the twin to a file of its own and is asked to keep both there.
- `InMemoryAttemptStore` keeps the version in `store.ProviderRefund.Version`, which the select of `loadProviderRefunds` reads too, and applies the same table. The oldest row is the first in `unmatched` with the same transaction and reason.

## Worked numbers

| Case | Answer |
|---|---|
| 392000 dong and 37000 xu, voucher 50000, commission 22350 at 500 bps, one return of 82396 | six entries: ORDER_SETTLEMENT +479000, COMMISSION -22350, REFUND_DEDUCTION -75290, COMMISSION_REVERSAL +4638, PLATFORM_VOUCHER_CLAWBACK -10377, XU_CLAWBACK -7106; net 368515; `xu_credited` 37000 |
| the same with a correction of -1000 | one entry more, ADJUSTMENT -1000, net 367515 |
| cash order of 300000 without xu and voucher, a return of 100000 | no entry, net 0; received 300000, given back 0, and 100000 once the cash is done |
| lost cash parcel, goods 300000 | COMPENSATION +300000, net 300000, no cash |
| 1001 arrive for an order of 1000 | events 1 (ON_THE_WAY, WRONG_AMOUNT, 1001, the order) and 2 (PAID) |

## Decisions

- **A fold in Go and not in SQL.** The grouping of `ListEntries` in SQL cannot be shared with the twin. The random test compares the result with the wallet, so a difference between the two shows.
- **An order that is paid and not credited is NOT_FOUND, for staff too.** `payment` does not know its seller then, and the contract wants one answer for everything it cannot show. It lasts as long as the event is on its way.
- **`tellLoose` reads the row again and takes nothing from its caller.** Three callers know different parts of it, and the read costs one statement in a rare transaction.
- **The version rises for the transfers of undos too.** A condition would save nothing.
