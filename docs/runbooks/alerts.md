# Runbook: alerts and the local alert channel

Rules: `infra/observability/prometheus/rules/alerts.yml`, loaded by the compose Prometheus (`http://localhost:9090/alerts`, no Alertmanager). The ConfigMap in `infra/gitops/platform/monitoring/alerts.yaml` holds the same text; change both, a test compares them.

Nothing deploys the monitoring manifests since 2026-12-25 (`infra/gitops/platform/README.md`). The commands below name the namespace `marketplace`, as the manifests do; they work again when an environment runs them.

Pipeline: Prometheus rules (`infra/gitops/platform/monitoring/alerts.yaml`) -> Alertmanager (`alertmanager.yaml`, one route) -> `webhook-logger` (`webhook-logger.yaml`, prints one JSON line per alert).

| Alert | Fires when | Metric | Severity |
|---|---|---|---|
| `HighErrorRate` | edge gRPC non-OK ratio > 5% for 2m and > 0.05 req/s | `marketplace_rpc_client_call_duration_seconds_count` | critical |
| `HighLatencyP95` | edge p95 > 500 ms for 5m | `marketplace_rpc_client_call_duration_seconds_bucket` | warning |
| `ServiceDown` | `up{job=~"ai\|otel-collector"} == 0` for 1m | scrape `up` | critical |
| `Ga4ReconcileDivergence` | GA4 vs first-party event count diverges > 35% for 5m (`ga4_reconcile_diff_ratio > 0.35`, `analytics`) | `ga4_reconcile_diff_ratio` | warning |
| `OutboxRowsParked` | a service has had a parked outbox row for 5m | `marketplace_outbox_rows{state="parked"}` | warning |
| `ParcelNotCreated` | `logistics` refused a shipped order for good in the last 24 h | `marketplace_logistics_parcel_events_refused_total` | warning |
| `ParcelHandOverWaiting` | `logistics` has not made the parcel of a shipped order for 15 minutes, for 5m | `marketplace_logistics_parcel_event_age_seconds` | warning |
| `ParcelEventRefused` | `order` refused the news of a parcel for good in the last 24 h | `marketplace_order_parcel_events_refused_total` | warning |
| `ParcelEventWaiting` | `order` has not applied a parcel event for 15 minutes, for 5m | `marketplace_order_parcel_event_age_seconds` | warning |
| `ReconciliationOpenItems` | a nightly comparison has an open difference for 5m, see `docs/runbooks/reconciliation.md` | `marketplace_reconciliation_open_items` | warning |
| `ReconciliationNotRunning` | no nightly comparison succeeded for 26 h, see the same page | `marketplace_reconciliation_last_success_seconds` | warning |
| `UndoNotBooked` | an undo has had no booking from `payment`, or no confirmation of the cash that Agora owes back, for 15 minutes, for 5m | `marketplace_order_undos_open{state="waiting"}` | warning |
| `UndoRefused` | `payment` refused to book an undo | `marketplace_order_undos_open{state="refused"}` | critical |
| `RefundStuck` | a refund could not be sent to the buyer, for 5m | `marketplace_order_undos_open{state="stuck"}` | warning |
| `RefundOnTheWayTooLong` | a refund has been on its way for more than 3 days, for 5m | `marketplace_order_undos_open{state="on_the_way"}` | warning |
| `LooseRefundFailed` | a transfer of money that fits no order failed, for 5m | `marketplace_payment_unmatched_refunds_failed` | warning |
| `XuReturnOwed` | cancels, decided returns or goodwill refunds have waited for more than an hour to give their xu back, for 5m | `marketplace_order_xu_owed` | warning |
| `StockReturnOwed` | units of returns that the seller can sell again have waited for more than an hour to get back into the stock, for 5m | `marketplace_order_stock_owed` | warning |
| `DisputeTooOld` | `order` has held money for a dispute for more than 5 days, for 5m | `marketplace_order_dispute_holds{state="old"}` | warning |
| `DisputeHoldUnconfirmed` | `order` has held money for 24 hours without news of a dispute, for 5m | `marketplace_order_dispute_holds{state="unconfirmed"}` | warning |

After a wallet was corrected, `ReconciliationOpenItems` keeps firing until the next comparison has closed the item; `docs/runbooks/reconciliation.md` names the command that runs it at once.

The gateway RED series only exist while the gateway exports OTLP to `otel-collector` (`OTEL_ENABLED=true`, which no environment sets today).

