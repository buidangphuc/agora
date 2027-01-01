## Context

`N` = `contexts/messaging/notification/internal`. Codes, parameters, links, the table event -> notice -> reader and all words are in the design of `undo-feedback-contract`. This file says how `notification` keeps them. Lines on `main` at `8a8abd10d`.

What L3 left in `N`:
- `N/events/order.go`: `codedOrderNotice` writes the codes 4, 27 and 28, always with the type ORDER. `undoNotices` exists already, with sentences for all but the cancel by a parcel; the builder below replaces it, and `returnedToBuyer` and `endedByDelivery` with it.
- `N/events/parcel.go`: a second consumer, `notification.parcel` on `logistics.events`, which writes 22 to 26 through `codedOrderNotice` and `notifyRespectingPrefs`. It needs an audience as well, and the guard for erased readers.

How the blocks of L3 change:

| Spec | Block | What this change does to it |
|---|---|---|
| `notification-order-work` | "A buyer is notified of the payment reminder and the expiry cancel" | removed |
| `notification-order-work` | "A late seller is reminded once of the shipment" | MODIFIED: code 3 with order and deadline instead of a title and a body |
| `notification-order-work` | "Both parties are told when a delivery ends the order" | MODIFIED: type MONEY, and told whatever the preferences say |
| `typed-app-values` | "A notice is a code with parameters" | removed and said again without an exception under a new title, parcels and shipped orders included |
| `notification-service-runtime` | "Notification rules keep their behaviour on the new wiring" | MODIFIED: switching ORDER off does not stop a notice about money |

## Migration `0004_notice_audience.up.sql`

```sql
TRUNCATE notifications;
ALTER TABLE notifications ADD COLUMN audience INT NOT NULL CHECK (audience IN (1, 2));
DROP INDEX idx_notifications_user_id;
CREATE INDEX idx_notifications_user_id ON notifications (user_id, created_at DESC, id DESC);
CREATE INDEX idx_notifications_user_audience ON notifications (user_id, audience, created_at DESC, id DESC);
```

Rows from before hold sentences and no audience. They are development data. `TRUNCATE`, because `tools/asdlc/sql_check.py` refuses a DELETE without WHERE; the migration runs as the owner of the tables (`infra/compose/postgres-init/10-create-service-databases.sh`), and no table refers to this one; `processed_events` stays, so nothing is told a second time. No default: an insert without an audience fails, and a test over all handlers finds the one that forgot it.
Down: drop the column and both indexes, create the older index.

## The builder (`N/events/undo_notices.go`, new)

```go
type notice struct {
	Code   notificationv1.NotificationCode
	Params *notificationv1.NotificationParams
	Once   string // the name of its mark; "" for a notice that hangs on the event
}
func returnNotices(e *orderv1.ReturnChanged) (buyer, seller *notice)
func undoNotices(e *orderv1.UndoDecided) (buyer, seller *notice)                 // takes the name of the function of today
func progressNotices(e *orderv1.UndoProgressed) (buyer []notice, seller *notice) // buyer: candidates in order; the handler stores one
```

- Pure functions, one switch over the stage each. Beside the stage they read three facts, each to choose a code and never to compute: the channel NONE with an online payment method (118 instead of 100), the channel NONE of an `UndoProgressed` (113), and the money state PAID_BY_HAND (117 instead of 112). An amount is taken as `order` sent it.
- `tell(buyer, seller, e)` drops the notice of the party that acted (`actor_is_buyer`, `actor_is_seller`), one whose account was erased (`buyer_erased`, `seller_erased`), without a log line, and one whose reader id is empty, with the warning of today. It sets user, audience, link and type.
- The type and the audience come from the code by one function, `kindOf(code)`: MONEY for 9, 27, 28 and 100 to 118, ORDER for the other codes of orders; the audience from the ending `_BUYER` or `_SELLER` of the enum name. A test walks all codes, so a new code without either fails.
- A stage that is UNSPECIFIED or unknown: no notice, no error, one INFO line with the event type. A new stage of a later step then reaches nobody by accident, and the walk test turns red until the table names it.
- The seller of a cancel in CANCELLED_NOT_COLLECTED is told only for a COD order or with `sale_paid_at`, the same condition by which `OrderPlaced` and `OrderPaidEvent` told him of the order.

## Told once per undo

