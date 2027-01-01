# Tech design: lines-in-the-apps

`B` = `apps/buyer/src`, `S` = `apps/seller/src`, `A` = `apps/admin/src`, `V` = `packages/web/contract/src/views`, `U` = `packages/web/ui/src/adapters`. Read on `main` at `d87e2b595`. Words, the card, `LineQuantityList` and `quoteLines` are in the design of `return-lines-contract`.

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
| units left, limit, blocked return | the quote of what is left | Local | its own ask, without reason, units and amount: when the form opens, after a refused quote of the content and after a refused request |
| money, xu, shipping | the quote of the content | Local | asked after each change of kind, reason, units or amount, when nothing is missing |
| kind, reason, units, amount, note | the form | Local | reset when it opens unless a lost answer is open; kept after a refusal and after a lost answer |
| request key with the content it was made for | the form | Local | a new one when kind, reason, units or amount differ from it; dropped after any accepted answer, and when a read of the page shows a claim that was not there before the lost call |
| numbers of the seller's answer | the dialog | Local | empty when it opens |

**The form lives above the branches of the page.** `ReturnRequestForm` in `B/features/order/ReturnRequestModal.tsx` is a provider around the content of `/account/orders/[id]`, with the button apart (`ReturnRequestButton`), as `GoodwillRefundForm` is in the admin app. The page renders it with the same key for a read order and for one that could not be read. Today the action reads the page again in `finally`, and when that read fails the page drops the modal; with a key inside, a repeat would then make a second claim.

**How a lost answer ends.** The provider keeps the return ids that the page showed before the call. When a later read shows a new one, the request has arrived: the form closes with "Đã gửi yêu cầu." and the key goes, so that the next request is a new one. While no read has shown it, content and key stay, also when the form is closed and opened. The unchanged content can then be sent again with its key, also when what is left or the quote now counts that very request. When the repeat is accepted and answers a claim that is no longer PENDING, the toast is "Yêu cầu này đã được gửi trước đó và đã có kết quả.", the form closes and the key goes.

## 3. Contracts

```ts
// B/lib/gateway/undos.ts
export type ClaimContent =
  | { kind: "GOODS"; reason: keyof typeof ReturnReason; lines: { orderItemId: string; quantity: number }[] }
  | { kind: "REFUND_ONLY"; reason: keyof typeof ReturnReason; amount: number };
export type QuoteAsk = { orderId: string; ask: "newReturn"; claim: ClaimContent } | { orderId: string; ask: "whatIsLeft" } | { orderId: string; ask: "cancel" };
export interface ViewQuote { /* as today, + */ lines: { orderItemId: string; left: number }[]; claimLimit: number; goodsBlocked: boolean; shippingLeft: number }
// B/features/order/actions.ts
createReturnRequestAction(orderId: string, claim: ClaimContent, note: string, requestKey: string): Promise<{ ok: true; repeated: boolean } | { ok: false; error: string; unknown?: true }>

// S/lib/gateway/undos.ts, S/features/seller/actions.ts
recordGoodsBackAction(returnId: string, orderId: string, lines: { orderItemId: string; quantity: number }[]): Promise<ActionResult>
```

- Lines of an ask stand in the order of the lines of the order and hold only those above 0, so the key of `useQuote` is stable.
- `whatIsLeft` is an empty `QuoteNewReturn`. `useQuote` runs twice in the form, once for each ask; `askAgain` of both is called after a refused request, and that of `whatIsLeft` after a refused quote of the content.
- `repeated` is true when the claim of the answer is not PENDING.
- `unknown` is what `mayHaveArrived` of the shared order errors says: every code, and a thrown error, except INVALID_ARGUMENT, FAILED_PRECONDITION, ALREADY_EXISTS, PERMISSION_DENIED, UNAUTHENTICATED, NOT_FOUND, RESOURCE_EXHAUSTED, OUT_OF_RANGE and UNIMPLEMENTED, whether or not it carries a reason: the claim may exist. `recordGoodsBackAction` asks the same.

