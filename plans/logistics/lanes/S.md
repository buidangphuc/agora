# Lane S: seller app (`apps/seller`)

Paths below are relative to `apps/seller/src/` unless they start with `apps/`, `packages/`, `openspec/`. Lines are those of `0ec0583e8`. Starts after P and W are merged; merged after E (order: P, W, F, H, N, E, B, S, A, T). Rules: `.claude/skills/wave-build/RULES.md`. No comments in the diff.

## Goal

The seller hands an order to Chuồn Chuồn without typing a code, reads the code that was made, and sees the parcel. Existing components only.

## Files

- `features/order/{actions,refusals}.ts`, `features/order/actions.test.ts`
- `lib/gateway/{client,orders}.ts`, `lib/gateway/{orders,orders.contract}.test.ts`
- `features/seller/{ShipOrderButton,BulkShipModal,OrderDetailView,RecentOrders,SellerOrdersTable}.tsx` and their tests, `OrderDetailView.shipFrom.test.tsx`, `ShipByLabel.test.tsx`, `BulkShipBar.test.tsx`
- `features/seller/domain/{bulkShip,fulfilment}.ts` and their tests
- `app/seller/orders/[id]/{page.tsx,page.test.tsx,page.route.test.tsx}`, `app/seller/orders/print/{page.tsx,page.test.tsx}`, `app/seller/orders/(list)/orders.test.tsx`
- `apps/seller/{README.md,FEATURES.yaml}`
- `openspec/changes/parcel-in-the-apps/specs/{ui-seller,seller-bulk-ship}/spec.md`

## What W and P give

- `views/orders`: `ViewOrder.deliveredAt?` (ISO; empty or absent when unset, so test it by truthiness and format it only inside that check), `orderStateText(order)`.
- `views/parcels`: `SHIPPING_BRAND`, `parcelStateText`, `parcelReasonText` exist; new `mapTracking(res): ViewTracking[]` (`code, direction, state, steps: { state, reason, occurredAt }[]`, ISO times, oldest step first).
- `views/cancelReasons`: `sellerCancelNote(order): string` (`sellerCancelText(reason, lang)` is the same sentence by reason).
- P in `features/order/refusals.ts`: rows `TRACKING_CODE_NOT_ACCEPTED` and `SHIP_FROM_UNKNOWN` (the text tells the seller to contact Agora); `TRACKING_CODE_TAKEN` is gone, with its row in `actions.test.ts:72-75`.

## Steps

1. `lib/gateway/orders.ts:90-102`: `updateOrderStatus(id, status, trackingNumber)` becomes

   ```ts
   export async function shipOrder(id: string): Promise<ViewOrder>
   ```

   It sends `updateOrderStatus({ id, status: OrderStatus.SHIPPED })`, no `trackingNumber`. Keep the throw when the answer has no order.
2. `features/order/actions.ts:23-39`: `updateOrderStatusAction` becomes `shipOrderAction(orderId: string): Promise<ActionResult<{ trackingNumber: string }>>`. The browser no longer names a status. It answers the code of the returned order and revalidates the same two paths. CHANGED: the design keeps the old name; a function that only ships should not be called "update status". Rename it in all test mocks (`git grep -l updateOrderStatusAction -- apps/seller/src`). Three page tests (`print/page.test.tsx:42`, `[id]/page.test.tsx:38`, `[id]/page.route.test.tsx:33`) already mock a `shipOrderAction` of `@/features/seller/actions` that does not exist: leave those lines.
3. `features/order/actions.ts:41-85`: `bulkShipOrdersAction(orderIds: string[])`. Trim, refuse an empty id, collapse duplicates with a `Set`, the same limits and texts, `runPool` calls `shipOrder(id)`.
   Error of a row: `sellerShipRefusal(err) ?? reasonForError(err)`, with a new function in `refusals.ts`:

   ```ts
   export function sellerShipRefusal(err: unknown): string | undefined
   ```

   It answers the text of `SELLER_REFUSALS` for the reason of `order`, and `undefined` for a reason without a row and for `ORDER_STATUS_NOT_ALLOWED`. CHANGED: the design sends every row through `sellerOrderError`; that would lose the better text of a changed status ("Trạng thái đơn không cho phép gửi (có thể đã huỷ hoặc đã gửi)", also expected by `e2e/src/pages/seller_bulk_ship_page.py:12`) and turn an outage into the generic text.
