# Lane W: words and shared views (package L5)

Paths are relative to the repository root. `V/` = `packages/web/contract/src/views/`. Lines are those of `0ec0583e8` (`main` after M4); P has moved some of them.
"CHANGED:" marks a line that differs from the design, with the reason.

## Goal

One place holds the view types of the parcel, the state text of a delivered order and the words of a cancelled order. The words of the notices are P's. The buyer, seller and admin lanes only call it. No word is written by a service. A delivered order never reads "Đang giao hàng", and an order whose parcel is lost never says that stock went back.

## Start

After P is merged; `packages/web` is green then. Run `make proto` first. P has already written the words of notices 4 and 22 to 28, the `{brand}` placeholder, the label sets `deliveryEndBuyer`, `deliveryEndSeller` and `noticeMoney`, `V/notifications.ts`, and "Đã đóng" for a closed claim in `V/orders.ts`. Change none of them.

Already there, use as is: `Order.delivered_at = 34`, `CancelReason` 9 to 12, `ParcelMoved`, `GetTracking`, and in `V/parcels.ts` `SHIPPING_BRAND` and `parcelReasonText(value, lang)`.

## Files

- `V/orders.ts`, `V/orders.test.ts`
- `V/parcels.ts`, `V/parcels.test.ts`
- `V/cancelReasons.ts`, `V/cancelReasons.test.ts` (new)
- `openspec/changes/parcel-in-the-apps/{proposal.md,tasks.md}` and `specs/typed-app-values/spec.md`

`packages/web/contract/package.json` exports `./views/*` already; no edit.

## Steps

1. **`V/orders.ts`, delivered.**
   - `ViewOrder` (31-70): `deliveredAt?: string;` after `shippedAt`. `mapOrder` (100-156): `deliveredAt: isoTs(o.deliveredAt)` after line 149.
   - CHANGED: the field is optional, as `directRefundedAmount?` is. A required field breaks about ten fixtures in `apps/buyer` and `apps/seller`, which belong to other lanes. `mapOrder` always sets it ("" when unset), and an absent value reads as "not delivered", which is the safe side. So B, S and A test it by truthiness and format it only inside that check.
   - New export:
     ```ts
     export function orderStateText(o: { status: OrderStatus; deliveredAt?: string }): string
     ```
     `"Đã giao"` for `SHIPPED` with a non-empty `deliveredAt`, else `ORDER_STATUS_TEXT[o.status] ?? "Không xác định"`.
   - CHANGED: `mapOrder` line 124 fills `statusText` with `orderStateText`. All badges read `order.statusText`, so they are right without an edit in any app. `ORDER_STATUS_TEXT` stays unchanged for tabs and filters.
2. **`V/parcels.ts`, tracking.** Add, with `isoTs` imported from `./orders`:
   ```ts
   export interface ViewTrackingStep { state: ParcelState; reason: ParcelReason; occurredAt: string }
   export interface ViewTracking {
     code: string; direction: ParcelDirection; state: ParcelState; attempts: number;
     promisedAt: string; deliveredAt: string; steps: ViewTrackingStep[];
   }
   export function mapTracking(res: GetTrackingResponse): ViewTracking[]
   ```
   One entry per parcel, in the order of the answer; the steps too. Times by `isoTs`, "" when unset. No words, and an enum number this build does not know passes through (the lookups turn it into "Không xác định"). It returns a list because the answer is one (`logistics.proto:201`); a page takes the entry with direction `TO_BUYER`. "No parcel yet" is NOT_FOUND from the server, never an empty list, and is handled by B and S.
   Do not import `./labels` or `./notifications` here: `notifications.ts` imports this file.
3. **`V/cancelReasons.ts`, tables.** `type Lang = "vi" | "en"`. Two exported tables `BUYER_CANCEL_TEXT` and `SELLER_CANCEL_TEXT`, each `Record<Lang, Record<CancelReason, string>>`, so a reason without words does not compile. The four parcel reasons repeat no sentence: their cells are `labelOf("deliveryEndBuyer", "PARCEL_LOST", lang)` and `labelOf("deliveryEndSeller", ...)` of `./labels`, the sentences P wrote for notices 27 and 28. Vietnamese words of the others (English says the same):

   | Reason | Buyer | Seller |
   |---|---|---|
   | UNSPECIFIED | Đơn hàng đã bị hủy. | Đơn hàng này đã bị hủy. |
   | CHANGED_MIND, WRONG_ITEM, DAMAGED, DELIVERY_DELAY, OTHER | Tồn kho sản phẩm đã được hoàn lại cho người bán. | Người mua đã hủy đơn hàng này. Tồn kho đã được hoàn lại. |
   | PAYMENT_EXPIRED | Đơn hàng đã hết hạn thanh toán và được hệ thống hủy tự động. | Đơn hàng bị hủy vì người mua không thanh toán đúng hạn. Tồn kho đã được hoàn lại. |
   | ADMIN_FORCE_FAIL | Agora đã hủy đơn hàng này. | Agora đã hủy đơn hàng này. |
   | SELLER_UNAVAILABLE | Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn. | Hệ thống đã hủy đơn hàng này vì shop không thể giao hàng. |
   | PARCEL_RETURNED, PARCEL_LOST, PARCEL_DAMAGED, PICKUP_FAILED | `deliveryEndBuyer` of P | `deliveryEndSeller` of P |

   The buyer sentences for the buyer's own reasons, PAYMENT_EXPIRED and SELLER_UNAVAILABLE are today's words of `apps/buyer/src/features/order/domain/orderDetail.ts:65-85`, byte for byte: tests in the buyer app pin them.
   CHANGED: ADMIN_FORCE_FAIL and UNSPECIFIED lose the stock sentence, because staff may now also cancel an order that hangs on the road, and `order` does not know where its goods are.
