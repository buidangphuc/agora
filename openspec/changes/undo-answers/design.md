## Context

`P` = `contexts/payment/payment/internal`. DDL, messages, codes, keys and the package `books` are in the design of `payment-answers-contract`. Today:

- `P/payment/undo.go:22` sends NONE to the void, cash to `ReverseCodShare` (nothing at all when xu and voucher are 0), the rest to `ApplyRefund`, which cuts (`P/store/refund.go:121`) and computes the xu again from its own sum (`:300`).
- `P/store/clawback.go:53` takes voucher and commission as targets less what was taken before, so they depend on the undos booked so far.
- `P/settlement/handler.go:299` parks a business fault; `ErrRefundAboveReceipt` is even retried for 25 seconds.

## Types (`P/store/undo.go`)

```go
type Undo struct {
	books.Undo
	ReturnID        string
	Seq             int32
	Asked           int64
	DecidedAt       time.Time
}

type UndoAsked struct {
	Undo      Undo
	Invalid   bool                   // the handler found parts that do not fit
	Repeated  bool                   // UndoMoneyRepeated
	CashState orderv1.UndoMoneyState // CASH_DONE and CASH_CLOSED count, everything else is ignored
}

type UndoAnswer struct {
	UndoID, OrderID                        string
	Version                                int32
	State                                  paymentv1.UndoBookingState
	Code                                   paymentv1.UndoRefusal
	Transfer                               paymentv1.UndoTransferState
	CommissionBack, SellerNet, LateMoney   int64
	CashDone                               bool
	ChangedAt                              time.Time
}

type AnswerFn func(UndoAnswer) (outbox.Row, error) // fills events.BuildUndoMoneyChanged of the contract change, event id uuid

var ErrUndoDiffers = errors.New("a booked undo came again with other parts")

func (s *PostgresSettlementLedger) BookUndo(ctx context.Context, in UndoAsked) (UndoAnswer, error)
func (s *PostgresSettlementLedger) MoveUndoCash(ctx context.Context, undoID string, state orderv1.UndoMoneyState) error
```

`NewPostgresSettlementLedger` takes the outbox store and the `AnswerFn` as required arguments, so that a wiring without answers does not compile.

## Which event does what

| Event | Call |
|---|---|
| `UndoDecided` | `BookUndo` |
| `UndoMoneyRepeated` | `BookUndo` with `Repeated` and the state of the cash |
| `UndoProgressed` with CASH_DONE or CASH_CLOSED | `MoveUndoCash`; every other state is acknowledged |
| `OrderPaidEvent`, `OrderCompleted` | the credit, with the batches of the undos that came first |
| `OrderPlaced` of an order that needs no payment | `SettleFreeOrder`, which looks for a cancel first (below) |

A record that does not decode, or an undo without undo id or order id, is `Permanent` and parked: there is nothing to answer to. `order` still sees it, the undo stays WAITING and raises its alert.

`invalidUndo` (from `impossibleUndo` and `impossibleGoodwill`) gives `INVALID_UNDO` for: no seller; a negative part; parts that do not add up; `platform_voucher_goods > platform_voucher`; more goods undone than paid, or less than this undo takes; `before_value + value > order_value`; an id that does not fit its kind; a kind and channel that do not fit; a goodwill refund of value 0; a cash undo without a return id; an unknown bearer.
AGORA is a bearer like the seller, for every kind and channel. The actor and the asked value are not checked.

## Booking, one transaction