The outbox series exist only for services that run with `OTEL_ENABLED=true`: in compose `identity`, `payment`, `listing`, `referral`, `order`, `engagement`, `chat`, `shop` and `logistics`, off by default.

## OutboxRowsParked
Kafka refused an event of the service for good, for example because it is too large. The row stays `failed`, and every later event of the same item waits behind it. It never resolves by itself.

| Service (`exported_job`) | Table |
|---|---|
| `identity` | `identity_outbox_events` |
| `payment` | `payment_outbox_events` |
| `listing` | `outbox_events` |
| `referral` | `referral_outbox_events` |
| `order` | `order_outbox_events` |
| `engagement` | `engagement_outbox_events` |
| `chat` | `chat_outbox_events` |
| `shop` | `outbox_events` |
| `logistics` | `outbox_events` |

1. Set `DATABASE_URL` to the database of the service, with its login `<service>_app`. On a cluster, open a port-forward to Postgres first.
2. List the parked rows and read `error`: `go run ./packages/go/cmd/outbox-requeue -table <table> -all`. Nothing changes without `-apply`.
3. Fix the cause, for example the `max.message.bytes` of the topic. Without that the rows are parked again.
4. Select the rows of that cause and check `matched`: `go run ./packages/go/cmd/outbox-requeue -table <table> -error-contains "<part of the error>"`. `-event-id` selects one row.
5. Run the same command with `-apply`. `requeued` is the number of rows put back.
6. Check that `marketplace_outbox_rows{state="parked", exported_job="<service>"}` is back at 0 and that the alert is resolved.

## ParcelNotCreated
`logistics` refused an `OrderShipped` for good, so that order has no parcel. The record is in `order.events.logistics.dlq` for 7 days. An outage does not end here: the consumer tries an event again until it is stored, and logs `consume: handler failed` while it waits, see `ParcelHandOverWaiting`.

1. Read the reason in the header `dlq-error`: `rpk topic consume order.events.logistics.dlq -X brokers=redpanda:9092 -o start -f '%o %h{%k=%v; }\n'`, run where `rpk` reaches the broker (in compose, `exec redpanda`). Leave the value of the record unprinted: it holds account ids.
2. Fix the cause first. `missing or malformed OrderShipped fields` or `unmarshal` is a bug of the producer in `order` or a contract that `logistics` does not know yet; the same record is refused again until the service that reads it is fixed. A database error of class 22, 23 or 54, or a parcel code that is already taken, needs the row or the schema looked at.
3. Count what would be sent: `KAFKA_BROKERS=<brokers> go run ./packages/go/cmd/dlq-redrive -dlq-topic order.events.logistics.dlq -dry-run`.
4. Run the same command without `-dry-run`. It sends the records back to `order.events`, so every consumer of that topic reads them again. On a cluster it needs the right to produce to `order.events`, which only `order` has.
5. Check that the parcel is there (the parcel list of the app `shipping`, searched by order id) and that `order.events.logistics.dlq` got no new record. The alert ends 24 h after the last refusal.

## ParcelHandOverWaiting
`logistics` has tried the same `OrderShipped` for more than 15 minutes. One record is handled at a time, so every later shipped order waits behind it. Nothing is lost: the parcel appears later, as long as Kafka still keeps the event.

1. Read `consume: handler failed` in the log of `logistics`.
2. `logistics_db` down or slow: bring it back. The parcel is made on the next try.
3. The broker down or `logistics` not running: bring it back. The gauge is only as fresh as the last attempt, so check that `logistics` still exports.
4. An error that no retry can fix is a bug of the classification in `logistics`: release a fix. Do not skip the offset.

## ParcelEventRefused
`order` refused a `ParcelMoved` for good, so that order does not follow its parcel. The record is in `logistics.events.order.dlq` for 7 days. An outage does not end here, see `ParcelEventWaiting`.

