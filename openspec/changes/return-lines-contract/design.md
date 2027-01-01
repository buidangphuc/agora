## Context

Checked against `main` at `d87e2b595` on 2027-01-01; it holds order migration 0012 and the cash sales of `plans/warehouse-stock`. `O` = `contexts/ordering/order/internal`, `L` = `contexts/catalog/listing/internal`, `N` = `contexts/messaging/notification/internal`, `V` = `packages/web/contract/src/views`, `U` = `packages/web/ui/src/adapters`.

This file holds what more than one change of the step needs: the changes and their owners, the contract, the calculation, the table of reasons, the stock, the notices, all words, the deviations from the plan, the owner questions and, at the end, the table for M7 and M8. The other designs only point here.

## The changes of the step

| # | Change | Lanes | Needs |
|---|---|---|---|
| 1 | `return-lines-contract` | W: contract and words | nothing |
| 2 | `stock-comes-back-by-part` | L: listing | 1 |
| 3 | `returns-name-their-lines` | U: the calculation and its proof in payment; O: order; G: gateway, alerts, nightly comparison | 1. O needs U for its second part and change 2 for its last; the comparison of G needs the first part of O |
| 4 | `notices-of-lines` | N: notification | 1; its last task also 3 |
| 5 | `lines-in-the-apps` | B buyer, S seller, A admin; then E: e2e, docs, search for leftovers | B, S, A need 1; E needs all |

2, U and G of 3, 4 and the three app lanes start side by side; O starts with its fixtures and its migration. Nothing leaves the contract, so there is no change for removals. What goes is code, each in the lane that owns it: the amount path of a return of goods, the amount 0 that meant "all that is left", and the list of reasons inside the buyer's form. Task 4 of lane E searches for leftovers.

### Who owns which files

| Lane | Owns |
|---|---|
| W | `contracts/platform/{order,listing,notification}/v1/**`, `contracts/testdata/return-asks.json`, `contracts/{README.md,FEATURES.yaml}`, `packages/web/contract/**` except `V/no-own-rules.test.ts`, `packages/web/ui/**`, `apps/buyer/src/components/ui/QuantityPicker*` and its importers for the move (below) |
| L | `contexts/catalog/listing/**`, `contexts/catalog/migrations/listing/0006_*` |
| U | `packages/go/pkg/undocalc/**`, `contracts/testdata/undo-vectors.json`, the new test `contexts/payment/payment/internal/settlement/kept_compensation_test.go` and its entry in `contexts/payment/payment/FEATURES.yaml` |
| O | `contexts/ordering/**` except the files of G, `contracts/testdata/{undo-series,refusal-reasons}.json` |
| G | `edge/gateway/**`, `infra/observability/prometheus/rules/alerts.yml`, `infra/observability/tests/test_stock_owed_alert.py` (new), `infra/gitops/platform/monitoring/alerts.yaml`, `docs/runbooks/{alerts,reconciliation}.md`, `O/reconcile/stock{,_test}.go`, `O/store/order_stock.go` with the new `O/store/order_stock_pg_test.go` |
| N | `contexts/messaging/**` |
| B, S, A | `apps/buyer/**`, `apps/seller/**`, `apps/admin/**` |
| E | `e2e/**`, `V/no-own-rules.test.ts`, `BACKLOG.md` (one point, see "What analytics reads"), `plans/money-flows/plan.md` (sections 5, 7, 11, 12, 13: an "As built (M6)" block each), `plans/money-flows/run/wave-6.md`, `docs/adr/{0008,0029}*.md` |

Rules for files that two lanes would touch:
- **Generated code** (`packages/go/gen`, `packages/web/contract/src/generated`): nobody edits it; `make proto` writes it and git ignores it.
- **For its one commit W also edits** what would be red otherwise: `N/store/notice_code_pg_test.go` (counts the parameters), `edge/gateway/internal/edge/rpc_classification_test.go` (`ListingService/ReturnStock` and, until lane G routes it, `OrderService/RecordGoodsBack` in `internalRPCs`), `contexts/messaging/notification/internal/events/audience_test.go` (`TestEveryCodeIsWritten` skips 120 and 121 by name until lane N writes them), `apps/seller/src/app/seller/orders/[id]/page.test.tsx` and `apps/seller/src/features/seller/SellerReturns.test.tsx` (they write a whole `ViewUndo`), and the importers of `QuantityPicker`: `apps/buyer/src/app/(shop)/dev/ui/{Catalogue,Interactive}.tsx`, `apps/buyer/src/components/ui/{index.ts,index.test.ts}`, `apps/buyer/src/features/cart/{CartQuantityControl,PurchasePanel}.tsx`, its path in `apps/buyer/FEATURES.yaml`. After that commit these files belong to their lane again.
- **`refusal-reasons.json`** must change in the commit of lane O, because `TestRefusalReasons` compares it with the Go source. The tests of the apps then ask for a text. So B and S write the texts of the new reasons in their first task, and O merges after B and S, or the branch of the step is red in between. An extra text without a row is not red.
- **Golden files** of `order` are written by O. Lane N reads them in its last task, after O is merged.
- **Every FEATURES.yaml and README** belongs to the lane of its unit. Lane G names its scenarios of `order` to lane O, which writes them into `contexts/ordering/order/FEATURES.yaml`. New entries stand in an own block at the end, as M7 and M8 do it.

### What stays untouched for M7 and M8

- M7: the release rule (`O/store/returns_closed.go`), `OrderReturnsClosed`, `CanEscalate` and the action DISPUTE, `O/events/dispute.go`, `O/store/cash_claim.go`, `contexts/community/engagement`, `features/dispute` of the apps. `RuleReturn` changes in one place: which units a rejected claim can still give (design of `returns-name-their-lines`).
- M8: no production code of `contexts/payment`, and not the settlement card of the seller's order page. Two things of M6 stand in their area: one new test file in `payment` (lane U), and `contracts/testdata/undo-series.json`, which a test of `payment` reads and lane O writes again.
- `contexts/analytics`: no file. The next section says why.

### What analytics reads

Merged with PR 240, so it is a reader of this step and not another branch:

