## Context

Nothing here is new behaviour. The order of work is: search, delete the readers and writers, delete the contract, correct the texts.

## What goes

| Unit | Goes | Stays |
|---|---|---|
| contract, `payment.proto` | rpc `RefundPayment`, `RefundPaymentRequest`, `RefundPaymentResponse`, `PaymentRefunded` | `PaymentRefund`, `PaymentRefundSource` with its values and names, `LEGACY` too. The comment of SELLER_OR_ADMIN says "a goodwill refund decided in order" |
| contract, `order.proto` | `ReturnRefunded`, `ReturnRequested`, `ReturnSettledOutside`, `CodPlatformShareReversed`, `OrderRefundRecorded`; in `OrderCancelled` `reserved 11, 12; reserved "goods_amount", "refunded_amount";` | `OrderCancelled` with its lines and `paid_at`; `RefundedReturn`, `ValuedReturn` |
| `contracts/buf.yaml` | - | `platform/payment/v1/payment.proto` joins `RPC_NO_DELETE` and `MESSAGE_NO_DELETE`; `order.proto` is there already |
| `payment` | `rpc` RefundPayment, `payment/refund.go` `RefundPayment`, `payment/settlement.go:101` `RefundReturn`; in `settlement/handler.go` `handleCancelled`, `handleReturnRefunded`, `handleShareReversed`, their types and the interface `Voider`; `store` `RefundStrict`, `ErrExceedsRemainder`, `announceRefund`, the refund outbox; `events/refunded.go` with its golden file; rule 2 of `refundTargets` with `RefundedPart` (`store/commission.go:31`) | `RefundCancelledOrder` as the inner step of `VoidCancelledOrder`; `ValidRefundID`; `auditx.Gate`, which `ResolvePayout` and `ResolveProviderRefund` use |
| `order` | the builders and options of the four events (`events/return.go`, `events/cod_share.go`), the two amounts in `events/order_cancelled.go`, `ReturnRefund`, `settledReturns`, the golden file `return_refunded` | `BuildUndoDecidedOutboxRow` with its golden files |
| `promotion` | `consumer/xu_refund.go`, `paymentTopic`, `paymentGroup`, `paymentDLQTopic` in `app/app.go` | `store.Return` and the RPC `ReturnXu` |
| gateway | the forwarder (`edge/payment.go:89`) and its line in `write_once_test.go:162` | |
| `auditx`, `audit-catalogue.json`, `audit.proto`, `auditCatalogue.ts` | `payment.admin_refund` | `order.goodwill_refund` from `goodwill-refund` |
| infra | `payment.events.promotion.dlq` in `infra/compose/topics.txt:40` and `infra/gitops/platform/infra/redpanda.yaml:10,98,141` | the topic `payment.events` with group `order.payment` |

**A refund without sums.** After the removal a row of `payment_refunds` without the sums of an undo is written in one case: money that settled after an unpaid cancel, which goes back in full. So `refundTargets` keeps three rules: everything when the payment is
refunded in full, but for an order whose vouchers paid all goods only by the undo that closes them (`undo-executors`); for such an order else the voucher sum of the event and no commission; else by goods.

**`RefundCancelledOrder` must stay.** `VoidCancelledOrder` calls it when the compare-and-set finds a settled payment. Deleting it with its handler would keep the buyer's money.

## Consumers after the change

| Unit | From `order.events` | From `payment.events` |
|---|---|---|
| payment | `OrderPlaced`, `OrderPaidEvent`, `OrderCompleted`, `OrderReturnsClosed`, `UndoDecided` | - |
| analytics | `OrderPaidEvent`, `UndoDecided` | - |
| notification | `OrderShipped`, `OrderPlaced`, `OrderPaidEvent`, `OrderPaymentReminder`, `OrderShipReminder`, `OrderCompleted`, `UndoDecided`, `ReturnChanged`, `UndoProgressed` | - |
| referral | `OrderCompleted`, `OrderReturnsClosed` | - |
| order | - | `PaymentSettled` |

`contracts/event_types_contract_test.go` lists exactly these; the list of `payment` also gets `OrderPlaced` and `OrderReturnsClosed`, which it reads today without being listed. `OrderCancelled` has no reader until a service needs it: the plan keeps it as the fact
about the order.

## Tests that change their input

The tests of `payment` in `settlement/{cancel,return,cod_share,settled_outside,unpaid_cancel,seller_unavailable,xu_refund,order_contract}_test.go` and `app/restart_test.go` build an older event. They build `UndoDecided` through one helper
`undoOf(t, kind, channel, parts)`; what they expect stays. Tests named after an older event get a new name, which the specs of this change use: `TestReturnRefunded_*` becomes `TestReturnUndo_*`. In `order`, a test that counted `ReturnRefunded` rows counts
`UndoDecided` rows. Tests of the deleted RPC go with it; their cases for the right, the audit and the refund id are in `rpc/goodwill_test.go` of `order` since `goodwill-refund`.

`order_contract_test.go` is the check between producer and consumer: the golden files `undo_decided_{cancel_provider,cancel_none,return_provider,return_cash,goodwill_provider,goodwill_cash}.golden.json` are written by a test of `order` since `one-decider-contract` and `goodwill-refund`; `analytics` reads them since `undo-readers`, and here `payment` and
`notification` follow. The read paths go into `units.yaml` next to the present ones.

e2e: scenarios that send a record again byte for byte send the `UndoDecided` record. A scenario that replays an older type would test an ignored event and stay green.

## Docs

`docs/adr/0009-payment-order-event-integration.md:72` gets one line that ADR-0029 replaced the addendum. `docs/adr/0013:58`, `docs/architecture/{ARCHITECTURE,CONTEXT_MAP,DATA_ARCHITECTURE}.md`, the READMEs of `payment` (also line 448, which is wrong today), `order`,
`promotion` and `contracts`.
`docs/runbooks/reconciliation.md:36` tells staff to refund as an admin when the event of a cancel is gone. That way no longer exists: `order` refuses a cancelled order, and `payment` has no refund call. The step becomes "send the `UndoDecided` record again:
`outbox-requeue` for a parked row of `order`, `dlq-redrive` for a dead letter; when neither has it, keep the item and open a bug". M4 brings the repeat.

## Decisions

- `OrderCancelled` stays although nobody reads it. Section 8 of the plan keeps it, and the cancel stage of M5 and logistics may use it.
- `PaymentRefundSource` keeps the name SELLER_OR_ADMIN. The enum goes with `payment_undos`; a rename now would touch three apps for one release.
