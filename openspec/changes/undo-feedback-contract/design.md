## Context

Numbers, lines and rules were compared with `main` at `8a8abd10d` on 2027-01-01. It holds the steps L3, L5 and L6 of logistics and the payment part of this step; no open branch takes a number of this design. `O` = `contexts/ordering/order/internal`, `A` = `apps/admin/src`, `N` = `contexts/messaging/notification/internal`, `P` = `contexts/payment/payment/internal`, `V` = `packages/web/contract/src/views`.

This file holds what more than one change of the step needs: the changes and their owners, the contract, the table of stages, the table of notices and all words. The other designs only point here.

## The changes of the step

| # | Change | Lanes | Needs | State |
|---|---|---|---|---|
| 1 | `undo-feedback-contract` | contract and words | nothing | can start |
| 2 | `order-tells-the-stage` | order, gateway and one condition of `analytics` | 1 | after 1 |
| 3 | `notices-of-money` | notification | 1 | after 1 |
| 4 | `payment-plain-answers` | payment | nothing | **merged** and archived |
| 5 | `feedback-in-apps` | buyer, seller, admin, e2e: four lanes | 1; its e2e lane also 2, 3 | after 1 |
| 6 | `feedback-removals` | one lane | 2, 3 and 5 | last |

2 and 3 run side by side, and the three app lanes of 5 can start with them, because they are tested against the contract. `A/features/finance/PaymentView.tsx` and `A/lib/gateway/payments.ts` belong to the admin lane, now that 4 is merged. The e2e lane of 5 and then 6 come last.

### Who owns which files

| Lane | Owns | Of these L3 changed (read them as they are on `main`) |
|---|---|---|
| contract and words | `contracts/platform/{order,notification}/v1`, `contracts/README.md`, for this one commit `N/store/notice_code_pg_test.go` (it counts the parameters), `V/**` except `payment.ts`, `packages/web/ui/src/adapters/UndoCard.tsx` | `order.proto`, `notification.proto`, the descriptor tests, `notice_code_pg_test.go`, `V/{orders,notifications,parcels,cancelReasons}.ts`, `V/labels/**`, their tests |
| order and gateway | `contexts/ordering/**`, `edge/gateway/**`, `contexts/analytics/analytics/**` (one condition, its tests and its `FEATURES.yaml`), `docs/runbooks/{alerts,reconciliation}.md` | almost every file of `O/store`, `O/order`, `O/rpc`, `O/app/app.go`; `edge/{policy,write_once,order_staff_policy}*.go`; both runbooks |
| notification | `contexts/messaging/**` | `N/events/{order,events,export_test}.go`, new `N/events/parcel.go` with a consumer of `logistics.events`, `N/app/app.go`, README, FEATURES |
| buyer | `apps/buyer/**` | order page, **pay page** (`checkout/pay/[id]`, it shows `buyerCancelNote` too), `OrderDetailView`, `OrderList`, `OrderTimeline*`, `domain/{lifecycle,orderDetail}.ts`, `refusals.ts`, `lib/gateway/{orders,orders-tracking,notification}.ts` |
| seller | `apps/seller/**` | `OrderDetailView`, `domain/fulfilment.ts` (holds `sellerCancelNote`), order page, `features/{order,seller}/actions.ts`, `lib/gateway/orders.ts` |
| admin | `apps/admin/**`, the row `order/UNDO_NOT_REPEATABLE` of `refusal-reasons.json` | `OrderDetailView`, `OrderControls`, `orderRules.ts`, `lib/gateway/orders.ts` |
| e2e | `e2e/**`, `tools/seed/**` | `order_work_support.py`, `prm_rma_support.py`, new `parcel_support.py`, the order pages |

Every service and app has its own `FEATURES.yaml` and `README.md`; the lane that owns the unit writes them.

## `order.proto`

