## Context

Checked against `main` at `d87e2b595` on 2027-01-01; it holds order migration 0012 and the cash sales of `plans/warehouse-stock`. `O` = `contexts/ordering/order/internal`, `L` = `contexts/catalog/listing/internal`, `N` = `contexts/messaging/notification/internal`, `V` = `packages/web/contract/src/views`, `U` = `packages/web/ui/src/adapters`.

This file holds what more than one change of the step needs: the changes and their owners, the contract, the calculation, the table of reasons, the stock, the notices, all words, the deviations from the plan, what the owner settled and, at the end, the table for M7 and M8. The other designs only point here.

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
| E | `e2e/**`, `V/no-own-rules.test.ts`, `BACKLOG.md` (one point, see "What analytics reads", and a second one when M8 does not compare the kept fee, see "Deviations"), `plans/money-flows/plan.md` (sections 5, 7, 11, 12: an "As built (M6)" block each), `plans/money-flows/run/wave-6.md`, `docs/adr/{0008,0029}*.md` |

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

One limit stays. Lane E names it in the plan and in `BACKLOG.md` with the next free `N` number: the stock report shows a unit that came back in the stock and still in the units sold in 30 days, until all goods of its order are back. So the days that the stock lasts read too low for such a product (settled, 6).
When every unit counts as undone, the undone goods are `goods_paid`, so `closes_goods` and the sum that `order_facts` compares agree for an order with goods paid. One exception: a ruling on a rejected return can be cut in part by a claim without goods that is open at that moment. The sum is reached when that claim is decided; when it is rejected, the units stay in the report until the rest is refunded.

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
// The amount of REFUND_ONLY is goods only, never the shipping fee. While such a claim of the buyer is pending, approved or decided, GOODS is refused.
// Fails with CLAIMED_WITHOUT_GOODS, RETURN_UNITS_TAKEN (order_item_id, quantity_left), REFUND_AMOUNT_INVALID, NOTHING_TO_RETURN, REQUEST_KEY_TAKEN,
// ORDER_NOT_DELIVERED, ORDER_NOT_RETURNABLE and RETURN_WINDOW_CLOSED.
message CreateReturnRequestRequest {  // existing
  string reason = 2;            // comment becomes: the note of the buyer, at most 500 characters; required for OTHER
  int64 refund_amount = 3;      // comment becomes: money plus xu; only for REFUND_ONLY, above 0
  ReturnReason reason_code = 4; // comment becomes: required, and it has to fit the kind
  ReturnKind kind = 5;          // required
  repeated OrderItemUnits lines = 6; // only for GOODS, at least one, each line once, quantity 1 or more
  string request_key = 7;       // required; 1 to 64 characters of [A-Za-z0-9._:-], chosen by the caller, unique per order
}

// The same claim as in CreateReturnRequest, refused with the same reasons. Without lines and without an amount it answers only what is left.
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
  int64 claim_limit = 11;        // the highest amount of a REFUND_ONLY claim, the same for every reason; only for new_return
  bool goods_blocked = 12;       // a claim without goods stands, so a return of goods is refused; only for new_return
  // comment of goods_left and shipping_left becomes: before this refund. For a new return and a goodwill refund less what open claims reserve,
  // for a claim less only what is undone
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
  int64 shipping_value = 43;        // the part of money plus xu that is the shipping fee; estimated like them; 0 for a claim without goods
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

- Comment of `UndoDecided.asked_value` becomes: "what the claim is worth at the decision before the caps: of a return of goods the value of its units and, when shipping is due, all the shipping that was paid, also when another undo gave it back already; of a claim without goods its amount; 0 for CANCEL, equal to value for GOODWILL".
- `OrderUndo.asked_value` of a decided return is that same number, before it the stored amount of the claim. It is 0 for a cancel and a goodwill refund.
- Since a request needs a reason, the comment of `UndoDecided.return_reason` becomes "set for RETURN" and the one of `ReturnChanged.reason_code` "UNSPECIFIED only for the claim of a goodwill refund".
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
| goods | the value of the units, at most `A` - undone - reserved | the amount |
| shipping | all that is not undone and not reserved, when it is **due**; else 0 | never |
| refused as CLAIMED_WITHOUT_GOODS | while a claim without goods of the buyer is PENDING, APPROVED or decided | - |
| refused as NOTHING_TO_RETURN | when it gives 0 although the buyer paid for goods (`A` > 0) | when `claim_limit` is 0, so always when vouchers paid all goods |
| value 0 | allowed when vouchers paid all goods (`A` = 0): the last unit closes voucher, commission and sold count, and each unit asks about the stock | not as a request |

