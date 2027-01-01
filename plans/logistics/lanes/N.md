# Lane N: notices of the parcel (package L5)

Paths are relative to the repository root. `N/` = `contexts/messaging/notification/`. Lines are those of `0ec0583e8` (`main` after M4).
"CHANGED:" marks a line that differs from the design, with the reason.

## Goal

Buyer and seller are told when the parcel moves in a way that matters to them, and when a delivery that failed ends the order. The service stores codes and parameters, never a sentence. One fact gives one notice.

## Start

After the contract commit of P (codes 22 to 28, `NotificationParams.parcel_reason = 16` and `cancel_reason = 17`, the two dead-letter topics and the group in Redpanda). Run `make proto` first. No migration: `code` and `params` exist (`0003_notice_codes`). P also adapted `N/internal/store/notice_code_pg_test.go`. Merged after H and before E.

## Files

- `N/internal/events/parcel.go`, `parcel_test.go` (new)
- `N/internal/events/order.go`, `events.go`, `export_test.go`
- `N/internal/events/{order_test,order_text_test,order_build_test,scenarios_test,decode_test}.go`
- `N/internal/config/config.go`, `config_test.go`
- `N/internal/app/app.go`, `helpers_test.go`, `broker_test.go`
- `N/.env.example`, `N/README.md`, `N/FEATURES.yaml`
- `openspec/changes/parcel-notices/**` (new)

## Steps

1. **Config.** `N/internal/config/config.go`, after line 27:
   ```go
   ParcelTopic         string `env:"LOGISTICS_EVENTS_TOPIC" default:"logistics.events"`
   ParcelDLQTopic      string `env:"LOGISTICS_EVENTS_DLQ_TOPIC" default:"logistics.events.notification.dlq"`
   ParcelConsumerGroup string `env:"NOTIFICATION_PARCEL_CONSUMER_GROUP" default:"notification.parcel"`
   ```
   The same three keys in `N/.env.example` after `NOTIFICATION_ORDER_CONSUMER_GROUP` (a test compares the two), in `managedKeys` (`config_test.go:19-30`), in the table of `TestConsumerSettingsDefaults` (`config_test.go:313`), and in `notifSettings` (`N/internal/app/helpers_test.go:70-85`), where an empty topic would stop the boot.
2. **Consumer name.** `N/internal/events/events.go:27-31`: `parcelConsumerName = "notification.parcel"`.
3. **Handler**, new `N/internal/events/parcel.go`, built as `referral.go:20-47`:
   ```go
   const evParcelMoved = "platform.logistics.v1.ParcelMoved"
   func NewParcelHandler(pool TxBeginner, logger *slog.Logger) consume.Handler
   func parcelNotices(e *logisticsv1.ParcelMoved) ([]*notificationv1.Notification, error)
   ```
   - Another envelope type: return nil and open no transaction.
   - All else inside `apply(ctx, pool, parcelConsumerName, env.GetEventId(), ...)`: unmarshal, `parcelNotices`, then `notifyRespectingPrefs` for each. The duplicate mark and all rows are one transaction.
   - `parcelNotices`: a direction other than `PARCEL_DIRECTION_TO_BUYER` gives nothing (wave 3 brings parcels to the shop). Then by state:

     | State | Code | Reader | Parameters |
     |---|---|---|---|
     | OUT_FOR_DELIVERY | 22 `PARCEL_OUT_FOR_DELIVERY_BUYER` | buyer | order_id, tracking_code |
     | DELIVERED | 23 `PARCEL_DELIVERED_BUYER` | buyer | order_id, tracking_code |
     | DELIVERY_FAILED | 24 `PARCEL_DELIVERY_FAILED_BUYER` | buyer | order_id, tracking_code, parcel_reason |
     | RETURNING | 25 `PARCEL_RETURNING_BUYER` | buyer | order_id, tracking_code |
     | RETURNING | 26 `PARCEL_RETURNING_SELLER` | seller | order_id, tracking_code |
     | every other and any unknown state | none | - | - |

     RETURNED, CANCELLED, LOST and DAMAGED give nothing here, because step 5 tells the cancel. Each attempt to deliver is its own event and its own notice.
   - For a state in the table, an empty `order_id`, `code` or needed reader id is `consume.Permanent(errMissing(...))`; check all before building, so no half set is stored. For the other states nothing is checked.
   - `tracking_code` is `e.GetCode()`. `parcel_reason` is always set for code 24, also when it is UNSPECIFIED. Log no order id and no user id.
4. **One builder of coded order notices**, in `order.go` beside `orderNotification` (80-88), used by steps 3, 5 and 6:
   ```go
   func codedOrderNotice(user string, code notificationv1.NotificationCode, params *notificationv1.NotificationParams, link string) *notificationv1.Notification
   ```
   Type ORDER, no title, no body. Links: buyer `/account/orders/<id>`, seller `/seller/orders/<id>`.