```proto
// Where a claim, a refund or a cancel is. order computes it at read and puts it into its events; no other code derives it.
// A dispute that is open (M7) and goods on their way back (logistics wave 3) get their own values with those steps.
enum UndoStage {
  UNDO_STAGE_UNSPECIFIED = 0;
  UNDO_STAGE_RETURN_WAITING_SELLER = 1;
  UNDO_STAGE_REFUND_SCHEDULED = 2;        // approved; decided at the latest at the deadline
  UNDO_STAGE_RETURN_REJECTED = 3;
  UNDO_STAGE_RETURN_CLOSED = 4;           // the order was cancelled; the cancel gives back what is left
  UNDO_STAGE_REFUND_BOOKING = 5;          // decided, payment has not booked it
  UNDO_STAGE_MONEY_ON_THE_WAY = 6;
  UNDO_STAGE_MONEY_STUCK = 7;             // booked, every try to send failed
  UNDO_STAGE_REFUND_REFUSED = 8;          // payment did not book it, nobody was charged
  UNDO_STAGE_MONEY_PAID = 9;              // confirmed by the provider, or paid by hand with a bank reference
  UNDO_STAGE_SELLER_OWES_CASH = 10;
  UNDO_STAGE_SELLER_SAYS_PAID = 11;
  UNDO_STAGE_SELLER_OWES_RULED = 12;
  UNDO_STAGE_CASH_CLOSED = 13;            // staff ended the cash without a payment
  UNDO_STAGE_CANCELLED_NOT_COLLECTED = 14;
  UNDO_STAGE_UNDO_DONE = 15;              // nothing is left to do about its money
  UNDO_STAGE_CANCELLED_ALREADY_REFUNDED = 16; // a cancel after earlier refunds took everything; those have their own stages
}

// What the caller of a read may do next. The calls themselves decide again.
enum UndoAction {
  UNDO_ACTION_UNSPECIFIED = 0;
  UNDO_ACTION_APPROVE = 1;
  UNDO_ACTION_REJECT = 2;
  UNDO_ACTION_REFUND_NOW = 3;
  UNDO_ACTION_REPORT_CASH_PAID = 4;
  UNDO_ACTION_CONFIRM_CASH = 5;
  UNDO_ACTION_DISPUTE = 6;        // order allows it; whether a dispute is open already is known to engagement (until M7)
  UNDO_ACTION_CLOSE_CASH = 7;
  UNDO_ACTION_RETRY_BOOKING = 8;
  UNDO_ACTION_REQUEST_RETURN = 9; // of the order, not of one undo
  UNDO_ACTION_CANCEL_ORDER = 10;  // of the order, for its buyer
}

enum ReturnRejectReason {
  RETURN_REJECT_REASON_UNSPECIFIED = 0;
  RETURN_REJECT_REASON_NOT_AS_CLAIMED = 1;
  RETURN_REJECT_REASON_GOODS_USED = 2;
  RETURN_REJECT_REASON_NOT_ENOUGH_PROOF = 3;
  RETURN_REJECT_REASON_SETTLED_WITH_BUYER = 4;
  RETURN_REJECT_REASON_OTHER = 5;
}

enum UndoQueue {
  UNDO_QUEUE_UNSPECIFIED = 0;
  UNDO_QUEUE_WAITING_SELLER = 1;
  UNDO_QUEUE_NOT_BOOKED = 2;
  UNDO_QUEUE_REFUSED = 3;
  UNDO_QUEUE_STUCK = 4;
  UNDO_QUEUE_ON_THE_WAY = 5;
  UNDO_QUEUE_SELLER_OWES = 6;
  UNDO_QUEUE_OWES_RULED = 7;
}

// ListOrderUndos lists what takes back a part of an order: each claim with its refund once decided, each cancel and each goodwill refund, newest
// first. For the buyer, the seller and a user with return.view or refund.view; everybody else gets PERMISSION_DENIED. A read that fails
// fails the call. A claim whose refund cannot be calculated is a row with parts_unknown.
rpc ListOrderUndos(ListOrderUndosRequest) returns (ListOrderUndosResponse);
// QuoteUndo says what a refund would give back now, with the calculation of the decision. It writes nothing and holds nothing: the decision
// can differ when something else is decided in between. It fails with the reasons of the call that it previews. new_return and cancel: the buyer.
// return_id: the seller and a user with return.decide. goodwill: the seller and a user with payment.refund.
rpc QuoteUndo(QuoteUndoRequest) returns (QuoteUndoResponse);
// ListUndoWork is what staff have to look at, oldest first. The queues WAITING_SELLER, SELLER_OWES and OWES_RULED need return.view, the others
// refund.view. counts names only the queues that the caller may open.
rpc ListUndoWork(ListUndoWorkRequest) returns (ListUndoWorkResponse);

message ListOrderUndosRequest { string order_id = 1; }
message ListOrderUndosResponse {
  repeated OrderUndo undos = 1;
  repeated UndoAction order_actions = 2; // REQUEST_RETURN, CANCEL_ORDER; only for the buyer
}

message OrderUndo {
  string undo_id = 1;   // empty until the refund of a claim is decided
  string return_id = 2; // empty for a cancel and for a goodwill refund that goes back through the provider
  string order_id = 3;
  UndoKind kind = 4;    // RETURN for a claim that is not decided
  UndoStage stage = 5;
  google.protobuf.Timestamp opened_at = 6;   // of the request, else of the decision
  google.protobuf.Timestamp stage_at = 7;
  google.protobuf.Timestamp deadline_at = 8; // its meaning is fixed by the stage; unset when nothing ends or begins
  int64 asked_value = 9; // what the claim asked for, money plus xu; 0 without a claim
  // What goes back. For an order that was never paid it is the money that came late, 0 when none did.
  int64 money = 10;
  int64 xu = 11;
  bool estimated = 12;   // not decided: money and xu are what the refund would give now
  bool xu_returned = 13; // promotion took the xu back into the account of the buyer
  UndoChannel channel = 14;
  CancelReason cancel_reason = 15;
  ReturnReason return_reason = 16;
  string return_note = 17; // what the buyer typed; not for staff without return.view
  ReturnRejectReason reject_reason = 18;
  repeated UndoAction allowed_actions = 19;
  // For the seller and staff.
  UndoBearer borne_by = 20;
  int64 platform_voucher = 21;
  int64 seller_net = 22; // what the wallet got or gave; 0 until payment booked it. Above 0 for an order that Agora lost before its cash was collected
  // For staff.
  UndoActor actor = 23;
  platform.payment.v1.UndoBookingState booking_state = 24;
  platform.payment.v1.UndoRefusal refusal = 25;
  string staff_note = 26; // of a goodwill refund or of the close of a cash
  // For all readers.
  bool paid_by_hand = 27;  // MONEY_PAID by a bank transfer of staff, not through the payment method of the order
  bool parts_unknown = 28; // not decided, and the refund cannot be calculated: money and xu are 0 and mean nothing
}

message QuoteUndoRequest {
  string order_id = 1;
  oneof ask {
    QuoteNewReturn new_return = 2;
    string return_id = 3; // the refund of this claim, decided now
    QuoteGoodwill goodwill = 4;
    QuoteCancel cancel = 5;
  }
}
message QuoteNewReturn { int64 amount = 1; }  // money plus xu; 0 asks for all that is left
message QuoteGoodwill {                       // 0 and 0 asks only what is left
  int64 goods_amount = 1;
  int64 shipping_amount = 2;
}
message QuoteCancel {}
message QuoteUndoResponse {
  int64 asked_value = 1;
  int64 goods_value = 2;
  int64 shipping_value = 3;
  int64 money = 4; // 0 when nothing was collected
  int64 xu = 5;
  UndoChannel channel = 6;
  int64 goods_left = 7;    // before this refund, without what other open claims reserve
  int64 shipping_left = 8;
  int64 platform_voucher = 9; // 0 for the buyer
}

message ListUndoWorkRequest {
  UndoQueue queue = 1; // UNSPECIFIED answers the counts only
  platform.common.v1.PageRequest page = 2;
}
message UndoWork {
  OrderUndo undo = 1;
  google.protobuf.Timestamp since = 2; // in this queue
  bool late = 3;                       // over the limit of its queue; the alerts count with the same limits
}
message UndoQueueCount {
  UndoQueue queue = 1;
  int32 count = 2; // 1000 means 1000 or more
  google.protobuf.Timestamp oldest_since = 3;
}
message ListUndoWorkResponse {
  repeated UndoWork items = 1;
  platform.common.v1.PageResponse page = 2; // total is -1
  repeated UndoQueueCount counts = 3;
}

message DecideReturnRequest {  // existing
  ReturnRejectReason reject_reason = 3; // required for REJECT, refused for every other decision
}
message StaffReturnRow {  // existing
  OrderUndo undo = 3;
}
```

New fields of the three events. Nothing else changes in them.