## 4. Backend calls and error matrix

- **Calls:** `order.quoteUndo`, `order.createReturnRequest`, `order.recordGoodsBack`, `order.listOrderUndos`, `order.listUndoWork`, `order.listReturnsForStaff`.

| Case | What the user sees | State after |
|---|---|---|
| the quote of what is left fails | "Chưa tính được số tiền hoàn." with "Thử lại"; no list of quantities | nothing can be sent |
| `goodsBlocked`, or CLAIMED_WITHOUT_GOODS of a quote or a request | the choice of a return is off, its sentence stands below the choices, the other kind is chosen | a claim without goods can be sent when a limit is left; what is left is asked again after a refusal |
| no unit is left | the list with "Không còn sản phẩm nào có thể trả." for each line | the other kind can be chosen |
| `claimLimit` is 0 | NOTHING_LEFT of `amountAsk` instead of the amount field | the other kind can be chosen |
| RETURN_UNITS_TAKEN, of a quote or a request | its text below the list. What is left is asked again, so the list shows the right numbers. A chosen number above the new limit stays as it was typed, is marked and has to be lowered | the form stays |
| REFUND_AMOUNT_INVALID, NOTHING_TO_RETURN | the text at the amount or below the list; what is left is asked again. A return can be refused although units are free, when goods and reason leave no money | the form stays |
| send while something is missing | the error at its field: "Vui lòng chọn lý do.", "Vui lòng chọn sản phẩm muốn trả.", the text of `amountAsk`, "Vui lòng mô tả lý do."; no call | the focus goes to the first of them |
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
| kind | `RadioGroup`, `testId` `return-kind-goods` and `return-kind-refund-only` | the two choices of `returnKindChoice`; GOODS at first. With `goodsBlocked` GOODS is `disabled` and REFUND_ONLY chosen. Below them, at full contrast and read with the group by `aria-describedby`, the sentences of `kindNote` (`return-kind-note`) |
| reason | `Select`, `return-reason` | the pairs of `RETURN_ASKS` for the kind, in the words of `returnReasonChoice`; the value of an option is the name of the enum, for example `DEFECTIVE`; emptied when the kind no longer has it |
| lines, only GOODS | `LineQuantityList`, `return-lines` | picture, title, variant, "Combo" for a line of a bundle, the picker from 0 to the units left, "Còn trả được {n}". All start at 0, except when one unit is left in all: it starts at 1; only the first answer after opening sets that. No price |
| amount, only REFUND_ONLY | `Input`, `return-amount` | empty at first; help, error and whether the field stands come from `amountAsk(typed, claimLimit)`. The limit is the same for every reason, 397.000đ for the worked order of 429.000đ |
| note | textarea, `return-reason-detail` | "Mô tả thêm", required for OTHER, at most 500 characters |
| quote | text, `aria-live="polite"`, `return-quote` | before a reason and a unit or an amount: "Chọn lý do và sản phẩm để xem số tiền hoàn." or "Chọn lý do và nhập số tiền để xem số tiền hoàn."; while it runs "Đang tính số tiền hoàn…"; then `quoteLines` |
| send | `Button`, `return-submit` | "Gửi yêu cầu". While something is missing it is on, and a click shows the errors at the fields and calls nothing. When nothing is missing it is off until the quote shown is the one for this content, and after a refused or failed quote, except the unchanged content of a lost answer, which goes with its key |

Success: toast "Đã gửi yêu cầu." and the returns tab. The header keeps "Yêu cầu trả hàng", offered as REQUEST_RETURN says. The line beside it becomes "Có thể gửi yêu cầu trả hàng / hoàn tiền đến {date}", because the action is also offered when only a claim without goods is possible. One part of a bundle can be returned alone; the remaining part keeps its price.

**The card** (all apps, `UndoCard`): the title by `undoTitle`, a row "Sản phẩm" with the lines. Before the decision the units that were asked for, after it those of the undo with their value.

