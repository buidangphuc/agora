# Tech design: feedback-in-apps

`B` = `apps/buyer/src`, `S` = `apps/seller/src`, `A` = `apps/admin/src`, `V` = `packages/web/contract/src/views`. It stands on `main` at `8a8abd10d`, with the lanes W, B, S, A and T of logistics step L3.

## 1. Architecture and hard constraints

- **Direction / ADR:** the apps render what `order` computed ([ADR-0029](../../../docs/adr/0029-order-decides-every-undo.md) point 3); words come from `V` (`undo-feedback-contract`).
- **Hard constraints (ticked in review):**
  - [ ] HC-1 (ADR-0029): no app derives a stage, an amount, a deadline or a right to act from other fields.
  - [ ] HC-2 (FE-0007): `page.tsx` and actions read, `*View.tsx` renders from props, `domain/` is pure. No component calls the gateway.
  - [ ] HC-3 (FE-0008): one `useAsyncAction` for each act and for the quote; no boolean flag for "running".
  - [ ] HC-4 (FE-0010): only server code reaches the gateway.
  - [ ] HC-5: components of the catalog only, no new colour.

Lanes and what L3 left there (files of a lane are its app; see `undo-feedback-contract`, "Who owns which files"):

| Lane | Files that L3 changed | How this change fits |
|---|---|---|
| buyer | order page, pay page, `OrderDetailView`, `OrderList`, `OrderTimeline*`, `domain/{lifecycle,orderDetail}.ts`, `refusals.ts`, `lib/gateway/{orders,orders-tracking,notification}.ts` | `deliveredAt`, `orderStateText`, tracking, `canConfirmReceipt` and `returnWindowClosed` stay. `canReturn` goes: the server knows `delivered_at`; `returnable` of `orderDetail.ts` comes from the list. `buyerCancelNote` gives the reason, the stage the money |
| seller | `OrderDetailView`, `domain/fulfilment.ts`, order page, `lib/gateway/orders.ts` | `sellerCancelNote` (in `orderTexts`) stays; the list of undos stands in its tab |
| admin | `OrderDetailView`, `OrderControls`, `orderRules.ts`, `lib/gateway/orders.ts` | `orderMoves` stays (hand over, force cancel are no actions of an undo). `takesGoodwillRefund` (L3 taught it `deliveredAt`), `returnDecisions`, `canCloseCash` and `staffCashText` go |
| e2e | `order_work_support.py`, `prm_rma_support.py`, `parcel_support.py` (new), order pages | on top of lane T: `request_return` ships and delivers first |

Blocks that are written on the text of L3, beside the ones that only this step touches: `order-staff-access` "The order team works in the admin app", `ui-orders` "OrderStatusBadge is the single status presentation" and "The order detail explains a cancel by delivery". `ui-orders` "Tracking hooks and test hooks are unchanged", `goodwill-refunds` "A goodwill refund of a cash order is a claim on the cash" and `xu-refunds` "The buyer reads where each part went" name an anchor or a test that this change moves.

What L3 decided and the pages keep:
- A return, and a goodwill refund of a cash order, need a delivery. The pages do not know this rule; the server answers by it.
- "Có thể trả hàng đến {ngày}" stands only while a return is offered, "Đã hết thời hạn trả hàng" only when the window has ended. A completed order without a delivery shows neither.
- `buyerCancelNote` has two callers: the order page and the **pay page** of a cancelled order.

## 2. State and data flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| undos of an order, order actions | `lib/gateway/undos.ts` of each app, read in the page | Server | `revalidatePath` of the order page after each act, also after a refused one |
| quote | component state of the dialog, by `quoteUndoAction` | Local | asked when the dialog opens and 400 ms after the last change of the amount; the answer of an older amount is dropped; gone when the dialog closes |
| amount, reason | component state of the dialog | Local | reset when it opens |
| open disputes of the order (buyer) | page, as today | Server | hides the action DISPUTE while one of this return is open, until M7 |
| queue, cursor (staff) | URL `?queue=&cursor=` | URL | a change of queue drops the cursor |
| notices of the seller, page | page `S/app/seller/notifications/page.tsx`, URL `?page=` | Server, URL | `revalidatePath("/seller", "layout")` after a mark |
| unread count of the seller | `S/app/seller/layout.tsx` | Server | with each page load |

