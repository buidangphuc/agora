## Context

`P` = `contexts/payment/payment/internal`. Read at `3b676138f` on 2027-01-01 and checked again at `63a3d75f5`, where no file of `payment` differs. The messages, the rules for who reads what, the event, the codes and the words are in the design of `seller-money-contract`, which binds this one. Here is how `payment` does it.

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
| `store/fake/books.go` | read only: seller and time of a release, stored by task 3.8 of change 1 | change 1 |
| `payment/settlement.go` | `Service.GetOrderStatement` | nobody |
| `store/{receipt,provider_refund,undo_progress}.go`, `store/fake/attempts.go` | the event | nobody |
| `README.md`, `FEATURES.yaml` of `payment` | own blocks | changes 2 and 3, blocks of their own |

`store/order_settlement.go` and `rpc/order_settlement.go` are not touched; they go with the removals. Only called, never edited: `walletLines`, `LineOf`, `NewWalletEntry`, `toWireLedgerEntry`, `SellerMoney.TellUnmatched`, `TransferStateOf`.

## The statement

```go
var ErrNoStatement = errors.New("payment has nothing about this order for this reader")

type BookedBatch struct {
	books.Batch
	At time.Time
}
type StatementUndo struct { SellerID string; GivenBack int64 } // GivenBack: its money when it is booked and its cash is done, else 0
type StatementRecord struct { // what the tables hold about one order, for all its sellers
	OrderID    string
	Batches    []BookedBatch   // by time, then id
	CashSale   *CodSale
	ReleasedTo string          // seller of the release
	ReleasedAt *time.Time
	Undos      []StatementUndo // those that name a seller, by seq, then id
}
type StatementReader struct { UserID string; Staff bool } // Staff: has payment.view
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
	OtherSellerIDs    []string
}
func StatementFor(r StatementRecord, reader StatementReader) (OrderStatement, error)

// in SettlementLedger
OrderStatement(ctx context.Context, orderID string, reader StatementReader) (OrderStatement, error)
```

Both stores read a `StatementRecord`, and the one pure function picks the seller and makes the statement, so they cannot differ in a rule.

**Whose statement.** An order can have rows of more than one seller. A statement is of one of them, and two are never added up. `StatementFor` decides in this order, before it builds a line:

1. `UserID` is not empty and is the seller of a batch, of the cash sale, of the release or of an undo: this seller, for a member of staff who sells too.
2. `Staff`: the seller of the cash sale, else of the release, else of the first batch, else of the first undo.
3. Otherwise, and when 2 finds nobody: `ErrNoStatement`.

"His" below means that `seller_id` of the row is this seller.

| Field | Rule |
|---|---|
| `entries` | for each of his batches in order: its accounts with a line, grouped by type, amount = - sum of the entries, in the order of the type number. This is the grouping of `ListEntries`, built by `NewWalletEntry`, so id, batch, order, reference, status and time are those of the wallet |
| `totals` | one per type that occurs, in the order of its first entry. It stays when it sums to 0, as a compensation that was taken back |
| `net` | sum of the entries. Every kind with an order has a line for each account of Agora, so it is also the sum of the SELLER entries of the order that he owns |
| `commission_rate_bps` | of his batch of kind `sale`; 0 without one |
| `xu_credited` | - XU_COST of his batch of kind `sale` or `cod_sale`; 0 without one |
| `released_at` | of `released_orders`, whoever it names, also before the credit: it is a fact of the order, as for the hold (`P/store/ledger.go:184`). Unset while the money is held, whatever the reason: the order can still be returned, or with M7 is disputed |
| `cash` | set when the row in `cod_sales` is his: `received` = its `cash_amount`, `given_back` as below. It is no entry and not in the net |
| `other_seller_ids` | only with `Staff`: the other sellers who have a batch of the order, in the order of their first batch |

His batch whose kind and account have no line, other than SELLER, is an error that names batch, kind and account for the log of `payment`. The caller gets INTERNAL with the fixed text of `grpcx.Status`; a statement that leaves money out would look right. A fault in the batch of another seller does not touch his statement.

**Given back** is the sum of `money` of his booked undos of the order with `cash_state` `cash_done`. Cash that the seller still owes, that he only says he paid, or whose claim staff closed is not in it. An undo that `payment` refused counts once it is booked.

What each order answers:

| Order | `entries` | `cash` |
|---|---|---|
| paid online, credited | the lines of sale, undos, compensations and corrections | – |
| cash, completed, with xu or voucher | COD_PLATFORM_SHARE, COD_SHARE_REVERSAL | set |
| cash, completed, without both | none | set |
| cash, lost by Agora | COMPENSATION | –, nobody paid cash |
| cancelled unpaid | none | – |
| paid and not credited yet, without an undo and a release | NOT_FOUND | |
| unknown | NOT_FOUND | |

**A sale that was booked for the wrong seller.** The sale of 500000 with a commission of 25000 at 500 bps was booked for A and belongs to B, who has a refused undo (`sale_mismatch`) or the release. The runbook corrects B first and then A.