5. **Cancel by delivery.** `N/internal/events/order.go:176-211` `undoNotices`: today the CANCEL case (188-191) asks `cancelText` (213-226), which answers nothing for the four parcel reasons, so nobody is told. Before it, a case for kind CANCEL with reason PARCEL_RETURNED (9), PARCEL_LOST (10), PARCEL_DAMAGED (11) or PICKUP_FAILED (12):
   - 27 `ORDER_ENDED_BY_DELIVERY_BUYER` to the buyer: `order_id`, `cancel_reason`; `amount` = `money` and `currency` only when `sale_paid_at` is set and `money > 0`; `xu` only when `xu > 0`, also for COD.
   - 28 `ORDER_ENDED_BY_DELIVERY_SELLER` to the seller: `order_id` and `cancel_reason`, never an amount.
   - The unpaid money of a COD cancel is in `UndoDecided.money` (channel NONE, `contexts/ordering/order/internal/store/undo.go:137-143`). Without the check of `sale_paid_at` the buyer would be promised cash that he never paid.
   - Decide by the reason, not by the actor. A missing reader is skipped with the existing warning and the other one is still told. Let `add` (178-184) take a built notice, or add a second closure; the texts of the other notices do not change.
   - Staff who cancel a hanging order (`ADMIN_FORCE_FAIL`) send nothing, as today.
6. **`OrderShipped` becomes code 4.** `order.go:100-112`: `codedOrderNotice(buyer, NOTIFICATION_CODE_ORDER_SHIPPED_BUYER, {order_id, tracking_code}, ...)`. The carrier of the event is not read and `carrier_name` is never set. A blank tracking code leaves the parameter unset; the app then shows its text for an unknown value. That happens only for an event from before L3. Missing `order_id` or `buyer_id` stays permanent. The import `strings` stays for `TrimSpace`.
7. **Wiring.** `N/internal/app/app.go:157-167`, after the order row:
   ```go
   {n.ParcelTopic, n.ParcelDLQTopic, n.ParcelConsumerGroup, events.NewParcelHandler(pool, logger)},
   ```
   It keeps the retry budget of 25 s that all consumers of this service have (`consumer.go:13`): a lost notice is not a lost order. The endless retries of lane E are for `order` only.
8. **Tests that hold the old words.**
   - `order_text_test.go`: delete `TestAShippedOrderNamesItsCarrierOrTheGenericOne` (37-53) and `TestAShippedOrderWithoutATrackingCodeNamesTheOrderInstead` (133-143).
   - `order_test.go:31-36` `shipped()`: carrier empty, code `CC1234567897`. `TestOrderShipped_NotifiesBuyer` (117-136) asks for code 4, the parameters and no title or body. It keeps its name: two specs and two FEATURES entries point to it.
   - `order_build_test.go:42-66` `TestOnlyExpiryAndUnavailableSellerCancelsNotifyTheBuyer` walks every `CancelReason`: skip the four parcel reasons there, and let the new table of step 5 cover them.
   - `decode_test.go:14-30`: a row `"parcel"` with `NewParcelHandler`, own type `ParcelMoved`, foreign `OrderShipped`. `scenarios_test.go:19-31`: a row for the redelivery on Postgres; and one in `TestEventsNeverCreateRowsForOtherUsers`.
9. **README** (`N/README.md`): line 5 ("four Kafka consumers"), the events table (a row for `logistics.events`; the `OrderShipped` row), the sentence that order notices have no code, the paragraph on `UndoDecided`, the consumer names, "shared by all six", the configuration table. Rewrite only these. The count of features there says 186, the file has 200: write the number that is true after your entries.
10. **OpenSpec and FEATURES** as below.

Notes for the reviewer, nothing to build: after an erasure `logistics` sends the hash of the user id, so such a notice is stored for an id that nobody has. It holds an order id and a parcel code, no contact data. Do not compare ids and do not log them.

## Red first