| Event | Fields |
|---|---|
| `UndoDecided` | `UndoStage stage = 32`, `google.protobuf.Timestamp deadline_at = 33`, `platform.payment.v1.PaymentMethod payment_method = 34` (of the order), `bool actor_is_buyer = 35`, `bool actor_is_seller = 36`, `bool buyer_erased = 37`, `bool seller_erased = 38`, `bool closes_goods = 39` |
| `ReturnChanged` | `UndoStage stage = 14` (UNSPECIFIED for REFUND_DECIDED: `UndoDecided` tells it), `deadline_at = 15`, `int64 money = 16`, `int64 xu = 17` (both only for APPROVED, as the refund would be now), `ReturnRejectReason reject_reason = 18`, `bool actor_is_buyer = 19`, `bool actor_is_seller = 20`, `bool buyer_erased = 21`, `bool seller_erased = 22` |
| `UndoProgressed` | `int32 version = 11`, `UndoStage stage = 12`, `UndoStage previous_stage = 13`, `deadline_at = 14`, `UndoActor actor = 15`, `PaymentMethod payment_method = 16`, `bool actor_is_buyer = 17`, `bool actor_is_seller = 18`, `UndoChannel channel = 19`, `bool buyer_erased = 20`, `bool seller_erased = 21` |

- The comment of `UndoProgressed` becomes "The stage of an undo changed after its decision. Event id undo-progressed:<undo_id>:<version>". `money` = "what goes back: the cash that the seller owes, the money that came late, else the money part".
- The comment of `UndoMoneyRepeated.undo` gets "its stage is the one of the decision, not of today".
- `actor_is_buyer` and `actor_is_seller` say whether the person who acted is a party of the order, in whatever role. A role alone cannot tell: a member of staff who also sells acts as STAFF on an own order (`accessTo`, `O/rpc/order.go:354`). No id is added to an event.
- `buyer_erased` and `seller_erased` say that the account of the party was erased, so nobody may be told in that name. The ids stay, because `payment` books by them.
- `closes_goods` is true for the one undo after which nothing of the goods stays with the buyer as sold, and false for every other. `all_goods_undone` cannot say it: every cancel has it, also one after a return that closed the goods, while a goodwill refund of an order whose goods vouchers paid never has it. `analytics` has guessed the difference from three amounts and misses one case: goods that a **shop** voucher paid wholly, a goodwill refund of the whole shipping, then a cancel by the parcel. There `before_value` equals `order_value` and `platform_voucher_goods` is 0, exactly as in a cancel after a closing return, so no present field tells the two apart. `order` knows it: `undocalc` computes `GoodsClosed` before and after. Comment of the field: "the goods are undone with this undo and were not before; at most one undo of an order".
- `UndoProgressed.channel` NONE says that the money came after the cancel. The stage before cannot say it: late money that was refused first comes from REFUND_REFUSED.

## `notification.proto`

```proto
enum NotificationType {  // existing
  NOTIFICATION_TYPE_MONEY = 7; // of a claim, a refund or a cancel; cannot be switched off
}
enum NotificationAudience {
  NOTIFICATION_AUDIENCE_UNSPECIFIED = 0;
  NOTIFICATION_AUDIENCE_BUYER = 1;
  NOTIFICATION_AUDIENCE_SELLER = 2;
}
message NotificationParams {  // existing
  optional platform.order.v1.UndoKind undo_kind = 18;
  optional platform.order.v1.ReturnReason return_reason = 19;
  optional platform.order.v1.ReturnRejectReason reject_reason = 20;
  optional platform.payment.v1.PaymentMethod payment_method = 21;
}
message Notification { NotificationAudience audience = 11; }                 // existing message
message ListNotificationsRequest { NotificationAudience audience = 3; }     // UNSPECIFIED: both; total_unread counts the same rows
message MarkAsReadRequest { NotificationAudience audience = 2; }            // only with an empty id; UNSPECIFIED: both
message GetUnreadCountRequest { NotificationAudience audience = 1; }        // UNSPECIFIED: both
```

Codes. The contract has kept "numbers from 100 on" for the money flows since the typed codes step, and the line still stands after L3, which took 22 to 28 and the parameters 16 and 17. So the new codes start at 100 and leave 29 to 99 to logistics.

A parameter with `?` is optional: without it the text is a whole sentence without that phrase. Every other one is required: without it the text is the one of an unknown notice. `deadline?` is optional everywhere, because a window can be unset. Of `amount?` and `xu?` in 101, 103 and 106 at least one is there.

| Code | Parameters | Link |
|---|---|---|
| 1 `ORDER_PLACED_SELLER`, 2 `ORDER_PAYMENT_DUE_BUYER`, 3 `ORDER_SHIP_OVERDUE_SELLER`, 7 `ORDER_COMPLETED_BUYER` | as the contract says today, with `deadline?` | as today |
| 9 `RETURN_REQUESTED_SELLER` | order_id, amount (money and xu), deadline? (answer by) | seller, returns |
| 27, 28 of L3 | unchanged; `amount?` and `xu?` of 27 may both be missing | unchanged |
| 100 `ORDER_CANCELLED_UNPAID_BUYER` | order_id, cancel_reason, xu? | buyer |
| 101 `ORDER_CANCELLED_REFUND_BUYER` | order_id, cancel_reason, amount? (money), xu? | buyer, returns |
| 102 `ORDER_CANCELLED_SELLER` | order_id, cancel_reason | seller |
| 103 `REFUND_SCHEDULED_BUYER` | order_id, amount? (money), xu?, deadline? | buyer, returns |
| 104 `REFUND_SCHEDULED_SELLER` | order_id, amount (money and xu), deadline? | seller, returns |
| 105 `RETURN_REJECTED_BUYER` | order_id, reject_reason, deadline? (dispute by) | buyer, returns |
| 106 `REFUND_DECIDED_BUYER` | order_id, amount? (money), xu? | buyer, returns |
| 107 `REFUND_DECIDED_SELLER` | order_id, amount (money and xu), undo_kind, return_reason | seller, returns |
| 108 `SELLER_OWES_CASH_BUYER` | order_id, amount (cash), xu?, deadline? (dispute from) | buyer, returns |
| 109 `SELLER_OWES_CASH_SELLER` | order_id, amount (cash) | seller, returns |
| 110 `SELLER_SAYS_PAID_BUYER` | order_id, amount (cash), deadline? (object by) | buyer, returns |
| 111 `REFUND_DELAYED_BUYER` | order_id | buyer, returns |
| 112 `REFUND_ARRIVED_BUYER` | order_id, amount (money), payment_method | buyer, returns |
| 113 `LATE_MONEY_BUYER` | order_id, amount? (money; `payment` names none while it refuses) | buyer, returns |
| 114 `CASH_CLOSED_BUYER` | order_id, amount (cash) | buyer, returns |
| 115 `CASH_CLOSED_SELLER` | order_id, amount (cash) | seller, returns |
| 116 `ORDER_CANCELLED_ALREADY_REFUNDED_BUYER` | order_id, cancel_reason | buyer, returns |
| 117 `REFUND_PAID_BY_HAND_BUYER` | order_id, amount (money) | buyer, returns |
| 118 `ORDER_CANCELLED_BEFORE_PAYMENT_BUYER` | order_id, cancel_reason, xu? | buyer |