`ReturnState` of the buyer app (a client copy of the returns) goes; the page is read again after each act.

## 3. Contracts

```ts
export type UndoList =
  | { status: "ok"; undos: ViewUndo[]; canRequestReturn: boolean; canCancel: boolean }
  | { status: "unavailable" };
export async function listOrderUndos(orderId: string): Promise<UndoList>;

export interface ViewQuote { asked: number; money: number; xu: number; goods: number; shipping: number; channel: UndoChannel; goodsLeft: number; shippingLeft: number }
export type QuoteResult = { status: "ok"; quote: ViewQuote } | { status: "refused"; error: string } | { status: "unavailable" };
export async function quoteUndoAction(ask: QuoteAsk): Promise<QuoteResult>; // server action, one per app, only with the cases of its reader

export interface UndoCardProps { undo: ViewUndo; reader: UndoReader; method: PaymentMethod; children?: ReactNode /* buttons */ }
```

`UndoCard` stands in `packages/web/ui/src/adapters/UndoCard.tsx`, handed to the buyer lane by the words lane as its last step, so that the three apps draw one card. It takes texts from `V/undos.ts` and has no action of its own.

## 4. Backend calls and error matrix

- **Calls:** `order.listOrderUndos`, `order.quoteUndo`, `order.listUndoWork`, `order.retryUndoBooking`, `order.listReturnsForStaff`, `notification.listNotifications`, `getUnreadCount`, `markAsRead`; the acts of today (`createReturnRequest`, `cancelOrder`, `decideReturn`, `reportCashPaid`, `confirmCashReceived`, `closeCashClaim`, `createGoodwillRefund`, `createDispute`).

| Case | What the user sees | State after |
|---|---|---|
| a claim has `parts_unknown` | its card with "Chưa tính được số tiền hoàn.", no amount, and the buttons that the answer allows ("Từ chối"); the other cards as always | the rest of the page stays |
| read of the undos fails, any code | "Chưa tải được phần hoàn và trả." with "Thử lại". No empty text, no button of an undo, no "Yêu cầu trả hàng" and no "Hủy đơn" | the rest of the page stays |
| quote refused (`failed_precondition`, `invalid_argument` with a reason) | the text of the reason at the amount; for a goodwill refund the rest of goods and shipping | the submit button is off |
| quote fails otherwise | "Chưa tính được số tiền hoàn." with "Thử lại" | the submit button is off; nothing is computed instead |
| act refused | the text of its reason in the dialog, as today; in the admin app also as a toast, which stays when the row goes | list and quote are read again |
| `unavailable`, timeout of an act | the texts of today; nothing is claimed | list is read again |
| double submit | one call | `useAsyncAction` |
| quote arrives after the amount changed or the dialog closed | nothing | dropped by its number |
| inbox fails | "Chưa tải được thông báo." with "Thử lại" | the menu shows no count |
| one queue fails | "Chưa tải được danh sách này." in the table; the tabs keep the counts, when they came | the filter stays |

## 5. UI structure and edge cases

**The card** (all apps):

| Block | Component | Content |
|---|---|---|
| title | `Descriptions` title | `undoKind`: "Hủy đơn", "Trả hàng", "Hoàn tiền thiện chí" |
| badge | `Tag` of `UndoCard`, `data-testid="undo-badge"` | `undoBadge(stage)`; the card owns the tone of a stage: warning while somebody has to act (1, 10, 12), info on its way (2, 5, 6, 8, 11), danger for 3 and 7 for staff, warning for 7 for the others, success for 9 and 15, neutral for the rest |
| sentence | text, `data-testid="undo-sentence"` | `undoSentence(undo, reader, method)` |
| rows | `Descriptions` | "Lý do" (the reason of the return or of the cancel; the note of the buyer below it; the reason of a rejection stands only in the sentence), "Yêu cầu" (asked value, only for a claim), "Hoàn" (`formatParts`, with "dự kiến" while estimated; "Chưa tính được" for `parts_unknown`; no row when money and xu are 0), "Gửi lúc" |
| facts | text | `undoFacts` |
| buttons | `Button` | one for each allowed action, in the order of `UndoAction`, words of `undoAction`; DISPUTE reads "Chưa nhận được tiền" in the stages SELLER_OWES_CASH and SELLER_SAYS_PAID; `data-testid="undo-action-<name>"` |

