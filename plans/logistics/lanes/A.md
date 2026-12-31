# Lane A: admin app (`apps/admin`)

Paths below are relative to `apps/admin/src/` unless they start with `apps/`, `packages/`, `openspec/`. Lines are those of `0ec0583e8`. Starts after P and W are merged; merged after E (order: P, W, F, H, N, E, B, S, A, T). Rules: `.claude/skills/wave-build/RULES.md`. No comments in the diff.

## Goal

Staff hand an order over with one button, cannot complete an order, see code and time of delivery, can refund a cash order once it is delivered, and have a way out for a shipped order that hangs. No app calls `CreateShipment` any more.

## Files

- `features/orders/{OrderControls,OrderDetailView}.tsx`, `features/orders/OrderDetailView.shipFrom.test.tsx`, new `features/orders/OrderControls.test.tsx`
- `features/orders/actions.ts`, `features/orders/actions.test.ts`
- `features/orders/domain/orderRules.ts`, new `features/orders/domain/orderRules.test.ts`
- `lib/gateway/orders.ts`, new `lib/gateway/orders.test.ts`
- `app/admin/orders/[orderId]/{page.tsx,page.test.tsx}`
- `features/admin/refusals.contract.test.ts` (after P)
- `apps/admin/{README.md,FEATURES.yaml}`
- `openspec/changes/parcel-in-the-apps/specs/order-staff-access/spec.md`

## What W and P give

- `views/orders`: `ViewOrder.deliveredAt?` (ISO; empty or absent when unset, so test it by truthiness and format it only inside that check), `orderStateText(order)` ("Đã giao" for SHIPPED with `deliveredAt`).
- P: the refusals `TRACKING_CODE_NOT_ACCEPTED` and `SHIP_FROM_UNKNOWN` have `admin` in their audience. P wrote the values `ship_from_unknown` and `tracking_code_not_accepted` of `OrderErrorStatus`, the mapping in `failure()`, their texts in `FAILED` and two `shownBy` rows that call `createShipmentAction`.

## Steps

1. `lib/gateway/orders.ts:258-274`: delete `createShipment` and `completeOrder`. New:

   ```ts
   export function handOverOrder(id: string)
   ```

   Through `call`: `order.updateOrderStatus({ id, status: OrderStatus.SHIPPED }, CALL)`, answer `{ status: "ok" as const, trackingNumber: res.order?.trackingNumber ?? "" }`. Staff with `order.edit` may call it (`rpc/order.go:184`) and it writes the audit action `order.admin_status_update`.
2. The two refusals: keep P's status names and texts. In `refusals.contract.test.ts` only move the `shownBy` rows `order/SHIP_FROM_UNKNOWN` and `order/TRACKING_CODE_NOT_ACCEPTED` from `createShipmentAction` to `handOverOrderAction("o1")`, against a client whose `updateOrderStatus` rejects. The scope `order.edit` is in the mock already.
3. `lib/gateway/orders.ts:221-230`: delete `getOrderShipment` and the imports `ViewShipment`, `mapShipment` (21, 26). Do not add `GetTracking`: staff with only `order.view` have no right to it.
4. `features/orders/actions.ts:78-105`: `createShipmentAction` and `completeOrderAction` go. New `handOverOrderAction(orderId)`: `run("order.edit", orderHref(String(orderId)), text(orderId), () => handOverOrder(orderId), ...)` with the message `Đã bàn giao. Mã vận đơn: <code>.`.
5. `features/orders/domain/orderRules.ts:23-39`:

   ```ts
   export const HANGS_AFTER_DAYS = 14;
   export function orderMoves(order: Pick<ViewOrder, "status" | "paymentMethod" | "shippedAt" | "deliveredAt">, now = Date.now())
   export function takesGoodwillRefund(order: Pick<ViewOrder, "status" | "paidAt" | "deliveredAt">)
   ```

   - `ship` as today. `complete` goes.
   - `cancel`: PENDING, PAID, or SHIPPED without `deliveredAt` whose `shippedAt` is more than 14 days ago. **OWNER: open.** This is the rule of `ForceFailSaga` after F (`store.HangsAfter`), and this button is its only place in an app. The server decides under its lock; a refusal shows the text of `refused`. An order without `shippedAt` is not offered.
   - `takesGoodwillRefund`: with `paidAt`: PAID, SHIPPED, COMPLETED. Without `paidAt`: SHIPPED or COMPLETED, and only with `deliveredAt`. This is the rule of the server after F (`O/store/goodwill.go:72-73`).