`claim_limit` = `A` - undone - reserved, for every reason.

**Shipping is due** for a return of goods when after it every unit of the order counts as undone and the fault is not the buyer's, or a ruling decides it. It is rule 3 of the plan. A ruling takes the place of the fault and not of the units.

**The goods are closed** by a cancel, by an undo after which every unit counts as undone and, when `A` > 0, by one with which the undone goods reach `A`. This decides `all_goods_undone` and `closes_goods`, and never the fee.

**The block.** A claim without goods has no lines, so nobody can tell later which unit its money was for. So a return of goods, also of other units, is refused while such a claim stands. A rejected and a closed claim block nothing. A goodwill refund blocks nothing, also not the REFUND_ONLY claim that one of a cash order writes: its undo has the kind GOODWILL. The other way round is allowed: with a return open or decided the buyer may ask for money for the rest of the goods. The block stops a request and not a ruling: a return that was rejected before the claim can still be ruled for the buyer, and gives what is left.

Two units of 100,000 with 30,000 shipping, one never came and one is broken: the buyer returns the broken one and claims 100,000 for the other, in this order. Both give 200,000. The 30,000 come back only as goodwill, because one unit never counts as undone. When he claims the missing one first, he can ask for the other only as money too.

### What an open claim reserves, and against whom

- Units: its lines, against every other claim.
- Goods: for GOODS what its units take from the value of the line after the units of the ask: per line `Share(value, u + q + o, Q) - Share(value, u + q, Q)`, with `u` undone units, `q` units of the ask and `o` units of the other open returns. For REFUND_ONLY its stored amount.
- Shipping: the stored shipping of a return.
- **These amounts bind every new claim, every goodwill refund and a ruling on a rejected claim.** They do not bind the decision of an open claim.

The share is taken over all open units of a line together, so a line whose units are all claimed has no rest: 3 units worth 100,000 in three claims reserve 100,000 and not 99,999.

A claim without goods is accepted only beside the full value of the open units, and no return can be asked for after it. So its decision always gives its amount. The sum of two open claims does not depend on which is decided first, also when one of them is rejected, with the one exception of rule 3: two returns with different faults take the last units together, and the one that is decided last decides about the fee.

Only after a goodwill refund can open returns be worth more than what is left. Then the one that is decided first gets its value and the other the rest. With 20,000 of goodwill, one of three and then the rest of the worked order open, quoted with 82,396 and 294,604:

| Decided first | Undos | Sum |
|---|---|---|
| one of three | 82,396, then 294,604 | 377,000 |
| the rest | 314,604, then 62,396 | 377,000 |

Cutting the decision at the other open claim instead would cut it for good when that claim is then rejected.

A rejected claim on a cash order holds goods back from a goodwill refund as today, because a ruling can still make the seller owe them. It holds the goods that a ruling would give now, so a rejected return holds nothing once its units came back by another claim. It never holds the shipping fee, because goodwill is the way to give the fee after a claim without goods or a change of mind. When the fee is given that way first, a later ruling gives the goods and no second fee, and the buyer has the same sum.

### The decision

- GOODS: `goods` = min(value of its units, `A` - undone). `shipping` = all that is not undone when due, else 0.
- REFUND_ONLY: `goods` = its amount, `shipping` = 0.
- A ruling on a rejected claim takes the reserves of the open claims off both, and of a return only the units that are still free. So a claim without goods that was rejected gets what a later return left. A ruling on a return uses up its units. So it is refused when no unit is free, and while goods are not undone but open claims leave none of them: the return stays REJECTED, and staff first decide the open claim. After that the ruling gives what is left, the fee too when it is due.