Links: buyer `/account/orders/<id>`, seller `/seller/orders/<id>`, "returns" adds `?tab=returns`. The codes 5, 6, 8 and 10 to 13 were never written. They mix a decided refund with one that arrived, or split one fact by the kind of money. `feedback-removals` takes them out.

## The table of stages

`order` holds it once (`O/store/stage.go`). The first row that matches wins. "Undo" is a row of `order_undos`.

| # | State | Stage |
|---|---|---|
| 1 | claim without undo: PENDING, APPROVED, REJECTED, CLOSED | RETURN_WAITING_SELLER, REFUND_SCHEDULED, RETURN_REJECTED, RETURN_CLOSED |
| 2 | channel SELLER_CASH, money above 0, whatever the booking: `seller_owes`, `seller_says_paid`, `seller_owes_ruled`, `cash_done`, `cash_closed` | SELLER_OWES_CASH, SELLER_SAYS_PAID, SELLER_OWES_RULED, UNDO_DONE, CASH_CLOSED |
| 3 | channel NONE, `not_collected` or `nothing_to_send`, last code ABOVE_RECEIPT | REFUND_REFUSED |
| 4 | channel NONE, `not_collected` or `nothing_to_send`; and a cancel with value 0 and before_value 0 on any channel | CANCELLED_NOT_COLLECTED |
| 5 | a cancel with value 0 and before_value above 0, whatever the booking | CANCELLED_ALREADY_REFUNDED |
| 6 | booking REFUSED | REFUND_REFUSED |
| 7 | booking WAITING | REFUND_BOOKING |
| 8 | BOOKED: `to_send`, `on_the_way`, `stuck`, `paid` or `paid_by_hand`, `nothing_to_send` | REFUND_BOOKING, MONEY_ON_THE_WAY, MONEY_STUCK, MONEY_PAID, UNDO_DONE |

Why these rows:
- **2 before 6.** The cash does not depend on `payment`. When `payment` refuses a cash undo, the seller still has to pay the buyer, and the buyer must keep his button. Staff see the refusal beside the stage and in the queue REFUSED, which looks at the booking and not at the stage.
- **3.** For an unpaid order `payment` answers ABOVE_RECEIPT only when money did arrive (`closeUnpaid` and `transfer`, `P/store/undo_book.go:273-353`). To say that nothing came would then be false, also while staff ask again. So `RetryUndoBooking` keeps the last code until an answer comes.
- **4.** An order that vouchers paid in full has the channel PROVIDER and the value 0. Nothing was collected from its buyer.
- **5.** A goodwill refund may give back all of a paid order that is on the road (`CheckGoodwill`, `O/store/goodwill.go:71`; only a cash order has to be delivered for it), and the delivery can cancel it later, or staff, 14 days after the hand-over and only without a delivery (`HangsAfter`). That cancel has value 0 as well, but its buyer did pay. The money has the stage of the earlier refund; this row promises none and claims no arrival. It is a stage and not a case of UNDO_DONE, so that no app has to compare amounts to choose the words.
- **4 and 5 hide the booking.** Staff see it as a fact below the sentence and in the queues.
- **8, `to_send`.** It is left when `order` meets a transfer state that it does not know (`O/store/undo_answer.go:40`).
- **SELLER_OWES_RULED** is reachable since M2: a ruling for the buyer that writes the undo starts there. It gets its stage and the words that the apps show today. Its notices, the hold in the wallet and the sentence about it stay with M7.
- **RETURN_CLOSED** is written by every cancel for the open claims of its order (`closeClaims`, `O/store/parcel.go:30`). Since L3 a return needs a delivery and a delivered order cannot be cancelled, so only an order from before can have both; the stage stays because the code writes it. The words name the cancel, not goods that were not sent.
- **CASH_CLOSED** is not UNDO_DONE, because nobody confirmed that the buyer has the cash.
- The xu are not a stage. They come back beside the money, sooner or later than it, and are a line of their own.

| Stage | `deadline_at` | Meaning |
|---|---|---|
| RETURN_WAITING_SELLER | `auto_approve_at` | the system approves then |
| REFUND_SCHEDULED | `auto_refund_at` | the system decides the refund then |
| RETURN_REJECTED | order COMPLETED: the later of `status_changed_at` + 7 days and `return_window_ends_at`; SHIPPED: `status_changed_at` + 7 days; CANCELLED: none | the buyer can dispute until then. It can move later when the order completes, never earlier |
| SELLER_OWES_CASH | `dispute_from` | the buyer can dispute **from** then |
| SELLER_SAYS_PAID | `money_state_at` + 7 days | the cash counts as paid then |
| every other | none | |

The dates come from the columns and constants of the sweeps and of `CanEscalate`. On `dev` the windows are seconds long, so no text names a number of days.

| Stage | Buyer | Seller | `return.decide` |
|---|---|---|---|
| RETURN_WAITING_SELLER | - | APPROVE, REJECT | APPROVE, REJECT |
| REFUND_SCHEDULED | - | REFUND_NOW, REJECT | REFUND_NOW, REJECT |
| RETURN_REJECTED | DISPUTE while `CanEscalate` | - | - |
| SELLER_OWES_CASH | CONFIRM_CASH; DISPUTE from the deadline | REPORT_CASH_PAID | CLOSE_CASH |
| SELLER_SAYS_PAID | CONFIRM_CASH; DISPUTE until the deadline | - | - |
| SELLER_OWES_RULED | CONFIRM_CASH | - | CLOSE_CASH |
| every other | - | - | - |

`refund.decide` gets RETRY_BOOKING by the booking and the money, not by the stage: REFUSED, WAITING for more than 15 minutes, or `on_the_way` for more than 3 days. A STUCK transfer is decided in `payment` (`ResolveProviderRefund`), so `order` offers nothing for it and the page links there. On a cancelled order a claim offers nothing. A person with two roles gets both sets.
For the order itself: REQUEST_RETURN when `CreateReturnRequest` would accept at least 1 đồng, which since L3 needs `delivered_at`, for a COMPLETED order too; CANCEL_ORDER when `CancelOrder` would accept the buyer. The forced cancel of an order that hangs is no action here: it stays a rule of `/admin/orders`.

