# Lane B: buyer app (`apps/buyer`)

Paths below are relative to `apps/buyer/src/` unless they start with `apps/`, `packages/`, `openspec/`. Lines are those of `0ec0583e8`. Starts after P and W are merged; merged after E (order: P, W, F, H, N, E, B, S, A, T). Rules: `.claude/skills/wave-build/RULES.md`. No comments in the diff.

## Goal

The buyer reads where the parcel is. No screen says "paid" or "delivered" before it is true. Receipt and return are offered only after delivery. Existing components only.

## Files

- `lib/gateway/{client,orders,orders-tracking}.ts`, `lib/gateway/orders.test.ts`, new `lib/gateway/orders-tracking.test.ts`
- `lib/gateway/{notification.ts,notification.contract.test.ts}`
- `features/order/{OrderTimeline,OrderTimelineSection,OrderDetailView,OrderList}.tsx` and their tests
- `features/order/{actions,refusals}.ts`, `features/order/actions.test.ts`
- `features/order/domain/{lifecycle,orderDetail,orderFixtures}.ts`, `features/order/domain/lifecycle.test.ts`
- `app/(shop)/account/orders/[id]/{page.tsx,page.test.tsx,guard.test.tsx}`
- `components/shell/ConsumerShell.tsx`: only the block "ĐƠN VỊ VẬN CHUYỂN" (429-447)
- `apps/buyer/{README.md,FEATURES.yaml}`
- `openspec/changes/parcel-in-the-apps/specs/{ui-orders,order-lifecycle-ui}/spec.md`

## What W and P give

- `@fe-platform/contract/views/orders`: `ViewOrder.deliveredAt?` (ISO; empty or absent when unset, so test it by truthiness and format it only inside that check), `orderStateText(order)` ("Đã giao" for SHIPPED with `deliveredAt`, else the status text).
- `@fe-platform/contract/views/parcels`: `SHIPPING_BRAND`, `parcelStateText(state, "vi")`, `parcelReasonText(reason, "vi")` exist today. New: `mapTracking(res): ViewTracking[]` with `code, direction, state, attempts, promisedAt, deliveredAt, steps: { state, reason, occurredAt }[]`; times are ISO, steps are oldest first as the server sends them.
- `@fe-platform/contract/views/cancelReasons`: `buyerCancelNote(order): string` for the screen (`buyerCancelText(reason, lang)` is the sentence without money). It holds every reason, says that stock went back only where that is true, and speaks of money or xu only when the order had any.
- P: the rows `ORDER_NOT_DELIVERED` and `SHIP_FROM_UNKNOWN` in `features/order/refusals.ts`; `trackingCode?`, `parcelReason?`, `cancelReason?` in `ViewNoticeParams`, and the words of the notices.

## Steps

1. `lib/gateway/client.ts:35-50`: add `logistics: LogisticsService` from `@fe-platform/contract/platform/logistics/v1/logistics_connect`.
2. `lib/gateway/orders-tracking.ts:40-51`: replace `getShipmentTracking` by

   ```ts
   export type TrackingResult =
     | { status: "ok"; parcel: ViewTracking }
     | { status: "waiting" }
     | { status: "unavailable" };
   export async function getTracking(orderId: string): Promise<TrackingResult>
   ```

   Call `gateway().logistics.getTracking({ by: { case: "orderId", value: orderId } })`, map with `mapTracking`, take the first parcel with `direction === ParcelDirection.TO_BUYER`. No such parcel, or a `ConnectError` with `Code.NotFound`: `waiting`. Every other error: `unavailable`. Remove the `ViewShipment*` types and `mapShipment` here (3-11) and in the re-exports of `lib/gateway/orders.ts:30-38`; export `getTracking`, `TrackingResult`, `ViewTracking`. `getSagaState` stays.
3. `features/order/OrderTimelineSection.tsx:9-21`: the prop becomes `order: Pick<ViewOrder, "id" | "status" | "trackingNumber" | "deliveredAt">`.
   - CHANGED: `getTracking` is called only when `order.trackingNumber !== ""`. Every hand-over makes a code, so an order without one has no parcel; without this rule an unpaid order would read "Đang chờ tạo kiện". Orders from before L3 have no code either and keep the saga steps.
   - Pass `awaitsParcel = status === SHIPPED && !deliveredAt` so that `waiting` is said only then. A cancelled order without a parcel shows the saga steps.
   - Tracking and saga are still read in parallel.
   - `app/(shop)/account/orders/[id]/page.tsx:102`: pass `order={res.order}`; the word "shipment" in the comment at 45 becomes "parcel".