| Reader | Reads | After M6 |
|---|---|---|
| `order_facts` from `UndoDecided` | `goods_value`, `goods_undone`, `goods_paid`, `closes_goods`, `cash_sale_at` | the same fields with the same meaning. A return of some units lowers the revenue of every line by its share and keeps the units, as the spec `order-facts` says. The units leave with the undo whose sum reaches `goods_paid` or, when vouchers paid all goods, with `closes_goods` |
| `order_facts` from `OrderCompleted` of a cash order | `goods_undone`, `goods_closed` | the same. `writeCompleted` calls `readUndoInput(ctx, tx, o)` and `in.before(UndoAsk{})`; both keep their signatures |
| `stock_facts` from `ListingStockChanged` | the absolute stock | a unit that is on sale again is a new row, and a time without stock ends there. No change |

One limit stays. Lane E names it in the plan and in `BACKLOG.md` with the next free `N` number: the stock report shows a unit that came back in the stock and still in the units sold in 30 days, until all goods of its order are back. So the days that the stock lasts read too low for such a product (Q5).
When every unit counts as undone, the undone goods are always `goods_paid`, so `closes_goods` and the sum that `order_facts` compares never disagree for an order with goods paid.

## `order.proto`

```proto
// Units of one line of an order.
message OrderItemUnits {
  string order_item_id = 1; // OrderItem.id
  int32 quantity = 2;
}

enum ReturnKind {  // existing
  RETURN_KIND_REFUND_ONLY = 2; // comment becomes: money without goods: not received, small damage. Also the claim of a goodwill refund of a cash order
}

// Where the goods of an undo are for the stock. For a cancel it is NONE: its reservations are given back whole and followed by themselves.
enum UndoStockState {
  UNDO_STOCK_STATE_UNSPECIFIED = 0;
  UNDO_STOCK_STATE_NONE = 1;           // no goods come back with this undo
  UNDO_STOCK_STATE_WAITING_SELLER = 2; // the seller has not said how many units can be sold again
  UNDO_STOCK_STATE_OWED = 3;           // he has; listing has not taken them yet
  UNDO_STOCK_STATE_RETURNED = 4;
  UNDO_STOCK_STATE_WRITTEN_OFF = 5;    // none can be sold again
}

enum UndoAction {  // existing
  UNDO_ACTION_RECORD_GOODS_BACK = 11;
}

// CreateReturnRequest: for the buyer of a delivered order inside its return window. GOODS names lines and no amount, REFUND_ONLY an amount
// and no lines. A repeat with the same request_key and the same content answers the stored claim, whatever the order allows by then.
// Fails with RETURN_UNITS_TAKEN (order_item_id, quantity_left), REFUND_AMOUNT_INVALID, NOTHING_TO_RETURN, REQUEST_KEY_TAKEN,
// ORDER_NOT_DELIVERED, ORDER_NOT_RETURNABLE and RETURN_WINDOW_CLOSED.
message CreateReturnRequestRequest {  // existing
  string reason = 2;            // comment becomes: the note of the buyer, at most 500 characters; required for OTHER
  int64 refund_amount = 3;      // comment becomes: money plus xu; only for REFUND_ONLY, above 0
  ReturnReason reason_code = 4; // comment becomes: required, and it has to fit the kind
  ReturnKind kind = 5;          // required
  repeated OrderItemUnits lines = 6; // only for GOODS, at least one, each line once, quantity 1 or more
  string request_key = 7;       // required; 1 to 64 characters of [A-Za-z0-9._:-], chosen by the caller, unique per order
}

// The same claim as in CreateReturnRequest. Without lines and without an amount it answers only what is left.
message QuoteNewReturn {  // existing
  int64 amount = 1;             // comment becomes: money plus xu, only for REFUND_ONLY
  ReturnKind kind = 2;
  ReturnReason reason_code = 3; // may be UNSPECIFIED only without lines and without an amount
  repeated OrderItemUnits lines = 4;
}

message QuoteLine {
  string order_item_id = 1;
  int32 quantity = 2;      // asked, 0 for a line that the claim does not name
  int32 quantity_left = 3; // units that no other open claim and no undo has
  int64 goods_value = 4;   // what the asked units give; the sum over the lines is goods_value of the answer
}
message QuoteUndoResponse {  // existing
  repeated QuoteLine lines = 10; // every line of the order, only for new_return
  int64 claim_limit = 11;        // the highest amount of a REFUND_ONLY claim with this reason, only for new_return
  // comment of goods_left and shipping_left becomes: before this refund. For a goodwill refund and a claim without goods less what open claims
  // reserve, for a return of goods less only what is undone
}

// RecordGoodsBack says how many units of a decided return can be sold again. For the seller of the order, once per return, at any time after
// the decision. lines names every line of the undo once, with 0 to the returned units. The units go back to listing at once or, when it does not
// answer, by the sweep. The same numbers again change nothing. Fails with RETURN_STATUS_NOT_ALLOWED when the refund is not decided or the
// claim has no goods, and with GOODS_BACK_RECORDED for other numbers than the stored ones.
rpc RecordGoodsBack(RecordGoodsBackRequest) returns (RecordGoodsBackResponse);
message RecordGoodsBackRequest {
  string return_id = 1;
  repeated OrderItemUnits lines = 2;
}
message RecordGoodsBackResponse {
  UndoStockState stock_state = 1; // OWED, RETURNED or WRITTEN_OFF
}

message UndoLine {
  string order_item_id = 1;
  string title = 2;        // title and variant_name only for the parties and staff with return.view
  string variant_name = 3;
  int32 quantity = 4;      // returned units; of the claim until the refund is decided, then of the undo
  int64 goods_value = 5;   // what they gave; 0 until the refund is decided
  optional int32 restock_quantity = 6; // for the seller and staff, unset until the seller said it
}
message OrderUndo {  // existing
  ReturnKind return_kind = 40;      // UNSPECIFIED for a cancel and a goodwill refund
  repeated UndoLine lines = 41;     // of a return of goods, in the order of the lines of the order
  UndoStockState stock_state = 42;  // for the seller and staff
  int64 shipping_value = 43;        // the part of money plus xu that is the shipping fee; estimated like them
}

// Lines in events: ids and numbers, no title.
message ReturnLineFact {
  string order_item_id = 1;
  string listing_id = 2;
  string variant_id = 3;
  int32 quantity = 4;
}
message UndoLineFact {
  string order_item_id = 1;
  string listing_id = 2;
  string variant_id = 3;
  int32 quantity = 4;
  int64 goods_value = 5;        // the sum over the lines is UndoDecided.goods_value
  bool counts_as_undone = 6;    // false only when a ruling gave less than the whole claim (M7)
}
message ReturnChanged {  // existing
  repeated ReturnLineFact lines = 40; // of a claim of kind GOODS, in every status
}
message UndoDecided {  // existing; 40 is cash_sale_at
  repeated UndoLineFact lines = 41;   // of a RETURN with goods; empty for every other undo
  ReturnKind return_kind = 42;        // of a RETURN
}
```