## The table of notices

"Told" already leaves out the one who acted: a row for the buyer needs `actor_is_buyer` false, a row for the seller `actor_is_seller` false. One event may give two notices, in one transaction with its duplicate mark. Each fact has one event that tells it, so nobody reads it twice.

| Event | Case | Buyer | Seller |
|---|---|---|---|
| `ReturnChanged` | PENDING | - | 9 |
| | APPROVED | 103 | 104 |
| | REJECTED | 105 | - |
| | REFUND_DECIDED, CLOSED | - (`UndoDecided` tells it) | - |
| `UndoDecided` | CANCEL, reason PARCEL_RETURNED, PARCEL_LOST, PARCEL_DAMAGED, PICKUP_FAILED | 27 | 28 |
| | CANCEL, stage CANCELLED_NOT_COLLECTED, channel NONE and a payment method other than COD and NOT_NEEDED | 118 | - (he was never told of the order) |
| | CANCEL, stage CANCELLED_NOT_COLLECTED, every other | 100 | 102, only when he was told of the order: COD, or `sale_paid_at` set |
| | CANCEL, stage CANCELLED_ALREADY_REFUNDED | 116 | 102 |
| | CANCEL, stage REFUND_BOOKING | 101 | 102 |
| | RETURN or GOODWILL, stage REFUND_BOOKING | 106 | 107 |
| | RETURN or GOODWILL, stage SELLER_OWES_CASH | 108 | 109 |
| | stage SELLER_OWES_RULED | - (M7) | - (M7) |
| `UndoProgressed` | SELLER_SAYS_PAID | 110 | - |
| | channel NONE: the first of REFUND_REFUSED, MONEY_ON_THE_WAY and MONEY_STUCK for this undo | 113 | - |
| | MONEY_STUCK or REFUND_REFUSED, the first of them for this undo that did not give 113 | 111 | - |
| | MONEY_PAID, `money_state` PAID_BY_HAND | 117 | - |
| | MONEY_PAID, every other | 112 | - |
| | CASH_CLOSED | 114 | 115 |
| | every other stage, and every stage after a retry | - | - |
| `UndoMoneyRepeated` | always | - | - |

- An undo that staff ask about again goes from REFUND_REFUSED back to REFUND_BOOKING. "Đã chấp nhận hoàn" hangs on `UndoDecided` alone and is not sent again.
- An answer may skip a stage. The notice follows the stage that was reached. Late money that is first heard of as paid gives 112 or 117 alone; 118 has already said that money which was sent comes back.
- 113 comes before any word about a delay. Refused, asked again, on its way, stuck, paid gives 113, nothing, nothing, 111, 112. While staff ask again the stage stays REFUND_REFUSED, so there is no event.
- A ruling for the buyer on an order that was paid online writes a RETURN undo in REFUND_BOOKING. It gives 106 and 107 like every other refund; today it gives the notice of the buyer only. What the ruling itself says is told in M7.
- The type of 9, 27, 28 and 100 to 118 is MONEY. 1, 2, 3, 4, 7 and 22 to 26 stay ORDER.
- `ReturnChanged` CLOSED comes before the `UndoDecided` of its cancel, with the actor of the cancel. It tells nobody, whoever cancelled.

What differs from section 9 of the plan:

| Plan | Here | Why |
|---|---|---|
| a seller hears of every cancel | not of an online order that was never paid | he was never told that it exists (`N/events/order.go:121`) |
| the seller hears of an approval by the timer | also of one by staff | the same: he did not do it himself |
| "Bạn chưa bị thu tiền" for every unpaid cancel | only for COD and for an order that vouchers paid; else "Agora chưa nhận được thanh toán. Nếu bạn đã trả tiền, tiền sẽ được trả lại đủ." | `order` knows only that it heard of no payment. The bank of the buyer may have taken the money seconds before |
| MONEY_PAID names the payment method | not when staff paid by hand | that is a bank transfer, made because the way back was closed |
| CASH_CLOSED has no row | stage and notices for both | staff ended a debt between them |
| REFUND_REFUSED "as MONEY_STUCK" | one notice 111 per undo for both | the buyer has nothing to do either way |
| "{xu} đã về, dùng đến {ngày}" | "đã được trả vào tài khoản xu", with a link to the xu page | `ReturnXu` names no end date, and old xu can expire at once. The xu page shows both |
| `UndoProgressed` carries borne_by, cash_debt, xu_returned, xu_expired, code | not added | nobody reads them before M7 |
| a line about the voucher | left out | `order` does not know what `promotion` did with it |

## Words

`V/labels/{types,vi,en}.ts` get the sets below. `undoStage*` and the sets of enums are `Record<keyof typeof <Enum>, string>`, so a value without a text does not compile. `labels.test.ts` ties each to its proto enum. The wording rule of the plan holds: decided = "đã chấp nhận hoàn", "sẽ"; booked = "đang chuyển"; confirmed = "đã về"; said by the seller = "người bán báo".

`undoStage`, the short word of the badge, the same for all readers:

| Stage | Word |
|---|---|
| RETURN_WAITING_SELLER | Chờ người bán trả lời |
| REFUND_SCHEDULED | Đã duyệt |
| RETURN_REJECTED | Đã từ chối |
| RETURN_CLOSED | Đã đóng |
| REFUND_BOOKING | Đã chấp nhận hoàn |
| MONEY_ON_THE_WAY | Đang chuyển tiền |
| MONEY_STUCK | Chuyển tiền chậm |
| REFUND_REFUSED | Đang kiểm tra |
| MONEY_PAID | Tiền đã về |
| SELLER_OWES_CASH | Chờ trả tiền mặt |
| SELLER_SAYS_PAID | Người bán báo đã trả |
| SELLER_OWES_RULED | Phải trả theo phán quyết |
| CASH_CLOSED | Agora đã đóng |
| CANCELLED_NOT_COLLECTED | Chưa nhận thanh toán |
| UNDO_DONE | Đã xong |
| CANCELLED_ALREADY_REFUNDED | Không còn khoản hoàn |

`undoStageBuyer`, `undoStageSeller`, `undoStageStaff`, the sentence below it:

