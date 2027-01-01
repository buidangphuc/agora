# Lane E. The order hears its parcel

Paths are relative to the integration branch. `O/` = `contexts/ordering/order/internal/`. Lines are those of `0ec0583e8` (main after M4, plus L3b). No comments in code; explanations go in the commit message.

## Goal

`order` reads `platform.logistics.v1.ParcelMoved` from `logistics.events` and applies the five final states by one table: DELIVERED marks the order delivered, RETURNED, CANCELLED, LOST and DAMAGED cancel it. One bad event never stops the others, an outage never loses one, and an order that hangs on the road is reported.

Starts after P is merged; merged after N (order: P, W, F, H, N, E). Steps 1 to 3 and 5 to 11 are built beside F, because the consumer knows F only through two interfaces and one sentinel error (`store.ErrUndoImpossible`), and the constant `store.HangsAfter`. Both are on the integration branch already. Step 4 and the real-store tests wait until F is merged.

## Files

- New: `O/events/parcel.go`; tests `O/events/parcel_test.go`, `parcel_pg_test.go`, `parcel_loop_test.go`, `parcel_metrics_test.go`; `infra/observability/tests/test_order_parcel_alerts.py`.
- Edit: `O/events/consumers.go`, `O/events/order_cancelled.go`, `O/config/config.go`, `O/app/app.go`, `O/reconcile/stock.go`, `O/store/order_stock.go`, `O/order/sagaview.go`, `contexts/ordering/order/.env.example`.
- Edit tests: `O/events/{envelope,loop_helpers}_test.go`, `O/config/config_test.go`, `O/app/{helpers,broker,wiring,run}_test.go`, `contracts/event_types_contract_test.go`, `O/reconcile/stock_test.go`, `O/order/sagaview_test.go`.
- Edit: `infra/observability/prometheus/rules/alerts.yml`, `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks/{alerts,reconciliation,rollback}.md`.
- Own entries and sections only: `contexts/ordering/order/FEATURES.yaml`, `contexts/ordering/order/README.md`.
- `openspec/changes/order-hears-parcel/**`.

## Steps

1. **Settings.** `O/config/config.go:50-61`, struct `Events`, three fields, defaults only, no validation:
   ```go
   LogisticsTopic string `env:"LOGISTICS_EVENTS_TOPIC" default:"logistics.events"`
   LogisticsGroup string `env:"ORDER_LOGISTICS_CONSUMER_GROUP" default:"order.logistics"`
   LogisticsDLQ   string `env:"LOGISTICS_EVENTS_DLQ_TOPIC" default:"logistics.events.order.dlq"`
   ```
   Add the keys to `.env.example` (after line 76), to `managedKeys` (`config_test.go:19-32`) and to the three maps of `TestKafkaEngagementConsumerSettings` (`:502`). Fill the fields in `orderSettings` (`app/helpers_test.go:66-74`) and, with the suffix `id`, in `newLoopEnv` (`events/loop_helpers_test.go:44-52`).

2. **Consumer options.** `O/events/consumers.go`: `NewParcelConsumer(client, h, dlq, keyFP, s)`, a copy of `NewDisputeConsumer` (`:30-38`) with `DLQTopic: s.Events.LogisticsDLQ`. So `MaxAttempts: math.MaxInt32`, `MaxBackoff: 5s`, `MaxPollRecords: 1`. Not the 25 s budget of the payment consumer (`:16`): nobody sends a `ParcelMoved` again.