4. `features/order/OrderTimeline.tsx:39-49,85-150`: props `tracking: TrackingResult | null`, `awaitsParcel?: boolean`, `sagaSteps`, `orderId`.
   - `ok`: header `{SHIPPING_BRAND.vi} · Mã vận đơn: {code} · {parcelStateText(state, "vi")}` and `<Timeline>` of the steps, newest first. Item: `testId: "timeline-checkpoint"`, title `parcelStateText`, description = the reason text (only when `reason !== ParcelReason.UNSPECIFIED`) and `formatDateTime(occurredAt)` from `@/domain/dateTime`, joined with " · "; the first item is `current` and `primary`, the others `neutral`. No saga steps and no failure alert, as today with checkpoints.
   - `waiting` with `awaitsParcel`: a line "Đang chờ tạo kiện", then the saga steps if any.
   - `unavailable`: `<Alert type="warning" description="Chưa tải được hành trình" />`, then the saga steps if any.
   - `Empty` (`timeline-empty`) only when there is no parcel, no such message and no saga step.
   - Keep all test ids: `orderGuards.test.ts` pins them.
5. `features/order/domain/lifecycle.ts:41-46` `canReturn`: first line `if (!order.deliveredAt) return false;`. The rest stays.
6. Receipt: `OrderDetailView.tsx:268` becomes `{receivable && <ConfirmReceiptButton .../>}`; `OrderList.tsx:158` uses the same rule. Put it once in `domain/lifecycle.ts`: `canConfirmReceipt(order) = status === SHIPPED && Boolean(deliveredAt)`, and return `receivable` from `orderDetailState`. The auto-complete text (`OrderDetailView.tsx:236`) stays: the server sets that time only at delivery.
7. `domain/orderDetail.ts:15-49`: `orderSteps(order: ViewOrder): StepItem[]`, five steps.

   | Order | Titles in order |
   |---|---|
   | paid online or free (`NOT_NEEDED`) | Đã đặt hàng, Đã thanh toán, Đóng gói, Đang vận chuyển, Đã giao |
   | COD, or method `UNSPECIFIED` | Đã đặt hàng, Đóng gói, Đang vận chuyển, Đã giao, Đã thanh toán |

   Done: "Đã đặt hàng" always; "Đóng gói" when SHIPPED or COMPLETED; "Đang vận chuyển" and "Đã giao" when `delivered`; "Đã thanh toán" when `paidAt !== ""`, for COD when `delivered`. `delivered = Boolean(deliveredAt) || status === COMPLETED`. Status of a step: done = `complete`; the first one that is not done = `current`; the rest `upcoming`. A free order gets `paid_at` with its move to PAID, so it needs no rule of its own. "Đã nhận hàng" goes.
   Line 105 passes the order.
8. `domain/orderDetail.ts:65-85`: delete `cancelNote`; line 104 uses `buyerCancelNote(order)`. The texts for PAYMENT_EXPIRED, SELLER_UNAVAILABLE and the buyer's own reasons must read as today (`OrderDetailView.test.tsx:361-405` stays green unchanged). `domain/cancelReasons.ts` does not change: a buyer never picks a parcel reason.
9. Badges: `OrderDetailView.tsx:214` and `OrderList.tsx:58` use `label={orderStateText(order)}`. The tone stays that of the status.
10. CHANGED (not in the design, found in the code): `features/order/actions.ts:153-168` turns every FAILED_PRECONDITION of `ConfirmReceipt` into "Đơn hàng đã được hoàn thành.". The new `ORDER_NOT_DELIVERED` has that code too and would tell the buyer that the order is complete. Inside that branch, after `revalidateBuyerOrder`, answer `buyerOrderError(err)` when `orderErrorReason(err) === "ORDER_NOT_DELIVERED"`, else the text of today.
11. `ConsumerShell.tsx:433-446`: one `<span>` with `{SHIPPING_BRAND.vi}`, the four names go. Do not touch any other block of the footer, above all "THANH TOÁN": the branch `chore/generic-payment-names` edits it.
12. `domain/orderFixtures.ts`: `deliveredAt: status === OrderStatus.COMPLETED ? "2026-10-01T00:00:00.000Z" : ""` (the field is optional; the fixture sets it so that a completed order reads as delivered).
13. `lib/gateway/notification.ts:61-81` `mapParams`: `trackingCode: p.trackingCode`, `parcelReason` and `cancelReason` as enum names, as `moderationReason` is: `ParcelReason[n] ?? "UNKNOWN"`, `CancelReason[n] ?? "UNKNOWN"`, absent when unset. Without it every notice of a parcel reads as the unknown text.
14. README of the app: `logistics` in the list of services in use (line 35); `/account/orders/[id]` reads the parcel with `GetTracking` and offers receipt and return after delivery (line 43).

## Red first