| Stage | Buyer | Seller | Staff |
|---|---|---|---|
| RETURN_WAITING_SELLER | Đã gửi yêu cầu. Đang chờ người bán trả lời{before}. | Đang chờ bạn trả lời{before}. | Người bán chưa trả lời. Hạn trả lời{at}. |
| REFUND_SCHEDULED | Yêu cầu đã được chấp nhận. Khoản hoàn{expected} được chốt{latest}. | Bạn có thể hoàn ngay. Hệ thống tự chốt khoản hoàn{latest}. | Đã duyệt. Hệ thống tự chốt khoản hoàn{latest}. |
| RETURN_REJECTED | Yêu cầu bị từ chối: {rejectReason}.{disputeBefore} | Đã từ chối: {rejectReason}. | Đã từ chối: {rejectReason}. |
| RETURN_CLOSED | Yêu cầu đã đóng vì đơn đã hủy. | Yêu cầu đã đóng vì đơn đã hủy. | Yêu cầu đã đóng vì đơn đã hủy. |
| REFUND_BOOKING | Đã chấp nhận hoàn {parts}. | Đã chấp nhận hoàn {total}. Đang ghi sổ, ví chưa bị trừ. | Đang chờ thanh toán ghi sổ {total}. |
| MONEY_ON_THE_WAY | {money} đang được chuyển về {destination}. | Tiền đang được chuyển cho người mua. | Đang chuyển {money} cho người mua. |
| MONEY_STUCK | Tiền về chậm hơn dự kiến. Agora đang xử lý, bạn không cần làm gì. | Agora đang xử lý việc chuyển tiền, bạn không cần làm gì. | Chuyển {money} thất bại, cần xử lý ở trang Hoàn tiền. |
| REFUND_REFUSED | Khoản hoàn chậm hơn dự kiến. Agora đang xử lý, bạn không cần làm gì. | Agora đang kiểm tra khoản hoàn này. Ví chưa bị trừ. | Thanh toán từ chối ghi sổ: {refusal}. |
| MONEY_PAID | {money} {arrival}. | Đã hoàn xong {money} cho người mua. | Đã hoàn xong {money}. |
| SELLER_OWES_CASH | Người bán cần trả bạn {money} tiền mặt.{disputeFrom} | Trả {money} tiền mặt cho người mua, rồi bấm "Đã trả". | Người bán chưa trả {money} tiền mặt. |
| SELLER_SAYS_PAID | Người bán báo đã trả {money}.{objectBefore} | Chờ người mua xác nhận đã nhận {money}. | Người bán báo đã trả {money}, chờ người mua xác nhận. |
| SELLER_OWES_RULED | Agora yêu cầu người bán trả bạn {money}. | Agora yêu cầu bạn trả {money} cho người mua. | Người bán phải trả {money} theo phán quyết. |
| CASH_CLOSED | Agora đã đóng khoản tiền mặt {money} này. | Agora đã đóng khoản tiền mặt {money} này. | Đã đóng khoản tiền mặt {money}. |
| CANCELLED_NOT_COLLECTED | Đơn đã hủy. {charge} | Đơn đã hủy, chưa nhận được tiền của người mua. | Đơn đã hủy, chưa nhận được tiền. |
| UNDO_DONE | Khoản hoàn này đã xong. | Khoản hoàn này đã xong. | Khoản hoàn này đã xong. |
| CANCELLED_ALREADY_REFUNDED | Đơn đã hủy. Mọi khoản của đơn đã được chấp nhận hoàn trước đó. | Đơn đã hủy. Mọi khoản của đơn đã được chấp nhận hoàn trước đó. | Đơn đã hủy. Mọi khoản của đơn đã được chấp nhận hoàn trước đó. |

UNSPECIFIED, and a stage that the build does not know: "Chưa đọc được trạng thái này." for each reader.

Placeholders that always have a value: `{money}`, `{xu}`, `{parts}`, `{total}` (money plus xu, as money), `{rejectReason}`, `{refusal}`, `{destination}`, `{charge}`, `{arrival}`. Placeholders that are a phrase or nothing, so that a missing date never spoils a sentence:

| Placeholder | Phrase | When |
|---|---|---|
| `{before}` | " trước {deadline}" | the deadline is set |
| `{at}` | ": {deadline}" | the deadline is set, else " chưa có" |
| `{latest}` | " chậm nhất {deadline}" | the deadline is set |
| `{disputeBefore}` | " Bạn có thể khiếu nại trước {deadline}." | the deadline is set |
| `{disputeFrom}` | " Nếu chưa nhận được, bạn có thể khiếu nại từ {deadline}." | the deadline is set |
| `{objectBefore}` | " Nếu chưa nhận được, hãy báo trước {deadline}." | the deadline is set |
| `{expected}` | " {parts}" | `parts_unknown` is false |
| `{ofAmount}` | " {amount}" | the amount is there |
| `{xuBack}` | " {xu} sẽ về tài khoản xu của bạn." | xu are above 0 |

Two placeholders choose between two phrases:

| Placeholder | Phrase | When |
|---|---|---|
| `{charge}` | "Agora chưa nhận được thanh toán. Nếu bạn đã trả tiền, tiền sẽ được trả lại đủ." | channel NONE and a payment method other than COD and NOT_NEEDED. It stays true before and after `payment` answers |
| | "Bạn chưa bị thu tiền." | else |
| `{arrival}` | "đã được Agora chuyển khoản cho bạn" | `paid_by_hand` |
| | "đã về {destination}" | else |

`{charge}` is one function, `chargeText(channel, method)`, so that the dialog of a cancel reads the same as the stage. All are the set `phrase`. Dates are written with `formatDateTime` in Vietnam time.

`undoFact`, lines below the sentence:

| Fact | Reader | Text |
|---|---|---|
| XU_COMING: xu above 0, not returned, stage 5 to 15 | buyer | {xu} sẽ về tài khoản xu của bạn. |
| XU_RETURNED | buyer | {xu} đã được trả vào tài khoản xu của bạn. |
| LESS_THAN_ASKED: decided, `asked_value` above money plus xu | all | Yêu cầu {asked}, chấp nhận {total} vì phần còn lại của đơn không đủ. |
| LATE_MONEY: channel NONE, money above 0 | buyer | Tiền đến sau khi đơn đã hủy nên được trả lại đủ. |
| BORNE_BY_AGORA: the channel is not NONE and the stage is neither CANCELLED_NOT_COLLECTED nor CANCELLED_ALREADY_REFUNDED | seller, staff | Agora chịu khoản hoàn này. |
| WALLET: `seller_net` below 0, in every stage and channel | seller | Ví đã trừ {amount}. |
| WALLET_ADDED: `seller_net` above 0, in every stage and channel | seller | Ví được cộng {amount}. |
| PARTS_UNKNOWN: `parts_unknown` | all | Chưa tính được số tiền hoàn. |
| BOOKING_REFUSED: decided, booking REFUSED, stage not REFUND_REFUSED | staff | Thanh toán từ chối ghi sổ: {refusal}. |
| BOOKING_WAITING: decided, booking WAITING, stage not REFUND_BOOKING | staff | Đang chờ thanh toán ghi sổ. |