"Tiền" is never written "0đ" beside xu. The badge has the text; colour is not the only sign.

**Buyer, `/account/orders/[id]`:**
- The tab "Trả hàng / Hoàn tiền" lists all cards, newest first, then the disputes. `OrderDisputeList` loses its prop `returns` and the two sentences below a ruling ("Phần trả bằng xu đã được trả về…", "Agora không giữ tiền của đơn COD…"): the card above it says what the seller has to pay in cash and whether the xu came back. The block "Hoàn tiền" of `OrderRefunds` under the items goes.
- A cancelled order shows at the top one `Alert`: the reason (`buyerCancelNote`, without its money) and the sentence of the cancel, with a link to the tab. The pay page of a cancelled order shows the reason alone; its link leads to `/account/orders/<id>` and no more to the list, because the money is explained there.
- The header offers "Yêu cầu trả hàng" and "Hủy đơn" as the list says. "Có thể trả hàng đến {ngày}" stands while REQUEST_RETURN is in the answer for a COMPLETED order with a window; "Đã hết thời hạn trả hàng" once the window has ended.
- Return form: opens with the quote for amount 0, which fills the field with all that is left. Below the field: "Bạn nhận lại {parts}." and, for cash, "Người bán trả bạn {money} tiền mặt." The limit under the field is `goodsLeft + shippingLeft`.
- Cancel dialog: the quote of a cancel. "Bạn nhận lại {parts}.", or for the channel NONE `chargeText` ("Bạn chưa bị thu tiền." for a cash order, "Agora chưa nhận được thanh toán. Nếu bạn đã trả tiền, tiền sẽ được trả lại đủ." for an online one) with the xu that come back. Its sentence about stock goes.
- "Đã nhận tiền" keeps its confirmation; "Khiếu nại lên Agora" opens the dialog of today with the title "Chưa nhận được tiền" in the stages of cash.
- The rows of `/account/orders` keep "Hủy đơn" for a PENDING order: the list has no undos, and a call for each row is not worth it. The dialog asks for the quote and shows a refusal. It is the one rule that stays in the app.

**Seller, `/seller/orders/[id]`, tab "Trả hàng":**
- The cards with their buttons. The block "Thanh toán" with "Đã hoàn x / y" and the join with the payment go; the settlement card stays.
- "Từ chối" opens a dialog with a required `Select` of the five reasons. "Hoàn tiền" opens the confirmation of today with the quote of this claim: online "Hoàn {parts} cho người mua. Ví của bạn bị trừ khi khoản hoàn được ghi sổ.", cash "Bạn sẽ trả {money} tiền mặt cho người mua. Agora không chuyển khoản tiền này."
- Online with a voucher part above 0: "Agora thu lại {voucher} tiền voucher sàn." In cash, when xu or voucher are above 0: "Ví của bạn bị trừ thêm {sum}: {xu} trả lại cho người mua và {voucher} voucher sàn.", without the part that is 0. {sum} is written as money (7.106 xu and 10.377đ are 17.483đ). Both numbers come from the quote; after the booking the card shows "Ví đã trừ {amount}." for every channel (fact WALLET).
- "Đã hoàn thiện chí" at the total becomes "Đã chấp nhận hoàn thiện chí", in `OrderDetailView` of the admin app too, and the warning of the seller "Bạn hoặc Agora đã hoàn …" becomes "… đã chấp nhận hoàn …".