- Comment of `UndoDecided.asked_value` becomes: "what the claim is worth at the decision before the caps: of a return of goods the value of its units and the shipping that is due, of a refund only its amount; 0 for CANCEL, equal to value for GOODWILL".
- `OrderUndo.asked_value` of a decided refund is that same number, before it the stored amount of the claim.
- `contracts/testdata/return-asks.json` (new): a list of `{"kind", "reason"}` with the ten pairs of the table below. A test of `order` compares its Go table with it, and one of `packages/web/contract` the choices of the form, so the form offers what the server takes.

## `listing.proto`

```proto
// ReturnStock puts units of committed reservations back on sale, once per return_key: all items or none. The reservation keeps its status and its
// quantity. A repeat with the same key and the same items changes nothing. A deleted listing or variant takes no stock and is no error.
// INVALID_ARGUMENT for an empty key, no item, more than 200, a reservation named twice or a quantity below 1. NOT_FOUND for an unknown
// reservation. FAILED_PRECONDITION for one that is not committed, for more units than are left of it, and for a known key with other items.
rpc ReturnStock(ReturnStockRequest) returns (ReturnStockResponse);   // service only, listing.write, not routed at the edge
message ReturnedUnits {
  string reservation_id = 1;
  int32 quantity = 2;
}
message ReturnStockRequest {
  string return_key = 1; // the id of the undo in order
  repeated ReturnedUnits items = 2;
}
message ReturnStockResponse {}
message ReservationState {  // existing
  int32 returned_quantity = 4; // units that ReturnStock gave back
}
```

## `notification.proto`

| Code | Parameters | Link |
|---|---|---|
| 120 `REFUND_REQUESTED_SELLER`: a claim for money without goods | order_id, amount (money and xu), undo_kind, return_reason, deadline? (answer by) | seller, returns |
| 121 `REFUND_NOTHING_DUE_BUYER`: a claim is accepted and gives neither money nor xu | order_id | buyer, returns |

New parameter: `optional int32 units = 22`, the returned units. It is optional for 9, 107 and 109. 119 stays unused, because 120 to 129 are the block of M6.

## The calculation

### The value of a line

- At placement `undocalc.Spread(goods_paid, nets)` gives each line its `goods_value`, the difference of two cumulative shares in the order of the lines. It is stored and never computed again. The lines have a fixed `position`.
- Returning `q` units of a line with `b` units already returned takes `Share(value, b + q, Q) - Share(value, b, Q)`.

### The rule for units

Under the lock of the order row, for each line: **units in open claims + units in undos <= quantity**. Open is PENDING and APPROVED. The units of a REJECTED and of a CLOSED claim are free at once. `free(line) = Q - undone units - units of other open claims`.

### What a claim may ask for

`A` = goods paid, `SH` = shipping paid. "Undone" counts all undos, "reserved" the open claims (next section).

| | GOODS | REFUND_ONLY |
|---|---|---|
| asks by | units, each at most `free` | an amount, at most `claim_limit` |
| goods | the value of the units, at most `A` - undone | the amount up to `A` - undone - reserved |
| shipping | all that is not undone, when it is **due** | the rest of the amount, at most `SH` - undone - reserved |
| shipping only when | the goods of the order are closed after it, and the fault is not the buyer's or a ruling decides | the fault is not the buyer's, and at least one unit of the order is neither undone nor in an open claim |
| refused as NOTHING_TO_RETURN | when it gives 0 although the buyer paid for goods (`A` > 0) | when `claim_limit` is 0 |
| value 0 | allowed when vouchers paid all goods (`A` = 0): the undo closes voucher, commission, sold count and stock | not as a request |

`claim_limit` = goods + shipping of the right column. For a reason that is UNSPECIFIED it is the limit without a fault of the buyer, so the form can open with it. A quote without lines and without an amount takes a reason and answers the limit of that reason.

**The goods are closed** by a cancel, by an undo after which every unit counts as undone, and, when `A` > 0, by one with which the undone goods reach `A`. When `A` = 0 a claim without goods for NOT_RECEIVED closes them too, once all the shipping is undone: the parcel never came, so the voucher of the goods goes back. Any other claim without goods and a goodwill refund never close them when `A` = 0. This one rule decides `all_goods_undone`, `closes_goods` and whether shipping is due.

So the order in which a buyer files does not decide about the fee. Two units of 100,000 with 30,000 shipping, one never came and one is broken: first 100,000 as NOT_RECEIVED and then the broken unit gives 100,000 and 100,000 + 30,000; first the broken unit and then 130,000 as NOT_RECEIVED gives the same. After 397,000 of the worked order as NOT_RECEIVED the 32,000 can still be claimed, because no unit came back. After everything was returned out of a change of mind no unit is left, so nobody can ask for the fee that stayed with the seller.

### What an open claim reserves, and against whom

- Units: its lines, against every other claim.
- Goods: for GOODS, per line, `Share(value, u + o, Q) - Share(value, u, Q)` with `u` undone units and `o` units in open claims; for REFUND_ONLY its stored goods. Shipping: the stored shipping of each.
- **These amounts bind only a new REFUND_ONLY claim, a goodwill refund and a ruling on a rejected REFUND_ONLY claim.** They do not bind a GOODS claim, and not the decision of an open claim.

The share is taken over all open units of a line together, so a line whose units are all claimed has no rest: 3 units worth 100,000 in three claims reserve 100,000 and not 99,999.

**Overlap.** A buyer may have asked for money for a damaged unit and then return everything. His return asks for the full value of its units. Each decision takes what is not undone yet, and the later one gets the rest, down to 0. So the sum does not depend on the order: with 100,000 open and all goods returned as DEFECTIVE, both orders end at 397,000 + 32,000; and when the seller rejects the 100,000, before or after the other decision, the return still gives 397,000 + 32,000. Nobody has to claim a rest again.

A rejected claim on a cash order holds a goodwill refund back as today, because a ruling can still make the seller owe it. A rejected GOODS claim holds only what a ruling would give now (its units that are still free), so it holds nothing once its units came back by another claim.