Money, xu, voucher and commission as `undocalc` gives them today. The value of an undo is spread over its lines by what their units are worth, with cumulative shares, so the line values sum to `goods_value`.
A decision is computed from the units at that moment and not from the stored amounts. It can be above what was quoted when an earlier undo made the shipping due or another claim was open at the request, and below it when a goodwill refund came before and another return was decided in between. A return that finds nothing left is decided with the value 0, so that it ends.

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
| Never received, 397,000 asked as REFUND_ONLY, the most he can ask | 397,000 | 0 | 362,760 | 34,240 | 50,000 | 22,350 | 32,000, the fee |
| The same, then the 32,000 as goodwill | 397,000, 0 | 0, 32,000 | 362,760, 29,240 | 34,240, 2,760 | 50,000, 0 | 22,350, 0 | 0; 32,000 when Agora bears it |
| One of three returned, then the rest as REFUND_ONLY | 82,396, 314,604 | 0, 0 | 75,290, 287,470 | 7,106, 27,134 | 10,377, 39,623 | 4,638, 17,712 | 32,000 |
| Everything out of a change of mind, by a ruling | 397,000 | 32,000 | 392,000 | 37,000 | 50,000 | 22,350 | 0 |
| Agora gives the 32,000 shipping as goodwill, then everything out of a change of mind | 0, 397,000 | 32,000, 0 | 29,241, 362,759 | 2,759, 34,241 | 0, 50,000 | 0, 22,350 | 0; in the other order 32,000 (settled, 5) |
| The bundle item as defective, then the other three out of a change of mind | 149,812, then 247,188 | 0, 0 | 136,892, 225,868 | 12,920, 21,320 | 18,868, 31,132 | 8,434, 13,916 | 32,000 |
| One of three in cash | 82,396 | 0 | 75,290 in cash | 7,106 | 10,377 | 0 | wallet -17,483 |

Two units of 100,000 whose goods a platform voucher of 100,000 paid, shipping 30,000, commission 5,000: the first unit gives 0 and closes nothing. The second gives 0 with a voucher part of 100,000 out of a change of mind, and 30,000 with the same voucher part when it is defective. The seller, credited 125,000, ends with the fee of 30,000 after the first and with 0 after the second. A claim without goods on this order is refused as NOTHING_TO_RETURN, because the buyer paid nothing for goods.

A model of these rules in Python, with money, xu, voucher, commission and the wallet of the seller, gave the table of the plan exactly and ran 200,000 random orders with claims of both kinds, rejections, rulings, goodwill and decisions in any order. Units and values never passed the order, no part was negative, no claim without goods gave shipping or less than its amount, and no return was accepted beside one. An order whose units all came back closed at exactly its goods and commission, apart from the cut ruling of "What analytics reads", and one that was given back in full left the seller 0. 76,054 pairs of open claims were decided in both orders, and with either one rejected, before and after the other: goods, shipping, money, xu, voucher, commission and wallet were equal, except in 12,038 pairs of returns with different faults that took the last units together, where only the fee and what follows from it differed. It is not the Go code; the property tests of `returns-name-their-lines` are.

## Reasons

| Kind | Reason | Accepted | Fault | Shipping |
|---|---|---|---|---|
| GOODS | CHANGED_MIND | yes | buyer | no |
| GOODS | DEFECTIVE, WRONG_ITEM, DAMAGED | yes | seller | with the undo after which every unit counts as undone |
| GOODS | OTHER | yes, with a note | buyer (settled, 1) | no |
| GOODS | NOT_RECEIVED | INVALID_ARGUMENT | | |
| REFUND_ONLY | NOT_RECEIVED, DAMAGED, DEFECTIVE, WRONG_ITEM | yes | seller | never (settled, 2) |
| REFUND_ONLY | OTHER | yes, with a note | buyer | never |
| REFUND_ONLY | CHANGED_MIND | INVALID_ARGUMENT | | |
| any | UNSPECIFIED or an unknown number | INVALID_ARGUMENT | | |

