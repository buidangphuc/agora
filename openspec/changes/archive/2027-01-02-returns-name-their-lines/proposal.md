## Why

`order` decides a return by an amount. It builds one invented line with the value of the whole order, splits the amount into goods first and shipping second, and gives the shipping fee back whatever the reason is. A buyer can claim one unit twice as long as other goods have value left, a full return out of a change of mind costs the seller the delivery, and returned goods never go back on sale.
`undocalc` has known lines since step M1. Step M6 of `plans/money-flows/plan.md` makes `order` use them.

initiative: money-flows

## What Changes

- Every line of an order keeps what was paid for it, fixed at placement, and the reservation that holds its stock.
- **BREAKING** A return of goods names lines and units and no amount. A claim without goods names an amount. Each needs a reason that fits and a request key; a repeat answers the stored claim.
- Under the lock of the order row, units in open claims and in undos never pass the quantity of a line.
- **BREAKING** The shipping fee comes back with a return of goods only when every unit of the order counts as undone after it, and the fault is not the buyer's or a ruling decides it. A claim without goods never gives it; staff give it as goodwill.
- **BREAKING** After a claim without goods that is pending, approved or decided, a return of goods on the same order is refused with `CLAIMED_WITHOUT_GOODS`.
- `all_goods_undone` counts units, or the goods paid, in one place of the calculation.
- A rejected return on a cash order holds its goods from a goodwill refund and no longer the shipping fee. A ruling on a rejected return waits while open claims hold all the goods that are left.
- Open claims reserve their value from every new claim and every goodwill refund. Whichever of two claims is decided first, the sum is the same, except when two returns with different faults take the last units.
- The quote takes the same claim as the request and answers the units that are left for each line and whether a return of goods is blocked.
- `RecordGoodsBack`: the seller says what can be sold again. The units go to `listing` once, by a mark and a sweep.
- The events carry the returned lines. The nightly comparison of stock knows the returned units.

## Capabilities

### New Capabilities

- `goods-back`: what happens to the stock of a decided return.

### Modified Capabilities

- `undo-calculation`, `undo-record`, `return-refund-settlement`, `order-dispute-refund`, `undo-stages`, `undo-contract`: a claim by lines, its value, its cap and its quote.
- `goodwill-refunds`: what a rejected return still holds.
- `order-receipt-completion`, `order-bundle-checkout`, `xu-refunds`: the same claim in their words.
- `order-listing-sales`: when the goods of an order count as refunded.
- `stock-reconciliation`, `order-upstream-principals`, `order-service-runtime`, `edge-route-policy`: the units that come back.
- `undo-booking`: a full return without the shipping fee does not end the order for the books.

## Impact

`contexts/ordering/order`, migration `0013_return_lines` of `order_db`, `packages/go/pkg/undocalc`, `edge/gateway` (one route), `contracts/testdata/{undo-vectors,undo-series,refusal-reasons}.json`, two alert files, two runbooks. `payment` gets one test and no code.

## Non-goals

- Dispute holds, an awarded part, `CanEscalate`, `OrderReturnsClosed` and the release rule (M7). A ruling keeps giving the whole claim.
- The settlement card, payouts and every production file of `contexts/payment` (M8).
- Analytics by line and a sold count by unit. `analytics` keeps reading the sums of the event; the design of `return-lines-contract` names what that means for the stock report of the seller.
- Goods on the way back and a claim that closes when nothing was sent (logistics wave 3).
- A timer or a reminder for the seller's answer about the stock.

## Non-functional requirements

- The list of an order and a page of a queue keep a fixed number of queries.
- No call to another service inside a transaction. `listing` gets at most 2 seconds of the seller's call.
- A claim, a decision and an answer about the stock take the lock of one order; no lock order of today changes.
- Every new state word in SQL is a literal, so the partial index of the sweep is used.

## Data classification

personal data: the note of the buyer, as today. Order lines tell what a person bought; `ListOrderUndos` names titles only to the parties and staff with `return.view`. Logs hold ids of orders, returns and undos, and no id of a person and no note.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of a seller | Tampering: a buyer claims a dear line of another order, or a unit twice in two requests at once | Each line is looked up in the locked order; the rule for units runs under that lock, and a test sends eight at once |
| Money of a seller | Repudiation: a repeat after a lost answer makes a second claim | The request key is unique per order, in the database too |
| Shipping fee | Tampering: a buyer picks "defective" to get it back | `ListOrderUndos` names the fee beside the amount, so the seller reads reason and fee before he approves, also when the timer decides the refund later. He can reject with NOT_AS_CLAIMED until then |
| Money of a seller | Tampering: a buyer gets money for a unit that he keeps and then returns the same unit | No return of goods is accepted after a claim without goods; the check runs under the lock of the order, and a test sends both at once |
| Stock | Elevation of privilege: a buyer or another seller reports goods back | Only the seller of the order; checked before the state is read |
| What a person bought | Information disclosure: staff without `return.view` read titles | The list leaves titles out for them; a test walks every reader |
| Service | Denial of service: a request with thousands of lines | At most 200 lines, each once and known to the order, before the lock is taken |

## Rollout and rollback

After `listing` and `notification`, before the apps. The older form of the buyer sends only an amount and is refused until the buyer app is out. The migration fills the new columns of present orders and turns open claims without lines into claims without goods, so no data has to be reset. A fault is fixed forward; the down migration drops the new tables and columns.