### The decision

- GOODS: `goods` = min(value of the free units, `A` - undone). `shipping` = all that is not undone when due, else 0.
- REFUND_ONLY: `goods` = min(stored goods, `A` - undone), `shipping` = min(stored shipping, `SH` - undone). A ruling on a rejected one takes the reserves off and puts the rest of the stored amount into the shipping, as today.

Money, xu, voucher and commission as `undocalc` gives them today. The value of an undo is spread over its lines by what their units are worth, with cumulative shares, so the line values sum to `goods_value`.
A decision is computed from the units at that moment and not from the stored amounts. It can be above what was quoted when an earlier undo made the shipping due, and below it when another claim was decided in between. A claim that finds nothing left is decided with the value 0, so that it ends.

### The example of plan section 7

3 x 99,000 and one bundle item of 180,000; `A` = 397,000, `SH` = 32,000, 392,000 money, 37,000 xu, platform voucher 50,000, commission 22,350. Lines: 247,188 and 149,812. The seller was credited 456,650.

| Undo | Goods | Per line | Shipping | Money | Xu | Voucher | Commission back | Seller |
|---|---|---|---|---|---|---|---|---|
| 1. One of three, any reason | 82,396 | 82,396 | 0 | 75,290 | 7,106 | 10,377 | 4,638 | -88,135 |
| 2. Goodwill 20,000 | 20,000 | none | 0 | 18,275 | 1,725 | 2,519 | 1,126 | -21,393 |
| 3. Two of three and the bundle item, seller's fault | 294,604 | 154,315 and 140,289 | 32,000 | 298,435 | 28,169 | 37,104 | 16,586 | -347,122 |
| Sum | 397,000 | | 32,000 | 392,000 | 37,000 | 50,000 | 22,350 | -456,650 |

In undo 3 the units are worth 164,792 and 149,812, together 314,604; the 20,000 of undo 2 are taken off. Its asked value is 346,604. All three match the plan.

| Other case, same order | Goods | Shipping | Money | Xu | Voucher | Commission back | Seller ends with |
|---|---|---|---|---|---|---|---|
| Everything out of a change of mind | 397,000 | 0 | 362,760 | 34,240 | 50,000 | 22,350 | 32,000, the fee |
| The same after a goodwill of 20,000 by Agora | 377,000 | 0 | 344,484 | 32,516 | 47,482 | 21,225 | 53,393 = the fee + 21,393, which he keeps |
| Never received, 429,000 asked as REFUND_ONLY | 397,000 | 32,000 | 392,000 | 37,000 | 50,000 | 22,350 | 0 |
| Agora gives the 32,000 shipping as goodwill, then everything out of a change of mind | 0, 397,000 | 32,000, 0 | | | 0, 50,000 | 0, 22,350 | 0; in the other order 32,000 (Q6) |
| The bundle item as defective, then the other three out of a change of mind | 149,812, then 247,188 | 0, 0 | 136,892, 225,868 | 12,920, 21,320 | 18,868, 31,132 | 8,434, 13,916 | 32,000 |
| One of three in cash | 82,396 | 0 | 75,290 in cash | 7,106 | 10,377 | 0 | wallet -17,483 |

Two units of 100,000 whose goods a platform voucher of 100,000 paid, shipping 30,000, commission 5,000: the first unit gives 0 and closes nothing. The second gives 0 with a voucher part of 100,000 out of a change of mind, and 30,000 with the same voucher part when it is defective. When the parcel never came, one claim of 30,000 as NOT_RECEIVED gives 30,000 with the voucher part of 100,000 and 5,000 commission back, and the seller, credited 125,000, ends at 0. The same 30,000 as DAMAGED gives no voucher back, because the buyer keeps the goods.

A model of these rules in Python ran 200,000 random orders with claims of both kinds, rejections, rulings, goodwill and decisions in any order: units and values never passed the order, no part was negative, and every order whose units all came back closed at exactly its goods, voucher and commission. 40,000 more orders had one claim without goods open beside a return of everything: both orders of the two decisions gave the same sum, also when the first claim was rejected before or after. It is not the Go code; the property tests of `returns-name-their-lines` are.

## Reasons

| Kind | Reason | Accepted | Fault | Shipping |
|---|---|---|---|---|
| GOODS | CHANGED_MIND | yes | buyer | no |
| GOODS | DEFECTIVE, WRONG_ITEM, DAMAGED | yes | seller | with the undo that closes the goods |
| GOODS | OTHER | yes, with a note | buyer (Q1) | no |
| GOODS | NOT_RECEIVED | INVALID_ARGUMENT | | |
| REFUND_ONLY | NOT_RECEIVED, DAMAGED, DEFECTIVE, WRONG_ITEM | yes | seller | as the rest of the amount, while a unit is free (Q2) |
| REFUND_ONLY | OTHER | yes, with a note | buyer (Q1) | no |
| REFUND_ONLY | CHANGED_MIND | INVALID_ARGUMENT | | |
| any | UNSPECIFIED or an unknown number | INVALID_ARGUMENT | | |

- "Seller" stands for "not the buyer". Until logistics wave 3 nobody can tell the delivery's fault apart, and the seller bears both, as today (`borne_by` SELLER).
- The reason of the undo that closes the goods decides (plan, rule 3), not the reasons of earlier returns.
- A ruling counts as fault whatever the reason is.

### Kind x reason x way of paying x state of the order

The three axes do not influence each other: the state decides whether a claim is accepted, kind and reason decide shipping and stock, the way of paying decides the channel. One table test walks the whole product of 2 kinds, 7 reasons, 3 ways of paying and 8 states (336 cases) against these tables.

| State of the order | New claim of either kind |
|---|---|
| PENDING, PAID, CANCELLED | ORDER_NOT_RETURNABLE |
| SHIPPED or COMPLETED without a delivery | ORDER_NOT_DELIVERED |
| SHIPPED and delivered; COMPLETED inside the window | accepted |
| COMPLETED after the window; after `OrderReturnsClosed` | RETURN_WINDOW_CLOSED |