**Seller, `/seller/notifications` (new):** menu entry "Thông báo" after "Quản lý đơn hàng" with the unread count ("99+" above 99) in sidebar and drawer. Page: `Breadcrumb`, "Đánh dấu tất cả đã đọc" while something is unread, a list of 20 per page, newest first, unread rows marked as in the buyer app, "Trang trước" and "Trang sau" (the last page is the one with fewer than 20 rows). A row opens its link in the seller app; `/chat/...` opens on the buyer app with `buyerAppUrl`. Empty: "Chưa có thông báo nào.".

**Buyer, `/notifications`:** asks for the audience BUYER in list, mark and count. The type MONEY stands under "Đơn hàng". The rule that sends `/seller` links to the other app goes. The preferences say below the switches: "Thông báo về tiền, hoàn và trả luôn được gửi."

**Admin:**

| Area | Page | Opens with |
|---|---|---|
| Hoàn và trả | "Việc cần xử lý" `/admin/undos` (new) | `return.view` or `refund.view` |
| | "Yêu cầu trả hàng" `/admin/returns` | `return.view` |
| | "Hoàn tiền" `/admin/payouts/refunds` | `refund.view` |
| | "Cờ COD" `/admin/cod-flags` | `cod_flag.view` |

- The area stands after "Đơn hàng" in the menu. Paths stay, so links, runbooks and bookmarks work. "Tài chính" keeps the payouts; `PayoutTabs` stays.
- `/admin/undos`: tabs of the queues that came with a count, in the order of `UndoQueue`, each "Bị từ chối ghi sổ (3, lâu nhất 3 ngày)", or "(0)" without work; the first tab with a count above 0 is open. Without open work: "Không có việc nào đang chờ.". Table: order (link with `order.view`), kind, sentence for staff, "Hoàn", "Chờ từ" with the age ("3 ngày") and `Tag` "Quá hạn" when late, actions. 20 rows, "Trang đầu" and "Trang sau".
- Actions: "Ghi sổ lại" with a confirmation ("Gửi lại khoản hoàn này sang thanh toán. Không có gì được ghi hai lần."), "Đóng khoản tiền mặt" as today, "Duyệt", "Từ chối" with a reason, "Hoàn tiền". STUCK and ON_THE_WAY link to `/admin/payouts/refunds?order=<id>` (`payment-plain-answers`).
- `/admin/returns`: the table draws `StaffReturnRow.undo` with badge, sentence and allowed actions. The tabs by status get "Đã đóng".
- `/admin/orders/[orderId]`: the section "Hoàn và trả" with the cards, only with `return.view` or `refund.view`.
- Goodwill refund: with `payment.refund` the order page asks for the quote with 0 and 0. Refused: no form. The form shows the rest of goods and shipping and the parts while typing. The payment page links to it on the order page for those with `order.view`, and keeps the form for the others, with the same quote.
- Amounts of xu are written as xu; today five places write them with ₫.

- **Edge cases:** a long reason or note wraps; the buttons stack at 375 px; no card: "Chưa có yêu cầu trả hàng hay hoàn tiền"; an unknown stage reads "Chưa đọc được trạng thái này." without a button; focus returns to the button that opened a dialog, as `Modal` does today.
- **Open questions:** none. The owner questions are in the design of `undo-feedback-contract`.

## 6. Side effects and rollout

- **Analytics, URL, logging:** no new event. `?queue=`, `?cursor=`, `?order=`, `?page=`; no person in a URL.
- **Flag and fallback:** none.

## 7. File impact and testable invariants

Buyer:
- `[NEW]` `B/lib/gateway/undos.ts`, `B/features/order/{UndoSection,CancelDialog}.tsx`, `B/features/order/undoActions.ts`
- `[MOD]` `B/features/order/{ReturnRequestModal,OrderActionButtons,OrderDetailView}.tsx`, `B/features/notification/**`, `B/lib/gateway/notification.ts`, `B/features/dispute/OrderDisputeList.tsx` with its test, the order page, the pay page, `OrderStatusBadge.tsx` (kind `return` goes), `orderGuards.test.ts` (`undo-badge` instead of `return-status`)
- `[DEL]` `B/features/order/{ReturnRequestSection,ReturnCash,ReturnState}.tsx`, `B/features/order/domain/{returnLimit,refundParts}.ts`, `canReturn`, `B/features/payment/OrderRefunds.tsx`, `B/lib/gateway/orders-returns.ts` (what is left moves to `undos.ts`)