**Seller, tab "Trả hàng".** `RECORD_GOODS_BACK` joins the table of acts in `SellerReturns.tsx` with `undo-action-goods-back`. It opens `GoodsBackDialog`:
- Title "Bao nhiêu sản phẩm bán lại được?", below it "Sản phẩm bán lại được sẽ được cộng vào kho nếu bạn còn bán sản phẩm đó. Bạn chỉ báo được một lần cho mỗi yêu cầu."
- `LineQuantityList` from 0 to the returned units, all fields empty. The button "Không có sản phẩm nào bán lại được" (`goods-back-none`) writes 0 into each.
- "Xác nhận" (`goods-back-submit`) is off until every line has a number. Toast: "Đã ghi nhận số lượng bán lại.". Whether the units are in the stock says the card, from the answer of `order`.
- "Duyệt" stays one click. The card above it names reason, amount and "Trong đó có {shipping} phí vận chuyển." (the fact SHIPPING of `UndoCard`), or for a claim without goods WITHOUT_GOODS, so the seller has read before he approves whether the fee is part of it. The refund dialog says the same from its quote.
- Texts that can meet a claim without goods say "yêu cầu" and no more "trả hàng": the toasts "Đã duyệt yêu cầu." and "Đã từ chối yêu cầu.", the title "Từ chối yêu cầu?", and RETURN_STATUS_NOT_ALLOWED "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này." in the seller and the buyer app.

**Admin.**
- The queue of returns gets a column "Yêu cầu" after "Đơn hàng", shown at every width: the title of the kind and below it the lines. On the work page the column "Loại" becomes "Yêu cầu" with the same content and loses its `hideBelow`, so that nobody approves on a phone without reading whether goods come back. A member without `return.view` reads "2 sản phẩm".
- The fee stands below the amount in both lists and on the card, and for a claim without goods the fact WITHOUT_GOODS_STAFF, which names the goodwill refund as the way to give the fee.
- The column "Lý do" shows the reason in the words of `returnReason` and the note below it. Today it shows only the note, which is optional from now on.
- The order page names the variant and "Combo" in its list of products, so that a line of a claim can be found.
- The confirmation of an approval says "Người mua được hoàn theo yêu cầu này.", that of a rejection "Yêu cầu bị từ chối. Người mua được biết lý do.", the toasts "Đã duyệt yêu cầu." and "Đã từ chối yêu cầu.".
- `UndoControls` draws a button only for the actions it names. Its last branch is RETRY_BOOKING by name and not for everything else, and RECORD_GOODS_BACK has none for staff.

**Edge cases:** two variants of one product have their variant in the name of each button; an order of 20 lines scrolls inside the modal; a line of which nothing is left stays visible without a picker; focus returns to the button that opened a dialog; the print page of a packing slip does not change.

**Open questions:** none. What the owner settled is in `return-lines-contract`.

## 6. Side effects and rollout

- **Analytics, URL, logging:** nothing new.
- **Flag and fallback:** none.

## 7. File impact and testable invariants