4. `features/seller/domain/bulkShip.ts:53-54`: delete `case Code.AlreadyExists` and its text. Lines 55-57 (Unavailable, DeadlineExceeded) stay.
5. `features/seller/ShipOrderButton.tsx`:
   - Drop the state `tracking` (33), the third argument (41-45) and the `Input` (93-98) with its import. The dialog body shows only the error.
   - One label for both places: default `label = "Giao cho Chuồn Chuồn"`, built from `SHIPPING_BRAND.vi`; `app/seller/orders/[id]/page.tsx:71` drops its own label.
   - Dialog title `Giao đơn cho Chuồn Chuồn?`, description and the button "Xác nhận bàn giao" stay.
   - Toast: `Đã giao cho Chuồn Chuồn. Mã vận đơn: <code>`.
   - The doc comment at 13-18 is wrong now: delete it.
6. `features/seller/BulkShipModal.tsx`: drop `tracking` (30, 58, 65), the payload (40-43) and the inputs (112-122). The body is a `<ul aria-label="Các đơn sẽ gửi">` with `#<first 8 of the id> · <recipientName>` for each chosen order. `submit` sends `chosen.map((o) => o.id)`. Toast, result list and "Xác nhận gửi hàng loạt" stay.
7. `lib/gateway/client.ts:35-50`: `logistics: LogisticsService`. `lib/gateway/orders.ts:104-119`: `getShipmentTracking` becomes `getTracking(orderId): Promise<TrackingResult>` with

   ```ts
   export type TrackingResult =
     | { status: "ok"; parcel: ViewTracking }
     | { status: "waiting" }
     | { status: "unavailable" };
   ```

   Call `gateway().logistics.getTracking({ by: { case: "orderId", value: orderId } })`; first parcel with `direction === ParcelDirection.TO_BUYER`; none or `Code.NotFound` = `waiting`; every other error = `unavailable`. The `ViewShipment*` imports and re-exports (6, 9, 15, 16) go.
8. `app/seller/orders/[id]/page.tsx:41`: read the parcel only when `tab === "shipment"` and `order.trackingNumber !== ""`, else `null`; start it before `await settlementRead`, together with the reads of the tab. Prop `tracking` instead of `shipment` (89).
9. `features/seller/OrderDetailView.tsx`:
   - 150-185 `ShipmentPanel({ tracking, awaitsParcel })`. `null`: `Empty` "Chưa có thông tin vận chuyển". `waiting`: `Empty` "Đang chờ tạo kiện" when the order is SHIPPED without `deliveredAt`, else as `null`. `unavailable`: `<Alert type="warning" description="Chưa tải được hành trình" />`. `ok`: `Descriptions` with "Đơn vị vận chuyển" = `SHIPPING_BRAND.vi`, "Mã vận đơn", "Trạng thái"; `Timeline` of the steps with title `parcelStateText`, description = reason text when there is one, `time` = `formatDateTime(occurredAt)`, last one current, as today.
   - 196: `tracking?: TrackingResult | null`; `print/page.tsx:78` drops the prop. The print page makes no call to `logistics`; the slip prints `order.trackingNumber` (238-241) as today.
   - 212: `text={orderStateText(order)}`.
   - 298-299: `description={sellerCancelNote(order)}`.
   - 303: `fulfilmentSteps(order)`.
10. `RecentOrders.tsx:40` and `SellerOrdersTable.tsx:67`: `text={orderStateText(o)}`.
11. `domain/fulfilment.ts:5-25`: `fulfilmentSteps(order: ViewOrder): StepItem[]`.

    | Order | Titles in order |
    |---|---|
    | paid online or free | Chờ xử lý, Đã thanh toán, Đang giao hàng, Đã giao, Đã hoàn thành |
    | COD, or method `UNSPECIFIED` | Chờ xử lý, Đang giao hàng, Đã giao, Đã thanh toán, Đã hoàn thành |

    Reached: the first always; "Đã thanh toán" with `paidAt`, for COD when delivered; "Đang giao hàng" when SHIPPED or COMPLETED; "Đã giao" with `deliveredAt` or COMPLETED; the last when COMPLETED. As today the last reached step is `current`, the ones before it `complete`, a completed order has all `complete`. Titles come from `ORDER_STATUS_TEXT`, except "Đã giao". `id` is the position (1 to 5).
12. README line 17: bulk ship without codes, hand-over makes the code, the tab "Vận chuyển" reads `GetTracking`.

## Red first