Seller:
- `[NEW]` `S/lib/gateway/{undos,notification}.ts`, `S/features/seller/{RejectReturnDialog,NotificationList}.tsx`, `S/app/seller/notifications/page.tsx`
- `[MOD]` `S/features/order/OrderStatusBadge.tsx` (kind `return` goes), `S/features/seller/{SellerReturns,OrderDetailView,nav,SellerSidebar,SellerNavDrawer}.tsx`, `S/app/seller/layout.tsx`, the order page
- `[DEL]` `S/features/seller/domain/returnRefund.ts`; `getPayment` where only the join used it

Admin:
- `[NEW]` `A/app/admin/undos/page.tsx`, `A/features/undos/{UndoWorkView,RetryBookingControl}.tsx`, `A/features/undos/actions.ts`, `A/lib/gateway/undos.ts`
- `[MOD]` `A/domain/areas.ts`, `A/features/orders/{ReturnQueueView,ReturnControls,OrderDetailView,actions}`, `A/features/finance/GoodwillRefundForm.tsx`, `PaymentView.tsx`, `A/lib/gateway/{orders,payments}.ts`

e2e:
- `[NEW]` `e2e/tests/e2e/features/order/undo_feedback.feature`, `e2e/tests/e2e/features/seller/seller_inbox.feature`, `e2e/tests/e2e/features/admin/undo_work.feature`, their steps and pages
- `[NEW]` `packages/web/contract/src/views/no-own-rules.test.ts`: this lane writes it, because it reads all three apps and can only be green after their lanes are merged
- `[MOD]` `support/prm_rma_support.py` (`decide_return` gets `reject_reason`, by default OTHER for REJECT and nothing for the others, so `dde_support`, `odr_support` and `dispute_cases_ui_support` stay as they are), `src/api/services/order_service.py` `decide_return` in the same way
- `[MOD]` `support/order_work_support.py` (`matching` has `code` and `order_id` since L3; `title` goes), `test_direct_refund.py`, `test_order_banned_seller_orders.py`, `test_notification_order_work.py`, `test_goodwill_refund.py`, `prm_rma_ui_steps.py`, `orders_ui_steps.py`, `dispute_cases_steps.py`, `src/pages/{order_detail,seller_order_returns,admin_returns,admin_payments}_page.py`, the features that they serve

Anchors that move: `return-status` becomes `undo-badge`, `return-cash-state` and `return-refund-state` become `undo-sentence`, `return-<act>` becomes `undo-action-<act>`; `data-return-id`, `return-reason`, `return-amount`, `return-submit` stay. "Đã chấp nhận hoàn tiền" becomes "Đã chấp nhận hoàn", "Đã xong khoản tiền mặt" becomes "Đã xong".
On `dev` the timer approves a waiting return after 30 seconds and looks every 2 (`e2e/compose/standing.yaml`). A delivered order completes after 12 seconds and its return window ends 20 seconds later, so a return has to be asked for within half a minute of the delivery. In `undo_work.feature` the member is therefore made and signed in before the parcel is delivered, as is the staff member of `parcel_support.staff_token`, the request is the last step before the queue opens, and the end is proved by the audit entry `return.admin_status_update` with the id of the member, not by the status alone.
A title that is searched for and no longer written would turn every "has no notification" green without a check. So `matching` loses the parameter `title` in the same commit.

- INV-1: no app file compares `UndoMoneyState`, `UndoBookingState` or a pair of status and money to decide a text or a button. Test: `V/no-own-rules.test.ts`, written by the e2e lane after the three app lanes.
- INV-2: every act of a card is an entry of `allowed_actions`. Test: `UndoSection.test.tsx`, `SellerReturns.test.tsx`, `UndoWorkView.test.tsx`.
- INV-3: no dialog shows an amount that did not come from a quote for exactly the amount in the field. Test: `ReturnRequestModal.test.tsx`, `GoodwillRefundForm.test.tsx`.
- INV-4: a failed read shows no empty text and no button. Test: the page test of each app.