| Step | What |
|---|---|
| 1 | Order lock: `pg_advisory_xact_lock(hashtextextended('payment_order:' || order_id, 0))` |
| 2 | The row of the undo. BOOKED with the same parts: store the cash state if it is new (as `MoveUndoCash`), answer with the version that the row has then, commit. BOOKED with other parts: `ErrUndoDiffers`, permanent, one ERROR line, no answer and no change: a true booking is never overwritten. REFUSED or none: go on |
| 3 | Invalid: refuse |
| 4 | By channel, below |
| 5 | Insert the row BOOKED, or update the REFUSED one with the parts of this event |
| 6 | Is the order credited? PROVIDER: the batch `sale:<order_id>` exists. SELLER_CASH: `cod_sales` has the order, with or without a batch. Then: seller lock, batches, `commission_back`, `seller_net` |
| 7 | CANCEL, channel NONE, borne by AGORA: seller lock and the compensation of `goods + voucher_goods`. It needs no sale: a cash parcel that was lost never was one |
| 8 | Version (1, or one more than the REFUSED row), answer into the outbox, commit |

**PROVIDER.** Lock the settled payment of the order (`SELECT ... FOR UPDATE`, statuses from one Go set). None: `NO_SETTLED_PAYMENT`. Its value is not `order_value`, or the credited seller is another one: `SALE_MISMATCH`. `money > amount - refunded_amount` or `xu > xu_amount - refunded_xu`: `ABOVE_PAYMENT`.
`money > 0`: request the transfer with the undo id; a missing receipt or one that does not cover it: `ABOVE_RECEIPT`. Then add money and xu to the payment. Status: REFUNDED when the refunded value reaches the value and either the value is above 0 or the undo is a cancel or closes the goods; PARTIALLY_REFUNDED when something is refunded; else unchanged. `transfer_state` is ON_THE_WAY, or NOTHING_TO_SEND for money 0.
`provider_reference` of the payment is no longer overwritten with `REFUND:<reason>`.

**SELLER_CASH.** No payment, no transfer, `transfer_state` empty: the cash belongs to `order`. Booked also when xu and voucher are 0.

**NONE.** Lock the latest payment of the order, if there is one.

| Payment | Then |
|---|---|
| none, or PENDING or FAILED | void it (CANCELLED); NOT_COLLECTED, or NOTHING_TO_SEND for money 0 |
| CANCELLED, and an `unmatched_money` row ORDER_CANCELLED of it exists | the first one by `created_at, id` is the late money: `transfer_id` = its transfer, `late_money` = its amount, the state from the transfer, whose row is locked |
| CANCELLED, no such row | as the first line |
| PAID (it settled while the order was cancelled) | everything goes back: transfer with the undo id, `late_money` = amount, payment REFUNDED with all money and xu, ON_THE_WAY; for an amount of 0 NOTHING_TO_SEND |
| REFUNDED | only after a change by hand: NOT_COLLECTED, no second refund |

**`payment_id`.** PROVIDER: the locked payment. NONE: empty in the first and the third line, although the payment was locked and closed: nothing goes back from it. In the second and the fourth line, where something goes back, it is that payment, also for an amount of 0 with xu. The last line leaves it empty. A receipt that comes later sets it together with the late money (`transfer-answers`).
A payment that is PAID without a receipt gives `ABOVE_RECEIPT` here too when its amount is above 0.

No sale exists for such an order, so no batch either. `VoidCancelledOrder` in `P/payment/payment.go:192` (a buyer pays an order that `order` calls cancelled) only voids an open payment from now on: the undo that is on its way books late money.

**A refusal** writes the row REFUSED with the code and whatever parts came, rolls nothing else back because nothing was written before it, answers, logs ERROR with undo id and code, and commits. `requestProviderRefund` checks before it inserts, so `ABOVE_RECEIPT` leaves no trace either.

**An undo that is wrong itself.** The stored body never changes, so a refusal that comes from a fault in `order` (INVALID_UNDO, or parts above the payment) stays one with every retry. `payment` books whatever body comes next under the same id, because a refused row has booked nothing: the repair is a new body from `order` (`order-reads-answers`, "An undo that is wrong itself").

A database or network error is not a refusal: the record is retried for 25 seconds and then parked; the next question of `order` heals it.

## A free order that is placed after its cancel