| State of the books | A reads | B reads | Staff read |
|---|---|---|---|
| wrong sale, undo of B refused | ORDER_SETTLEMENT +500000, COMMISSION -25000, net 475000, 500 bps | no line, net 0 | A; others: none, because B has no batch |
| released for B | the same with the time | the same with the time | B; others: A |
| both corrected | one line more, ADJUSTMENT -475000, net 0 | ADJUSTMENT +475000, net 475000, 0 bps | B; others: A |

### The three reads

All in one transaction, REPEATABLE READ and READ ONLY as in `P/store/reconcile.go:128`, so that a sale is never shown without the undo that was booked with it.

```sql
SELECT b.batch_id, b.kind, b.seller_id, b.order_id, b.reference_id, b.commission_rate_bps, b.created_at, e.account, e.amount
FROM ledger_batches b JOIN ledger_entries e USING (batch_id)
WHERE b.order_id = $1 AND b.order_id <> '' ORDER BY b.created_at, b.batch_id, e.account;

SELECT c.seller_id, c.cash_amount, r.seller_id, r.released_at
FROM (SELECT $1::text AS id) o
LEFT JOIN cod_sales c ON c.order_id = o.id LEFT JOIN released_orders r ON r.order_id = o.id;

SELECT u.seller_id, CASE WHEN u.state = $2 AND u.cash_state = $3 THEN u.money ELSE 0 END
FROM payment_undos u WHERE u.order_id = $1 AND u.seller_id <> '' ORDER BY u.seq, u.undo_id;
```

The reads take the rows of all sellers, because staff are told who else has batches and the seller is picked afterwards. There are two at most in practice.
`b.order_id <> ''` repeats the condition of the partial index `ledger_batches_order_idx`, so that a plan without the value of `$1` can use it too. The entries come by their primary key, `cod_sales` and `released_orders` by theirs, the undos by `payment_undos_order_idx`. `$2` and `$3` are `enumtext.Of` of BOOKED and CASH_DONE. No row is locked and none is written.

### The call

1. No principal: UNAUTHENTICATED. An empty `order_id`: INVALID_ARGUMENT.
2. The reader: `UserID` is the id of the caller when he is a user, else empty; `Staff` is `isStaff(p, payment.view)`, which is false for a service. Without both: NOT_FOUND "statement not found", without a read.
3. `OrderStatement`. `ErrNoStatement`: the same NOT_FOUND. Any other error goes through `h.fail`.

`StatementFor` checks the reader before it builds a line, so an order with a fault in its books is NOT_FOUND for a stranger too, and only those who may read it get INTERNAL.
No answer with an error repeats the order id or anything of a row. The two texts of this call are fixed, and `h.fail` answers "internal error" and logs the rest (`packages/go/pkg/grpcx/status.go:133`). So the edge, which logs the text that it gets, has nothing to store.

| Caller | Answer |
|---|---|
| a seller with a row of the order | his statement |
| staff with `payment.view` | the statement of the seller picked above, and the ids of the others |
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
| `SaveRefundTry`, tenth failure | SENT, or REQUESTED when the provider of the receipt is not configured and nothing was ever sent | STUCK | transfer open | + 1 | yes |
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
| `GetOrderStatement` | one read-only snapshot, no lock, nothing written |

`tellLoose` and `TellUnmatched` take no lock but that of their outbox row, so the order of locks stays: payment row, receipt, transfer, undo.

| Race | What decides |
|---|---|
| Two receipts of one cancelled order | the payment row; the later one is told here, the earlier by the cancel |
| A receipt and its cancel | the payment row; the age of the row does not depend on who wins |
| A sweep against staff | the status in the WHERE of both |
| The buyer is erased while an event is written | an event that commits first went out before the erasure; `notification` has its own list for the minutes between |

## In-memory twins

- `InMemorySettlementLedger.OrderStatement` fills a `StatementRecord` under `s.mu` and then `ledger.mu` from `books.ofOrder` with `books.at`, `cashSales`, `undos` and the release, and calls `StatementFor`. Seller and time of the release come from `books.released`, which change 1 turns from a boolean into `release{SellerID, At}` where the first release wins. This change only reads them; `wallet-corrections` keeps both when it edits `store/fake/released_order.go`.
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

- **A seller who is named only by an undo that was refused reads a statement.** `order` names him as the seller, and the sale may be booked for the wrong one. He sees his own rows, which are none until he is corrected, and nothing of the other seller.
- **Own rows go before `payment.view`.** A member of staff who sells sees his own money on his order page. The other sellers are still named to him, because he may read them.
- **The store picks the seller and not the handler.** One pure function checks the reader before the lines, for both stores, and no caller can forget it.
- **A fold in Go and not in SQL.** The grouping of `ListEntries` in SQL cannot be shared with the twin. The random test compares the result with the wallet, so a difference between the two shows.
- **An order that is paid and not credited is NOT_FOUND, for staff too.** `payment` does not know its seller then, and the contract wants one answer for everything it cannot show. It lasts as long as the event is on its way.
- **`tellLoose` reads the row again and takes nothing from its caller.** Three callers know different parts of it, and the read costs one statement in a rare transaction.
- **The version rises for the transfers of undos too.** A condition would save nothing.