6. `features/orders/OrderControls.tsx`: `CARRIERS` (19), the states `carrier` and `tracking` (32-33), `Select`, `Input` and their imports go. `canShip` draws one button "Bàn giao vận chuyển" (the label stays, `e2e/src/pages/admin_orders_page.py:11` uses it) that sends `handOverOrderAction(orderId)`. `canComplete` and its button (79-88) go. New prop `shipped: boolean`; the description of "Buộc hủy đơn" for a shipped order is "Chỉ hủy khi đơn không có kiện, hoặc kiện đã hoàn về shop hoặc đã hủy. Kiện thất lạc, hư hỏng hoặc đã giao: không hủy tại đây, hãy báo kỹ thuật. Đơn sẽ bị hủy và không thể hoàn tác.", else as today.
7. `features/orders/OrderDetailView.tsx`:
   - Prop `shipment` (47, 56), its import (4) and the block "Vận chuyển" (187-196) go.
   - 65, 81: the new signatures; 77 goes; pass `shipped={status === OrderStatus.SHIPPED}`.
   - 99: `children: orderStateText(order)`. The import `orderStatusLabel` (21) goes; the function stays for the two lists.
   - In `Descriptions` after `eta`: "Mã vận đơn" when `order.trackingNumber` is not empty; "Đã giao lúc" with `formatVnMinutes(order.deliveredAt)` from `@/domain/dateTime` when it is not empty.
8. `app/admin/orders/[orderId]/page.tsx:14,67-82`: no `getOrderShipment`, no `shipment`.
9. The lists stay: `StaffOrderRow` has no time of delivery, so `/admin/orders` and the customer page keep "Đang giao hàng" for a delivered order.
10. README line 20: "shipment and steps" becomes code and time of delivery and steps; "Ship, mark completed and force cancel by state" becomes "Hand over and force cancel by state"; rights: `order.edit` for the hand-over.

## Red first

| Test | Red because |
|---|---|
| `lib/gateway/orders.test.ts` `hands over through UpdateOrderStatus without a code` (request equals `{ id, status: SHIPPED }`, the code of the answer is returned) | goes through `CreateShipment` |
| the two rows of `refusals.contract.test.ts`, called through `handOverOrderAction` | the action does not exist |
| `OrderControls.test.tsx` `hands over with one button and no field`; `offers no completion`; `two clicks hand over once` | fields and the button exist; the last is a guard that may be green at once |
| `orderRules.test.ts` `a shipped order can be force cancelled only when it hangs` (13 and 15 days, delivered, no `shippedAt`); `a cash order takes a goodwill refund once it is delivered` | SHIPPED never; COMPLETED without a delivery is accepted, SHIPPED never |
| `page.test.tsx` `shows the code and the time of delivery` and `reads no shipment` | no such lines |
| `page.test.tsx` `reads Đã giao after delivery` | label by status |

Existing tests that change, each to be listed in the report: the table in `page.test.tsx:123-131` gets a column for `deliveredAt`: `[COMPLETED, paid false]` is offered with delivery and not without, `[SHIPPED, paid false]` is offered with delivery and not without; the mock `getOrderShipment` goes (page.test.tsx 18, 39, 64, 118); `actions.test.ts:21-27` mocks `handOverOrder` instead of the two deleted calls; `OrderDetailView.shipFrom.test.tsx` drops `shipment={null}`.
Keep the test names `offers a goodwill refund for status`, `shows no action and no returns with order.view alone` and `reports a cancelled order whose stock release waits`: the spec names them.

## OpenSpec

Change id `parcel-in-the-apps`, shared by W, B, S, A. A writes only the delta of `order-staff-access`. W has written `proposal.md` and `tasks.md`; send the text for your part in the report.

- `order-staff-access`, MODIFIED: "The order team works in the admin app". Copy the whole requirement with all its scenarios. The page shows code and time of delivery instead of the shipment; no completion by staff; hand-over without fields; a forced cancel also for a SHIPPED order that is not delivered 14 days after its hand-over; a goodwill refund without a paid time only after delivery.
  - Scenario "Order page: A goodwill refund of a cash order": the shipped cash order comes once on the road (not offered) and once delivered (offered).
  - New scenarios: "Order page: One button hands an order over", "Order page: The code and the time of delivery", "Order page: A shipped order that hangs".
  - "Order team: From an unknown order to a decided return" stays in words; T changes its audit check.
- No other lane may modify this requirement. The rule of `ForceFailSaga` is in F's own requirement (`order-read-access`).
- FEATURES entries: unit `admin`, `apps/admin/FEATURES.yaml`, next to 7796 and 7814; the entry at 4349 changes its text; three new entries (`status: not-testable`, `services: [admin]`, `tests.unit`).

## Do not touch

`packages/web/**`, `contracts/**`, the other apps, `e2e/**`; `features/admin/domain/auditCatalogue.ts` (`shipment.admin_create` stays, old rows carry it; P owns new actions); `features/finance/**`; `features/orders/domain/{orderFilters,orderLabels}.ts`; `features/orders/ReturnQueueView.tsx`.

## Proof

```
(cd apps/admin && npx vitest run src/features/orders src/features/admin/refusals.contract.test.ts src/lib/gateway src/app/admin/orders)
(cd apps/admin && ../../tools/devenv/buildlock.sh npm run check)
tools/devenv/buildlock.sh npm run build -w apps/admin
bash -c 'git grep -nE "getShipmentTracking|createShipment|completeOrder|CARRIERS|SPX|GHTK" -- apps/admin/src'   # nothing
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
```