- "Seller" stands for "not the buyer". Until logistics wave 3 nobody can tell the delivery's fault apart, and the seller bears both, as today (`borne_by` SELLER).
- The reason of the return after which every unit counts as undone decides (plan, rule 3), not the reasons of earlier returns.
- A ruling on a return of goods counts as fault whatever the reason is. On a claim without goods it gives no shipping either.
- Staff give the fee as goodwill in every other case.

### Kind x reason x way of paying x state of the order

The three axes do not influence each other: the state of the order and its claims decide whether a claim is accepted, kind and reason decide shipping and stock, the way of paying decides the channel. One table test walks the whole product of 2 kinds, 7 reasons, 3 ways of paying and 8 states (336 cases) against these tables.

| State of the order | New claim of either kind |
|---|---|
| PENDING, PAID, CANCELLED | ORDER_NOT_RETURNABLE |
| SHIPPED or COMPLETED without a delivery | ORDER_NOT_DELIVERED |
| SHIPPED and delivered; COMPLETED inside the window | accepted |
| COMPLETED after the window; after `OrderReturnsClosed` | RETURN_WINDOW_CLOSED |

| Earlier claim on an order that accepts claims | New GOODS | New REFUND_ONLY |
|---|---|---|
| none, or only rejected and closed ones | accepted | accepted |
| GOODS, PENDING, APPROVED or decided | accepted for free units | accepted for the rest of the goods |
| REFUND_ONLY of the buyer, PENDING, APPROVED or decided | CLAIMED_WITHOUT_GOODS | accepted for the rest of the goods |
| a goodwill refund, online or in cash | accepted, at most what is left | accepted for the rest of the goods |

| Undo | Fault | Paid online | Cash on delivery | Vouchers paid all goods | Shipping | Stock state at the decision |
|---|---|---|---|---|---|---|
| CANCEL, any reason | as today | PROVIDER | NONE | PROVIDER or NONE, voucher whole | all that is left | NONE; the reservations are released whole, or written off for a lost parcel, as today |
| RETURN, GOODS, CHANGED_MIND or OTHER | buyer | PROVIDER | SELLER_CASH, SELLER_OWES | value 0, voucher of the goods with the last unit | 0 | WAITING_SELLER |
| RETURN, GOODS, DEFECTIVE, WRONG_ITEM or DAMAGED | seller | PROVIDER | SELLER_CASH, SELLER_OWES | the shipping with the last unit, voucher of the goods with it | with the last unit | WAITING_SELLER |
| RETURN, REFUND_ONLY, every reason | by the reason | PROVIDER | SELLER_CASH, SELLER_OWES | refused, NOTHING_TO_RETURN | 0 | NONE |
| RETURN by a ruling, GOODS | counts as seller | PROVIDER | SELLER_CASH, SELLER_OWES_RULED | as the seller's fault | with the last unit, whatever the reason | WAITING_SELLER |
| RETURN by a ruling, REFUND_ONLY | no matter | PROVIDER | SELLER_CASH, SELLER_OWES_RULED | refused, nothing is left | 0 | NONE |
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

`refund.decide` keeps RETRY_BOOKING as it is. Of the order: REQUEST_RETURN when a claim of at least one kind would be accepted, that is, all free units as DEFECTIVE or `claim_limit` as a claim without goods. So after a claim without goods it is offered only while goods are left; CANCEL_ORDER unchanged.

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
An asked value above 0 with the value 0 means that other refunds took the rest since the approval, whose notice named an amount; so the buyer is told again.
Without 121 a claim of value 0 gives 103 and 106 without an amount and without xu, and the buyer reads "Nội dung này chưa hiển thị được.".

## Words

New and changed entries of `V/labels/{types,vi,en}.ts`. English says the same with the same placeholders.

