## Why

`payment` splits every refund itself and by the whole value of the order, because it does not know which part was goods. So a refund of shipping gives commission back that shipping
never paid, and a return online and in cash take different voucher shares. `order` will send the decided parts (`UndoDecided`, change `undo-contract`). This change lets `payment`
read them before `order` writes them. It is the first half of step M2 of `plans/money-flows/plan.md` (ADR-0029).

## What Changes

- `payment` reads `UndoDecided` and books it under the refund key of today, in its present tables. The older event with the same key becomes a replay, in either order.
- Voucher and commission of such a refund follow the goods. Direct refunds, still decided in `payment` until M3, keep the old basis; the next undo closes the difference.
- The nightly rule `refund_entry` computes the same expectation.
- Nothing changes for the events that `order` sends today.

## Capabilities

### New Capabilities
- `undo-booking`: how `payment` books an undo that `order` decided.

### Modified Capabilities
- `seller-commission`: the commission of an undo goes back by goods.
- `seller-refund-deduction`: the voucher share of an undo is the one of the event.
- `cod-platform-share`: a reversal comes from either event.
- `payment-service-runtime`: the consumer handles one more event type.
- `money-reconciliation`: rule `refund_entry` knows both ways; two rules no longer name a status of `order`.

## Impact

`contexts/payment/payment` (`settlement`, `payment`, `store`, `store/fake`, `reconcile`), `contexts/payment/migrations/payment/0004_undo_parts`, `contracts/event_types_contract_test.go`,
`docs/runbooks/reconciliation.md`, `docs/architecture/DATA_ARCHITECTURE.md`. No new topic, consumer group, setting or call between services.

## Non-goals

- `payment_undos`, the balanced ledger, answers to `order`, refusing instead of applying less, repeats (M4). Until then `payment` still takes what is left when `order` asks for more.
- Direct refunds and `RefundPayment` (M3). `PaymentRefunded` stays as it is; `promotion` still returns the xu from it.
- Debt of a cash undo before the completion of its order (M4).

## Non-functional requirements

- One transaction and the present lock order: payment row, then seller lock.
- An `UndoDecided` that arrives twice, late or with the older event changes nothing more.
- Without a direct refund the entries are exactly the parts of the event. With one, the sum after the undo is exactly the sum of the event, unless `order` had not seen the direct refund; then the sums are the ones it would have named, except for the shipping part of a voucher above the goods due, which the next refund takes back.
- Integer arithmetic only.

## Data classification

personal data: ids of order, seller and return in `payment_refunds` and the ledger, as today. No new kind of data. The buyer id of the event is neither stored nor logged.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Buyer's money | Tampering: two events refund twice | One row per refund key under the payment row lock |
| Platform money | Tampering: an event asks for more than was paid | The value is cut to what is left of the payment; the CHECK constraints of `payment_transactions` stay |
| Seller wallet | Tampering: parts that do not fit the value | The event is parked unless value = money + xu = goods + shipping |
| Consumer | Denial of service: one bad event stops the partition | A bad event is permanent and parked; the next one is handled |

## Rollout and rollback

After `undo-contract`, before `undo-record`. The migration adds nullable columns and works with the previous version of `payment`.
Rollback before `undo-record` is released: the previous version. After it, `payment` must not go back alone, because the older events would then be split by value; nothing is
lost, but amounts differ by some hundred VND.