| Undo | Fault | Paid online | Cash on delivery | Vouchers paid all goods | Shipping | Stock state at the decision |
|---|---|---|---|---|---|---|
| CANCEL, any reason | as today | PROVIDER | NONE | PROVIDER or NONE, voucher whole | all that is left | NONE; the reservations are released whole, or written off for a lost parcel, as today |
| RETURN, GOODS, CHANGED_MIND or OTHER | buyer | PROVIDER | SELLER_CASH, SELLER_OWES | value 0, voucher of the goods with the last unit | 0 | WAITING_SELLER |
| RETURN, GOODS, DEFECTIVE, WRONG_ITEM or DAMAGED | seller | PROVIDER | SELLER_CASH, SELLER_OWES | the shipping with the last unit, voucher of the goods with it | with the undo that closes the goods | WAITING_SELLER |
| RETURN, REFUND_ONLY, NOT_RECEIVED | seller | PROVIDER | SELLER_CASH, SELLER_OWES | the shipping; with the last of it the voucher of the goods | after all goods that are left | NONE |
| RETURN, REFUND_ONLY, DAMAGED, DEFECTIVE or WRONG_ITEM | seller | PROVIDER | SELLER_CASH, SELLER_OWES | only shipping, no voucher | after all goods that are left | NONE |
| RETURN, REFUND_ONLY, OTHER | buyer | PROVIDER | SELLER_CASH, SELLER_OWES | refused, NOTHING_TO_RETURN | 0 | NONE |
| RETURN by a ruling, GOODS | counts as seller | PROVIDER | SELLER_CASH, SELLER_OWES_RULED | as the seller's fault | with the undo that closes the goods, whatever the reason | WAITING_SELLER |
| RETURN by a ruling, REFUND_ONLY | counts as seller | PROVIDER | SELLER_CASH, SELLER_OWES_RULED | as asked | as asked | NONE |
| GOODWILL | none | PROVIDER | SELLER_CASH, SELLER_OWES | as chosen, no voucher | as chosen | NONE |

## The stock of a return

| From | What happens | To |
|---|---|---|
| none | the refund of a GOODS claim is decided, by whomever | WAITING_SELLER |
| WAITING_SELLER | `RecordGoodsBack` with a sum above 0 | OWED |
| WAITING_SELLER | `RecordGoodsBack` with 0 for every line | WRITTEN_OFF |
| OWED | `listing` answered `ReturnStock` with OK | RETURNED |

- No timer answers for the seller (D7). An unanswered question holds nothing back: not the refund, not the release of his money, not the deletion of an account.
- The key of `ReturnStock` is the undo id. The mark OWED and the numbers are stored before the call, so every repeat sends the same body.
- While `listing` is down the seller's answer is accepted, the page says that the units are on their way into the stock, and the sweep brings them back. Nothing else waits for it.
- A cancel keeps its own way (`order_reservations` and the sweep). A return needs a delivery and a cancel excludes one, so both never touch one reservation.
- Units of a flash sale go back to the normal stock. The hold of the flash sale stays as sold, so its count and the limit per buyer do not change.

## Stage and allowed actions

No stage is added. RECORD_GOODS_BACK does not depend on the stage but on the stock state, like RETRY_BOOKING on the booking.

| Stage | Buyer | Seller | `return.decide` |
|---|---|---|---|
| RETURN_WAITING_SELLER | - | APPROVE, REJECT | APPROVE, REJECT |
| REFUND_SCHEDULED | - | REFUND_NOW, REJECT | REFUND_NOW, REJECT |
| RETURN_REJECTED | DISPUTE while `CanEscalate` | - | - |
| REFUND_BOOKING, MONEY_ON_THE_WAY, MONEY_STUCK, REFUND_REFUSED, MONEY_PAID, UNDO_DONE, CASH_CLOSED | - | RECORD_GOODS_BACK while WAITING_SELLER | - |
| SELLER_OWES_CASH | CONFIRM_CASH; DISPUTE from the deadline | REPORT_CASH_PAID; RECORD_GOODS_BACK while WAITING_SELLER | CLOSE_CASH |
| SELLER_SAYS_PAID | CONFIRM_CASH; DISPUTE until the deadline | RECORD_GOODS_BACK while WAITING_SELLER | - |
| SELLER_OWES_RULED | CONFIRM_CASH | RECORD_GOODS_BACK while WAITING_SELLER | CLOSE_CASH |
| RETURN_CLOSED, CANCELLED_NOT_COLLECTED, CANCELLED_ALREADY_REFUNDED | - | - | - |

`refund.decide` keeps RETRY_BOOKING as it is. Of the order: REQUEST_RETURN when a claim of at least one kind would be accepted, that is, all free units as DEFECTIVE or `claim_limit` as a refund only; CANCEL_ORDER unchanged.

## Notices

| Event | Case | Buyer | Seller |
|---|---|---|---|
| `ReturnChanged` PENDING | GOODS | - | 9 with units |
| | REFUND_ONLY | - | 120 |
| `ReturnChanged` APPROVED | money or xu above 0 | 103 | 104 |
| | both 0 | 121 | 104 without an amount |
| `ReturnChanged` REJECTED | | 105 | - |
| `UndoDecided` RETURN, REFUND_BOOKING | value above 0 | 106 | 107 with units for GOODS |
| | value 0, and actor DISPUTE or asked value above 0 | 121 | 107 without an amount, with units for GOODS |
| | value 0, asked value 0, every other actor | - (121 came with the approval) | 107 without an amount, with units |
| `UndoDecided` SELLER_OWES_CASH | | 108 | 109 with units for GOODS |

Every other row of the table of `undo-feedback-contract` stays. Who acted is not told, as there. There is no notice that the stock went back: the seller did it himself.
An asked value above 0 with the value 0 means that another refund took the rest since the approval, whose notice named an amount; so the buyer is told again.
Without 121 a claim of value 0 gives 103 and 106 without an amount and without xu, and the buyer reads "Nội dung này chưa hiển thị được.".

## Words

New and changed entries of `V/labels/{types,vi,en}.ts`. English says the same with the same placeholders.