3. **Handler.** `O/events/parcel.go`. Reuse `permanent`, `ErrPermanent`, `dedupe` and `DB` of `events/payment.go:22-39`.
   ```go
   const parcelMovedType = "platform.logistics.v1.ParcelMoved"
   const parcelConsumerName = "order.logistics"

   type ParcelOrders interface {
       GetOrder(ctx context.Context, id string) (store.Order, error)
       MarkDelivered(ctx context.Context, orderID, code string, at time.Time) (bool, error)
   }
   type ParcelEnder interface {
       EndByParcel(ctx context.Context, orderID, code string, reason orderv1.CancelReason) error
   }
   func NewParcelHandler(orders ParcelOrders, ends ParcelEnder, db DB, logger *slog.Logger) *ParcelHandler
   func (h *ParcelHandler) Handle(ctx context.Context, rec consume.Record) error
   func (h *ParcelHandler) ReportRefusals(ctx context.Context)
   func (h *ParcelHandler) RegisterMetrics(meter metric.Meter) (metric.Registration, error)
   ```
   Contract with F: `MarkDelivered` is `store/parcel.go` on `*store.PostgresOrderRepository`, `false` = no row changed. `EndByParcel` is `order/parcel.go` on `*order.OrderService`; a lost compare-and-set is `order.ErrInvalidStatus`, an unknown order `store.ErrOrderNotFound`, a calculation that cannot work `store.ErrUndoImpossible` (new sentinel, wrapped by `PlanUndo`, `store/undo.go:93-168`, F's file).

   Order of the checks:
   1. Envelope unreadable: permanent. Another type: `nil`. Empty `event_id`: permanent.
   2. Payload unreadable: permanent. `direction` is not `PARCEL_DIRECTION_TO_BUYER`: `nil`, nothing touched (wave 3 sends parcels to the shop).
   3. State is none of DELIVERED (5), RETURNED (8), CANCELLED (9), LOST (10), DAMAGED (11): `nil`; a state that the enum does not know, or 0, also logs a warning. No `processed_events` row for points 1 and 2 and here.
   4. Empty `order_id` or `code`, or DELIVERED without `occurred_at`: permanent.
   5. `dedupe.Processed`; already there: `nil`. After success `dedupe.Seen`, as `events/dispute.go:66-93`.
   6. `GetOrder`: `store.ErrOrderNotFound` is permanent. `order.TrackingNumber != code` is permanent. Never compare buyer or seller id: they are hashes after an erasure.
   7. Decide by the table:

   | Order | DELIVERED | one of the other four |
   |---|---|---|
   | SHIPPED, `DeliveredAt` nil | `MarkDelivered(id, code, occurred_at)` | `EndByParcel(id, code, reason)` |
   | SHIPPED, `DeliveredAt` set | nothing | permanent |
   | COMPLETED | `MarkDelivered` when `DeliveredAt` is nil, else nothing | permanent |
   | CANCELLED | permanent | same `CancelReason`: nothing; another: permanent |
   | PENDING, PAID | permanent | permanent |

   Reason from the state, never from `ParcelMoved.reason`, which is free on a cancel: RETURNED `CANCEL_REASON_PARCEL_RETURNED` (9), CANCELLED `PICKUP_FAILED` (12), LOST `PARCEL_LOST` (10), DAMAGED `PARCEL_DAMAGED` (11).
   8. `false` of `MarkDelivered` or `order.ErrInvalidStatus` means that another write was first: read the order again and decide again by the table, at most 3 rounds, then permanent. The payment consumer acknowledges every conflict; do not copy that. The limit keeps a rule that differs between this table and the WHERE of F from blocking the topic.

   **Permanent or not**, decided in one place around points 1 to 8, as `contexts/logistics/logistics/internal/events/consumers.go:71-105` does: `errors.Is(err, ErrPermanent)`, `errors.Is(err, store.ErrUndoImpossible)`, or a `*pgconn.PgError` whose class is 22, 23 or 54. Everything else is an outage and is returned as it is, so it is tried without end.
   CHANGED: class 54 is added to 22 and 23, because L3a found that such a record blocks the topic in the same way.

   **Refusal.** Count, log at Error with `order_id`, `event_id`, the state and the error, return `consume.Permanent(err)`. No buyer id, no seller id, no code of a voucher. A panic is counted and raised again (`logistics/.../consumers.go:108-113`); `consume` parks it.

   **Metrics.** Counter `order.parcel_events_refused` from `otel.Meter("order/parcels")` in the constructor; `ReportRefusals` adds 0 so that the series starts at 0. Gauge `order.parcel_event_age`, unit `s`, in `RegisterMetrics`: seconds since `rec.Timestamp` of the event that fails now, 0 when none does. The handler keeps that timestamp in an `atomic.Int64`: set when it returns an error that is not permanent, cleared when it returns `nil` or a permanent one. One record is handled at a time and the topic has 1 partition, so this is the oldest event that is not applied. Exported names: `marketplace_order_parcel_events_refused_total`, `marketplace_order_parcel_event_age_seconds`.

4. **Wiring, after F is merged.** `O/app/app.go`, after the dispute consumer (`:242-254`): client with `s.Events.LogisticsGroup` and `[]string{s.Events.LogisticsTopic}`, `kgo.AllowAutoTopicCreation()`, `stack.Push(kafkax.Closer(...))`, `events.NewParcelHandler(orderRepo, orderSvc, pool, logger)`, `ReportRefusals(ctx)`, `events.NewParcelConsumer`. Register the gauge beside the others (`:300-309`) and push its `Unregister`. Component `wrapComponent("parcel-consumer", parcelConsumer)` after line 325; add the name to the list in `app/run_test.go:223`. No new health check: `layout_test.go:216` allows one.
   Also here: `store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow)` in the options of `NewPostgresOrderRepository` (`app.go:165-178`). P has the option, F writes the event with it; without this line a closed claim is silent.
   `contracts/event_types_contract_test.go`: `platform.logistics.v1.ParcelMoved` in `consumedOverKafka` for `contexts/ordering/order` and for `contexts/messaging/notification`. Both entries are this lane's, because N is merged before.

5. **`previous_status`.** `O/events/order_cancelled.go:39-45`: after the `PaidAt` block, `if order.ShippedAt != nil { previous = ORDER_STATUS_SHIPPED }`. `paid_at` stays as it is. Shorten the comment at `:28-33` that says only Pending or Paid orders are cancelled. The two golden files do not change. No consumer reads the field today.

6. **Reservations in the nightly comparison.** `O/store/order_stock.go:12-21`: `OrderReservation` is read by position. Add `Status ReservationStatus` after `Quantity` and `r.status` at the same place in `selectOrderReservations`. `O/reconcile/stock.go:109-116`, `brokenRule`: the first branch becomes `r.OrderStatus == CANCELLED && r.Status != store.ReservationStatusWrittenOff` (P adds the value 7). A written-off reservation falls through to the check "COMMITTED with the same quantity". In `Ours` (`:101`) write `written off` for it.
   CHANGED: a written-off reservation that listing released is reported under `live_order_stock` and not `cancelled_order_stock`: the mistake is the same (stock was given back that does not exist) and the runbook of the other rule sends the reader to a sweep that must not run here.

7. **Orders that hang.** Third rule `RuleUndeliveredOrder = "undelivered_order"` in `O/reconcile/stock.go` and in `Rules` (`:30`). New method on `PostgresSagaRepository` in `store/order_stock.go`, added to the interface `Reservations` (`stock.go:32-35`):
   ```go
   type UndeliveredOrder struct { ID string; ShippedAt time.Time }
   func (r *PostgresSagaRepository) UndeliveredOrders(ctx context.Context) ([]UndeliveredOrder, error)
   ```
   ```sql
   SELECT id, COALESCE(shipped_at, updated_at) FROM orders
   WHERE status = 3 AND delivered_at IS NULL AND COALESCE(shipped_at, updated_at) < now() - make_interval(secs => $1::float8)
   ORDER BY 2, id
   ```
   `$1` = `store.HangsAfter.Seconds()`, 14 days, the constant that also opens the way out for staff (F, step 13). One `Difference` per order: subject id = the order id, `Ours` = `order SHIPPED since <day>`, `Theirs` = `no delivery and no end of the parcel was heard`. **The rule does not look at `job.Period`**: such an order last changed two weeks ago, and the nightly run reads only 3 days. It always reads all of them, so an item closes when its order moves on. In `Stock` (`:58-61`) leave subjects of this rule out of `ids`, they are no reservation ids. No index: one scan a night.
   CHANGED: no gauge and no alert of its own. An item that two runs saw is counted in `marketplace_reconciliation_open_items{rule}` and raises `ReconciliationOpenItems` (`alerts.yml:61`).

8. **Saga view.** `O/order/sagaview.go`.
   - `:113-135`: RELEASED and WRITTEN_OFF both count as ended; `lastRelease` takes the `UpdatedAt` of both. When any is written off the step is COMPENSATED with the detail `Hàng mất hoặc hỏng trên đường, không hoàn tồn kho`, never the sentence that stock came back. `IsCompensated` true, `ReleasePending` false.
   - `:87`: the COD branch needs `order.DeliveredAt == nil`. Delivered: SUCCESS, detail `Đã thu tiền khi giao hàng (COD)`, **no time**: the migration sets `delivered_at = shipped_at` for old orders, so the time could be wrong.
   - Correct the table in the comment `:38-49` where it became false.

9. **Alerts.** In `alerts.yml`, group `marketplace-events`, after `ParcelNotCreated` (`:49-58`), and the same text in the ConfigMap `alerts.yaml` (a test compares them):
   - `ParcelEventRefused`: the expression of `ParcelNotCreated` with `marketplace_order_parcel_events_refused_total`, `for: 1m`, warning, summary `"{{ $labels.exported_job }} refused the news of a parcel; its order does not follow"`.
   - `ParcelEventWaiting`: `max by (exported_job) (marketplace_order_parcel_event_age_seconds) > 900`, `for: 5m`, warning, summary `"{{ $labels.exported_job }} has not applied a parcel event for {{ $value }} seconds; all later ones wait"`.
   - Both with `service: "{{ $labels.exported_job }}"` and `runbook: docs/runbooks/alerts.md`.

10. **Runbooks.**
    - `docs/runbooks/alerts.md`: two rows in the table (after `:16`) and two sections after `ParcelNotCreated` (`:52-59`). `ParcelEventRefused`: read the header `dlq-error` of `logistics.events.order.dlq` with the `rpk` command of `ParcelNotCreated` and leave the value unprinted, it holds account ids; find the order by the `order_id` of the log line; fix the cause, then `dlq-redrive -dlq-topic logistics.events.order.dlq -dry-run`, then without `-dry-run`. It goes back to `logistics.events`, every consumer of it reads it again, and the topic keeps a record for 7 days. A record that the table refuses is refused again, so do not send it twice.
    - `ParcelEventWaiting`: read `consume: handler failed` in the log of `order`; `order_db` down: bring it back, nothing is lost. An error that no retry can fix is a bug of the classification: release a fix, do not skip the offset.
    - The way out, decided by the owner on 2027-01-01, in `ParcelEventRefused` and named by `undelivered_order`: staff with `order.force_cancel` call `ForceFailSaga` for a SHIPPED order without delivery that was handed over more than 14 days ago; the server refuses an earlier one with ORDER_STATUS_NOT_ALLOWED. Only when the app `shipping` shows that no parcel exists, or that it is RETURNED or CANCELLED. For LOST, DAMAGED and DELIVERED fix the cause and send the dead letter again: a forced cancel would let the seller pay for lost goods, or take back a delivered order. The dead letter lives 7 days and the count starts at 14, so act on `ParcelEventRefused` and do not wait for the count. When the letter is gone, stop and ask the owner. The forced cancel writes the audit row first and cancels with money, xu, voucher and stock. Later parcel events of that order are refused; that is right. A delivered order is not cancelled this way: it completes by itself, and money goes back by a goodwill refund.
    - `docs/runbooks/reconciliation.md:67-73`: section `undelivered_order` with the order of the search: `ParcelNotCreated` (no parcel), `ParcelEventRefused`, `ParcelEventWaiting`, a parcel that really is still on its way, then the way out. Extend `live_order_stock` with the lost parcel. Correct the first paragraph (`:3`).
    - `docs/runbooks/rollback.md`: when the repair script of the release window and of a rollback runs (once after the old pods are gone, again after rolling forward) and what it leaves alone. It is P's `contexts/ordering/order/scripts/repair_release_window.sql`.

11. **README of `order`.** Consume row after `:197`; `previous_status` in `:202`; the dead-letter row `:212`; the consumers in the bullet `:214`; the stock comparison `:171` with the third rule and the written-off case; three settings after `:275`. Both new metrics with their alerts beside `:93`.

## Red first

- `TestParcelStatesMoveAnOrderByTheTable` (`parcel_test.go`, fake): the order states of the table times all eleven parcel states, each event twice. Red: no handler.
- `TestAParcelToTheShopChangesNothing`; `TestAnUnknownStateIsAcknowledgedWithAWarning`; `TestAParcelOfAnotherCodeIsRefused`; `TestAnErasedBuyerDoesNotStopTheParcel` (ids in the event are hashes). Red: no handler.
- `TestALostRaceIsDecidedAgain`: the fake completes or cancels the order between read and write; and a conflict that never ends is refused after 3 rounds. Red: no handler.
- `TestOnlyAnOutageIsTriedAgain`: classes 22, 23, 54 and `ErrUndoImpossible` are permanent; `08006`, `57P01`, `40001`, a deadline and an unknown error are not.
- `TestAPoisonOrderDoesNotStopTheNextOne` (`parcel_loop_test.go`, real broker, `NewParcelConsumer`): poison, then a good one; one dead letter, the good one applied. Red: with the dispute classification the topic stands still.
- `TestADatabaseOutageLosesNoParcelEvent` (`parcel_loop_test.go`): 12 failures, then success, no dead letter. Pattern `dispute_loop_test.go:27`.
- `TestRefusedAndWaitingParcelEventsAreMeasured` (`parcel_metrics_test.go`): series at 0 at start; age above 0 during an outage and 0 after it. Pattern `logistics/.../refused_test.go`.
- After F, `TestParcelStatesMoveARealOrder` (`parcel_pg_test.go`): the table on Postgres, each event twice; one `UndoDecided` and one `OrderCancelled` for each cancel, none for DELIVERED. Build the repository with the real outbox builders and the service with `upstreamtest`.
- `TestRunFollowsAParcelFromTheBroker` (`app/broker_test.go`): the running service reads DELIVERED for a SHIPPED order and stores `delivered_at`. Red: no consumer.
- `TestAClosedClaimIsAnnouncedByTheRunningService` (`app/wiring_test.go`, after F): an order with an open claim is cancelled through the wired service; one `ReturnChanged` with CLOSED is in the outbox. Red without `WithClosedClaimOutbox` in `app.go`.
- `TestEveryEventTypeInCodeNamesAContractMessageWithAProducer` with the two new entries. Red: `order` does not name `ParcelMoved`.
- `TestCancelledEnvelopeMatchesContract` (`envelope_test.go:80`): two new cases, shipped and paid, shipped and not paid. Red: PAID and PENDING.
- `stock_test.go`: `TestALostParcelGivesNoItem` (red: reported as `cancelled_order_stock`), `TestStockOfALostParcelGivenBackIsFound`, `TestAnOrderThatHangsOnTheRoadIsFound` (shipped and last changed 15 days ago is found outside the period; 13 days, delivered and cancelled are not; the open item closes after the delivery). The rig needs the status of the reservation as a parameter.
- `TestSagaViewShowsOnlyRecordedFacts`: rows "lost parcel" and "cash order delivered". Red: PENDING.
- `test_order_parcel_alerts.py`, pattern `test_parcel_alert.py`: both alerts fire, stay quiet at 0, and `ParcelEventWaiting` ends when the age is 0.

## OpenSpec

Change `order-hears-parcel` (proposal, design, tasks, specs). CHANGED: not a part of `order-follows-parcel`, because `proposal.md` and `tasks.md` of one change cannot have two owners.

- ADDED, new capability `order-parcel-events`: "An order follows the events of its parcel" (table, direction, code, repeat); "A refused parcel event does not stop the others and is reported" (classes, dead letter, both alerts).
- MODIFIED `stock-reconciliation`: "The stock of an order is compared across order and listing" (written off). ADDED there: "An order that hangs on the road is reported" (14 days, not bound to the period).
- MODIFIED `order-read-access`: "The saga view reflects persisted state" (written off counts as ended, delivered cash order). Copy all present scenarios of a modified requirement.
- `previous_status` = SHIPPED: a scenario of the first new requirement.
- Every scenario has a VERIFIED BY line and one entry in `contexts/ordering/order/FEATURES.yaml` (unit `contexts/ordering/order`, `services: [order]`, `status: not-testable`, `notes` as at `:460-475`), placed after `:475-560` or the saga entries at `:1740`, never at the end.

## Do not touch

- `O/store/parcel.go`, `O/order/{parcel,cancel,transitions}.go`, `O/store/{undo,order_status,lifecycle}.go`, `O/store/fake/{order,return}.go`, `O/rpc/saga.go`, `O/app/auto_complete_window_test.go` (F); `O/order/saga.go` and the sweeps.
- `O/events/order_shipped.go`, the shipped outbox option in `app.go:174`, `wiring_test.go:49` and the ship calls in `broker_test.go:202-237` (H). `O/store/{order,saga}.go`, `O/rpc/errors.go`, migrations, `contracts/**` except the test above, `infra/compose/topics.txt`, `redpanda.yaml` (P).
- `docs/architecture/**` (integrator). In the other tests of `O/app`, F and H made small edits before this lane: keep them. No second cancel path, no `AGORA` bearer from this lane, no call to `logistics`.

## Proof

- `go test ./contracts/...`; `make check UNIT=contexts/ordering/order` with Postgres and Redpanda, nothing skipped; `bash contexts/ordering/order/tests/readme_docs_test.sh`.
- `e2e/.venv/bin/python -m pytest infra/observability/tests/test_order_parcel_alerts.py infra/observability/tests/test_parcel_alert.py infra/observability/tests/test_outbox_alert.py infra/observability/tests/test_reconciliation_alert.py` (needs `promtool`; `parts.py` does not run this folder, so run it by hand).
- `openspec validate order-hears-parcel --strict`; `PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo`.
- The report quotes each red line above.