An order of 0 dong gets its PAID payment from `OrderPlaced`. When that record was parked and is sent again after the unpaid cancel was booked, today a payment with the xu would stay PAID for ever: the booked undo is only answered, and there is no receipt that would find the order cancelled.
`CreatePaidTx` therefore takes the order lock and reads `payment_undos` for `cancel:<order_id>`. BOOKED with the channel NONE: it creates nothing, writes no `PaymentSettled`, and the record is acknowledged with an INFO line. `order` gave the xu back with the undo. In the other order of arrival the undo finds the PAID payment and closes it, as the table above says.
A payment of money needs no such look: `StartPayment` asks `order` for the status, and a receipt of a cancelled order is late money.

## Batches of an undo (`P/store/undo_ledger.go`)

`bookBatches(sale, undos in seq order, u)` runs for a credited order, also when the batch of the sale or of the undo is empty: a cash order without xu and voucher has neither, and steps 3 and 4 still count. `ended(u)` = another booked undo of the order with `EndsOrder()`.

1. `u.Batch(C)` with C = the COMMISSION entry of the sale, 0 for cash. `commission_back` is `u.CommissionBack(C)`.
2. AGORA: `u.Compensation(-SELLER entry of step 1)`, unless a goodwill refund whose order has `ended`.
3. AGORA, SELLER_CASH, `cash_state` CASH_DONE: `u.CompensationCash()`, with the same exception.
4. `u.EndsOrder()` and not `ended(u)`, because a cancel of an order that is already fully undone ends it a second time: `paid` = -(sum of COMPENSATION over the goodwill undos of the order); when it is above 0, `u.CompensationBack(paid)`.
5. `seller_net` of an undo = the sum of the SELLER entries of the batches with `reference_id = undo_id`.

**The order of booking does not matter.** Steps 1 and 5 use the event of the undo only. If the undo that ended the order is booked before a goodwill refund of Agora, steps 2 and 3 pay nothing; if after, step 4 takes the sum back. Both leave the seller the same.
"Ends the whole order" is: borne by the seller, nothing of the value is left, and all goods are undone. A goodwill refund of the last shipping of goods that vouchers paid does not end it, the buyer keeps the goods.
A compensation of a cancel or a return is never taken back.

**The credit.** `CreditSettlement` and `CreditCodShare`: order lock; payment row (online); `payment_undos` of the order `FOR UPDATE` by seq; seller lock; the `cod_sales` row (cash); `Sale.Batch()`. When the order was credited by this call, steps 1 to 5 for each BOOKED undo by seq. "By this call" means that the batch was written now (online) or that the `cod_sales` row was inserted now (cash). Every undo whose `commission_back` or `seller_net` changed gets the next version and an answer.
The credit is still `value of the payment + platform discount` and the commission `CommissionAmount(items - shop discount, rate)`. `EventTotal` differs: logged as today.

**A repeated `OrderPaidEvent`** finds the batch `sale:<order_id>` right after the order lock and ends there, before a commission is computed. The rate is a setting: with another rate than at the first time the same event would give other lines, and `books.Write` would call them a conflict. The stored batch and its rate stay. Another seller than the one of the batch is `ErrBatchConflict`, which is `Permanent`, as is every conflict of the credit.

No breakdown in the event: `Permanent`; the interface `BreakdownApplier`, `CreditSettlement` without a breakdown and the counter `payment_commission_skipped` go.

`MoveUndoCash`: order lock, the row. None: acknowledged, the repeat carries the state. REFUSED: store the state. BOOKED: store it once (a final state never changes). For an undo borne by AGORA and CASH_DONE: step 3 when the order is credited, then always the next version and an answer with `cash_done`, also when no money moved, because `order` asks until it reads that (`order-reads-answers`). An order that is not credited yet gets the cash part with its credit.
Every answer has `cash_done` = the stored state is CASH_DONE.

## Lock order

Order lock, payment rows, receipt, transfer, undo rows, seller lock. Each path takes a subset in this order:

| Path | Takes |
|---|---|
| `BookUndo` | order, payment, receipt, transfer, undo, seller |
| `SettleFreeOrder` | order, payment (new) |
| Credits | order, payment, undos, seller |
| `MoveUndoCash` | order, undo, seller |
| `SettleReceipt` (`transfer-answers`) | payments of the attempt, receipt, transfer (new), undo |
| Sweep, staff (`transfer-answers`) | transfer, undo |
| Payout, fee, release | seller |

`BookUndo` reads the row of the undo in step 2 without a lock. That is safe for the booking: only `BookUndo` changes state, code and parts, and it holds the order lock. The write of step 5 to 8 is an UPDATE by id, which waits for a sweep that holds the row and adds to its version.

## Races

| Race | What decides |
|---|---|
| The same undo twice, or a decision and its repeat at once | the order lock; the second is answered with the present version |
| Undo against the credit of its sale | the order lock. Undo first: the credit brings its batches. Credit first: the undo writes them |
| Two undos of one order | the order lock; each has its own parts, so the order does not matter |
| Unpaid cancel against a settlement | the payment row. Settlement first: the undo sends all of it back. Void first: `transfer-answers` |
| Unpaid cancel against `OrderPlaced` of a free order | the order lock. Cancel first: no payment is created. Placement first: the undo closes it |
| `OrderPaidEvent` again after the rate changed | the stored batch; nothing is computed |
| CASH_DONE before the undo is booked | stored with the refused row, or carried by the repeat |
| CASH_DONE against the undo that ends the order | the order lock; the end state is the same |
| Payout against an undo | the seller lock: the payout is refused, or the balance goes below 0 as today |
| CASH_DONE before `OrderCompleted` of a cash order | stored; the credit pays the cash part |
| Refund of two orders of one receipt | the receipt row |

## Worked numbers

The order of plan section 7: G 477000, S 30000, F 32000, P 50000, X 37000, T 392000, C 22350. The rows are cumulative.

| Case | Answer | Seller after it |
|---|---|---|
| credited | - | +456650 |
| return of 82396 (`goods_undone` 82396) | BOOKED, ON_THE_WAY, commission back 4638, net -88135 | 368515 |
| goodwill of 20000 | commission back 1126, net -21393 | 347122 |
| return of the rest with shipping | commission back 16586, net -347122 | **0** |
| the goodwill is refused, the return of the rest is booked, then the goodwill | the same three nets; the payment reads PARTIALLY_REFUNDED until the goodwill is booked | 21393, then **0** |
| cancel of the untouched order | net -456650 | **0** |

| Borne by Agora | Batches | Seller |
|---|---|---|
| goodwill of 20000 on the untouched order | -21393, compensation +21393; `seller_net` 0 | 456650 |
| then the cancel by the buyer | -435257, taken back -21393 | **0** |
| or then a parcel lost by delivery (CANCEL, AGORA) | -435257, compensation +435257 | 456650 |
| a parcel lost, no earlier undo | -456650, compensation +456650 | 456650 |
| the same after logistics wave 3, when the fee of 32000 no longer goes to the seller | -424650, compensation +424650 | 424650 = G - S - C |
| the same order by cash, parcel lost (NONE, never credited) | compensation 397000 + 50000 | 447000 = G - S |
| cash order, completed, goodwill of 20000 | undo -4242, compensation +4242; at CASH_DONE +18276 | 87000 in the wallet and 18276 for the cash he gave |
| then a cash return of the rest | undo -82758, taken back -22518 | **0** in the wallet; the cash of the sale went back to the buyer |
| cash order of 100000 without xu and voucher, completed, goodwill of 20000 | no batch for the sale and the undo; at CASH_DONE +20000 | 20000 for the cash he gave |
| then a cash return of the rest, 80000 | no batch for the undo; taken back -20000 | **0** |
| the same, but the return is booked before CASH_DONE of the goodwill | nothing at CASH_DONE | **0** |