4. **`V/cancelReasons.ts`, functions.** The names are final; B and S call the two notes.
   ```ts
   export function buyerCancelText(reason: number, lang: Lang): string
   export function sellerCancelText(reason: number, lang: Lang): string
   export function buyerCancelNote(order: Pick<ViewOrder, "cancelReason" | "paidAt" | "totalAmount" | "xuAmount">): string
   export function sellerCancelNote(order: Pick<ViewOrder, "cancelReason">): string
   ```
   - An unknown number gives the text of UNSPECIFIED.
   - `buyerCancelNote` is Vietnamese, as the order screens are. It appends the money sentence (parts joined by " và ", first letter in upper case, then " sẽ được hoàn lại."; nothing without parts) only for SELLER_UNAVAILABLE and the four parcel reasons, with "số tiền đã thanh toán" when `paidAt` is set and `totalAmount > 0`, and "số xu đã dùng" when `xuAmount > 0`. So an unpaid COD order gets no money sentence, and one with xu names the xu only. Other reasons keep today's text.
   - `sellerCancelNote` never speaks of money.
   - Import `ViewOrder` with `import type`, so no cycle appears.
5. **Spec and change** as below. Report the FEATURES entries; do not write them.

## Red first

- `orders.test.ts` "a delivered order reads Đã giao": SHIPPED with `deliveredAt` gives `statusText` "Đã giao"; without it "Đang giao hàng"; COMPLETED with it "Đã hoàn thành". Red: `mapOrder` ignores `delivered_at`. Add `deliveredAt` to the list and the full case at 109-140.
- `parcels.test.ts` "maps a tracking answer to codes and times": two parcels, steps in order, unset times "", unknown state 99 kept. Red: no function.
- `cancelReasons.test.ts`, all red because the file is missing:
  - "has words for every reason": walks `proto3.getEnumType(CancelReason)` for both readers and languages; 99 reads as UNSPECIFIED.
  - "a lost or damaged parcel does not say that stock went back": neither reader reads "Tồn kho được cộng lại" or "Tồn kho đã được hoàn lại" (P's seller text says "Tồn kho không được cộng lại"). RETURNED and PICKUP_FAILED say to the seller that it was added back.
  - "a parcel reason reads as its notice": the four cells equal the label sets of P, in both languages.
  - "names money only when the order was paid or used xu": paid, COD, COD with xu, paid with xu, for each of the four parcel reasons; and CHANGED_MIND of a paid order keeps today's text.

## OpenSpec

Change `parcel-in-the-apps`, shared with B, S and A. W writes `proposal.md` (with Non-functional requirements, Data classification and Threat model) and `tasks.md` for all four lanes, from their briefs. B, S and A write only their own deltas and send corrections of the proposal in their reports. W's delta is `typed-app-values`:
- ADDED "A cancelled order is explained by its reason": the table per reader, no sentence that stock was added back for LOST and DAMAGED, an unknown reason as an error scenario. VERIFIED BY `V/cancelReasons.test.ts`. The words of the notices are in P's change `parcel-order-contract`; do not modify a requirement about them.

FEATURES entries go to unit `apps/buyer` (`apps/buyer/FEATURES.yaml`, beside `account.typed-values.the-buyer-app-writes-the-words-of-a-coded-notice`, line 1444). That file is lane B's: hand the entries over in the report. The badge requirement of `ui-orders` is B's.

## Do not touch

- `V/labels/**`, `V/labels.test.ts`, `V/notifications.ts`, `V/notifications.test.ts`, `V/enum-coverage.test.ts` (P).
- `V/payment.ts` (branch `chore/generic-payment-names` of the money session), all of `apps/**`, `contracts/**`, generated code.
- `ViewShipment`, `mapShipment` and their tests: they go with removal PR R1.
- `PARCEL_*_TEXT` tables of the shipping app.

## Proof

```bash
make proto
(cd packages/web && npx vitest run contract/src/views && npm run check)
(cd apps/buyer && npx tsc --noEmit && npx vitest run src/features/order src/features/notification)
(cd apps/seller && npx tsc --noEmit)
(cd apps/admin && npx tsc --noEmit)
(cd apps/shipping && npx tsc --noEmit)
openspec validate parcel-in-the-apps --strict
```
`openspec validate` needs at least one delta, which is W's own. Quote every red line and its green run in the report.