WALLET is a fact and not a part of three sentences, because the wallet also pays for the xu and the platform voucher of a cash refund (17.483đ in the example of the plan) and for a refund of xu alone.
WALLET_ADDED exists since L3: an order that Agora lost or damaged is borne by Agora, and for a cash order `payment` then pays the goods into the wallet of the seller (`P/store/undo_book.go:232`), although nothing was collected and nothing goes back to the buyer. So the seller reads CANCELLED_NOT_COLLECTED with "Ví được cộng …", and not that Agora bears a refund that does not exist.

Other sets:

| Set | Texts |
|---|---|
| `undoKind` | CANCEL "Hủy đơn", RETURN "Trả hàng", GOODWILL "Hoàn tiền thiện chí" |
| `returnReason` | CHANGED_MIND "người mua đổi ý", DEFECTIVE "sản phẩm bị lỗi", WRONG_ITEM "giao sai sản phẩm", NOT_RECEIVED "chưa nhận được hàng", DAMAGED "sản phẩm bị hư hỏng", OTHER "lý do khác", UNSPECIFIED "trả hàng" |
| `returnRejectReason` | NOT_AS_CLAIMED "hàng không có vấn đề như đã báo", GOODS_USED "hàng đã qua sử dụng", NOT_ENOUGH_PROOF "chưa đủ thông tin để xác nhận", SETTLED_WITH_BUYER "hai bên đã thỏa thuận cách khác", OTHER "lý do khác", UNSPECIFIED "không nêu lý do" |
| `undoRefusal` | INVALID_UNDO "phiếu hoàn không hợp lệ, hãy báo kỹ thuật", NO_SETTLED_PAYMENT "không tìm thấy khoản đã thu", SALE_MISMATCH "đơn không khớp với khoản đã thu", ABOVE_PAYMENT "vượt phần còn lại của khoản đã thu", ABOVE_RECEIPT "vượt số tiền đã nhận", UNSPECIFIED "chưa rõ lý do" |
| `undoQueue` | WAITING_SELLER "Chờ người bán trả lời", NOT_BOOKED "Chờ ghi sổ", REFUSED "Bị từ chối ghi sổ", STUCK "Chuyển tiền thất bại", ON_THE_WAY "Đang chuyển tiền", SELLER_OWES "Chờ trả tiền mặt", OWES_RULED "Phải trả theo phán quyết" |
| `undoAction` | APPROVE "Duyệt", REJECT "Từ chối", REFUND_NOW "Hoàn tiền", REPORT_CASH_PAID "Đã trả", CONFIRM_CASH "Đã nhận tiền", DISPUTE "Khiếu nại lên Agora", CLOSE_CASH "Đóng khoản tiền mặt", RETRY_BOOKING "Ghi sổ lại", REQUEST_RETURN "Yêu cầu trả hàng", CANCEL_ORDER "Hủy đơn" |
| `refundDestination` | MOCK_MOMO "ví điện tử của bạn", MOCK_BANK "tài khoản ngân hàng của bạn", MOCK_CARD "thẻ của bạn", OTHER "nguồn tiền bạn đã thanh toán" |

The destination is the payment method of the order. `payment` accepts an attempt only with that method (`P/payment/attempt.go:142`), so it is where the money came from and where the provider sends it. A payment by hand goes to a bank account and never names it (`{arrival}`, code 117).

Notices:

| Code | Title | Body |
|---|---|---|
| 1 | Đơn hàng mới | Đơn {orderId} trị giá {amount}.{shipBy} |
| 2 | Đơn hàng sắp hết hạn thanh toán | Đơn {orderId} ({amount}) cần thanh toán{before}. |
| 3 | Đơn hàng đã quá hạn gửi | Đơn {orderId} chưa được gửi.{shipBy} |
| 7 | Đơn hàng đã hoàn tất | Đơn {orderId} đã hoàn tất. Hãy đánh giá sản phẩm.{returnUntil} |
| 9 | Yêu cầu trả hàng mới | Đơn {orderId} có yêu cầu trả hàng {amount}. Hãy trả lời{before}. |
| 27 | as L3 | {cancelReason}{refundBack} |
| 100, 118 | Đơn hàng đã bị hủy | Đơn {orderId}: {cancelReason} and the first phrase of `{charge}` for 118, the second for 100, then {xuBack} |
| 101 | Đơn hàng đã bị hủy và sẽ được hoàn | Đơn {orderId}: {cancelReason} Bạn sẽ được hoàn {parts}. |
| 102 | Một đơn của shop đã bị hủy | Đơn {orderId}: {cancelReason} Nếu chưa gửi hàng, đừng gửi nữa. |
| 103 | Yêu cầu trả hàng đã được chấp nhận | Đơn {orderId}: khoản hoàn dự kiến {parts} được chốt{latest}. |
| 104 | Yêu cầu trả hàng đã được duyệt thay bạn | Đơn {orderId}: khoản hoàn {amount} được chốt{latest}. |
| 105 | Yêu cầu trả hàng bị từ chối | Đơn {orderId}: {rejectReason}.{disputeBefore} |
| 106 | Khoản hoàn đã được chấp nhận | Đơn {orderId} được chấp nhận hoàn {parts}. |
| 107 | Đơn của shop có khoản hoàn | Đơn {orderId} được chấp nhận hoàn {amount} cho người mua: {undoReason}. |
| 108 | Người bán cần trả bạn tiền mặt | Đơn {orderId}: người bán cần trả bạn {amount} tiền mặt.{disputeFrom}{xuBack} |
| 109 | Bạn cần trả tiền mặt cho người mua | Đơn {orderId}: trả {amount} cho người mua, rồi bấm "Đã trả". |
| 110 | Người bán báo đã trả tiền mặt | Đơn {orderId}: người bán báo đã trả {amount}.{objectBefore} |
| 111 | Khoản hoàn chậm hơn dự kiến | Đơn {orderId}: Agora đang xử lý, bạn không cần làm gì. |
| 112 | Tiền hoàn đã về | Đơn {orderId}: {amount} đã về {destination}. |
| 113 | Khoản thanh toán đến muộn sẽ được trả lại | Khoản thanh toán{ofAmount} của đơn {orderId} đến sau khi đơn đã hủy và sẽ được trả lại đủ. |
| 114 | Khoản tiền mặt đã được đóng | Đơn {orderId}: Agora đã đóng khoản {amount} mà người bán cần trả bạn. |
| 115 | Bạn không còn khoản tiền mặt phải trả | Đơn {orderId}: Agora đã đóng khoản {amount} bạn cần trả người mua. |
| 116 | Đơn hàng đã bị hủy | Đơn {orderId}: {cancelReason} Mọi khoản của đơn đã được chấp nhận hoàn trước đó. |
| 117 | Tiền hoàn đã được chuyển khoản | Đơn {orderId}: Agora đã chuyển khoản {amount} cho bạn. |