| Set | Entry | Text |
|---|---|---|
| `returnKind` (new), the title of a card | GOODS, UNSPECIFIED | Trả hàng |
| | REFUND_ONLY | Hoàn tiền, không trả hàng |
| `returnKindChoice` (new), what the buyer picks | GOODS | Trả hàng và nhận lại tiền |
| | REFUND_ONLY | Chỉ nhận lại tiền, không trả hàng |
| `returnReasonChoice` (new), what the buyer picks | CHANGED_MIND | Tôi đổi ý, không muốn nhận hàng nữa |
| | DEFECTIVE | Sản phẩm bị lỗi |
| | WRONG_ITEM | Giao sai sản phẩm hoặc phân loại |
| | NOT_RECEIVED | Tôi chưa nhận được hàng |
| | DAMAGED | Sản phẩm bị hư hỏng khi nhận |
| | OTHER | Lý do khác |
| `undoAction` | RECORD_GOODS_BACK | Nhập lại kho |
| `undoFact` | SHIPPING, all readers: `shipping_value` above 0, not rejected, not closed | Trong đó có {shipping} phí vận chuyển. |
| | NOTHING_DUE, all readers: a claim with asked 0, money and xu 0, not rejected, not closed, parts known | Voucher đã trả hết tiền hàng nên không có tiền hoàn lại. |
| | NOTHING_MORE, all readers: the same with asked above 0, not decided. Decided, LESS_THAN_ASKED says it | Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền. |
| | GOODS_BACK_ASKED, seller, WAITING_SELLER | Khi nhận lại hàng, hãy báo bao nhiêu sản phẩm bán lại được. |
| | GOODS_BACK_AWAITED, staff, WAITING_SELLER | Người bán chưa báo bao nhiêu sản phẩm bán lại được. |
| | STOCK_OWED, seller and staff | {units} sản phẩm đang được đưa lại vào kho. |
| | STOCK_RETURNED, seller and staff | {units} sản phẩm đã được ghi nhận để bán lại. |
| | STOCK_WRITTEN_OFF, seller and staff | Không có sản phẩm nào bán lại được. |
| `quoteLine` (new), below the return form | PARTS, money or xu above 0 | Bạn nhận lại {parts}, dự kiến. |
| | SHIPPING, shipping above 0 | Trong đó có {shipping} phí vận chuyển. |
| | NO_SHIPPING, GOODS with shipping 0 and shipping left above 0 | Chưa gồm phí vận chuyển. Phí này chỉ được hoàn khi bạn trả hết hàng của đơn và lý do là sản phẩm lỗi, hư hỏng hoặc giao sai. |
| | NO_SHIPPING_OTHER, REFUND_ONLY with OTHER and shipping left above 0 | Chưa gồm phí vận chuyển. Phí này không được hoàn với "Lý do khác". |
| | CASH, the seller pays in cash | Người bán trả bạn {money} tiền mặt. |
| | LESS, asked above goods plus shipping | Một phần giá trị đã được chấp nhận hoàn trước đó nên số tiền thấp hơn giá trị sản phẩm. |
| | NOTHING, GOODS with money and xu 0 | Voucher đã trả hết tiền hàng nên không có tiền hoàn lại. |
| `returnAmount` (new), at the amount field | MAX | Tối đa {limit} |
| | EMPTY | Vui lòng nhập số tiền muốn hoàn. |
| | INVALID | Số tiền hoàn phải là số nguyên lớn hơn 0. |
| | ABOVE | Chỉ có thể hoàn tối đa {limit} với lý do này. |
| | NOTHING_LEFT, instead of the field | Với lựa chọn này không còn số tiền nào có thể hoàn. |
| `noMoney` (new), the same entry when money and xu are 0 | notice 9 | Đơn {orderId} có yêu cầu trả hàng{ofUnits}, không có tiền hoàn. Hãy trả lời{before}. |
| | notice 104 | Đơn {orderId}: yêu cầu đã được duyệt thay bạn, không có tiền hoàn. |
| | notice 107 | Đơn {orderId}: yêu cầu được chấp nhận, không có tiền hoàn: {undoReason}.{goodsBack} |
| | buyer, REFUND_SCHEDULED | Yêu cầu đã được chấp nhận và được chốt{latest}. |
| | buyer, REFUND_BOOKING | Yêu cầu đã được chấp nhận. |
| | seller, REFUND_BOOKING | Yêu cầu đã được chấp nhận. Đang ghi sổ. |
| | staff, REFUND_BOOKING | Đang chờ thanh toán ghi sổ. |
| `phrase` | OF_UNITS, when units are set | " ({units} sản phẩm)" |
| | GOODS_BACK, when units are set | " Khi nhận lại {units} sản phẩm, hãy báo bao nhiêu sản phẩm bán lại được." |
| `notificationTitle` | 103 | Yêu cầu của bạn đã được chấp nhận |
| | 104 | Một yêu cầu hoàn đã được duyệt thay bạn |
| | 105 | Yêu cầu của bạn bị từ chối |
| | 120 | Yêu cầu hoàn tiền mới |
| | 121 | Yêu cầu của bạn đã được chấp nhận |
| `notificationBody` | 9 | Đơn {orderId} có yêu cầu trả hàng{ofUnits}, hoàn {amount}. Hãy trả lời{before}. |
| | 107 | Đơn {orderId} được chấp nhận hoàn {amount} cho người mua: {undoReason}.{goodsBack} |
| | 109 | Đơn {orderId}: trả {amount} cho người mua, rồi bấm "Đã trả".{goodsBack} |
| | 120 | Đơn {orderId} có yêu cầu hoàn {amount} và không trả hàng: {undoReason}. Hãy trả lời{before}. |
| | 121 | Đơn {orderId}: yêu cầu được chấp nhận. Không có thêm khoản tiền nào được hoàn. |

- `{units}` of a fact counts the units that can be sold again, of a notice the returned ones.
- 103, 104, 105 and 121 are neutral, because the same code tells of a claim without goods.
- "đã được ghi nhận để bán lại" stands only for RETURNED, when `listing` confirmed it. It does not say that the stock rose: `listing` also answers OK for a product that the seller deleted.
- NO_SHIPPING names both conditions in one sentence, so it is true for every reason and needs no rule in the app. Nothing is said when no shipping is left: free delivery, or a fee that is back already.
- "phí vận chuyển" is the word of all three apps for this amount.
- `undoKind` stays: a claim of either kind is a RETURN. The title of a card is `undoTitle(undo)`: `returnKind` for RETURN, else `undoKind`. A goodwill refund in cash keeps "Hoàn tiền thiện chí", told by the kind of the undo and not of the claim.

