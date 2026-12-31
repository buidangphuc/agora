## Why

`order` will decide refunds that sellers and staff make (goodwill), and it will give a used voucher back when an order ends before delivery (decision D1). Today `payment` parks a goodwill undo as impossible, and `promotion`
refuses to release a voucher that was used. Both have to learn it before `order` asks for it, or a refund is lost in a dead-letter topic and a voucher mark is cleared without effect. Step M3 of `plans/money-flows/plan.md`,
findings 2 and 8.

## What Changes

- `payment` books an `UndoDecided` of kind GOODWILL: through the provider as a refund `rpc:<refund_id>`, in cash as a reversal of the platform share.
- A goodwill refund that finds nothing left is recorded with 0 instead of failing on every retry. A refund key that belongs to another refund is parked.
- The nightly check finds a goodwill refund that `payment` never booked.
- A refund that completes a payment no longer takes the voucher and the commission of the goods back when vouchers paid all goods and the buyer keeps them.
- `promotion` gives the use of a voucher back when its committed hold is released.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `undo-booking`: the goodwill refund.
- `voucher-reservation-integrity`: a release undoes a commit.
- `money-reconciliation`: rule `return_refund` compares by the id of the undo.

## Impact

`contexts/payment/payment` (`settlement`, `payment`, `reconcile`, `store/fake`), `contexts/payment/migrations/payment/0005_goodwill_refunds`, `contexts/growth/promotion` (`store/reservation.go`, its fake),
`contexts/growth/migrations/promotion/0004_voucher_used_check`, the comment of `ReleaseReservation` in `promotion.proto`. No new topic, setting or call between services.

## Non-goals

- Refusing instead of applying less, answers to `order`, `payment_undos`, the balanced ledger, a compensation by Agora (M4).
- Removing the older events, `RefundPayment`, `PaymentRefunded` and the xu consumer of `promotion` (`one-decider-removal`).
- Answering the stored result of a repeated `ReturnXu` and the xu that expired (M5, which shows them).

## Non-functional requirements

- Every write stays one transaction with the present lock order: payment row, then seller; reservation row, then voucher row.
- An event that comes twice or late changes nothing more and never blocks the partition.
- `vouchers.used` never goes below 0, which a CHECK keeps.
- Both services run unchanged with the `order` of `one-decider-contract`.

## Data classification

personal data: ids of order, seller and return, as today. No new kind of data. The note of a goodwill refund does not reach `payment`.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Buyer's money | Tampering: a goodwill refund is booked twice, by the event and by a repeat | One row per refund key under the payment row lock |
| Platform money | Tampering: an event with an id of another kind moves money under a foreign key | The id must be `rpc:` and a valid refund id, else the event is parked |
| Voucher quota | Elevation of privilege: somebody gives himself a used voucher back | `ReleaseReservation` stays open to a service with `promotion.reserve` only and is not routed at the gateway |
| Voucher quota | Tampering: a repeated release lowers the count twice | The count falls only with the change from committed to released, in one transaction |

## Rollout and rollback

After `one-decider-contract`, whose `order` must be running, because the nightly check compares by the `undo_id` that it sends. Before `goodwill-refund`. Both migrations work with the previous version of their service. Rollback before `goodwill-refund` is released: the previous versions. After it, `payment` must not go
back alone, because it would park every goodwill refund.