1. Read the reason in the header `dlq-error`: `rpk topic consume logistics.events.order.dlq -X brokers=redpanda:9092 -o start -f '%o %h{%k=%v; }\n'`, run where `rpk` reaches the broker (in compose, `exec redpanda`). Leave the value of the record unprinted: it holds account ids.
2. Find the order by the `order_id` of the log line `parcel event refused`.
3. Fix the cause. `unmarshal` or a missing field is a bug of `logistics` or a contract that `order` does not know yet. A database error of class 22, 23 or 54, or an order whose undo cannot be calculated, needs the row looked at.
4. Count what would be sent: `KAFKA_BROKERS=<brokers> go run ./packages/go/cmd/dlq-redrive -dlq-topic logistics.events.order.dlq -dry-run`, then run it without `-dry-run`. It sends the records back to `logistics.events`, so every consumer of that topic reads them again, and the topic keeps a record for 7 days. On a cluster it needs the right to produce to `logistics.events`, which only `logistics` has.
5. A record that the table of `order` refuses (the state of the order does not fit the parcel) is refused again, so do not send it twice. The alert ends 24 h after the last refusal.

### The way out for a SHIPPED order without delivery
Decided by the owner on 2027-01-01. Staff with `order.force_cancel` call `ForceFailSaga` for a SHIPPED order without delivery that was handed over more than 14 days ago; the server refuses an earlier one with `ORDER_STATUS_NOT_ALLOWED`.

- Only when the app `shipping` shows that no parcel exists, or that the parcel is `RETURNED` or `CANCELLED`.
- For `LOST`, `DAMAGED` and `DELIVERED` fix the cause and send the dead letter again: a forced cancel would let the seller pay for lost goods, or take back a delivered order.
- The dead letter lives 7 days and the count starts at 14, so act on `ParcelEventRefused` and do not wait for the count. When the letter is gone, stop and ask the owner.
- The forced cancel writes the audit row first and cancels with money, xu, voucher and stock. Later parcel events of that order are refused; that is right.
- A delivered order is not cancelled this way: it completes by itself, and money goes back by a goodwill refund.

## ParcelEventWaiting
`order` has tried the same parcel event for more than 15 minutes. The topic has one partition, so every later parcel event waits behind it. Nothing is lost.

1. Read `consume: handler failed` in the log of `order`.
2. `order_db` down: bring it back. The event is applied on the next try.
3. An error that no retry can fix is a bug of the classification in `order`: release a fix. Do not skip the offset.

## The undos behind UndoNotBooked, UndoRefused, RefundStuck and RefundOnTheWayTooLong
All four read `order_db`. In the admin app, open Hoàn và trả > Việc cần xử lý: the queue "Chờ ghi sổ" for `UndoNotBooked`, "Bị từ chối ghi sổ" for `UndoRefused`, "Chuyển tiền thất bại" for `RefundStuck` and "Đang chuyển tiền" for `RefundOnTheWayTooLong`. The 15 minutes of a waiting undo count from its last change of booking, so "Ghi sổ lại" starts them again. Without the app, this lists the undos that are not finished, with the database of `order`:

```sql
SELECT id, order_id, booking_state, answer_code, money_state, decided_at FROM order_undos
WHERE booking_state <> 'booked' OR money_state IN ('stuck', 'on_the_way')
   OR (money_state = 'cash_done' AND next_ask_at IS NOT NULL) ORDER BY decided_at;
```

`order` asks `payment` again by itself: every hour while an undo waits, every 24 hours while money is on its way or stuck. Staff with `refund.decide` can ask at once with `OrderService.RetryUndoBooking` and the `undo_id` (the gateway route of the same name). It sends the same body again, is written to the audit log first, and `payment` books an undo id once.

## UndoNotBooked
An undo has waited for more than 15 minutes, or Agora owes the seller the cash that he paid out and `payment` has not confirmed that it knows.
1. Is `payment` running and reading `order.events`? Look for `consume: handler failed` in its log and for records in its dead-letter topic.
2. Is the decision of the undo (event type `platform.order.v1.UndoDecided`, event id `undo-decided:<undo_id>`), or a later question (`undo-money-repeated:<undo_id>:<ask>`), still in `order_outbox_events`? A parked row has its own alert, `OutboxRowsParked`.
3. Fix the cause, then use "Ghi sổ lại" in the queue (`RetryUndoBooking`) or wait for the next question.
4. The second case, a booked undo whose paid cash `payment` has not confirmed (`booking_state` `booked`, `money_state` `cash_done` in the SQL above), is in no queue and has no button: call `OrderService.RetryUndoBooking` with its `undo_id`, or wait for the hourly question.

## UndoRefused
`payment` answered that it cannot book the undo. Its order is not released and neither side can delete the account until this ends. `answer_code` names the cause:

| `answer_code` | What it means | Repair |
|---|---|---|
| `no_settled_payment` | `order` says the order was paid online and `payment` has no settled payment of it | find why the settlement never reached `payment`, or restore the payment row |
| `sale_mismatch` | the value of the order or its seller is another one in `payment` | compare `orders` with the payment and repair the wrong side |
| `above_payment` | the undo takes more money or xu than the payment has left | compare the payment with the order and its earlier undos |
| `above_receipt` | the money that came in does not cover the transfer | compare the receipt with the payment |
| `invalid_undo` | the ids, kind, channel or parts of the undo do not fit together | always a bug of `order`, see below |

Tell the two kinds apart by comparing the parts of the undo with the order and its earlier undos (`ListOrderMoney`), not with the payment.
- The amounts are right: the cause is on the side of `payment`. Repair it there and use "Ghi sổ lại".
- The amounts are wrong, and always for `invalid_undo`: a repeat sends the same wrong body. It is a bug of `order` and is corrected by a release that brings a one-off command for the undos it names. Do not change the rows by SQL, the stored body is a protobuf message. When the order has a later undo, correct nothing without the owner.

## RefundStuck
Every try to send the money to the buyer failed. Find the failed refund of the order in the refund list of the admin app, repair the cause and choose to retry, or pay by hand with the bank reference. `payment` then answers by itself, and `order` also asks it again every 24 hours while the transfer is stuck. The button "Ghi sổ lại" is not offered for a stuck transfer; if `order` still reads `stuck` and you cannot wait, call `OrderService.RetryUndoBooking` with the `undo_id`.

## RefundOnTheWayTooLong
The provider has had the refund for more than 3 days. Ask the provider about it. When it is done and `order` still reads `on_the_way`, use "Ghi sổ lại".

## LooseRefundFailed
`payment` took money that fits no order and could not send it back. No undo of `order` points to it. In the admin app, list the failed provider refunds that have no order, repair the cause and send them again.

## XuReturnOwed
`order` could not give xu back through `promotion` for more than an hour. `kind="cancel"` are cancelled orders, `kind="return"` decided returns, paid online or in cash, and `kind="goodwill"` goodwill refunds. Nothing is lost: the sweep of `order` tries again every minute.
1. Read the log of `order` for `the sweep retries it`; it names the `undo_id` (`cancel:<order_id>`, `return:<return_id>` or `rpc:<refund_id>`) and the error.
2. If `promotion` does not answer, bring it back; the sweep then clears the rows.
3. `NOT_FOUND` for one row means that `promotion` has no hold of that order. Compare `xu_holds` in `promotion_db` with `orders.xu_amount`; this is a bug.

## StockReturnOwed
The seller of a return said that units can be sold again, and `order` could not give them back through `listing` (`ReturnStock`) for more than an hour. The return reads OWED. Nothing is lost: the sweep of `order` repeats the same call, with the undo id as key.
1. Read the log of `order` for the errors of the stock sweep; a refused return is logged with its `undo_id` and the code.
2. If `listing` does not answer, bring it back; the sweep then clears the marks.
3. A refusal of one return does not stop the others. `UNIMPLEMENTED` means that `listing` is older than `order`: release `listing`. Any other refusal is a bug; compare the reservations of the undo in `order_undo_lines` and `order_items` with `listing`.
4. When the return read OWED for 3 days or more, no nightly run compares its units after the mark clears, whether the sweep or a person cleared it: RETURNED does not change `orders.updated_at`. Read `updated_at` of the order (`order_undos.order_id` of the `undo_id`), then run `/server reconcile -from <day> -to <day>` for that day in Vietnam time in the container of `order`, and read the `returned_stock` items, see `docs/runbooks/reconciliation.md`.