Texts of refusals: lane B writes RETURN_UNITS_TAKEN "Một số sản phẩm đã nằm trong yêu cầu khác hoặc đã được trả. Hãy kiểm tra lại số lượng." and REQUEST_KEY_TAKEN "Yêu cầu này đã được gửi với nội dung khác. Hãy tải lại trang để xem."; lane S writes GOODS_BACK_RECORDED "Bạn đã báo số lượng bán lại cho yêu cầu này. Muốn thay đổi, hãy sửa tồn kho của sản phẩm.". The text of NOTHING_TO_RETURN becomes "Với lựa chọn này không còn số tiền nào có thể hoàn.", because the refusal depends on reason and units: after a goodwill refund of all goods a return as DEFECTIVE still gives the shipping and one out of a change of mind nothing.

## Functions in `packages/web`

```ts
// V/undos.ts
export interface ViewUndoLine { orderItemId: string; title: string; variantName: string; quantity: number; goodsValue: number; restock: number | null }
// ViewUndo + returnKind: ReturnKind; lines: ViewUndoLine[]; stockState: UndoStockState; shipping: number
export function undoTitle(u: ViewUndo, language?: Language): string;
export function lineText(line: ViewUndoLine, language?: Language): string;   // "Áo thun (Đỏ) × 2"; without a title "2 sản phẩm"

// V/returnForm.ts (new)
export const RETURN_ASKS: Record<"GOODS" | "REFUND_ONLY", readonly (keyof typeof ReturnReason)[]>;   // equal to contracts/testdata/return-asks.json
export interface QuotedClaim { kind: ReturnKind; reason: ReturnReason; channel: UndoChannel; asked: number; goods: number; shipping: number; shippingLeft: number; money: number; xu: number }
export function quoteLines(q: QuotedClaim, language?: Language): string[];   // the sentences below the form, from the set quoteLine
export type AmountAsk = { field: boolean; ok: boolean; help: string; error: string };
export function amountAsk(typed: string, limit: number | null, language?: Language): AmountAsk;   // the only place that compares an amount with claim_limit; limit null: not known yet

// U/QuantityPicker.tsx: moved from apps/buyer
//   + itemName?: string       goes into the names of its two buttons
//   + describedBy?: string    aria-describedby of the field
//   + value?: number | null   null: an empty field without aria-valuenow; the first typed number, 0 too, is reported, a step up gives min + step, a step down min
// U/Radio.tsx: RadioOption + testId?: string, set as data-testid on the input
// U/LineQuantityList.tsx (new)
export interface QuantityLine { id: string; name: string; note?: string; image?: ReactNode; max: number; value: number | null }
export interface LineQuantityListProps { label: string; lines: QuantityLine[]; limitText: (max: number) => string; disabled?: boolean; onChange: (id: string, value: number) => void }
```

- `UndoCard` gets a row "Sản phẩm" with one `lineText` per line, and with its value once decided. It takes its title from `undoTitle` and shows the fact SHIPPING, so the seller reads the fee before he approves, and the buyer after the form is closed.
- `LineQuantityList` is a list, one row per line, with the picker named after the line and its variant, and the limit as text that `aria-describedby` points to. It serves the return form (from 0) and the seller's dialog (empty until typed: `value` null). A line with `max` 0 is shown without a picker.
- A copy of the picker in the seller app would be cheaper today and would drift apart.

## Deviations from the plan

| Plan | Here | Why |
|---|---|---|
| 5: `order_undos.reason_code`, `fault` | not stored | the claim has the reason, and the fault is a function of it. Nobody reads a column until the delivery can be at fault (logistics wave 3) |
| 5: `order_undos.dispute_id`, `order_returns.decide_at`, `goods_back_at`, `reject_note`, `version` | not added | M7, logistics wave 3, or settled otherwise in M5 |
| 5: `stock_state` also for a cancel | NONE for a cancel | its reservations already carry RELEASED, RELEASE_FAILED and WRITTEN_OFF and have their sweep; a second mark for one fact can only disagree |
| 5: + `order_items.reservation_id`, `position`; `order_undos.asked_value`, `stock_state_at` | added | a bundle line and a plain line of one listing are two lines with two reservations, and nothing else tells them apart; the order of the lines decides the rounding; a card says "less than asked" only when a cap took something; the gauge needs an age |
| 6.1: a rejected claim stays reserved while it can be disputed | units and value are free at once | settled by the owner for M5: a buyer may ask again after a rejection. A later ruling gives what is still free, as today |
| 7, rule 2: "asked" | recomputed from the units at the decision | the stored amount of a claim is older than the undos in between |
| 7, rule 2: goods reserved by other open claims are taken off | not for a return of goods and not at the decision of an open claim | with the rule, a return that is decided beside an open claim for money is cut for good when that claim is then rejected, and the sum depends on which claim the seller answers first. The sum still never passes the order |
| 7, rule 3: shipping when every unit counts as undone | when the goods are closed, by units or by amount | one rule for `all_goods_undone` and for the fee. With a missing and a broken unit the buyer would lose the fee when he reports the missing one first |
| 7, "the goods part is closed by the cancel or by the return that takes the last unit" when vouchers paid all goods | also by NOT_RECEIVED with all the shipping | such a claim has no units, and the voucher would stay with a seller whose parcel never came |
| 7, rule 3 for a claim without lines | shipping as the rest of the amount | such a claim has no units, so the rule as written would never give the fee back for a parcel that did not arrive (Q2) |
| 8: the request key of a goodwill claim is its refund id | empty | the id of the undo already holds the refund id, and a buyer's key could collide with it |
| 8: `analytics` reads the lines of an undo | it reads the sums, as today | one rule takes every mix of returns, goodwill refunds and cancels to exactly 0. Units by line need a second rule for the amounts beside it, and the plan gives no content for it (Q5) |
| 11: compare the kept shipping fee every night | left to M8 | it is a rule of `payment`; the stock of undos is compared (change 3) |

Known limits: when vouchers paid goods and shipping (the order cost nothing), a claim for a parcel that never came has no amount, so it cannot be made and the voucher money stays with the seller, as today. The sold count falls only when all goods are undone (`order-listing-sales`), and analytics spreads a refund over all lines ("What analytics reads"). A restock tells no buyer who waits for the product, as a cancel does not.

## Decisions

- One shape for quote and request, checked by a test over both descriptors, so the quote cannot be for another claim than the one that is sent.
- No stage for the open question of the stock. A stage says where the money is; a second axis in it would hide "Tiền đã về" behind a question to the seller.
- New codes 120 and 121 and not a parameter that chooses the sentence: a code without a text stops the build.
- `RecordGoodsBack` names the return like every other call about a claim.
- The counts of lines stand in events, the titles do not: `payment` and `analytics` read these events too.

