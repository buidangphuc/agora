# Lane F: the order after the hand-over

`O/` = `contexts/ordering/order/internal/`. Lines are those of the integration branch before lane P's pure moves; after P find moved functions by name.
Start: after P. Merge order: P, W, F, H, N, E; so before H and before the last step of E.

## Goal

An order completes only after its parcel was delivered. A parcel that does not arrive cancels the order through the one existing cancel, with money, xu, voucher and stock, recorded as DELIVERY. A lost or damaged parcel is paid by Agora and its stock is written off. Staff keep one way out.

## Files

- New: `O/store/parcel.go`, `O/order/parcel.go`, `O/store/parcel_test.go`, `O/order/parcel_test.go`, `O/store/claims_closed_test.go`
- `O/store/{order_status,undo,goodwill,return,lifecycle}.go`, `O/store/fake/{order,return}.go`
- `O/order/{transitions,cancel,receipt,return,lifecycle}.go`, `O/rpc/{receipt,return,saga}.go`
- `O/events/undo_contract_test.go`, `O/events/testdata/undo_decided_cancel_{lost_provider,lost_none,returned_provider}.golden.json`, `contexts/payment/payment/internal/settlement/order_contract_test.go` (test only)
- Every other test of `order` that this lane turns red (orders that complete or are returned without a delivery). Not the tests that H's brief lists, except their functions about completing.
- `O/app/auto_complete_window_test.go`: the order is delivered before its timer runs (`MarkDelivered` with the code of the hand-over). In the other tests of `O/app` (E's) only the delivery that the new rules force on a seeded order: `rpc_wiring_test.go:87,92` (returns of cash orders), `broker_test.go:147`, `wiring_test.go`.
- Own entries in `contexts/ordering/order/{FEATURES.yaml,README.md}`

## Steps

1. **Done on the integration branch before the lanes started:** `const HangsAfter = 14 * 24 * time.Hour` in the new `store/parcel.go` (step 13 and the count of hanging orders of E use this one constant), and `var ErrUndoImpossible = errors.New("the undo of the order cannot be calculated")` in `store/undo.go`; `PlanUndo` wraps it with `%w` around both errors of the calculation (`undocalc.New` and `calc.Decide`).
2. **Table** (`order/transitions.go:19-71`). New actors `ActorDelivery` ("delivery") and `ActorStaff` ("staff"), also in `String()` and the comment.
   - SHIPPED to COMPLETED: `ActorBuyer`, `ActorSystem`. The seller goes; a seller or staff who asks COMPLETED gets PERMISSION_DENIED through `ErrActorForbidden`. The value COMPLETED_BY_SELLER stays, old events hold it.
   - SHIPPED to CANCELLED: `ActorDelivery`, `ActorStaff`. PENDING and PAID to CANCELLED: also `ActorStaff`.
   - `deliveryCancelFrom`, `staffCancelFrom` beside `cancelFrom` (135). Buyer, system and enforcement sets do not change.
   - `returnStatusNames`: `store.ReturnStatusClosed: "closed"`.
3. **The compare-and-set** (`store/order_status.go:103-122`).
   - `auto_complete_at` (109): shipping gives NULL; `WHEN $2 = 4 THEN NULL` stays. The old `$7` goes. Final numbers: `$1` to `$6` as today, `$7` return window, `$8` COD method (both places), `$9` parcel code, `$10` seconds of `HangsAfter`.
   - WHERE, under the row lock, for every caller:
     ```sql
     AND NOT ($2 = 4 AND delivered_at IS NULL)
     AND NOT ($2 = 5 AND status = 3 AND delivered_at IS NOT NULL)
     AND ($9::text = '' OR tracking_number = $9)
     AND NOT ($2 = 5 AND $5::int = 7 AND status = 3
              AND COALESCE(shipped_at, updated_at) >= now() - make_interval(secs => $10::float8))
     ```
     The fourth is step 13 (7 = ADMIN_FORCE_FAIL). `$9` is a new `StatusOption` `WithParcelCode(code string)`.
4. **Delivered** (`store/parcel.go`): `func (r *PostgresOrderRepository) MarkDelivered(ctx, orderID, code string, at time.Time) (bool, error)`; `false` = no row changed. One statement:
   ```sql
   UPDATE orders SET delivered_at = $3, updated_at = now(),
     auto_complete_at = CASE WHEN status = 3 THEN GREATEST($3::timestamptz, now()) + make_interval(secs => $4::float8) ELSE auto_complete_at END
   WHERE id = $1 AND tracking_number = $2 AND $2 <> '' AND status IN (3, 4) AND delivered_at IS NULL
   ```
   `$4` = `durSecs(r.autoCompleteAfter)`. `paid_at` of a COD order stays NULL: undo, comparison and returns read it as "paid online".
5. **Cancel by delivery** (`order/parcel.go`): `func (s *OrderService) EndByParcel(ctx, orderID, code string, reason orderv1.CancelReason) error`.
   - Only the four parcel reasons and a code that is not empty; anything else is `ErrInvalidStatus`.
   - It is the existing cancel: split `CancelOrderWithReason` (`order/cancel.go:34`) into a private `cancel(ctx, id, reason, opts ...store.StatusOption)` that both call. A lost claim stays `ErrInvalidStatus`, an unknown order `store.ErrOrderNotFound`.
   - `claimCancel` (58-65): parcel reasons use `deliveryCancelFrom`; `ADMIN_FORCE_FAIL` uses `staffCancelFrom`.
   - After the commit all present steps run: stock, voucher, xu, flash units, with their sweeps. For LOST and DAMAGED only `returnStock` (47) is left out and `ReleasePending` is false. The platform voucher of a checkout over several shops still comes back only when all its orders are cancelled (93).
6. **Actor.** `cancelActor` (`store/order_status.go:206`) becomes exported `CancelActor` with four rows to `UNDO_ACTOR_DELIVERY`. The actor is never passed: `writeCancelled` (186) takes it from `o.CancelReason`, which the UPDATE wrote.
7. **Bearer.** CHANGED: M4 already carries it: `WithCancelBearer` (39), `statusConfig.cancelBearer`, `writeStatusEffects` (154), `UndoAsk.BorneBy` (186), `bearerOrSeller` in `PlanUndo`. Add nothing in `undo.go`. `claimCancel` passes `store.WithCancelBearer(orderv1.UndoBearer_UNDO_BEARER_AGORA)` for PARCEL_LOST and PARCEL_DAMAGED and for nothing else; PARCEL_RETURNED and PICKUP_FAILED pass none and get SELLER.
   Trap: `payment` pays G - S for every CANCEL with channel NONE and bearer AGORA and does not look at the payment method. An unpaid ONLINE order cancelled with AGORA would pay the seller. The two reasons are allowed only from SHIPPED, which such an order cannot reach; a test pins it.
8. **`writeCancelled`** (`store/order_status.go:183`), in this order, in the transaction that holds the row lock of the order (its UPDATE):
   1. **Close the open claims**, for every reason, before `decideUndo`:
      ```sql
      SELECT id, status FROM order_returns WHERE order_id = $1 AND status IN (1, 2) ORDER BY id FOR UPDATE
      ```
      Collect the rows, then for each `scanReturn(tx.QueryRow(ctx, moveReturnSQL, id, from, int32(ReturnStatusClosed), nil), &ret)` (`store/return.go:417`; it sets `status_changed_at` and empties `auto_refund_at`), then one `ReturnChanged` with the previous status and the actor `CancelActor(o.CancelReason)`, event id `return-changed:<id>:closed` (given by `ReturnChangedEventID`). Put this in `store/parcel.go` as `closeClaims`. The builder is `r.closedClaimOutbox`, set by P's option `WithClosedClaimOutbox`; nil writes no event, as the other builders do.
      `ReturnStatusClosed ReturnStatus = 7` in `store/return.go:38-44`. Never REJECTED: that would open a dispute and count against the seller. REJECTED and REFUND_DECIDED claims are not touched.
      CHANGED: the design says the reservations "are still counted" otherwise. `decideUndo` does not read reservations for a cancel (`store/undo.go`, the switch has no case for it), so amounts are right in either order. The order stays because readers see the claim end before the undo, and because nobody may decide it later. Lock order is order row, then return row, as in `RefundReturn`; a reject by the seller locks only the return and waits.
   2. `decideUndo` as today (one undo `cancel:<order_id>`, all that is left).
   3. LOST and DAMAGED: `UPDATE order_reservations SET status = 7, updated_at = now() WHERE order_id = $1 AND status IN (3, 5)`. In this transaction, or the sweep releases them first. `FindReleasable` and `FindHeldByCancelledOrders` (`store/saga.go:386,422`) skip 7 by themselves.
   4. `OrderCancelled` and the sold count as today.
9. **Receipt.** `ConfirmReceipt` (`order/order.go:221`, after P `order/receipt.go`): on `ErrStatusConflict` read the order; SHIPPED without `DeliveredAt` is `store.ErrOrderNotDelivered`, else as today. The handler needs no new code when P's row is in `errors.go`; correct its comment.
10. **Returns.** `checkReturnable` (`store/return.go:165`) gets `deliveredAt *time.Time`: closed; status neither SHIPPED nor COMPLETED; not delivered (`ErrOrderNotDelivered`); window. `CreateReturnCapped` reads `delivered_at` in its `SELECT ... FOR UPDATE` (278). Before the lock (`order/return.go:35-41`) the same check; pass `ErrOrderNotDelivered` through (57-70). The fake calls `checkReturnable` through an exported wrapper; today it checks nothing.
11. **Goodwill.** `CheckGoodwill` (`store/goodwill.go:72`): an order that was not paid online is refundable only with `DeliveredAt` and the status SHIPPED or COMPLETED; COMPLETED alone is not enough. Paid online is unchanged, also on the road; a later cancel takes only the rest. The spec line "a cash order that is placed or shipped" becomes "placed or on the road".
12. **Sweep.** `ListAutoCompletable` (`store/lifecycle.go:94`) also asks `delivered_at IS NOT NULL`. `AutoCompleteShipped` already skips `ErrStatusConflict`.
13. **Way out for staff**, decided by the owner on 2027-01-01 (`rpc/saga.go:70`): no change of rights or order: `order.force_cancel`, audit row first, reason ADMIN_FORCE_FAIL, so actor STAFF and bearer SELLER, stock released. It cancels a SHIPPED order only when `delivered_at` is empty AND the hand-over is older than 14 days (`HangsAfter`), checked by the WHERE of step 3 under the row lock. A fresh or a delivered one is refused with ORDER_STATUS_NOT_ALLOWED. PENDING and PAID as today. Correct the comment.
    `shipped_at` can be NULL in old rows; `COALESCE(shipped_at, updated_at)` is what E counts by, so every counted order can be cancelled.
    CHANGED: the state of the parcel cannot be checked here, because `order` never calls `logistics`. The dialog (A) and the runbook (E) say: only when no parcel exists, or it is RETURNED or CANCELLED. For LOST, DAMAGED and DELIVERED the cause is fixed and the dead letter is sent again. A parcel event that comes later for a cancelled order is refused by E's table.
14. **Fake** (`fake/order.go:214-303, 405-486`): no timer at shipping; the four conditions of step 3; `MarkDelivered` with the same signature; `ListAutoCompletable` with `DeliveredAt`; a cancel plans its undo ALWAYS, not only with xu (294), with `store.CancelActor(o.CancelReason)` and the bearer. Claims and written-off stock are proved on Postgres only; do not rebuild them here.
15. **README of `order`:** table rows 133-139, 36, 43, 155, 167, 227, 285 (`AUTO_COMPLETE_AFTER` counts from the delivery).

## What M4 does with this undo (read, do not build)

- **Booking.** `UndoDecided` has kind CANCEL, reason, actor DELIVERY, bearer. `payment` does not read the actor. Bearer SELLER, paid: PROVIDER, the seller pays back his credit. AGORA, paid: a second batch gives him exactly what the undo cost (`undo_ledger.go:23-35`); he ends at G - S - C + F until logistics wave 3. AGORA, COD: channel NONE, G - S (`undo_book.go:232-245`). SELLER, COD: nothing moves.
- **Asked again.** `next_ask_at` and `RetryUndoBooking` send the stored bytes of `decided_event`. So reason, actor, bearer and amounts can never be corrected by a retry; they must be right in step 8.
- **Refused.** The undo stays REFUSED, the seller's money stays held, `UndoRefused` fires, staff use `RetryUndoBooking` after the cause is fixed.
- **Release.** `CloseReturnWindows` releases a CANCELLED order when it has an undo and ALL its undos are BOOKED (`store/returns_closed.go:47-57`), once, whatever its earlier status, its claims and its owed cash. No change here. A decided goodwill refund that is not booked yet holds it too.
- **Ruling** on a claim of a cancelled order: acknowledged with a warning (`events/dispute.go:105-112`, `RuleReturn` answers `ErrOrderCancelled`).
  CHANGED: not parked. This is the design for a dispute that is still open on such a claim: the cancel gave the buyer everything that was left. `RefundReturn`, approve and both sweeps refuse a CANCELLED order already since M4: nothing to add.

## Red first

| Test (Postgres unless said) | Red because |
|---|---|
| `TestAnOrderOnTheRoadNeverCompletes`: 8 days after the hand-over still SHIPPED; 7 days after the delivery completed; a direct write to COMPLETED is a conflict | timer from shipping |
| `TestADeliveryIsMarkedOnce`: twice, wrong code, empty code, PAID, CANCELLED, COMPLETED without a date; COD `paid_at` stays NULL; a delivery heard 10 days late still leaves the whole window | no method |
| `TestEveryCancelReasonHasItsActor`: walks all values of `CancelReason` in the generated map | parcel reasons give BUYER |
| `TestARefusedCashParcelEndsTheOrder`: xu, voucher, flash, stock back; one undo, DELIVERY, NONE, SELLER; no `OrderCompleted` | conflict |
| `TestAReturnedPaidParcelGivesTheRestBack`: with and without an earlier goodwill refund; both undos sum to what was paid | conflict |
| `TestALostParcelIsWrittenOff`, LOST and DAMAGED: reservations 7, also from RELEASE_FAILED; no `ReleaseStock` after two sweeps; bearer AGORA; RETURNED releases | stock is released |
| `TestOnlyAShippedOrderIsBorneByAgora`: PENDING online and PAID orders with PARCEL_LOST are refused, no undo | guards the trap |
| `TestACancelClosesTheOpenClaims`: PENDING, APPROVED, REJECTED, decided claim (rows inserted directly, the state an older version leaves); two `ReturnChanged` CLOSED before `UndoDecided`; the undo takes the whole rest; approve, reject, refund, ruling and sweeps change nothing after; `can_escalate` false; the order is released when its undos are booked | claims stay open |
| `TestSellerAndStaffCannotComplete`, `TestReceiptNeedsADelivery`, `TestAReturnNeedsADelivery` (also in the store), `TestACashGoodwillNeedsADelivery` (SHIPPED and COMPLETED, each with and without `delivered_at`) | accepted or refused otherwise |
| `TestStaffCancelAnOrderThatHangs`: SHIPPED 15 days ago without delivery: audit first, STAFF, stock back; 13 days ago, and delivered 15 days after: refused with ORDER_STATUS_NOT_ALLOWED, nothing changes | the old one is refused today |
| `TestThePlatformVoucherWaitsForItsSiblings`: one order lost, the other delivered: not released | guards |
| `TestOneOfTwoRacingWritesWins`, 20 rounds each: receipt/delivery, sweep/cancel, goodwill/cancel, claim/cancel, delivery/cancel | no rule under the lock |
| `TestTheUndosMatchTheGoldenFilesThatReadersUse` (order) three new files; `TestAParcelThatNeverArrivedMovesTheRightMoney` (payment) reads them: paid + AGORA leaves 296000, COD + AGORA 280000, paid + SELLER 0 for the golden order; no refusal | no files |

Change, keep the names: `TestACancelledOrderTakesNoMoreReturns` (its last loop rejects claims: now `ErrReturnStatusConflict`), `TestAllowedFrom_MatchesTheTableForEveryPair`, `TestTransitionsCompletedActors`, `TestGetOrder_LifecycleDeadlinesOnTheWire`, `TestAGoodwillRefundNeedsAPaidOrder`, `TestUpdateOrderStatusAdminInvalidTransitionAfterAudit` (PERMISSION_DENIED, audit row kept). `TestForceFailSaga_ShippedOrderRefused` stays as the fresh order and gets the delivered case. Delete `TestSellerCompletionCommitsCODVoucher`. Fixtures get one helper per package, `deliver(t, ...)`; no switch in the product code.

## OpenSpec

Change `order-follows-parcel` (F alone; E has `order-hears-parcel`). A MODIFIED block must keep every scenario title: reword a scenario that changed; when its title became false, use REMOVED plus ADDED under a new requirement title.

- `order-lifecycle-guards`: "Order status changes follow one transition table with actor classes" (9; F also takes out typed number, checkpoint and default carrier; "The seller ships a paid order" is then proved by `TestCreateShipmentAfterUpdateOrderStatusShippedRefused`), "Cancelling claims the order first, ..." (154), "A cash-on-delivery order's vouchers are committed when it completes" (276). ADDED "A delivery that fails ends the order", "Lost goods are written off and paid by Agora".
- Three scenarios that T proves later in the browser and through the API. Use the exact titles; `VERIFIED BY` names a Go test now, because the feature file does not exist before T:
  - "Order follows parcel: A delivered order shows its delivery and completes by the timer" in `order-receipt-completion` "A shipped order completes by itself after the auto-complete window" (52): `TestAnOrderOnTheRoadNeverCompletes`
  - "Order follows parcel: Three failed attempts end a cash order and bring the stock back" in "A delivery that fails ends the order": `TestARefusedCashParcelEndsTheOrder`
  - "Order follows parcel: A seller cannot complete an order" in the transition table (9): `TestSellerAndStaffCannotComplete`
- `order-receipt-completion`: the requirements at 8, 52, 111, 145, 233, 257.
- `order-lifecycle-contract`: "OrderService exposes ConfirmReceipt and the lifecycle enums" (8, precondition of the receipt). The requirement at 42 is P's.
- `goodwill-refunds`: "Order decides a goodwill refund like every other undo" (8).
- `undo-record`: "A return is decided through DecideReturn" (8), "Every change of a claim and of its cash is said once" (42, CLOSED). NOT "Every undo is one row" (P).
- `order-read-access`: "ForceFailSaga validates its step and reports what it did" (44; the 14 days). `order-admin-audit`: "Admin order status updates are audited" (47).

FEATURES: unit `contexts/ordering/order`, `services: [order]`, `status: not-testable`, next to 1458, 1592, 1887, 2485, 4646-5143, 5547, 11160, 13741, 14318. The entries of the three titles above too; T makes them `automated`.

## Do not touch

`O/store/{order,saga,order_stock,returns_closed,undo_ask,undo_answer,handover}.go`, `O/order/{order,handover,shipment,saga,sagaview}.go`, `O/rpc/{errors,order,shipment}.go`, `O/events/*.go` except the named test, `O/app/**` except the tests named above, `O/config`, migrations, contracts, `contexts/payment` except the named test, `docs/**`. The dead branch of `UpdateOrderStatus` is H's. Return window, `OrderCompleted`, COD share, sold count, reviews and xu rights all start from COMPLETED: unchanged.
From P: `Order.DeliveredAt`, the actor check, both enum values, `ReservationStatusWrittenOff`, `store.ErrOrderNotDelivered`, `closedClaimOutbox` with the option `WithClosedClaimOutbox` in `store/order.go`. E wires `store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow)` in `app.go` with a wiring test; F's own tests pass the option themselves.

## Proof

```
go test ./contexts/ordering/order/... ./contexts/payment/payment/internal/settlement/...
make check UNIT=contexts/ordering/order
make check UNIT=contexts/payment/payment
git grep -n "COMPLETED_BY_SELLER" -- contexts/ordering/order ':!*_test.go'      # empty after H
openspec validate order-follows-parcel --strict
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
```
