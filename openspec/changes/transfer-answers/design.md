## Context

`P` = `contexts/payment/payment/internal`. `payment_undos`, the messages and `AnswerFn` are in the designs of `payment-answers-contract` and `undo-answers`. After `undo-answers` every undo is booked and answered, with ON_THE_WAY for a transfer that it started. Nothing tells `order` what became of it: `P/store/provider_refund.go:142-198` moves a transfer with single statements, outside a transaction, and `P/store/receipt.go` sends late money back without a word on the undo.

`NewPgAttemptStore` takes the outbox store and the `AnswerFn` as required arguments, so that a wiring without answers does not compile.

## The transfer and its answer

`SaveRefundTry` and `DecideProviderRefund` become transactions:

1. `UPDATE provider_refunds ... WHERE id = $1 AND status = ANY(...)`. 0 rows: end, no answer.
2. `SELECT ... FROM payment_undos WHERE transfer_id = $1 FOR UPDATE`. None: end (money without an undo).
3. The state from the table below. Changed: `transfer_state`, version, answer.

| Transfer | Undo |
|---|---|
| REQUESTED, SENT | ON_THE_WAY |
| SUCCEEDED | PAID, or PAID_BY_HAND with `paid_by_hand` |
| FAILED | STUCK |

RETRY moves FAILED to SENT: ON_THE_WAY. A refused PAID_BY_HAND (`REFUND_ALREADY_PAID`) also moves FAILED to SENT, and commits that with its answer before it returns the error. A try that fails below the tenth changes nothing for the undo.
`SettleReceipt` writes late money of a cancelled order as today, and in the same transaction, for each such row: the undo `cancel:<order_id>` `FOR UPDATE`; when it is BOOKED, has the channel NONE and no transfer yet, it gets `payment_id` (the transaction of the row), `transfer_id`, `late_money`, ON_THE_WAY, the next version and an answer. A second receipt has no undo and stays money that fits no order.

PAID_BY_HAND needs `bank_reference`: 1 to 64 characters after trimming, else `INVALID_ARGUMENT`. Audit `payment.refund_resolve` gets the metadata `has_bank_reference`. The admin dialog has the field "Mã giao dịch ngân hàng", required for this choice, and the list shows it. A new migration of this change, with up and down, adds `CONSTRAINT provider_refunds_by_hand_check CHECK (NOT paid_by_hand OR bank_reference <> '') NOT VALID` to `provider_refunds`; it is `NOT VALID` because `dev` may hold refunds that were paid by hand without a reference.

The payment stays CANCELLED with a refunded amount of 0: this money goes back as money that fits no order, not as a refund of the payment. `GetPayment` lists it through the undo.

The sweep reports a transfer that no undo knows yet (late money before its cancel was read) to nobody; the booking of the cancel reads its state then.

## Lock order

The one of `undo-answers`: order lock, payment rows, receipt, transfer, undo rows, seller lock. `SettleReceipt` takes the payments of the attempt, the receipt, the new transfer and the undo; the sweep and staff take the transfer and the undo. None of them takes the order lock or the seller lock.
The booking of an undo writes its row by id, so it waits for a sweep that holds the row, and adds to the version of the sweep.

## Races

| Race | What decides |
|---|---|
| Unpaid cancel against a receipt | the payment row. Void first: the receipt finds CANCELLED and reports late money on the undo. Settlement first: the undo sends all of it back (`undo-answers`) |
| Receipt before the undo of the cancel | `SettleReceipt` finds no undo; the undo finds the row of the money |
| Sweep finishes a transfer while the undo that owns it is being booked | the transfer row: a new transfer is not visible before the commit; an older one is locked by the undo. The sweep looks for the undo after its own UPDATE, so it sees it |
| Retry by staff against the sweep | the status in the WHERE of both |
| Two receipts of one cancelled order at once | the payment row; the first one is on the undo, the second fits no order |

## Worked numbers

| Case | Undo | Payment |
|---|---|---|
| order of 392000 dong and 37000 xu, cancelled unpaid | NONE, NOT_COLLECTED, version 1, no payment | CANCELLED, refunded 0; `GetPayment` lists no refund |
| 392000 arrive an hour later | version 2: late money 392000, ON_THE_WAY, its payment | CANCELLED, refunded 0; one refund of 392000 is listed |
| the provider confirms | version 3: PAID | the refund reads SUCCEEDED |
| 392000 arrive once more | unchanged | goes back as money that fits no order |

## Claim indexes

The claims pass the open states as parameters, so an index with `WHERE status = ...` cannot serve a generic plan. Migration `0009_claim_indexes` replaces `provider_receipts_open_idx` with `(status, next_try_at)` and `provider_refunds_due_idx` with `(status, next_try_at, id)`. The claim of receipts updates by `ctid`, so that its outer read does not scan the table. `TestTheClaimsReadOnlyTheOpenRows` explains both claims.

## Gauge

`payment.unmatched_refunds_failed` (`marketplace_payment_unmatched_refunds_failed`): FAILED transfers that no undo points to. The others are STUCK undos, which `order` counts. The alert rule is written by `order-reads-answers`.

## Codes

`AttemptStatus`, `UnmatchedReason` and `ProviderRefundStatus` of `P/store` become names for the enums of the contract. The columns that hold upper-case words (`provider_refunds.status`, `payment_attempts.status`, `unmatched_money.reason`, `provider_receipts.status`) keep their texts, through one pair `wordOf` and `parseWord` in `P/store/words.go`: `strings.ToUpper(enumtext.Of(v))`.
A renamed text would touch four CHECKs and the mock provider for no gain. The set `openTransfers` lives once and reaches SQL as a parameter. With this change no SQL of `payment` names a status or a type by hand, and `P/store/sql_words_test.go` is switched on for the whole unit.

## Decisions

- A change of its own after `undo-answers`: it needs only the row of the undo and the function that answers, and the booking is large enough for one builder and one review.
- `payment_id` of an unpaid cancel is set by the money and not by the cancel, so that a buyer never reads a refund of money that he did not pay.