- `TestAParcelMoveGivesTheNoticesOfTheTable` (`parcel_test.go`, on `parcelNotices` through `export_test.go`): walks all of `ParcelState_name` and 99, times both directions and UNSPECIFIED; compares code, reader, parameters, link, and that title and body are empty. Red: no handler.
- `TestARepeatedParcelMoveNotifiesOnce` (Postgres): RETURNING twice gives one notice to the buyer and one to the seller, one ledger row. Red: no handler.
- `TestAFailedNoticeOfAParcelLeavesNone` (Postgres, `failInsertsFor` the seller): RETURNING stores nothing, not the notice of the buyer either, and the retry gives both. Red: no handler.
- `TestAParcelMoveWithoutItsIdsIsPermanent`: no order, no code, no buyer; RETURNING without a seller; broken payload; no event id. Red: no handler.
- `TestAParcelMoveRespectsThePreferences`: ORDER switched off by the buyer, the seller still gets code 26. Red: no handler.
- `TestACancelByDeliveryTellsBothPeople`: four reasons times paid, COD, COD with xu, paid with xu, xu only, nothing left; codes 27 and 28 with exact parameters. COD has no `amount`. Red: today no notice at all.
- `TestACancelByDeliveryWithoutABuyerStillTellsTheSeller`: one warning without a user id. Red: same.
- `TestOrderShipped_NotifiesBuyer` as changed. Red: today a title and a body with the carrier.
- `TestAParcelMoveReachesTheInbox` (`N/internal/app/broker_test.go`, real Redpanda and Postgres): a `ParcelMoved` DELIVERED on `logistics.events` gives code 23 to the buyer; the dead-letter topic holds nothing. Red: no consumer is wired.
- `TestConsumerSettingsDefaults` with the three keys. Red: no fields.

## OpenSpec

Change `parcel-notices`: `proposal.md` with Non-functional requirements, Data classification (order id, parcel code, reason codes; no contact data) and Threat model, `tasks.md`, deltas. A MODIFIED requirement is copied whole with all its scenarios.

| Spec | Requirement | Change |
|---|---|---|
| `notification-order-work` | ADDED "A buyer and a seller follow the parcel" | the table of step 3; scenarios: each state, repeated event, parcel to the shop, missing id (error) |
| `notification-order-work` | ADDED "Both parties are told when a delivery ends the order" | step 5; scenarios: paid, COD, xu, reader missing (error) |
| `notification-order-work` | MODIFIED "A buyer is notified of the payment reminder and the expiry cancel" (67) | "any other `cancel_reason` ... SHALL create no notification" gets the exception of the four parcel reasons |
| `notification-order-work` | MODIFIED "A seller is notified once of a late shipment" (254) | the last scenario (283-287) loses the part about shipping without a code and is renamed "Order work: A late seller is reminded once" |
| `buyer-notifications` | MODIFIED "Shipping an order notifies the buyer" | code 4 with order and parcel code, no carrier; new scenario "Order work: A shipped order reaches the buyer feed once with its parcel code", `VERIFIED BY` `N/internal/events/order_test.go` `TestOrderShipped_NotifiesBuyer` until T has the feature; the scenario "A shipment without a tracking code names the order instead" goes |
| `notification-service-runtime` | MODIFIED "Settings load from the environment with no dependency enable flags" (8), "Kafka consumers run on the SDK loop with a transactional ledger" (154), "Notification rules keep their behaviour on the new wiring" (193) | the parcel consumer, its topic, group and dead letters |
| `typed-app-values` | MODIFIED "A notice is a code with parameters" (417) | notices of parcels, shipped orders and cancels by delivery are codes too; the other notices of orders keep title and body |

CHANGED: the design names two requirements for this lane. The rows for the expiry cancel, the runtime spec and `typed-app-values` are added, because their sentences become false.
P and W add requirements to `typed-app-values` in their own changes; they do not meet this one.

FEATURES: unit `notification`, `N/FEATURES.yaml`, one entry per new scenario beside `notification.order-shipped` (241), `status: not-testable` with `tests:`; T later makes the entry of "Order work: A shipped order reaches the buyer feed once with its parcel code" `automated`. Change `notification.order-shipped` (summary at 243, the deleted test at 263). Delete `notification.a-shipment-without-a-tracking-code-names-the-order-instead` (423). Rename the entry at 616-638 with its scenario: drop the third acceptance line, `status: not-testable`, no `covered_by` (T renames its e2e scenario to the one above). `automated` falls by one in the README; the commit carries `Counts-Fall: <reason>` if the gate asks for it. Check line 917, which names the walked test of step 8.

## Do not touch

- `contracts/**` (P; the entry of `ParcelMoved` in `contracts/event_types_contract_test.go` is E's), `N/internal/store/notice_code_pg_test.go` (P), `infra/**` (P: topics and access), `docs/architecture/**` (integrator), `e2e/**` (T), `apps/**`, `packages/**`.
- Texts and codes of the other order notices: money step M5 rewrites them. No migration.
- `contexts/logistics/**` and `contexts/ordering/**`.

## Proof

```bash
make proto
go test ./contexts/messaging/notification/...
make check UNIT=contexts/messaging/notification
go test ./contracts/...
openspec validate parcel-notices --strict
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
git grep -nE "GHN|GHTK|SPX" -- contexts/messaging
```
`make check` runs with Docker and skips nothing. The last command finds nothing. `parts.py repo` can stay red on the e2e scenario of `order_work.feature` until T has changed it; name that in the report.