## DisputeTooOld
`order` still holds money for a dispute that is older than 5 days: staff have not ruled, or a ruling was not applied.
1. Open the work page of the admin app, queue "Đang khiếu nại", and take the oldest row and its dispute.
2. The dispute is open: staff rule or reject it.
3. The dispute is closed but the row stays: the ruling was not applied. Read the lag of the group `order.dispute`, then the header `dlq-error` in `engagement.events.order.dlq`. Leave the value of the record unprinted.
4. The reason says that the ruling waits: open claims or earlier disputes of the same order have what is left, and nothing is broken. Open the order and end the open claim or the earlier dispute. Then send the record again: `KAFKA_BROKERS=<brokers> go run ./packages/go/cmd/dlq-redrive -dlq-topic engagement.events.order.dlq -dry-run`, and then the same command without `-dry-run`. It sends every waiting record of that topic back to `engagement.events`; what was applied already changes nothing. The ruling then gives what is left and the row goes. Too early does no harm, the record comes back to the dead letters. They keep it for 7 days. Each redrive that is refused writes a new record and the 7 days start again, so run it every few days while the claim or the dispute is still open.
5. Any other reason: fix the cause and send the record again in the same way. A ruling that cannot be calculated is a bug of `order` and is corrected by a release. When the release takes longer, redrive every few days to keep the record.
6. The record is gone: no command sends the ruling again and the row stays. Stop and ask the owner; it needs a release of `order` or `engagement` that sends the `DisputeChanged` again. Do not change rows by SQL, and do not close the hold: the server refuses it for a dispute that was announced.

The open holds, read only, for a day without the app: `SELECT dispute_id, return_id, order_id, opened_at, confirmed_at FROM order_dispute_holds WHERE closed_at IS NULL ORDER BY opened_at;`

## A ruling that finds nothing left
No alert. `order` logs `dispute event refused` at ERROR with `return_id`, `dispute_id` and the reason `order has no returnable amount left`, and the record goes to `engagement.events.order.dlq` with that reason in `dlq-error`.
1. The hold is closed as ruled for the buyer and the return stays REJECTED. No money was moved and no event was written.
2. Do not send the record again: it changes nothing.
3. Open the order and read its earlier refunds. When the buyer is still owed something, settle it by hand; no SQL.

## DisputeHoldUnconfirmed
`order` holds money for a return, and no dispute was announced for 24 hours.
1. Read the lag of the group `order.dispute`: every later dispute waits behind a record that is tried again. `audit` down stops it too, when a ruling for the buyer is first in line.
2. Check the parked rows of `engagement`, see `OutboxRowsParked`.
3. Only when the consumer `order.dispute` has no lag and `engagement` has no parked row: press "Đóng khoản giữ" in the queue "Đang khiếu nại". The page looks for an open dispute of this return.
4. It links one: never close the hold. Its event did not arrive, so find the record in `engagement.events.order.dlq` and send it again with `dlq-redrive`, as under `DisputeTooOld`. Staff can rule on the dispute meanwhile, and the ruling ends the hold.
5. It finds none: look at the disputes on the customer page of the buyer, which lists the closed ones too. A dispute that was opened since the hold and is closed already has its ruling in the dead letters: send both records again and do not close the hold.
6. Only without any such dispute: close the hold with a note.

## Read fired alerts
`kubectl -n marketplace logs deploy/webhook-logger --tail=50` (lines with `"event": "alert"`, `status` firing/resolved, `runbook`).

## Prove the channel works (no workload is touched)
```bash
kubectl -n marketplace port-forward svc/alertmanager 9093:9093 &
curl -s -XPOST localhost:9093/api/v2/alerts -H 'Content-Type: application/json' -d \
 '[{"labels":{"alertname":"ServiceDown","job":"drill","severity":"critical"},"annotations":{"summary":"alert drill","runbook":"docs/runbooks/alerts.md"}}]'
sleep 15; kubectl -n marketplace logs deploy/webhook-logger --tail=5     # expect a firing ServiceDown line
kill %1
```
Real firing (human-approved): `kubectl -n marketplace scale deploy/ai --replicas=0` is reverted by ArgoCD/KEDA, so prefer the synthetic alert above, or stop the pod's `/metrics` by scaling otel-collector to 0 for 90s and let `ServiceDown{job="otel-collector"}` fire (ArgoCD selfHeal will restore it afterwards).

Check rules/state: `kubectl -n marketplace port-forward svc/prometheus 9090:9090` then `http://localhost:9090/alerts`.

## Drill log
<!-- Fill during the live run: date, method (synthetic / real), alert, time to appear in webhook-logger. -->

| Date | Operator | Method | Alert | Time to webhook-logger | Result |
|---|---|---|---|---|---|
| | | | | | |

## Drill log
| Date | Check | Result |
|---|---|---|
| 2026-10-11 | Prometheus rules loaded (`/api/v1/rules`) | ServiceDown, HighErrorRate, HighLatencyP95: health ok, inactive |
| 2026-10-11 | Synthetic ServiceDown → Alertmanager → webhook-logger | firing line logged with runbook link (route verified) |
