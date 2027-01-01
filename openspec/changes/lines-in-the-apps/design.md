# Tech design: lines-in-the-apps

`B` = `apps/buyer/src`, `S` = `apps/seller/src`, `A` = `apps/admin/src`, `V` = `packages/web/contract/src/views`, `U` = `packages/web/ui/src/adapters`. Read on `main` at `3b676138f`. Words, the card, `LineQuantityList` and `quoteLines` are in the design of `return-lines-contract`.

## 1. Architecture and hard constraints

- **Direction / ADR:** the apps render what `order` computed (ADR-0029 point 3).
- **Hard constraints (ticked in review):**
  - [ ] HC-1 (ADR-0029): no app computes a stage, an amount, free units, a limit, or a right to act.
  - [ ] HC-2 (FE-0007): pages and actions read, views render from props, `domain/` is pure.
  - [ ] HC-3 (FE-0008): one `useAsyncAction` for each act and for the quote.
  - [ ] HC-4 (FE-0010): only server code reaches the gateway.
  - [ ] HC-5: shared components only, no new colour.

Lanes and files: each app lane owns its app, lane E the rest (`return-lines-contract`, "Who owns which files"). The buyer's order page also draws `features/dispute`, which belongs to M7; lane B does not open it.

## 2. State and data flow

| Data / State | Owner | Type | Lifecycle / Invalidation |
|---|---|---|---|
| lines of the order | the page; the form keeps the last ones it got | Server | `revalidatePath` after each act |
| units left, limit | the quote | Local | asked when the form opens and after each change |
| kind, reason, units, amount, note | the form | Local | reset when it opens, kept after a refusal and after a lost answer |
| request key with the content it was made for | the form | Local | a new one when kind, reason, units or amount differ from it; dropped after a success |
| numbers of the seller's answer | the dialog | Local | empty when it opens |

**The form lives above the branches of the page.** `ReturnRequestForm` in `B/features/order/ReturnRequestModal.tsx` is a provider around the content of `/account/orders/[id]`, with the button apart (`ReturnRequestButton`), as `GoodwillRefundForm` is in the admin app. The page renders it with the same key for a read order and for one that could not be read. Today the action reads the page again in `finally`, and when that read fails the page drops the modal; with a key inside, a repeat would then make a second claim.

## 3. Contracts

```ts
// B/lib/gateway/undos.ts
export type ClaimContent =
  | { kind: "GOODS"; reason: keyof typeof ReturnReason; lines: { orderItemId: string; quantity: number }[] }
  | { kind: "REFUND_ONLY"; reason: keyof typeof ReturnReason; amount: number };
export type QuoteAsk = { orderId: string; ask: "newReturn"; claim: ClaimContent } | { orderId: string; ask: "cancel" };
export interface ViewQuote { /* as today, + */ lines: { orderItemId: string; left: number }[]; claimLimit: number }
// B/features/order/actions.ts
createReturnRequestAction(orderId: string, claim: ClaimContent, note: string, requestKey: string): Promise<ActionResult | { ok: false; error: string; unknown: true }>

// S/lib/gateway/undos.ts, S/features/seller/actions.ts
recordGoodsBackAction(returnId: string, orderId: string, lines: { orderItemId: string; quantity: number }[]): Promise<ActionResult>
```

- Lines of an ask stand in the order of the lines of the order and hold only those above 0, so the key of `useQuote` is stable.
- `unknown` is set for UNAVAILABLE, DEADLINE_EXCEEDED, UNKNOWN and a thrown error: the claim may exist.

## 4. Backend calls and error matrix

- **Calls:** `order.quoteUndo`, `order.createReturnRequest`, `order.recordGoodsBack`, `order.listOrderUndos`, `order.listUndoWork`, `order.listReturnsForStaff`.

| Case | What the user sees | State after |
|---|---|---|
| first quote of the form (GOODS, no lines) fails | "Chưa tính được số tiền hoàn." with "Thử lại"; no list of quantities | nothing can be sent |
| no unit is left | the list with "Không còn sản phẩm nào có thể trả." for each line | the other kind can be chosen |
| `claimLimit` is 0 | "Không còn số tiền nào có thể hoàn." instead of the amount field | the other kind can be chosen |
| RETURN_UNITS_TAKEN | its text below the list and a new quote, so the limits are right | the form stays |
| REFUND_AMOUNT_INVALID, NOTHING_TO_RETURN | the text at the amount or below the list, and a new quote | the form stays |
| REQUEST_KEY_TAKEN | its text | the form stays; a change of the content makes a new key |
| no answer (`unknown`) | "Chưa nhận được kết quả. Hãy bấm gửi lại trên biểu mẫu này, yêu cầu sẽ không bị tạo hai lần." | key and content stay |
| the page cannot be read after the act | the page shows its failure, the form stays open above it | the same |
| GOODS_BACK_RECORDED | its text as a toast and in the dialog | the list is read again |
| `recordGoodsBack` without an answer | "Chưa nhận được kết quả. Vui lòng thử lại." | the dialog stays with its numbers; a repeat with them is safe |
| double submit | one call | `useAsyncAction` |

## 5. UI structure and edge cases

**Buyer, the return form.** `Modal` of size md, title "Yêu cầu trả hàng / hoàn tiền". From top to bottom:

