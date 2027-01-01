## Why

Buyer, seller and staff read three different stories about one refund. The buyer's page joins `order` with `payment`, the seller's page says "Đã hoàn" when `payment` has only booked the refund, and the notices are sentences that `notification` writes by itself.
Since step M4 `order` knows every answer of `payment`, so it can say one status. Step M5 "Feedback" of `plans/money-flows/plan.md` makes that status the only one. This is the part that the other changes of the step share. It goes first, so that they can be built side by side.

initiative: money-flows

## What Changes

- `UndoStage`: where a refund, a return or a cancel is, as an enum of `order.proto`, with only the stages that can be reached today.
- `ListOrderUndos`, `QuoteUndo` and `ListUndoWork` with their messages, `UndoAction` and `UndoQueue`. They answer `UNIMPLEMENTED` until `order-tells-the-stage`.
- `UndoDecided`, `ReturnChanged` and `UndoProgressed` carry the stage, its deadline, whether the person who acted is the buyer or the seller, and whether the account of either was erased. `UndoDecided` also says whether this undo closes the goods of the order.
- `ReturnRejectReason`: why a return was refused.
- `NotificationType` MONEY, `NotificationAudience`, the notification codes 100 to 118 and four parameters.
- One table of words for each reader and stage in `packages/web/contract`, one formatter for money and xu, and one mapper of a notice for both inboxes. A stage or a code without a text does not compile.

## Capabilities

### New Capabilities
- `undo-words`: which words people read for a stage, a reason and an amount.
- `notification-contract`: the type, the readers, the codes and the parameters of the notices about money.

### Modified Capabilities
- `typed-app-values`: the notice of a cancel by a parcel promises and does not claim, and the reason of a cancel names no money.
- `undo-contract`: the stage, the three reads, the reason of a rejection, the new fields of the three events, the flag for the goods.

## Impact

`contracts/platform/{order,notification}/v1`, `contracts/{FEATURES.yaml,README.md}`, `packages/web/contract/src/views/{money,undos}.ts` (new), `views/{notifications,cancelReasons}.ts`, `views/labels/{types,vi,en}.ts` and their tests, `contexts/messaging/notification/internal/store/notice_code_pg_test.go` (it counts the parameters of a notice), `edge/gateway/internal/edge/rpc_classification_test.go` (the three RPCs are listed as not routed until `order-tells-the-stage`).
No service changes its behaviour.

## Non-goals

- Writing or reading one of the new fields (the other changes of the step).
- Removing a field, an RPC or a code (`feedback-removals`).
- A stage for an open dispute, a hold in the wallet and `cash_debts` (M7), for goods on their way back (logistics wave 3), and notices of payouts, balances and debts (M8). No value is made for them; a comment says which step adds it.
- The enum and the refusals of `payment` (`payment-plain-answers`, which needs nothing from here).
- Prices of products. They keep `formatPrice` ("₫75.290").

## Non-functional requirements

- `buf breaking` against `main` passes without a new exception.
- No number of this change is in use on `origin/main` or on a branch of logistics.
- `packages/web/contract` stays free of react, next and `packages/web/ui`.

## Data classification

personal data: ids of orders, undos, buyers and sellers, as today. `OrderUndo.return_note` is what the buyer typed; the buyer, the seller and staff with `return.view` read it today through `ListOrderReturns`. `OrderUndo.staff_note` is internal and only for staff. No event and no parameter of a notice has typed text, a bank account or a phone number.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Note of the buyer and of staff | Information disclosure: typed text gets into an event or a notice and outlives an erasure | The descriptor test allows only ids as strings in the three events, and only enums, numbers and times among the new parameters |
| Terms between seller and Agora | Information disclosure: the buyer reads the voucher part, the bearer or the net of the seller | The comment of `OrderUndo` names the reader of each field; `order-tells-the-stage` tests it per reader |
| Trust of the buyer | Spoofing: a text says that money arrived when it was only booked | The words of each stage are one table, and a test forbids "đã về" and "đã hoàn" outside the stages that a provider or a person confirmed |

## Rollout and rollback

First of the step, in one release with the others. It stands on `main` with the logistics steps L3, L5 and L6. Nothing reads it before the other changes. A fault is fixed forward; there is no production and no real data.