## Owner questions

| # | Question | Options | Default in this design |
|---|---|---|---|
| Q1 | A buyer returns everything and chooses "Lý do khác". Does the shipping fee come back? | a) no, like a change of mind; staff can still give it by a ruling or as goodwill. b) yes, like the seller's fault | a |
| Q2 | May a claim without goods (not received, damaged) include the shipping fee? | a) yes, once the claim takes all goods that are left and while not every unit came back, and not for "Lý do khác". b) never; staff give it as goodwill | a |
| Q3 | A buyer got money for a damaged unit without sending it back, and later returns the same unit as goods. The plan says that a claim by amount has no lines, so the system cannot tell. | a) allow it up to what is left of the order; the seller sees both claims and can reject the second. b) allow no return of goods after a claim without goods on the same order | a |
| Q4 | May the seller correct his answer about units that can be sold again? | a) no, once per return; he corrects the stock of the product as he does today. b) yes, until a deadline | a |
| Q5 | One of two units comes back and is on sale again. Does the seller see it taken off "units sold in 30 days" at once? | a) no, as today: a partial return lowers the revenue and keeps the units until all goods are back. b) yes, in a change of its own in `analytics` after M6, which reads the lines of the event | a |
| Q6 | Agora gives the shipping fee as goodwill, and the buyer later returns all goods out of a change of mind. Does the seller keep the compensation of 32,000? The owner's two sentences for M4 disagree here: "returns all goods without the shipping fee: the seller keeps it" and "taken back only when the whole order is undone". | a) no, as `payment` books it today: with both undos the whole order is undone, and the seller ends at 0. In the other order of the two undos he keeps 32,000. b) yes, he always ends at 32,000. It needs a fact in `UndoDecided` (43) that says whether the return itself made the shipping due, and a change in `payment`, agreed with M8 | a |

## What M6 changes, for M7 and M8

Numbers of messages and enums:

| Where | Number and name |
|---|---|
| `order.proto` `UndoAction` | 11 RECORD_GOODS_BACK |
| `UndoStage`, `UndoQueue`, `UndoActor`, `ReturnStatus`, `ReturnReason`, `ReturnRejectReason` | nothing; 17 to 19 of `UndoStage` stay free |
| `UndoStockState` (new) | 0 to 5 |
| `CreateReturnRequestRequest` | 5 kind, 6 lines, 7 request_key |
| `QuoteNewReturn` | 2 kind, 3 reason_code, 4 lines |
| `QuoteUndoResponse` | 10 lines, 11 claim_limit |
| `OrderUndo` | 40 return_kind, 41 lines, 42 stock_state, 43 shipping_value; 44 stays free |
| `ReturnChanged` | 40 lines |
| `UndoDecided` | 41 lines, 42 return_kind; 40 is `cash_sale_at` on `main`, 43 and 44 stay free |
| `UndoProgressed`, `OrderReturn`, `OrderMoney`, `UndoMoney`, `OrderReturnsClosed`, `OrderCompleted` | nothing |
| new messages | `OrderItemUnits`, `QuoteLine`, `UndoLine`, `ReturnLineFact`, `UndoLineFact`, `RecordGoodsBackRequest`, `RecordGoodsBackResponse` |
| `listing.proto` | `ReturnStock`, `ReturnStockRequest`, `ReturnStockResponse`, `ReturnedUnits`; `ReservationState` 4 returned_quantity |
| `notification.proto` | codes 120, 121; `NotificationParams` 22 units. Free again: 119, 122 to 129, parameters 23 and 24 |
| `payment.proto` | nothing |

Tables:

| Table | Change |
|---|---|
| `order_items` | + `position`, `goods_value`, `reservation_id` |
| `order_returns` | + `request_key`; goods claims without lines become `refund_only` |
| `order_return_lines`, `order_undo_lines` | new; `order_undo_lines.counts_as_undone` is written from a value of the line, true in M6 |
| `order_undos` | + `asked_value`, `stock_state`, `stock_state_at` |
| `listing_db.reservation_returns` | new |
| migrations | order `0013_return_lines` (0012 is on `main`), listing `0006_reservation_returns`; payment none |

Code of `order` that M7 edits too:

| File | What M6 changes |
|---|---|
| `O/store/return.go` | `CreateReturnCapped`; `decideRefund` takes one struct `RefundDecision` with the claim, who decides and the award; `RuleReturn` passes the units that are free |
| `O/store/undo.go` | `PlanUndo` reads `UndoAsk.Award`; the insert writes three more columns and the lines |
| `O/store/undo_input.go` | items, claim lines and undone units in `UndoInput`; `PlanClaim`, `FullAward`; `reserved` by line; `before` takes reserves only for a goodwill refund and a ruling on a rejected claim without goods |
| `O/store/undo_actions.go` | RECORD_GOODS_BACK, REQUEST_RETURN. `CanEscalate` and DISPUTE untouched |
| `O/store/fake/return.go` | the same rules in memory |
| `O/rpc/{return,undo_list,undo_quote}.go`, `O/events/{undo,return_changed}.go` | the new fields |
| new files | `O/store/goods_back.go`, `O/store/stock_metrics.go`, `O/order/goods_back.go`, `O/rpc/goods_back.go` |
| not touched | `O/store/returns_closed.go`, `O/store/cash_claim.go`, `O/store/stage.go`, `O/store/stage_change.go`, `O/store/user_erasure.go`, `O/events/{dispute,returns_closed,undo_progressed,undo_repeated}.go` |

The seam for an award (M7): `RefundDecision.Award` is `ClaimAward{Goods, Shipping, ShippingDue, NotReceived, Partial, Lines}`, where each line has its units and `CountsAsUndone`. `FullAward` builds it in M6 for the seller, staff, the timer and a ruling, always with the whole claim, `Partial` false and every line true. For an award below the limit M7 sets `Goods` and `Shipping` to the parts of the award, `Partial` to true, and `ShippingDue` and each `CountsAsUndone` to false. `Partial` belongs to the whole award, because a claim without goods has no line that could carry it. `undocalc` then closes neither goods nor shipping with this undo, by units or by amount, also when the award equals the goods paid; two vectors hold that. Units that do not count stay used up, and every later undo can close only by amount.