| Test | Red because |
|---|---|
| `lib/gateway/orders-tracking.test.ts` `tells a missing parcel from an outage` (NotFound, Unavailable, an answer with only a TO_SHOP parcel, ok) | both end as null today |
| `OrderTimeline.test.tsx` `lists the moves of the parcel newest first` (reason shown for DELIVERY_FAILED, none for a move without one) | reads checkpoints |
| `OrderTimeline.test.tsx` `says that the parcel is awaited`, `says that the journey did not load and keeps the order steps` | no such states |
| `OrderTimeline.test.tsx` (section) `asks for no parcel before the hand-over` | asks for every order |
| `lifecycle.test.ts` `no return and no receipt before delivery` | SHIPPED is enough today |
| `OrderDetailView.test.tsx` `a shipped order offers receipt and return only after delivery`; `OrderList.test.tsx` `a row offers receipt only after delivery` | same |
| `OrderDetailView.test.tsx` `orderSteps`: `a cash order on the road is not paid`, `a delivered order is delivered before it is completed` | steps follow the status |
| `OrderDetailView.test.tsx` `a lost parcel does not say that stock went back` | default text says so |
| `OrderDetailView.test.tsx`, `OrderList.test.tsx` `the badge reads Đã giao after delivery` | badge reads `statusText` |
| `notification.contract.test.ts` `parcel notices map to plain codes and parameters` (code 24 with a reason, 27 with a cancel reason, amount and xu, a reason 99 as "UNKNOWN", none set) | `mapParams` drops the three |
| `actions.test.ts` `a confirm before delivery is not read as completed` | step 10 |

Existing tests that change, each to be listed in the report: every SHIPPED fixture that expects receipt or return gets `deliveredAt` (`OrderDetailView.test.tsx:291,424,441,495`, `OrderList.test.tsx:282`, `lifecycle.test.ts:64`); `orderSteps` calls at 243-259 take an order; the timeline tests take `tracking`; the mocks `getShipmentTracking` in `page.test.tsx` and `guard.test.tsx` become `getTracking`. In `OrderDetailView.test.tsx:65-102` the shipped COD order still has "Đang vận chuyển" as the current step.
Test 424 (`given back in full`) must have `deliveredAt`, or it passes for the wrong reason.

## OpenSpec

Change id `parcel-in-the-apps`, shared by W, B, S, A. B writes only the two delta files above. W has written `proposal.md` and `tasks.md`; send the text for your part in the report. Copy the whole requirement into `## MODIFIED Requirements`, with all scenarios that stay.

- `ui-orders`, MODIFIED: "Order screens show only real data" (the parcel answer instead of the shipment), "OrderStatusBadge is the single status presentation" (text from `orderStateText`), "The order detail follows the Advanced Profile anatomy" (steps of step 7), "OrderTimeline renders checkpoints and the saga failure checkpoint" (parcel, awaited, unavailable; the scenario "Shipment checkpoints are listed newest first" becomes "Parcel moves are listed newest first").
- `ui-orders`, ADDED: "The order detail explains a cancel by delivery".
- `order-lifecycle-ui`, MODIFIED: "Cancel is offered only where the backend allows it and sends a reason code" (a SHIPPED order offers receipt and return only after delivery), "The buyer confirms receipt of a shipped order", "Returns follow the return window". Titles of requirements stay.
- Every scenario has `VERIFIED BY` with a real test. Three scenarios name Go tests that F may have renamed: `TestConfirmReceiptBuyerConfirmsShippedOrder`, `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`, `TestSweepLifecycleCompletesAShippedOrderPastItsDeadline`; take the names on the integration branch after F.
- FEATURES entries: unit `buyer`, `apps/buyer/FEATURES.yaml`, next to the entries with the same titles (6148, 6279, 6363, 6399, 11640, 12005, 12018, 12083-12152). Change the text and test names of changed scenarios; one new entry for each new scenario (`status: not-testable`, `services: [buyer]`, `tests.unit`).

## Do not touch

`packages/web/**`, `contracts/**`, the other apps, `e2e/**`; `features/listing/domain/fabricatedText.ts` and `app/(shop)/listing/[id]/page.test.tsx` (lane L6); `features/order/domain/paymentOptions.ts`, `PaymentOptionsGrid.test.tsx`, `lib/gateway/payment.test.ts`, the checkout pages (money session); `mapShipment` in the web contract (removal PR R1).

## Proof

```
(cd apps/buyer && npx vitest run src/features/order src/lib/gateway "src/app/(shop)/account/orders")
(cd apps/buyer && ../../tools/devenv/buildlock.sh npm run check)
tools/devenv/buildlock.sh npm run build -w apps/buyer
bash -c 'git grep -nE "getShipmentTracking|mapShipment|ViewShipment" -- apps/buyer'        # nothing
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
```