| Set | Entry | Text |
|---|---|---|
| `returnKind` (new), the title of a card | GOODS, UNSPECIFIED | Trả hàng |
| | REFUND_ONLY | Hoàn tiền, không trả hàng |
| `returnKindChoice` (new), what the buyer picks | GOODS | Trả hàng và nhận lại tiền |
| | REFUND_ONLY | Chỉ nhận lại tiền hàng, không trả hàng |
| `returnKindNote` (new), below the choice of the kind | REFUND_ONLY, when it is chosen | Không gồm phí vận chuyển. Sau khi gửi, bạn không thể gửi thêm yêu cầu trả hàng cho đơn này, trừ khi yêu cầu này bị từ chối. |
| | GOODS_BLOCKED, when `goods_blocked` | Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng. |
| `returnReasonChoice` (new), what the buyer picks | CHANGED_MIND | Tôi đổi ý, không muốn nhận hàng nữa |
| | DEFECTIVE | Sản phẩm bị lỗi |
| | WRONG_ITEM | Giao sai sản phẩm hoặc phân loại |
| | NOT_RECEIVED | Tôi chưa nhận được hàng |
| | DAMAGED | Sản phẩm bị hư hỏng khi nhận |
| | OTHER | Lý do khác |
| `undoAction` | RECORD_GOODS_BACK | Nhập lại kho |
| `undoFact` | SHIPPING, all readers: `shipping_value` above 0 and not above the money, not rejected, not closed | Trong đó có {shipping} phí vận chuyển. |
| | SHIPPING_OF_TOTAL, the same, with the money below `shipping_value` and money plus xu not below it | Trong tổng tiền hoàn {total} có {shipping} phí vận chuyển. |
| | NOTHING_DUE, all readers: a claim with asked 0, money and xu 0, not rejected, not closed, parts known | Voucher đã trả hết tiền hàng nên không có tiền hoàn lại. |
| | NOTHING_MORE, all readers: the same with asked above 0, not decided. Decided, LESS_THAN_ASKED says it | Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền. |
| | WITHOUT_GOODS_BUYER: a claim of kind REFUND_ONLY, not rejected, not closed | Không gồm phí vận chuyển. Bạn không thể gửi thêm yêu cầu trả hàng cho đơn này. |
| | WITHOUT_GOODS_SELLER: the same | Không gồm phí vận chuyển. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này. |
| | WITHOUT_GOODS_STAFF: the same | Không gồm phí vận chuyển. Phí này chỉ được hoàn bằng hoàn tiền thiện chí. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này. |
| | GOODS_BACK_ASKED, seller, WAITING_SELLER | Khi nhận lại hàng, hãy báo bao nhiêu sản phẩm bán lại được. |
| | GOODS_BACK_AWAITED, staff, WAITING_SELLER | Người bán chưa báo bao nhiêu sản phẩm bán lại được. |
| | STOCK_OWED, seller and staff | {units} sản phẩm đang được đưa lại vào kho. |
| | STOCK_RETURNED, seller and staff | {units} sản phẩm đã được ghi nhận để bán lại. |
| | STOCK_WRITTEN_OFF, seller and staff | Không có sản phẩm nào bán lại được. |
| `quoteLine` (new), below the return form | PARTS, money or xu above 0 | Bạn nhận lại {parts}, dự kiến. |
| | SHIPPING, shipping above 0 | Trong đó có {shipping} phí vận chuyển. |
| | NO_SHIPPING, GOODS with shipping 0 and shipping left above 0 | Chưa gồm phí vận chuyển. Phí này chỉ được hoàn khi bạn trả hết hàng của đơn và lý do là sản phẩm lỗi, hư hỏng hoặc giao sai. |
| | CASH, the seller pays in cash | Người bán trả bạn {money} tiền mặt. |
| | LESS, GOODS, asked above goods plus shipping, money or xu above 0 | Một phần giá trị của đơn đã nằm trong khoản hoàn khác nên số tiền thấp hơn. |
| | NOTHING, GOODS with money and xu 0 | Voucher đã trả hết tiền hàng nên không có tiền hoàn lại. |
| `returnAmount` (new), at the amount field | MAX | Tối đa {limit} |
| | EMPTY | Vui lòng nhập số tiền muốn hoàn. |
| | INVALID | Số tiền hoàn phải là số nguyên lớn hơn 0. |
| | ABOVE | Chỉ có thể hoàn tối đa {limit}. |
| | NOTHING_LEFT, instead of the field | Không còn tiền hàng nào có thể hoàn. |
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
- A claim without goods says at every place that the fee is not part of it: in the form by `returnKindNote`, on the card of each reader by WITHOUT_GOODS. Staff also read how the fee can be given back. So the quote needs no sentence about it.
- The sentences about the block speak of a further request, because a return that was asked for earlier goes on beside the claim. The card names no condition: it says what holds now, and the fact leaves the card with the rejection. The form names the rejection, because there the buyer still decides.
- "phí vận chuyển" is the word of all three apps for this amount.
- `undoKind` stays: a claim of either kind is a RETURN. The title of a card is `undoTitle(undo)`: `returnKind` for RETURN, else `undoKind`. A goodwill refund in cash keeps "Hoàn tiền thiện chí", told by the kind of the undo and not of the claim.

