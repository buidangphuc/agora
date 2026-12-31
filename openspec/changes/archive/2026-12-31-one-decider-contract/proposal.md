## Why

Step M3 of `plans/money-flows/plan.md` makes `order` the only service that decides how much of a sale goes back (ADR-0029). A refund by a seller or by staff is still decided in `payment`, and a request, an approval or a
cash report of a return travels in events that only one kind of reader understands. This is the contract part of the step. It is additive and goes first, so that the other changes of the step can be built side by side.

## What Changes

- New RPC `OrderService.CreateGoodwillRefund`, which will replace `PaymentService.RefundPayment`. It answers `UNIMPLEMENTED` until `goodwill-refund`.
- `UndoDecided` can carry a goodwill refund: `UNDO_KIND_GOODWILL = 3` and `borne_by = 30`.
- New events `ReturnChanged` and `UndoProgressed`, which will replace `ReturnRequested` and `ReturnSettledOutside`.
- `OrderReturnsClosed.all_goods_undone = 4`, `OrderReturn.kind = 18` and `RefundedReturn.undo_id = 3`.
- `order` already fills `RefundedReturn.undo_id` for returns and keeps golden files of `UndoDecided`, which the later changes read.
- The web contract has a text for every kind of return.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `undo-contract`: the goodwill refund, the change of a return, the progress of the cash and the kind of a return.

## Impact

`contracts/platform/order/v1/order.proto` with its descriptor tests, `contracts/README.md`, `contracts/FEATURES.yaml`, `packages/web/contract/src/views/orders.ts`,
`contexts/ordering/order` (`store/order_money.go`, `rpc/order_money.go`, golden files), `edge/gateway/internal/edge/rpc_classification_test.go`. No migration, no setting, no new event is written yet.

## Non-goals

- The stage, its deadline, the version and the lines of the two new events (M4 to M6). Each is a later additive field.
- A choice of Agora as the bearer that has an effect (M4). The value exists, `order` refuses it until then.
- Removing an event or an RPC. `one-decider-removal` does it.

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- No existing field, value or RPC changes its name, number or type.
- No number of the change is in use on `origin/main` or reserved by the logistics branch.

## Data classification

personal data: ids of buyer and seller in the two new events, as in `ReturnRequested` today. The note of a goodwill refund is typed text; it is in the request only, never in an event, a response, a log or an audit entry.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Note of a refund | Information disclosure: typed text reaches every reader of `order.events` | No event has a field for it; `TestTheNewEventsCarryNoTypedText` |
| Address of the buyer | Information disclosure: staff with `payment.refund` but without `order.view` get the order | The response names the undo and its parts and holds no `Order` |

## Rollout and rollback

Merge before the other four changes of the step. Rollback before `undo-executors` is the previous version: nothing uses the messages. After it `order` must keep sending `undo_id`.