- Buyer `[MOD]` `B/features/order/{ReturnRequestModal,OrderActionButtons,OrderDetailView}.tsx`, `B/features/order/{actions,undoActions,refusals,useQuote}.ts`, `B/lib/gateway/undos.ts`, the order page, `orderGuards.test.ts` (the new test ids). `[DEL]` `RETURN_REASONS`, `validateReturnForm` and the sum `goodsLeft + shippingLeft`.
- Seller `[NEW]` `S/features/seller/GoodsBackDialog.tsx`. `[MOD]` `S/features/seller/{SellerReturns,RefundConfirmDialog,RejectReturnDialog}.tsx`, `S/features/seller/actions.ts`, `S/features/order/refusals.ts`, `S/lib/gateway/undos.ts`.
- Admin `[MOD]` `A/features/undos/{UndoControls,UndoWorkView,ApproveControl,RejectReturnControl}.tsx`, `A/features/orders/{ReturnQueueView,OrderDetailView}.tsx`, `A/features/orders/actions.ts`, `A/features/orders/domain/orderRules.ts`.
- Tests that hold an old text change with it: `S/features/seller/returnActions.test.ts`, `B/features/order/returns.actions.test.ts`, `B/features/order/OrderDetailView.test.tsx`, `A/features/undos/UndoWorkView.test.tsx`, `A/features/orders/actions.test.ts`, `A/features/undos/actions.test.ts`.
- e2e `[MOD]` `tests/e2e/support/prm_rma_support.py` and every file that calls it with an amount, `src/api/services/order_service.py`, `src/pages/{order_detail,seller_order_returns,admin_returns}_page.py`, `unit/test_parcel_support.py`, `tests/e2e/features/payment/xu_refunds.feature` with `step_definitions/{xu_refunds,xu_settlement}_steps.py`, `tests/e2e/features/order/undo_feedback.feature` with `step_definitions/test_undo_feedback.py`, `tests/e2e/features/frontend/orders_ui.feature` with `step_definitions/orders_ui_steps.py`. `[NEW]` `tests/e2e/features/order/return_lines.feature` with its steps.

**The e2e helper.** `request_return(amount)` becomes a claim without goods with DAMAGED: the scenarios mean "a part of the money", and most orders have one unit. `request_return(None)` becomes a return of every line as DEFECTIVE, so that "the rest" still includes the shipping. Both send a new key. So amounts, PARTIALLY_REFUNDED, commission and referral keep what they prove. No scenario may return goods after an amount on the same order: that is refused now. `create_return_request` of `order_service.py` does the same. `request_units(units)` is new: a return of that many units of the only line, as DEFECTIVE.

**Four older scenarios change in more than the helper:**
- "XUR-16 Returns and a cancel give xu and money back end to end" returns 5,000 and then the rest. The buyer now buys 2 units of 10,000 from "mixed", and the two steps return 1 unit and then the other, both as DEFECTIVE, so the payment still ends REFUNDED. `_buy` gets a quantity, and the feature says "2 units", "a return of 1 unit" and "has 10000 back".
- "One refund reads the same online and in cash" has to show "Trả hàng", so goods have to come back. Both orders get 5 units of 100,000 (`r.o.create_listing(prm, "L", seller, 200, price=100_000)`, not the helper `seller_with_listing`, which takes the shipping fee off the price; quantity 5), and the step becomes `"b1" asks to return 1 unit of each`. The amounts stay 100,000.
- "A rejected return is told with its reason and its deadline" finds the notice by "Yêu cầu của bạn bị từ chối", the new title of 105.
- "The return Modal validates and then submits" keeps its steps: a click without a reason still shows an error, now "Vui lòng chọn lý do.". Its reason is `DEFECTIVE`, the order has one unit, which is chosen already, and the button waits for the quote. `rma_success_alert` reads "Đã gửi yêu cầu.".

Lane E searches the whole suite for every text that this step changes (the titles 103 to 105, the toasts, the errors of the form), not only for calls of the helper.

**The short times of `dev`.** A delivered order completes after 12 seconds and its window ends 20 seconds later, and a timer approves after 30. So the browser scenario fills the form right after the delivery, and every combination of kind, reason and units is a component test.

**`V/no-own-rules.test.ts`** gets three patterns over the three apps: `stockState` or `UndoStockState`; a sum or comparison of `goodsLeft`, `shippingLeft` or `claimLimit` (an app passes them to `amountAsk` and `quoteLines` and draws the answer); `unitPrice` multiplied in a file whose name has Return, Undo or GoodsBack. The admin goodwill form compares nothing today and stays.

- INV-1: no form sends a claim whose quote is not shown, except the unchanged content of a lost answer, which goes with its key. Test: `ReturnRequestModal.test.tsx`.
- INV-2: one content has one key until the request is known to have arrived. Test: `ReturnRequestModal.test.tsx`, the page test.
- INV-3: every action that `order` offers the seller has a button. Test: `SellerReturns.test.tsx`.