Texts of refusals: lane B writes CLAIMED_WITHOUT_GOODS "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.", RETURN_UNITS_TAKEN "Một số sản phẩm đã nằm trong yêu cầu khác hoặc đã được trả. Hãy kiểm tra lại số lượng." and REQUEST_KEY_TAKEN "Yêu cầu này đã được gửi với nội dung khác. Hãy tải lại trang để xem."; lane S writes GOODS_BACK_RECORDED "Bạn đã báo số lượng bán lại cho yêu cầu này. Muốn thay đổi, hãy sửa tồn kho của sản phẩm.". The text of NOTHING_TO_RETURN becomes "Với lựa chọn này không còn số tiền nào có thể hoàn.", because the refusal depends on reason and units: after a goodwill refund of all goods a return as DEFECTIVE still gives the shipping and one out of a change of mind nothing.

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
export function kindNote(kind: "GOODS" | "REFUND_ONLY", goodsBlocked: boolean, language?: Language): string[];   // the sentences of returnKindNote

// U/QuantityPicker.tsx: moved from apps/buyer
//   + itemName?: string       goes into the names of its two buttons
//   + describedBy?: string    aria-describedby of the field
//   + value?: number | null   null: an empty field without aria-valuenow; the first typed number, 0 too, is reported, a step up gives min + step, a step down min
//   + onClear?: () => void    called when the field is emptied; without it leaving an empty field restores a number
//   + keepAboveMax?: boolean  shows a controlled value above max as it is and marks it, until it is lowered
// U/Radio.tsx: RadioOption + testId?: string, set as data-testid on the input
// U/LineQuantityList.tsx (new)
export interface QuantityLine { id: string; name: string; note?: string; image?: ReactNode; max: number; value: number | null }
export interface LineQuantityListProps { label: string; lines: QuantityLine[]; limitText: (max: number) => string; disabled?: boolean; onChange: (id: string, value: number) => void; onClear?: (id: string) => void }
```

- `UndoCard` gets a row "Sản phẩm" with one `lineText` per line, and with its value once decided. It takes its title from `undoTitle` and shows the facts SHIPPING and WITHOUT_GOODS, so the seller reads before he approves whether the fee is part of the amount, and the buyer after the form is closed.
- `LineQuantityList` is a list, one row per line, with the picker named after the line and its variant, and the limit as text that `aria-describedby` points to. It serves the return form (from 0) and the seller's dialog (empty until typed: `value` null). A line with `max` 0 and no number is shown without a picker. The list passes `keepAboveMax` to every picker, so a number above a limit that fell stays and is marked.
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
| 7, rule 2: goods reserved by other open claims are taken off | from a new claim, a goodwill refund and a ruling on a rejected claim, not at the decision of an open claim | only after a goodwill refund can this make a difference. With the rule, a return that is decided beside another open one is cut for good when that one is then rejected, and the sum depends on which the seller answers first. The sum still never passes the order |
| 5: a REFUND_ONLY claim by an amount has no lines | while it stands, no return of goods on the order | settled by the owner (3): nobody can tell which unit its money was for |
| 8: the request key of a goodwill claim is its refund id | empty | the id of the undo already holds the refund id, and a buyer's key could collide with it |
| 8: `analytics` reads the lines of an undo | it reads the sums, as today | one rule takes every mix of returns, goodwill refunds and cancels to exactly 0. Units by line need a second rule for the amounts beside it, and the plan gives no content for it (settled, 6) |
| 11: compare the kept shipping fee every night | left to M8 | it is a rule of `payment` (`order_zero`); the stock of undos is compared (change 3). When the specification of M8 does not have it at the merge of M6, lane E names the gap in `BACKLOG.md` |

Known limits:
- When vouchers paid all goods, a claim without goods is refused. For such a parcel that never came staff can give the fee as goodwill; the voucher money of the goods stays with the seller, as after every goodwill refund.
- A buyer with one missing and one broken unit gets both only when he returns the broken one first, or asks for both as money. The form says before he sends a claim without goods that no return can follow.
- The sold count falls only when all goods are undone (`order-listing-sales`), and analytics spreads a refund over all lines ("What analytics reads").
- A restock tells no buyer who waits for the product, as a cancel does not.

## Decisions

- One shape for quote and request, checked by a test over both descriptors, so the quote cannot be for another claim than the one that is sent.
- No stage for the open question of the stock. A stage says where the money is; a second axis in it would hide "Tiền đã về" behind a question to the seller.
- `goods_blocked` is a field and not only a refusal: the form asks once what is left, and needs the highest amount for the other kind in the same answer.
- New codes 120 and 121 and not a parameter that chooses the sentence: a code without a text stops the build.
- `RecordGoodsBack` names the return like every other call about a claim.
- The counts of lines stand in events, the titles do not: `payment` and `analytics` read these events too.

## Settled by the owner on 2027-01-01

| # | Answer |
|---|---|
| 1 | A return of goods for "Lý do khác" gives no shipping fee back, like a change of mind. Staff can give it by a ruling or as goodwill. |
| 2 | A claim without goods never includes the shipping fee, for no reason and also not by a ruling on it. Staff give the fee as goodwill. |
| 3 | After a claim without goods a return of goods on the same order is blocked, also of other units, while that claim is pending, approved or decided. A rejected or closed one and a goodwill refund block nothing. |
| 4 | The seller says once per return how many units can be sold again. Later he corrects the stock of the product as today. |
| 5 | When Agora gave the shipping fee as goodwill and the buyer then returns all goods out of a change of mind, the whole order is undone and the seller does not keep the compensation. In the other order he keeps it. This is what `payment` books today. |
| 6 | "Units sold in 30 days" stay as they are until all goods of an order are back. No change in `analytics`. |
| 7 | A return of goods is rejected, the buyer then asks for money without goods, and staff rule for the buyer on the rejected return: the ruling gives what is left of the order after the claim without goods. While an open claim holds all the goods, the ruling waits until that claim is decided. When it holds a part, the ruling gives the rest at once and uses up the units; if the claim is then rejected, the buyer asks for that part again, as money. |

## What M6 changes, for M7 and M8

Numbers of messages and enums:

| Where | Number and name |
|---|---|
| `order.proto` `UndoAction` | 11 RECORD_GOODS_BACK |
| `UndoStage`, `UndoQueue`, `UndoActor`, `ReturnStatus`, `ReturnReason`, `ReturnRejectReason` | nothing; 17 to 19 of `UndoStage` stay free |
| `UndoStockState` (new) | 0 to 5 |
| `CreateReturnRequestRequest` | 5 kind, 6 lines, 7 request_key |
| `QuoteNewReturn` | 2 kind, 3 reason_code, 4 lines |
| `QuoteUndoResponse` | 10 lines, 11 claim_limit, 12 goods_blocked |
| `OrderUndo` | 40 return_kind, 41 lines, 42 stock_state, 43 shipping_value; 44 stays free |
| `ReturnChanged` | 40 lines |
| `UndoDecided` | 41 lines, 42 return_kind; 40 is `cash_sale_at` on `main`, 43 and 44 stay free |
| `UndoProgressed`, `OrderReturn`, `OrderMoney`, `UndoMoney`, `OrderReturnsClosed`, `OrderCompleted` | nothing |
| new messages | `OrderItemUnits`, `QuoteLine`, `UndoLine`, `ReturnLineFact`, `UndoLineFact`, `RecordGoodsBackRequest`, `RecordGoodsBackResponse` |
| `listing.proto` | `ReturnStock`, `ReturnStockRequest`, `ReturnStockResponse`, `ReturnedUnits`; `ReservationState` 4 returned_quantity |
| `notification.proto` | codes 120, 121; `NotificationParams` 22 units. Free again: 119, 122 to 129, parameters 23 and 24 |
| `payment.proto` | nothing |
| reasons of a refusal (`refusal-reasons.json`) | CLAIMED_WITHOUT_GOODS, RETURN_UNITS_TAKEN, REQUEST_KEY_TAKEN for the buyer, GOODS_BACK_RECORDED for the seller |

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
| `O/store/return.go` | `CreateReturnCapped`; `decideRefund` takes one struct `RefundDecision` with the claim, who decides and the award; `RuleReturn` passes the units that are free, and refuses while open claims hold all the goods |
| `O/store/undo.go` | `PlanUndo` reads `UndoAsk.Award`; the insert writes three more columns and the lines |
| `O/store/undo_input.go` | items, claim lines and undone units in `UndoInput`; `PlanClaim`, `FullAward`, `ClaimedWithoutGoods`; `reserved` by line; `before` takes reserves for a new claim, a goodwill refund and a ruling on a rejected claim, and not for the decision of an open one |
| `O/store/undo_actions.go` | RECORD_GOODS_BACK, REQUEST_RETURN. `CanEscalate` and DISPUTE untouched |
| `O/store/fake/return.go` | the same rules in memory |
| `O/rpc/{return,undo_list,undo_quote}.go`, `O/events/{undo,return_changed}.go` | the new fields |
| new files | `O/store/goods_back.go`, `O/store/stock_metrics.go`, `O/order/goods_back.go`, `O/rpc/goods_back.go` |
| not touched | `O/store/returns_closed.go`, `O/store/cash_claim.go`, `O/store/stage.go`, `O/store/stage_change.go`, `O/store/user_erasure.go`, `O/events/{dispute,returns_closed,undo_progressed,undo_repeated}.go` |

Rules that M7 meets:
- A claim without goods never gives shipping, so the limit of a hold on one is goods only.
- The block is one function, `UndoInput.ClaimedWithoutGoods`. It reads claims that are PENDING, APPROVED or decided. Whether a rejected claim without goods with an open hold blocks too is for M7 to say; in M6 a rejected one does not.
- The block does not stop a ruling on a return that was rejected before. Such a ruling is refused while open claims hold all the goods that are not undone.
- A rejected claim on a cash order holds goods and never the fee from a goodwill refund.

The seam for an award (M7): `RefundDecision.Award` is `ClaimAward{Goods, Shipping, ShippingDue, Lines}`, where each line has its units and `CountsAsUndone`. `decideRefund` is the one function that writes the undo of a claim, with `RefundDecision` as its one input. `FullAward` builds the award in M6 for the seller, staff, the timer and a ruling, always with the whole claim, `Shipping` 0 and every line true. For an award below the limit M7 sets `Goods` and `Shipping` to the parts of the award, and `ShippingDue` and each `CountsAsUndone` to false. There is no flag for a part. One closing rule holds for every undo, also for such an award: the goods are closed when every unit counts as undone or, when `A` > 0, when the undone goods reach `A`. So an award equal to the goods paid closes them by amount. The amount never makes the fee due. Units that do not count stay used up. `undocalc` and `PlanUndo` need no change for it.
