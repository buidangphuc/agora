## Why

`order` has to tell `payment` one thing for every way a sale is taken back: the decided parts (ADR-0029). Today a cancel, an online return and a cash return travel in three events
that carry an amount and leave the split to the reader. Buyer and seller also have no message for the cash of a cash-on-delivery return. This is the contract part of step M2 of
`plans/money-flows/plan.md`. It is additive and goes first, so that `payment` can read before `order` writes.

## What Changes

- New event message `UndoDecided` with the enums `UndoKind`, `UndoActor`, `UndoChannel` and `UndoMoneyState`.
- New return status `RETURN_STATUS_REFUND_DECIDED = 6`. It will replace `REFUNDED` and `SETTLED_OUTSIDE`; both stay until the end of `undo-record`.
- New RPCs `DecideReturn`, `ReportCashPaid`, `ConfirmCashReceived` and `CloseCashClaim`. They answer `UNIMPLEMENTED` until `undo-record`.
- New field `OrderReturn.money_state = 17`.
- The web contract has a text for the new status, and one text table per reader for the cash states.

## Capabilities

### New Capabilities
- `undo-contract`: the messages by which a decided undo and the cash of a return travel.

### Modified Capabilities

None.

## Impact

`contracts/platform/order/v1/order.proto`, its descriptor tests, `contracts/README.md`, `packages/web/contract/src/views/orders.ts`. No migration, no setting, no producer and no
consumer yet.

## Non-goals

- Lines of an undo, fault, bearer, booking state and the answers of `payment` (steps M3 to M8). Each is a later additive field.
- Removing `UpdateReturnStatus`, `REFUNDED` or `SETTLED_OUTSIDE`. The last task of `undo-record` does it.

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- No existing field, value or RPC changes its name, number or type.

## Data classification

personal data: ids of buyer and seller in `UndoDecided`, as in `ReturnRefunded` and `OrderCancelled` today. No contact data, no address and no typed text: the note of the buyer
and the note of staff are not in the event.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Money of an order | Tampering: a client sends an amount with a decision | No request message of a decision or of the cash carries an amount |
| Note of the buyer | Information disclosure: typed text reaches every reader of `order.events` | `UndoDecided` carries the reason code only |

## Rollout and rollback

Merge before `undo-booking` and `undo-record`. Rollback is the previous version: nothing uses the messages.