Two notices hang on the undo and not on one event. In the transaction of the event the handler asks the ledger that is already there, `dedupe.Seen(ctx, tx, <name>, undo_id)`. The first time it stores the mark and the notice, later it stores nothing. If the insert fails, both roll back.

| Case | Name of the mark | Gives |
|---|---|---|
| channel NONE and REFUND_REFUSED, MONEY_ON_THE_WAY or MONEY_STUCK | `notification.order.late-money` | the first time 113 and nothing else; later the next row |
| MONEY_STUCK or REFUND_REFUSED | `notification.order.delay` | the first time 111, later nothing |

So the buyer of an unpaid cancel first reads that a late payment came and goes back, and only then that it takes longer. The previous stage is not asked: late money that `payment` first refused comes from REFUND_REFUSED. `progressNotices` gives the candidates in order (113 then 111 for refused or stuck late money), each with the name of its mark; the handler stores the first whose mark is new, or none.

## The other notices of orders

| Event | Code | Parameters |
|---|---|---|
| `OrderPlaced` of a COD order, `OrderPaidEvent` | 1 | order_id, amount (`total_amount + xu_amount`), currency, deadline `ship_by` |
| `OrderPaymentReminder` | 2 | order_id, amount, currency, deadline `payment_due_at` |
| `OrderShipReminder` | 3 | order_id, deadline `ship_by` when set |
| `OrderCompleted` | 7 | order_id, deadline `return_window_ends_at` |

`orderNotification`, `partsText`, `returnedXuText`, `cancelText` and `N/events/vntime.go` go, with `order_text_test.go`, `cod_return_text_test.go` and `xu_refund_text_test.go`. `cancel_delivery_test.go` and `parcel_test.go` stay. Dates are formatted by the page, in Vietnam time.

## Preferences

`notifyFromRespectingPrefs` reads the preferences only when the type is not MONEY. `prefs.Service.Update` refuses `NOTIFICATION_TYPE_MONEY: false` with `INVALID_ARGUMENT`; `true` is dropped. `DefaultPrefs` does not list MONEY, because it is no choice.
A person who switched ORDER off hears of refunds again from this release on. That is the rule of the plan.

## Audience

| Notices | Audience |
|---|---|
| orders, parcels, money | by the ending of the code |
| price drop, back in stock, referral reward | BUYER |
| low stock, listing approved, rejected, banned | SELLER |
| chat | SELLER when the recipient is the `seller_id` of the message, else BUYER |

- `ListNotifications`, `GetUnreadCount` and `MarkAsRead` without an id take the audience. UNSPECIFIED means both; the e2e helpers and an export use it. An unknown number is `INVALID_ARGUMENT`. `total_unread` counts the same audience.
- Two SQL texts for each, with and without the audience, so that each has its index.
- The link of a chat notice stays `/chat/<thread>`. The seller app has no chat page and opens it on the buyer app, as its menu entry does.

## Erased readers

Before a notice of `order.events` is stored, the handler asks `LockUserAndCheckErased` (today `LockSenderAndCheckErased`, used for the sender of a chat message) for its reader and drops the notice when the person is erased. The handler of parcels asks the same. With two readers it locks the smaller id first. The eraser takes the same lock, marks the id and deletes the notices, so there is no gap.
That mark is deleted after 14 days as today (`notification-user-erasure`), and a refund can move later: a buyer may delete the account while a seller still owes the cash (`UserObligations`, `O/store/user_erasure.go:18`). So it covers only the events that were written before `order` heard of the erasure. For every later one `order` sends `buyer_erased` and `seller_erased`, which have no end, and the notice is dropped before anything is asked.

`logistics` has no such mark. After an erasure it sends the hash of the person in `buyer_id` or `seller_id` of `ParcelMoved` (`userHash`, SHA-256 in lowercase hex, the same function as `senderHash` here). That happens when staff cancel an order that hangs, the person is erased, and the parcel then moves. The notice would be stored for an id that nobody has and that no erasure deletes. So the parcel handler drops a notice whose reader id has 64 hex characters: no user id has this form, they are UUIDs. It needs no lookup and has no end. The other reader is still told.

## Decisions

- No second consumer and no read of `payment.events`: `order` tells every stage.
- The handler decides by the stage and by the reason of a cancel, never by the actor's role. The role cannot tell a seller who acts as staff.
- A notice once per undo is a rule of telling, so its marks are here and not in `order`.