More phrases: `{shipBy}` " Hạn gửi hàng: {deadline}.", `{returnUntil}` " Có thể trả hàng đến hết {date}.", `{refundBack}` " Bạn sẽ được hoàn {parts}." or nothing. `{undoReason}` is `undoKind` GOODWILL in lower case, or `returnReason`. `{cancelReason}` is the full sentence of `BUYER_CANCEL_TEXT` or `SELLER_CANCEL_TEXT` (`V/cancelReasons.ts` of L3), chosen by the reader of the code.
102 says "Nếu chưa gửi hàng", because staff may also cancel an order that hangs on the road.

English texts say the same and use the same placeholders.

## Functions in `packages/web/contract`

```ts
// V/money.ts (new)
export type Amount = number | bigint | string;
export function formatMoney(value: Amount, language?: Language): string;            // 75.290đ
export function formatXu(value: Amount, language?: Language): string;               // 7.106 xu
export function formatParts(money: Amount, xu: Amount, language?: Language): string; // 75.290đ và 7.106 xu; one part alone; 0đ for nothing

// V/undos.ts (new)
export type UndoReader = "buyer" | "seller" | "staff";
export interface ViewUndo {
  key: string; undoId: string; returnId: string; orderId: string; // key: undoId, else returnId
  kind: UndoKind; stage: UndoStage; channel: UndoChannel; borneBy: UndoBearer; actor: UndoActor;
  openedAt: string; stageAt: string; deadlineAt: string;          // ISO, "" when unset
  asked: number; money: number; xu: number; estimated: boolean; partsUnknown: boolean; xuReturned: boolean; paidByHand: boolean;
  cancelReason: CancelReason; returnReason: ReturnReason; rejectReason: ReturnRejectReason;
  returnNote: string; staffNote: string;
  platformVoucher: number; sellerNet: number; bookingState: UndoBookingState; refusal: UndoRefusal;
  actions: UndoAction[];
}
export function mapUndo(u: OrderUndo): ViewUndo;
export function undoBadge(stage: UndoStage, language?: Language): string;
export function undoSentence(u: ViewUndo, reader: UndoReader, method: PaymentMethod, language?: Language): string;
export function chargeText(channel: UndoChannel, method: PaymentMethod, language?: Language): string;
export function undoFacts(u: ViewUndo, reader: UndoReader, language?: Language): string[];

// V/notifications.ts
export interface ViewNotification extends ViewNotice { id: string; type: NotificationType; audience: NotificationAudience; linkUrl: string; isRead: boolean; createdAt: string }
export function mapNotification(n: Notification): ViewNotification;  // moved here from the buyer app
```

- `V/fill.ts` holds the one function that fills placeholders; `noticeText` and `undoSentence` both use it. A missing required value gives the text of the unknown value, a missing optional one the sentence without its phrase.
- The special case for the money of code 27 in `noticeText` and the set `noticeMoney` of L3 go (`V/notifications.ts`, `moneyText`); `{refundBack}` replaces them. "Bạn được hoàn" becomes "Bạn sẽ được hoàn", because the money has not arrived.
- Notices write prices with `formatMoney`, so notice 14 reads "250.000đ". Pages of products keep `formatPrice`.
- `buyerCancelNote` loses its sentence about money and takes only `cancelReason`: the stage says where the money is. The reason and the stage stand next to each other on the order page. The pay page of a cancelled order shows the note as well and reads no undos; there the reason stands alone and its link leads to the order (`feedback-in-apps`).

These two points change what two requirements of L3 in `typed-app-values` demand. The delta has the first as a MODIFIED block and the second as REMOVED and ADDED under the title "The reason explains a cancelled order", because one of its scenarios gets another title:

| Requirement of L3 | Change | Scenario and test |
|---|---|---|
| "The words of a parcel notice" | "SHALL name the money that goes back" becomes "SHALL say with `{refundBack}` what will be given back", still only with money or xu | "Typed values: The money sentence stands only with money or xu": `notifications.test.ts` `adds what will be given back for %o` instead of `adds the money that goes back for %o`; 27 promises ("sẽ được hoàn") and never says that it is done |
| "A cancelled order is explained by its reason" | the two sentences from "The note on the buyer screen SHALL add that money or xu are returned" to "only of the rest" become "The note SHALL name no money and no xu; the stage of the cancel does (`undo-words`)" | "Cancel words: money is named only when the order had it" becomes "Cancel words: the note names no money": for the same five orders the note is the reason alone, `cancelReasons.test.ts` `names no money for any order`. The two tests that it named go |

Their entries in the `FEATURES.yaml` files follow with the same titles.

- `MoneyNoticeCode` shrinks to the codes that `feedback-removals` takes out.

## Decisions

- One code per stage and reader and not one code with the stage as a parameter: a code without a text then stops the build, as for all other notices.
- Words of a stage and words of a notice are two tables. A notice stays in the past, a stage does not.
- The three RPCs are in the contract at once, so that the app lanes can start.
- `ListUndoWork` checks its permission in `order`, by queue. The gateway maps a procedure to one permission, and here two are right.

## Owner questions

Answered by the owner on 2027-01-01, all as proposed.

| # | Question | Answer |
|---|---|---|
| Q1 | Does a rejection need a reason from the seller? The notice of the plan names one, but no step asks for it | Yes: one of five reasons, no typed text |
| Q2 | May a buyer ask again after a rejection or a partial refund? The server allows it, the page hides it today | Yes, the page follows the server while something is left and the window is open |
| Q3 | Is the seller told of the cancel of an online order that was never paid? | No. The seller never heard of the order |
| Q4 | Are both parties told when staff close a cash claim without a payment? | Yes |
| Q5 | Do notices for sellers leave the buyer app? | Yes, they are only in the new inbox of the seller app |