An order of goods 100000, shipping 30000, voucher 130000 (V = 0, credit 125000): the cancel has value 0, books SELLER -125000, COMMISSION -5000, VOUCHER_COST +130000, answers BOOKED with NOTHING_TO_SEND, and the seller ends at **0**.
With a voucher of 100000 and a goodwill refund of the whole shipping of 30000 the payment reads REFUNDED; a later cancel by delivery has value 0 and takes 100000 of voucher back with 5000 commission: today nothing would be booked.

## Reads that change their source

- `GetPayment.refunds`: the BOOKED undos with a `payment_id`, by `created_at`. Source by kind (CANCEL and NONE: ORDER_CANCEL, RETURN, GOODWILL: SELLER_OR_ADMIN), `source_id` as today, `reason` the same three words, requested = asked value, or the value for a cancel, `amount` = money for PROVIDER and late money for NONE, `provider_status` from the transfer. A refused undo is not a refund and is not listed. A cancel that only closed an open payment has no `payment_id`, so its buyer reads no refund of money that he never paid.
- `ListProviderRefunds`: order and payment through `payment_undos.transfer_id` in the place of `payment_refunds`. Only the join changes here; the rest of that file belongs to `transfer-answers`.

## Codes

`PaymentStatus` and `PaymentMethod` of `P/store` become names for the enums of the contract. Sets live once: `settledPayments`, `voidablePayments`. They reach SQL as parameters. The words of attempts, receipts and transfers follow in `transfer-answers`.

## What goes

With the last caller: `ApplyRefund`, `RefundRequest`, `RefundMode`, `RefundSums`, `UndoSums`, `RefundEntries`, `refundTargets`, `Refund.Closes`, `ReverseCodShare`, `RefundCancelledOrder`, `CreditSettlement` without a breakdown; from the files of the wallet `insertLedgerOnce`, `entryByReference`, the four `Append*` functions and `CreditWallet`, `LedgerEntry` with its type names; in the in-memory stores `refundIndex`, `appendOnceLocked`, `byReferenceLocked`, `orderOfPayment`. The old tables stay until `old-books-removal`; nothing in the service names them after this change.

## e2e

| File | Change |
|---|---|
| `step_definitions/plp_steps.py`, `psc_steps.py` | the inserts and deletes in `wallet_ledger` go with the scenarios of the store rules, which are Go tests; the reference of the credit is the order |
| `features/payment/{plp_settlement_credit,plp_refund_deduction,psc_commission,cumulative_refunds}.feature` | words of the reference; amounts stay |
| `features/payment/undo_answers.feature` (new) | `Undo answers: Agora bears a refund and the seller keeps his money`: staff refund with Agora as the bearer, the buyer's payment shows the refund, the seller's wallet has the deduction and the compensation, and the balance is unchanged. No lower test sees `order`, `payment` and the wallet page together |

## Decisions

- **Answers go through the present outbox** with a new uuid for every message. A fixed id would be dropped in silence by `ON CONFLICT (event_id) DO NOTHING` while the first row is kept.
- **A repeat of a refused undo always raises the version**, also when it is refused with the same code; else `order`, which went back to WAITING, would drop the answer as old and wait for ever.
- **`order_value` must equal the value of the payment.** Parts of another total never close, and nobody would notice before the last undo.
- **The compensation is what the undo cost the seller, shipping included, until logistics takes the fee out of his credit** (rule 8 of the plan). See the questions to the owner.
- **The in-memory store stays.** It keeps maps and calls `books`; `TestAnySeriesBooksTheSameInBothStores` compares it with Postgres, now with refusals, retries, bearers and cash states, and runs the comparison of `undo-reconciliation` after every step. The random orders are cash in one case of three, and a third of those has neither xu nor a voucher.
- **The seam is tested on what `order` wrote down.** `payment` cannot import the calculation of `order` (`internal`), so `order_seam_test.go` books the series of `contracts/testdata/undo-series.json`, in the order of their decision and shuffled, with the credit at every place.
