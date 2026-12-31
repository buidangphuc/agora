## Why

`payment` applies `min(asked, left)`, lets a cancel sweep up whatever remains and writes only a warning when its amounts differ from the decision. An event that cannot be booked goes to a dead-letter topic that nobody watches. A voucher or commission of an undo of value 0 waits for a next refund that may never come,
and nobody can bear a refund but the seller. This change lets `payment` book exactly what `order` decided, or refuse with a code, and answer every undo. Step M4 of `plans/money-flows/plan.md`, sections 6.2, 7 and 8, payment findings 1 and 4.

## What Changes

- Every `UndoDecided` with an undo id and an order id gets one row in `payment_undos` and an answer `UndoMoneyChanged`, also when no money moves: cash, an unpaid cancel, a value of 0.
- `payment` books the parts of the event or refuses. It never applies less, and a cancel no longer takes the rest of an undo that was refused.
- A refused undo can be asked again: `UndoMoneyRepeated` checks it from the start. A booked one is answered with its present state.
- Sales, undos and compensations are batches of the balanced ledger. An undo without a credited sale has no batch; the sale brings it.
- Agora can bear an undo: a second batch pays the seller back what it cost him. The cash part follows when the cash is done. A lost cash parcel, which never was a sale, gives him G - S. An undo that ends the whole order at the seller's cost takes earlier goodwill compensations back.
- A free order whose placement is read after its cancel gets no payment any more.
- An `OrderPaidEvent` without its price breakdown is parked. It was credited without voucher and commission, which an exact undo would then take from the seller.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `undo-booking`: exact parts, refusals, answers, compensation.
- `payment-cumulative-refunds`, `seller-refund-deduction`, `seller-commission`, `seller-settlement-credit`, `cod-platform-share`, `xu-settlement`, `xu-refunds`, `unpaid-order-payment`, `return-refund-settlement`, `payment-service-runtime`: the same rules without a cut and with an answer in the place of a dead letter.

## Impact

`contexts/payment/payment/internal`: `settlement/handler.go`, `payment/{undo,settlement,refund,payment,service}.go`, `store/{settlement,cod_share,refund,clawback,commission,payment,outbox}.go`, the join in `store/provider_refund.go`, new `store/{undo,undo_ledger}.go`, `store/fake/{settlement,payment,txwriter}.go`, what is left of the old writers in `store/ledger.go` and `store/fake/ledger.go`,
`rpc/payment.go`, `app/app.go`; `contracts/event_types_contract_test.go`; `e2e`. No migration of its own (0007 is in `payment-answers-contract`), no topic, no setting.

## Non-goals

- `order` reading the answer (`order-reads-answers`), so nothing waits for it yet.
- What becomes of a transfer after its booking, money that comes after an unpaid cancel was booked, and the bank reference (`transfer-answers`).
- Dropping the old tables (`old-books-removal`).
- Closing or replacing an undo that is wrong itself: a fault of `order`, which is repaired with the release that corrects it (`order-reads-answers`).
- Holding cash of a ruling in the wallet, `cash_debts` (M7); payout states, adjustments (M8).
- Checking the actor of an undo: `payment` accepts one it does not know, so that logistics can add DELIVERY.
- Refund reasons as codes (finding 5, M5).

## Non-functional requirements

- One undo is one transaction: payment row, transfer, undo, batches, answer. A crash leaves all or nothing.
- The amounts of an undo do not depend on which other undos are booked, nor on the order of arrival.
- A return by provider of a credited order costs 14 statements (`TestOneUndoStaysWithinItsStatements`); a bearer of Agora and an undo that ends the order add the statements of their batches. Measured on 2026-12-31 with `BookUndo` called for 2000 returns by provider of credited orders, one after another, on a `postgres:16-alpine` test container (OrbStack, Apple M4 Pro): p50 1.9 ms, p95 2.5 ms in two runs, without concurrent load on that database.
- No answer, log line or metric holds a buyer id. A refusal is one ERROR line with undo id and code.

## Data classification

personal data: ids of order, seller and undo in the new event and table.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Buyer's money | Tampering: a repeat or a second consumer sends a refund twice | One row per undo and one transfer per undo id, written in one transaction |
| Agora's money | Elevation of privilege: a seller gets a compensation that nobody granted | The bearer is only read from `order.events`, which staff alone can set there |
| Agora's money | Tampering: a compensation is paid twice, or stays after the seller owes the whole order | Batch keys by undo; the undo that ends the order takes the sum back; a cash part that comes later is not paid |
| Agora's money | Spoofing: a seller reports cash of a refund that Agora bears and never paid it | It is paid only with CASH_DONE: the buyer confirmed, or was silent for 7 days in which he can dispute. Staff choose the bearer, audited |
| Books | Repudiation: a refund is cut in silence | No cut exists any more; a refusal has a code, a row, an answer and an ERROR line |
| Consumer | Denial of service: a bad undo blocks the partition | A refusal is an answer and commits; only an unreadable record is parked |

## Rollout and rollback

One release with the whole step, on reset data of `order_db` and `payment_db` together, or on neither: an undo that `payment` does not know would be booked and sent a second time. `payment` starts before `order`, so that every question finds an answer. No way back across the step (owner, 2026-12-31); faults are fixed forward in `dev`.