| Test | Red because |
|---|---|
| `ShipOrderButton.test.tsx` `asks for no code and shows the one that was made` (row and dialog: no textbox; toast with the code) | input exists, fixed toast |
| `ShipOrderButton.test.tsx` `two clicks ship once` | new guard; `useAsyncAction` already holds it, so it may be green at once: say so in the report |
| `BulkShipModal.test.tsx` `lists the chosen orders and has no field` | inputs |
| `actions.test.ts` `ships each order without a code`, `shipping names no status` | sends a code and any status |
| `actions.test.ts` `a row whose shop is not known says what to do` (`SHIP_FROM_UNKNOWN`, FailedPrecondition with ErrorInfo) | reads "Trạng thái đơn không cho phép gửi" |
| `actions.test.ts` `a changed status and an outage keep their row texts` | guard for step 3, green before and after |
| `orders.test.ts` `tells a missing parcel from an outage` | both are null |
| `[id]/page.test.tsx` `reads the parcel only in its tab` | read on every tab |
| `(list)/orders.test.tsx` `the parcel tab: loaded, awaited, unavailable` (replaces the test at 460) | reads checkpoints |
| `fulfilment.test.ts` `a cash order on the road is not paid`, `a delivered order is not yet completed` | steps follow the status |
| `OrderDetailView.test.tsx` `a lost parcel does not say that stock went back` | one fixed sentence (the new one says "Tồn kho không được cộng lại") |
| `SellerOrdersTable.test.tsx` `a delivered order reads Đã giao` | reads `statusText` |

Existing tests that change, each to be listed in the report: `bulkShip.test.ts:85` goes; `actions.test.ts` bulk calls take ids, the test at 169 (duplicate number) goes; `BulkShipModal.test.tsx:80-98`; `ShipOrderButton.test.tsx` labels and the test at 80; `(list)/orders.test.tsx:425-457` labels, and the Stepper test at 425 needs `paymentMethod` and `paidAt`; `fulfilment.test.ts:7` keeps its name (`names each step with the order status words`), because the spec `typed-app-values` and `FEATURES.yaml:4670` name it.
Fixtures without `deliveredAt` read as not delivered, because the field is tested by truthiness.

## OpenSpec

Change id `parcel-in-the-apps`, shared by W, B, S, A. S writes only the two delta files above. W has written `proposal.md` and `tasks.md`; send the text for your part in the report. Copy the whole requirement into `## MODIFIED Requirements`, with all scenarios that stay.

- `ui-seller`, MODIFIED: "The seller order detail is an Advanced Profile on real data" (`GetTracking` in its tab, five steps, button, `shipOrderAction`, cancel text; the scenarios "Detail shows the real order" and "Shipping an order gives feedback" have no `VERIFIED BY` today: add it).
- `seller-bulk-ship`, MODIFIED: "Bulk ship moves each selected order to SHIPPED and reports per-order results" (no code typed; `order` makes it; scenario "three paid orders ship with tracking numbers" becomes "three paid orders ship"; "a tracking number already in use fails only its row" is replaced by "an order without a known shop says what to do"), "The bulk ship action validates and authorises before any upstream call" (takes ids), "Bulk ship and batch print are verified in the browser against the real services" (no code is entered; T owns the e2e test).
- FEATURES entries: unit `seller`, `apps/seller/FEATURES.yaml`: 471, 494 (test names), 4670 (stays), 6103 and 7472 (replaced), 6341 (text only, T owns the scenario; `services` gets `logistics` only if the scenario reads the parcel). The number of entries must not fall, else the commit needs `Counts-Fall: <reason>`.
- The entry at 488 names the Go test `TestUpdateOrderStatusShippedStoresTheGivenTrackingCode`, which H removed: the new name is `TestEveryHandOverMakesOneCode`.

## Do not touch

`packages/web/**`, `contracts/**`, the other apps, `e2e/**`; `isShippable` and `isToShip` in `domain/orderStatus.ts`; `features/order/OrderStatusBadge.tsx`. In `OrderDetailView.test.tsx`, `OrderDetailView.shipFrom.test.tsx` and `ShipByLabel.test.tsx` leave the fixture word of the payment method alone: the branch `chore/generic-payment-names` edits it.

## Proof

```
(cd apps/seller && npx vitest run src/features/order src/features/seller src/lib/gateway src/app/seller/orders)
(cd apps/seller && ../../tools/devenv/buildlock.sh npm run check)
tools/devenv/buildlock.sh npm run build -w apps/seller
bash -c 'git grep -nE "getShipmentTracking|mapShipment|ViewShipment|updateOrderStatusAction|SPX" -- apps/seller/src'   # nothing
PATH="$PWD/e2e/.venv/bin:$PATH" python tools/ci/parts.py repo
```