| Block | Component | Content |
|---|---|---|
| kind | `RadioGroup`, `data-testid="return-kind-goods"` and `"return-kind-refund-only"` | the two choices of `returnKindChoice`; GOODS at first |
| reason | `Select`, `return-reason` | the pairs of `RETURN_ASKS` for the kind, in the words of `returnReasonChoice`; emptied when the kind no longer has it |
| lines, only GOODS | `LineQuantityList`, `return-lines` | picture, title, variant, "Combo" for a line of a bundle, the picker from 0 to the units left, "Còn trả được {n}". All start at 0, except when one unit is left in all: it starts at 1. No price |
| amount, only REFUND_ONLY | `Input`, `return-amount` | empty at first, "Tối đa {claimLimit}" |
| note | textarea, `return-reason-detail` | "Mô tả thêm", required for OTHER, at most 500 characters |
| quote | text, `aria-live="polite"`, `return-quote` | before a reason and a unit or an amount: "Chọn lý do và sản phẩm để xem số tiền hoàn." or "Chọn lý do và nhập số tiền để xem số tiền hoàn."; while it runs "Đang tính số tiền hoàn…"; then `quoteLines` |
| send | `Button`, `return-submit` | "Gửi yêu cầu"; off until the quote shown is the one for this content |

Success: toast "Đã gửi yêu cầu." and the returns tab. The header keeps "Yêu cầu trả hàng", offered as REQUEST_RETURN says. One part of a bundle can be returned alone; the remaining part keeps its price.

**The card** (all apps, `UndoCard`): the title by `undoTitle`, a row "Sản phẩm" with the lines. Before the decision the units that were asked for, after it those of the undo with their value.

**Seller, tab "Trả hàng".** `RECORD_GOODS_BACK` joins the table of acts in `SellerReturns.tsx` with `undo-action-goods-back`. It opens `GoodsBackDialog`:
- Title "Bao nhiêu sản phẩm bán lại được?", below it "Sản phẩm bán lại được sẽ vào lại kho. Bạn chỉ báo được một lần cho mỗi yêu cầu."
- `LineQuantityList` from 0 to the returned units, all fields empty. The button "Không có sản phẩm nào bán lại được" (`goods-back-none`) writes 0 into each.
- "Xác nhận" (`goods-back-submit`) is off until every line has a number. Toast: "Đã ghi nhận số lượng bán lại.". Whether the units are in the stock says the card, from the answer of `order`.
- The refund dialog adds "Trong đó có {shipping} phí giao hàng." when the quote has shipping, so that the seller sees it before he confirms. Toasts and dialog titles say "yêu cầu" and no more "yêu cầu trả hàng", because a claim can be without goods.

**Admin.**
- The queue of returns and the work page get the lines below the title of the kind. A member without `return.view` reads "2 sản phẩm".
- The column "Lý do" shows the reason in the words of `returnReason` and the note below it. Today it shows only the note, which is optional from now on.
- The order page names the variant and "Combo" in its list of products, so that a line of a claim can be found.
- The confirmation of an approval says "Người mua được hoàn theo yêu cầu này.".
- `UndoControls` draws a button only for the actions it names. Its last branch is RETRY_BOOKING by name and not for everything else, and RECORD_GOODS_BACK has none for staff.

**Edge cases:** two variants of one product have their variant in the name of each button; an order of 20 lines scrolls inside the modal; a line of which nothing is left stays visible without a picker; focus returns to the button that opened a dialog; the print page of a packing slip does not change.

**Open questions:** none here. The owner questions are in `return-lines-contract`.

## 6. Side effects and rollout

- **Analytics, URL, logging:** nothing new.
- **Flag and fallback:** none.

## 7. File impact and testable invariants

- Buyer `[MOD]` `B/features/order/{ReturnRequestModal,OrderActionButtons,OrderDetailView}.tsx`, `B/features/order/{actions,undoActions,refusals,useQuote}.ts`, `B/lib/gateway/undos.ts`, the order page, `orderGuards.test.ts` (the new test ids). `[DEL]` `RETURN_REASONS` and the sum `goodsLeft + shippingLeft`.
- Seller `[NEW]` `S/features/seller/GoodsBackDialog.tsx`. `[MOD]` `S/features/seller/{SellerReturns,RefundConfirmDialog,RejectReturnDialog}.tsx`, `S/features/seller/actions.ts`, `S/features/order/refusals.ts`, `S/lib/gateway/undos.ts`.
- Admin `[MOD]` `A/features/undos/{UndoControls,UndoWorkView,ApproveControl}.tsx`, `A/features/orders/{ReturnQueueView,OrderDetailView}.tsx`, `A/features/orders/domain/orderRules.ts`.
- e2e `[MOD]` `tests/e2e/support/prm_rma_support.py` and every file that calls it with an amount, `src/api/services/order_service.py`, `src/pages/{order_detail,seller_order_returns,admin_returns}_page.py`, `unit/test_parcel_support.py`. `[NEW]` `tests/e2e/features/order/return_lines.feature` with its steps.

**The e2e helper.** `request_return(amount)` becomes a claim without goods with DAMAGED: the scenarios mean "a part of the money", and most orders have one unit. `request_return(None)` becomes a return of every line as DEFECTIVE, so that "the rest" still includes the shipping. Both send a new key. So amounts, PARTIALLY_REFUNDED, commission and referral keep what they prove. `create_return_request` of `order_service.py` does the same.

**The short times of `dev`.** A delivered order completes after 12 seconds and its window ends 20 seconds later, and a timer approves after 30. So the browser scenario fills the form right after the delivery, and every combination of kind, reason and units is a component test.

**`V/no-own-rules.test.ts`** gets three patterns over the three apps: `stockState` or `UndoStockState`; a sum or comparison of `goodsLeft`, `shippingLeft` or `claimLimit`; `unitPrice` multiplied in a file whose name has Return, Undo or GoodsBack. The admin goodwill form compares nothing today and stays.

- INV-1: no form sends a claim whose quote is not shown. Test: `ReturnRequestModal.test.tsx`.
- INV-2: one content has one key until it succeeded. Test: `ReturnRequestModal.test.tsx`, the page test.
- INV-3: every action that `order` offers the seller has a button. Test: `SellerReturns.test.tsx`.
