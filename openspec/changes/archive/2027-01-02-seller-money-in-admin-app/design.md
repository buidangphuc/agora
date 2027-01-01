# Tech design: seller-money-in-admin-app

`A` = `apps/admin/src`, `V` = `packages/web/contract/src/views`. Read at `3b676138f` on 2027-01-01. States, guards, refusals, rights, events and shared words are in [seller-money-contract/design.md](../seller-money-contract/design.md), called "the contract" here; it is right where the two differ. This change has no table, event, notice or transaction of its own.

## 1. What the code does today

- `A/lib/gateway/payouts.ts:17` knows PENDING, COMPLETED and REJECTED. An address with another status shows PENDING (`A/features/admin/domain/payoutParams.ts:32`), so a payout in PROCESSING would be in no list.
- `PayoutsView.tsx:80` masks the number only for PENDING; for the other states it prints the text of the server. The contract gives the full number for PROCESSING too, so the table would print it.
- `PayoutRowControls.tsx` draws its buttons only on the list PENDING and reads `canComplete`, which is false for every other state.
- `A/app/admin/payments/page.tsx:58` reads the settlement only after a payment was found, and only with `wallet.view`. A cash order without a payment never shows figures.
- `listPayouts` already gets the balance and the ban of the seller for every state; `payment` fills both for each row (`payout_queue.go`).
- `bankReferenceError` (`A/features/admin/domain/refundParams.ts`) checks only a length, and a refund may keep that.
- `PayoutRowControls.tsx:94` and `payoutActions.ts:34` say "chỉ có thể từ chối" when the money does not cover a payout. With a hold that is not true: the payout can be approved as soon as the hold ends.
- `GoodwillRefundForm.tsx` has the shape that a correction needs: a provider around the whole page holds the open form and its id, so a page that is read again does not drop them.

## 2. Hard constraints

- [ ] HC-1 (FE-0007): `page.tsx` and server actions read, `*View.tsx` draws from props, `domain/` is pure.
- [ ] HC-2 (FE-0008): one `useAsyncAction` for each act, no flag for "running".
- [ ] HC-3 (FE-0010): only files under `A/lib/gateway` call the gateway.
- [ ] HC-4: words of a state, a reason or a type come from `V` through `labelOf`. Texts of this file are the only ones in the app.
- [ ] HC-5: components of the catalog only, no new colour.
- [ ] HC-6: every server action asks `requirePermission` and checks each value again before a call.

## 3. Files

| File | What |
|---|---|
| `A/lib/gateway/payouts.ts` | rewritten: views, rows, decisions (section 4) |
| `A/lib/gateway/adjustments.ts`, `debts.ts`, `reconciliationItems.ts` | new |
| `A/lib/gateway/payments.ts` | `getSettlement` is replaced by `getOrderStatement`; nothing in the app calls `GetOrderSettlement` any more |
| `A/lib/gateway/wallets.ts` | the debt of the balance; `batchId`, `orderId` and `batchAmount` of a line; with M7 `heldForRulings`; `toLedgerRow` is exported and the statement uses it |
| `A/features/admin/PayoutsView.tsx`, new `PayoutsTable.tsx` | the page; the table, shared with the search |
| `A/features/admin/PayoutRowControls.tsx` | the buttons by state; one dialog at a time |
| new `A/features/admin/PayoutDialogs.tsx` | the five dialogs |
| new `A/features/admin/PayoutSearch.tsx` | the form that posts, and its result |
| `A/features/admin/payoutActions.ts`, `domain/payoutParams.ts` | actions, views, checks |
| new `A/features/finance/StatementView.tsx` | the statement; the function `Settlement` of `PaymentView.tsx` goes |
| new `A/features/finance/AdjustmentDesk.tsx`, `adjustmentActions.ts`, `domain/adjustment.ts` | provider, form, buttons, action, checks |
| new `A/features/finance/OpenItemsTable.tsx` | the open items, on the page of corrections and in the wallet |
| new `A/features/finance/DebtsView.tsx`, `AdjustmentsView.tsx`; `WalletView.tsx` | |
| new `A/app/admin/debts/{page,loading}.tsx`, `A/app/admin/adjustments/{page,loading}.tsx`; `payouts`, `wallets`, `payments` `page.tsx` | |
| new `A/domain/moneyIds.ts` | the character checks of a transfer code, a batch and a subject (section 4) |
| new `A/components/CopyText.tsx` | a text with the button "Sao chép" |
| `A/domain/areas.ts` | two lines |

`ageText` and `ReadFailure` are imported from `A/features/undos`. `refundParams.ts` is not changed.

## 4. Types

```ts
// lib/gateway/payouts.ts
export type PayoutView =
  | { status: "PENDING" | "PROCESSING" | "COMPLETED" | "FAILED" | "REJECTED" }
  | { unclaimed: true };
export interface PayoutRow {
  id: string; sellerId: string; status: PayoutStatus; amount: number;
  bankCode: string; accountNumber: string; accountName: string; accountErased: boolean;
  createdAt: string; approvedAt: string; paidAt: string;
  transferCode: string; failure: PayoutFailure; rejectReason: PayoutRejectReason; unclaimed: boolean;
  sellerBalance: number; canApprove: boolean; moneyShort: boolean; sellerBanned: boolean;
  xuIncome: number; xuSharePercent: number; needsReview: boolean;
}
export type PayoutDecision =
  | { outcome: "APPROVED"; releaseBanned: boolean }
  | { outcome: "COMPLETED" }
  | { outcome: "FAILED"; failure: PayoutFailure }
  | { outcome: "REJECTED"; rejectReason: PayoutRejectReason };
export type ResolvePayoutStatus =
  | "ok" | "handled" | "changed" | "money_is_back" | "account_erased" | "balance_short" | "seller_banned"
  | "not_booked" | "refused" | "not_found" | "unauthenticated" | "forbidden" | "unavailable" | "unknown";
export function listPayouts(view: PayoutView, cursor: string): Promise<ListPayoutsResult>;          // 20 rows
export function findPayout(transferCode: string): Promise<ListPayoutsResult>;                       // one row or none
export function resolvePayout(payoutId: string, decision: PayoutDecision): Promise<ResolvePayoutStatus>;

// features/admin/payoutActions.ts
export type PayoutActionResult = { ok: true; message: string } | { ok: false; error: string; handled?: true; stale?: true; reread?: true };
export function approvePayoutAction(payoutId: string, releaseBanned?: boolean): Promise<PayoutActionResult>;
export function payPayoutAction(payoutId: string): Promise<PayoutActionResult>;
export function failPayoutAction(payoutId: string, failure: PayoutFailure): Promise<PayoutActionResult>;
export function rejectPayoutAction(payoutId: string, reason: PayoutRejectReason): Promise<PayoutActionResult>;
export interface PayoutSearchState { code: string; rows: PayoutRow[] | null; error: string; typed?: string; codeError?: string }
export function findPayoutAction(previous: PayoutSearchState, form: FormData): Promise<PayoutSearchState>;

// lib/gateway/wallets.ts
export interface WalletDebtView { cause: SellerDebtCause; orderId: string; openedAt: string }
// SellerBalanceResult "ok" gets debt: WalletDebtView | null; LedgerRow gets batchId, orderId and batchAmount

// lib/gateway/debts.ts
export interface DebtRow { id: string; sellerId: string; amount: number; peak: number; cause: SellerDebtCause; orderId: string; openedAt: string; openPayouts: number }
export function listSellerDebts(cursor: string): Promise<ListDebtsResult>;

// lib/gateway/adjustments.ts
export interface ReconciliationItemRef { rule: ReconciliationRule; subjectId: string }
export interface AdjustmentInput {
  key: string; sellerId: string; amount: number; reason: AdjustmentReason;
  expectedBalance: number; batchId?: string; item?: ReconciliationItemRef; alsoSettles?: ReconciliationItemRef[];
}
export type CreateAdjustmentResult =
  | { status: "ok"; alreadyBooked: boolean; settledItems: ReconciliationItemRef[] }
  | { status: "key_taken" | "target_unknown" | "already_made" | "booking_missing" | "other_item_open" | "payout_open" | "balance_changed" | "above_debt" | "seller_erased" | "invalid" | "forbidden" | "unauthenticated" | "unavailable" | "unknown" };
export interface AdjustmentRow { id: string; sellerId: string; orderId: string; amount: number; reason: AdjustmentReason; batchId: string; item: ReconciliationItemRef | null; createdAt: string }
export function createAdjustment(input: AdjustmentInput): Promise<CreateAdjustmentResult>;
export function listAdjustments(sellerId: string, cursor: string): Promise<ListAdjustmentsResult>;

// lib/gateway/reconciliationItems.ts
export interface OpenItemRow { item: ReconciliationItemRef; sellerId: string; orderId: string; proposedAmount: number; bookingMissing: boolean; compareAgain: boolean; accountErased: boolean; otherItemFirst: boolean; firstSeen: string }
export function listOpenItems(filter: { sellerId?: string; orderId?: string }, cursor: string): Promise<ListOpenItemsResult>;

// features/finance/domain/adjustment.ts
export type AdjustmentTarget = { balance: number | null } & ( // what the page showed when the form opened; null when it showed none
  | { kind: "line"; sellerId: string; batchId: string; orderId: string; type: WalletTransactionType; amount: number; batchAmount: number }
  | { kind: "item"; sellerId: string; item: ReconciliationItemRef; orderId: string; proposedAmount: number }
  | { kind: "repaid" | "written_off"; sellerId: string; debt: number }); // debt 0: a repayment without one
export function hasFurtherItems(target: AdjustmentTarget): boolean; // a line with an order, or an item that is not PAYOUT_ENTRY

// features/finance/adjustmentActions.ts
export type AdjustmentActionResult = { ok: true; message: string; settledItems: ReconciliationItemRef[] } | { ok: false; error: string; unanswered?: true; balanceChanged?: true };
export function createAdjustmentAction(input: AdjustmentInput, orderId: string): Promise<AdjustmentActionResult>; // the order of the target, for the check of further items only
export function walletNowAction(sellerId: string): Promise<{ ok: true; balance: number; corrections: AdjustmentRow[] } | { ok: false }>; // first GetWalletBalance, and only after its answer the 5 latest of ListAdjustments; one failed read is a failure of both
export function furtherItemsAction(sellerId: string, orderId: string): Promise<{ ok: true; items: ReconciliationItemRef[] } | { ok: false }>;

// lib/gateway/payments.ts
export interface StatementDetail {
  orderId: string; sellerId: string; entries: LedgerRow[]; totals: { type: WalletTransactionType; amount: number }[];
  net: number; commissionRatePercent: number; xuCredited: number; releasedAt: string;
  cash: { received: number; givenBack: number } | null;
  otherSellerIds: string[];
}
export type GetStatementResult = { status: "ok"; statement: StatementDetail } | { status: "not_found" | "unauthenticated" | "unavailable" };
export function getOrderStatement(orderId: string): Promise<GetStatementResult>;

// domain/moneyIds.ts
export function transferCodeError(value: string): string | null;       // AGR and 12 letters and digits
export function bookingIdError(value: string): string | null;          // a batch or a subject, 1 to 200
```

All trim first. The code is read in capital letters. Batch and subject allow only `[A-Za-z0-9._:/-]`, as the contract says. Batch and subject are never typed, so a wrong one is a forged call and has the text for wrong data of section 6.

| Transfer code | Text |
|---|---|
| empty | Vui lòng nhập mã chuyển khoản. |
| another form, too long included | Mã chuyển khoản gồm AGR và 12 chữ cái hoặc chữ số. |

A list result is `ok` with `rows` and `nextCursor`, or `unauthenticated`, `forbidden` or `unavailable`, as today. Every call has a limit of 5 s. `PERMISSION_DENIED` of `GetOrderStatement` counts as `unavailable`, because the page already has the permission.

## 5. `/admin/payouts`

Address: `?status=pending|processing|completed|failed|rejected|unclaimed&cursor=`. An unknown status is `pending`.

Order on the page: title, the tabs "Rút tiền" and "Hoàn tiền" (`PayoutTabs`, unchanged), the search, the filter, the table, "Trang sau".

Filter labels: `payoutStatusStaff` for the five states, then "Tiền trả về không có chủ".

| Column | Shown in | Content |
|---|---|---|
| Người bán | all | id, a link to the wallet with `wallet.view`; badge "Người bán bị khoá" while `sellerBanned` and the state is PENDING or PROCESSING |
| Trạng thái | unclaimed, search | `payoutStatusStaff` |
| Số tiền, Ngân hàng | all | as today |
| Chủ tài khoản, Số tài khoản | all | the name, and `maskAccountNumber` in **every** tab. With `accountErased` both read `erasedText` ACCOUNT |
| Ngày yêu cầu | all | as today |
| Số dư người bán | pending, processing, search | the balance as sent; "—" for a row of another state. In PROCESSING with the badge "Ví đang âm" below 0, else with "Tiền đang bị giữ" when `moneyShort` |
| Thu từ xu (30 ngày) | pending | as today, with "Cần kiểm tra" |
| Đã duyệt | processing | "{thời gian} ({tuổi})" from `approvedAt` and `ageText` |
| Mã chuyển khoản | processing, completed, failed, unclaimed, search | `transferCode`; "—" when empty |
| Ngày chuyển | completed, failed, unclaimed, search | `paidAt`; "—" when empty |
| Lý do | failed, rejected, unclaimed, search | `payoutFailure` or `payoutRejectReason` by the state, "—" for the others |
| Thao tác | pending, processing, completed, search | only with `payout.decide`, by the **state of the row** |

Masking a masked number gives the same text, so the page needs no rule by state. Below the filter "Tiền trả về không có chủ" stands: "Ngân hàng hoặc Agora đã trả lại các khoản này sau khi người bán xóa tài khoản. Tiền nằm ở Agora và chưa chi được."

Empty texts: "Không có yêu cầu rút tiền nào."; unclaimed "Không có khoản tiền nào không có chủ.". A failed read keeps the text of today.

### Buttons and dialogs

| State | Button | Dialog title | Inside | Confirm | Toast |
|---|---|---|---|---|---|
| PENDING | "Duyệt", off when `canApprove` is false | Duyệt yêu cầu rút tiền | "Sau khi duyệt, hệ thống tạo mã chuyển khoản. Hãy chuyển tiền với mã đó ở mục Cần chuyển tiền."; amount, bank, **full number**, name | "Xác nhận duyệt" | "Đã duyệt yêu cầu rút tiền." |
| PENDING, banned | the same | the same | and the warning "Tài khoản người bán đã bị khoá. Chỉ giải ngân khi đã quyết định trả số tiền này." | "Giải ngân cho người bị khoá" | the same |
| PENDING | "Từ chối" | Từ chối yêu cầu rút tiền | money text; the five reject reasons | "Xác nhận từ chối" | "Đã từ chối yêu cầu rút tiền." |
| PROCESSING | "Đã chuyển tiền" | Ghi nhận đã chuyển tiền | "Dán mã này vào nội dung chuyển khoản. Chỉ xác nhận sau khi đã chuyển tiền tới tài khoản này."; "Mã chuyển khoản" with "Sao chép"; amount, bank, **full number**, name; the warnings below. No field | "Xác nhận đã chuyển tiền" | "Đã ghi nhận chuyển tiền." |
| PROCESSING | "Chuyển không thành công" | Ghi nhận chuyển không thành công | money text; the failures 1 to 5 | "Xác nhận không thành công" | "Đã ghi nhận chuyển không thành công." |
| COMPLETED | "Ngân hàng trả lại tiền" | Ghi nhận ngân hàng trả lại tiền | amount, "Ngày chuyển", "Mã chuyển khoản"; money text | "Xác nhận tiền đã trở lại" | "Đã ghi nhận ngân hàng trả lại tiền." |
| FAILED, REJECTED, unknown | none | | | | |

- Every dialog has "Huỷ". One dialog of a row is open at a time.
- Money text: "Số tiền trở lại ví của người bán. Người bán đọc được lý do này." With `accountErased`: "Người bán đã xóa tài khoản, nên số tiền về Agora và nằm ở mục Tiền trả về không có chủ."
- Warning of an erased account in PROCESSING: "Tài khoản nhận tiền đã bị xóa. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công."
- Warning of a banned seller in PROCESSING: "Tài khoản người bán đang bị khoá. Nếu chưa chuyển tiền và không muốn chuyển nữa, hãy chọn Chuyển không thành công."
- Warning of a balance below 0 in PROCESSING: "Ví của người bán đang âm {số}. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công với lý do Agora đã dừng lệnh trước khi chuyển." The number is written without its minus. The transfer can still be recorded, because the money may have left already.
- Warning of `moneyShort` in PROCESSING, when the balance is not below 0: "Số dư còn lại của người bán ít hơn số tiền đang bị giữ, vì có khoản hoàn hoặc phán quyết sau khi duyệt. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công với lý do Agora đã dừng lệnh trước khi chuyển." This is the case of a ruling of M7: a cash debt never makes the balance negative. It does not block either.
- "Sao chép" writes the code to the clipboard and then reads "Đã sao chép"; when the browser refuses: "Chưa sao chép được. Hãy chọn mã và sao chép." The code is a text that can be selected.
- Reasons are radios under the legend "Lý do (người bán đọc đúng câu này)", none chosen before, without UNSPECIFIED. Without a choice: "Vui lòng chọn lý do." and no call. RETURNED_BY_BANK is never in the list; its own dialog sends it.
- "Duyệt" is off with "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối." when `accountErased`, else "Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem ví người bán trước khi từ chối.", with "ví người bán" as a link with `wallet.view`. The page shows `canApprove` and computes nothing. An open order, a dispute or a cash debt of M7 can hold the money, and then the payout can be approved later.
- Ids of fields come from `useId`, because one payout can stand in the search and in the list.

### Answers

| Answer | Text | Dialog | List |
|---|---|---|---|
| ok | the toast above | closes | read again |
| `already_resolved` | Yêu cầu rút tiền này đã được xử lý. | closes, error toast | read again |
| `PAYOUT_STATE_CHANGED` | Yêu cầu này đã đổi trạng thái. Danh sách đã được tải lại. | closes, error toast | read again |
| `PAYOUT_NOT_PENDING` (until the removals) | Yêu cầu rút tiền này đã được xử lý. | closes, error toast | read again |
| `PAYOUT_ACCOUNT_ERASED` | Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối. | closes, error toast | read again |
| `SELLER_BANNED` | as today | closes, error toast | read again |
| `PAYOUT_MONEY_IS_BACK` | Khoản này đã được ghi là không thành công. Tiền đã trở lại ví người bán, hoặc nằm ở Agora nếu lúc đó người bán đã xóa tài khoản. Nếu bạn đã chuyển tiền và tiền đã trở lại ví, hãy điều chỉnh ví để trừ lại số tiền này. | **stays open** with the code, confirm is off | read again when it closes |
| `SELLER_BALANCE_SHORT` | Số dư có thể rút không đủ (tiền đã hoàn hoặc đang bị giữ). Hãy xem ví người bán trước khi từ chối. | stays open | read again |
| `PERMISSION_DENIED` | Bạn không có quyền xử lý yêu cầu này. Không ai được tự xử lý yêu cầu rút tiền của mình; hãy nhờ một nhân viên khác. Nếu đã chuyển tiền, hãy báo cho người đó. | stays open with the chosen reason | not read |
| `PAYOUT_NOT_BOOKED`, refused, not found, audit or service down | as today | stays open | not read |
| no answer | as today: "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần." | stays open with the chosen reason | not read |

- A member without `payout.decide` is stopped by the action before a call, with the text of today. So `PERMISSION_DENIED` of `payment` nearly always means the own payout.
- The warning about money that is back must not pass by as a toast, and reading the list at once would take the row and its dialog away. So this result is `stale`, and closing the dialog calls `router.refresh()`.
- After no answer the list is not read, for the same reason. The repeat is the same call, and `payment` answers it with `already_resolved`.

### Search

A form "Tìm theo mã chuyển khoản" with one field and "Tìm", drawn with `payout.view`.

- It is `<form action={action}>` of `useActionState(findPayoutAction, …)`, as in `LoginForm.tsx`. React draws it as a POST, so the code stays out of the address also before the scripts have loaded. A plain form with `onSubmit` would send a GET in that moment.
- The action checks `payout.view`, then `transferCodeError`, then calls `findPayout`.
- Result above the filter, under "Kết quả tìm": the table with the columns "search" and one row, because a code belongs to one payout. None: "Không có yêu cầu rút tiền nào với mã chuyển khoản này.". Failure: "Chưa tải được kết quả. Vui lòng thử lại."
- After a decision in the result `PayoutRowControls` calls `onDone`, and the search runs again with the same code. The list below is read again by the action.

## 6. Corrections

`AdjustmentDesk` is a provider around the whole page, like `GoodwillRefundForm`. It holds the one open form: target, key, values. Buttons below it call `open(target)`. So a row that goes away, or a read that fails, never drops an open form.

The key is `crypto.randomUUID()`, taken when the form opens and kept until success or until the form is closed.

| Opened by | Where | Target | Fields |
|---|---|---|---|
| "Sửa sai lệch" | an open item on `/admin/adjustments` and `/admin/wallets` | `item` | direction and amount from `proposedAmount`, further items. Shown: rule, subject, order |
| "Sửa dòng này" | a line of `/admin/wallets` that has a `batchId` | `line` | direction and amount from minus `batchAmount`, further items. Shown: type, amount and batch of the line, and "Số tiền điền sẵn lấy lại cả bút toán này." |
| "Ghi nhận trả nợ" | a debt on `/admin/debts`; `/admin/wallets`, also without a debt | `repaid` | amount from the debt, empty without one. Shown: the debt, and "Phần nhiều hơn khoản nợ sẽ nằm trong ví của người bán." |
| "Xóa nợ" | a debt on `/admin/debts` and `/admin/wallets` | `written_off` | amount from the debt. Shown: the debt |

All buttons are drawn only with `wallet.adjust`. Seller, target, reason, direction and amount are filled in by the page; direction and amount can be changed. The reason is shown in the words of `adjustmentReason` and is never chosen. There is no note and no bank reference: staff confirm a filled form and change at most the amount. "Ghi nhận trả nợ" stands in the wallet too, because the list of debts has no filter and a seller who repays is looked up by his wallet.

**The balance.** Each form shows "Số dư ví: {số}" and sends this number as `expectedBalance`.

- It is the balance that the page showed when the form was opened: of the wallet page, and on `/admin/debts` the debt of the row with its sign turned. A page that is read again under an open form does not change it. Otherwise a colleague's booking would slip in unseen.
- `/admin/adjustments` shows no balance, and that of a wallet can have failed. Then `walletNowAction` reads it when the form opens, with the latest corrections. Until it is there "Tiếp tục" is off.
- After `ADJUSTMENT_BALANCE_CHANGED` the form goes back to its fields with the text of the contract and calls `walletNowAction`. It shows the new balance and, above the button, "Các điều chỉnh gần đây của người bán này" with time, amount, reason and "Sửa cho" of the 5 latest, or "Chưa có điều chỉnh nào.". The amount stays as it was. The next call has the new balance. For a repayment also: "Nếu khoản chuyển này đã có trong danh sách, hãy đóng biểu mẫu. Hệ thống không nhận ra một khoản được ghi hai lần."
- `walletNowAction` reads the balance first and the corrections after it, never side by side. A colleague's booking between the two reads is then in the list, and the balance that the form sends is the older one, so the call is refused. In the other order the form would send the new balance with a list that lacks the booking, and nothing would show it.
- When that read fails: "Chưa tải được số dư ví và các điều chỉnh gần đây." with "Thử lại", and "Tiếp tục" stays off.

After such a reload a person can still book the same transfer twice, and so can one who opens the form after the first booking. The list of corrections is the only sign of it.

**The open items**, `OpenItemsTable`, from `ListReconciliationItems`:

| Column | Content |
|---|---|
| Sai lệch | `reconciliationRule`, and below it the subject |
| Người bán | link to the wallet; "—" when the answer has none; not drawn in the wallet |
| Đơn hàng | link with `order.view`; "—" for a payout |
| Ví cần | `proposedAmount` with its sign; 0 reads "Ví đã đúng", with `compareAgain` "—" |
| Từ | `firstSeen` and "{tuổi}" |
| Thao tác | "Sửa sai lệch", or in its place, in this order: `bookingMissing` "Chưa ghi sổ. Hãy gửi lại sự kiện."; `compareAgain` "Số tiền chưa theo lần điều chỉnh hoặc đối soát mới nhất. Hãy chạy đối soát trước."; `otherItemFirst` "Đơn này còn sai lệch khác. Hãy sửa sai lệch đó trước."; amount 0 "Không phải lỗi của ví. Hãy báo đội kỹ thuật."; `accountErased` with an amount above 0 "Người bán đã xóa tài khoản, không thể cộng tiền." |

Empty: "Không có sai lệch nào cần điều chỉnh." Failed: "Chưa tải được các sai lệch." with "Thử lại", and not the empty text.

| Field | Check, in the form and again in the action | Text |
|---|---|---|
| direction | "Cộng vào ví" or "Trừ khỏi ví", chosen before by the sign of the proposal | Vui lòng chọn cộng hay trừ. |
| amount, "Số tiền (đồng)" | digits only, 1 to the largest safe integer. "1.000" and "-5" are refused and not read as 1 or 5 | Số tiền là số đồng nguyên, lớn hơn 0. |
| further items | ticked in the list, at most 20 | Chọn tối đa 20 sai lệch. |

**Further items** are for one fault that shows under several rules. They are drawn only when the target has an order (`hasFurtherItems`): a line with `orderId`, or an item whose rule is not PAYOUT_ENTRY. A payout, a fee, a repayment and a write-off have none, and `payment` would refuse each with a text about an entry that was not found.

When such a form opens, `furtherItemsAction` reads the open items of this seller and order, at most 100, and keeps those of SETTLEMENT_ENTRY, COD_SHARE and UNDO_BATCH that are neither the target nor without their booking. Legend "Sai lệch khác do cùng một lỗi (không bắt buộc)", with "Chỉ chọn khi điều chỉnh này sửa luôn sai lệch đó. Sai lệch không chọn vẫn được báo mỗi đêm."; one checkbox for each, none ticked before. None left: the block is not drawn. Failed: "Chưa tải được các sai lệch khác của đơn này."; the form still works without them. They go as `also_settles`.

The action also checks the key (`[A-Za-z0-9._:-]{1,64}`), the seller id, that the expected balance is a whole number, batch and subjects with `bookingIdError`, the rules, that no further item stands twice or is the target, that there are none without an order of the target, that reason and target fit, that the two debt reasons have no further items, and that amount is above 0 for the two debt reasons. A wrong value: "Dữ liệu không hợp lệ; ví không thay đổi."

"Tiếp tục" leads to the confirmation, "Quay lại" back. Nothing is sent before it. The focus goes to the confirmation sentence and the second click of a double click is ignored, so that one double activation of "Tiếp tục" books nothing.

| Target | Title | Confirmation | Button |
|---|---|---|---|
| line | Điều chỉnh ví | "{Cộng/Trừ} {số tiền} {vào/khỏi} ví của người bán {id}, sửa bút toán {batch}?" | Xác nhận điều chỉnh |
| item | Điều chỉnh ví | "… , sửa sai lệch {quy tắc} {mã}?" | Xác nhận điều chỉnh |
| repaid | Ghi nhận trả nợ | "Người bán {id} đã chuyển khoản {số tiền} cho Agora?" | Xác nhận đã nhận tiền |
| written_off | Xóa nợ | "Agora xóa {số tiền} trong khoản nợ của người bán {id}?" | Xác nhận xóa nợ |

For a line also: "Nếu đối soát đang báo sai lệch của bút toán này, sai lệch đó được coi là đã sửa." With further items: "Các sai lệch cũng được coi là đã sửa:" and a list with `reconciliationRule` and subject of each.

For a repayment the sentence about the part above the debt stands there again, whatever the amount is, because the page compares no amounts. Below each: "Người bán đọc được số tiền và lý do. Bút toán không sửa hay xóa được."

| Answer | What staff see | Form |
|---|---|---|
| ok, no settled item | toast "Đã ghi điều chỉnh." | closes |
| ok, `already_booked`, no settled item | toast "Điều chỉnh này đã được ghi ở lần gửi trước." | closes |
| ok or `already_booked`, with settled items | the same sentence in the dialog, then "Đối soát hằng đêm sẽ không báo lại:" and a list with rule and subject of each item of the answer | shows only this and "Đóng" |
| `ADJUSTMENT_BALANCE_CHANGED` | the text of the contract, the new balance and the latest corrections | back to the fields with the values |
| each of the eight other `ADJUSTMENT_*` | the text of the contract | back to the fields with the values |
| `PERMISSION_DENIED` | "Bạn không có quyền điều chỉnh ví này. Không ai được tự điều chỉnh ví của mình." | back to the fields |
| `INVALID_ARGUMENT` | "Dữ liệu không hợp lệ; ví không thay đổi." | back to the fields |
| service or audit down, timeout, no answer, a thrown action | "Chưa nhận được kết quả. Hãy bấm Gửi lại ngay trên biểu mẫu này để không ghi hai lần. Nếu đã đóng, hãy xem Điều chỉnh ví của người bán này trước khi ghi lại." | stays on the confirmation, locked: only "Gửi lại" and "Đóng" |

- Locked means that the repeat has the same key and the same content. Otherwise a correction that was booked and not answered would be refused as another one.
- The list of settled items is no toast: it can have 21 rows, and staff compare it with what they wanted to repair.
- After a clear refusal nothing was booked, so the same key may carry changed values.
- The action reads `/admin/wallets`, `/admin/debts`, `/admin/adjustments` and `/admin/payments` again after ok, `above_debt`, `already_made`, `other_item_open`, `balance_changed`, `payout_open` and no answer.

## 7. `/admin/debts`, `/admin/adjustments`, `/admin/wallets`

**`/admin/debts` "Nợ của người bán"**, `wallet.view`, `?cursor=`, oldest first, 20 rows.

| Column | Content |
|---|---|
| Người bán | id, link to the wallet |
| Đang nợ | `amount`; below it, when `openPayouts` is above 0: "Có yêu cầu rút tiền chưa xong ({số})", and with `payout.view` the links "Chờ duyệt" (`/admin/payouts?status=pending`) and "Cần chuyển tiền" (`?status=processing`), because the amount counts both states |
| Cao nhất | `peak` |
| Nguyên nhân | `sellerDebtCause`; the order id, a link with `order.view` |
| Từ | `openedAt` and "{tuổi}" |
| Thao tác | the two buttons, with `wallet.adjust`. "Xóa nợ" is off while `openPayouts` is above 0, with "Hãy xử lý yêu cầu rút tiền trước khi xóa nợ." by `aria-describedby`: `payment` would always refuse it. "Ghi nhận trả nợ" stays on |

Empty: "Không có người bán nào đang nợ.". Failed: "Chưa tải được danh sách nợ." with "Thử lại" (`ReadFailure`), and not the empty text.

**`/admin/adjustments` "Điều chỉnh ví"**, `wallet.adjust`, `?seller=&cursor=&items=`. First "Sai lệch cần điều chỉnh", the open items, oldest first, 20 rows, with a cursor of its own in `items`; then "Các điều chỉnh đã ghi", newest first, 20 rows. Both follow `seller`, each link keeps the other cursor, and each part can fail alone. A GET form "Mã người bán" with "Lọc", as on the wallet page. Columns: Thời gian, Người bán (link to the wallet), Số tiền (with its sign), Lý do (`adjustmentReason`), "Sửa cho" (the batch, or rule and subject, or "Khoản nợ" for a write-off), Đơn hàng (link with `order.view`). "Sửa cho" of every repayment reads "Chuyển khoản của người bán", because a repayment may exceed the debt or have none. An empty cell reads "—". The desk stands around the page. Below the title: "Sai lệch được đối soát mỗi đêm. Để sửa một dòng khác, hãy mở ví của người bán." Empty: "Chưa có điều chỉnh nào.". Failed: "Chưa tải được danh sách điều chỉnh." with "Thử lại". Who entered a correction is not shown; the audit log has it.

**`/admin/wallets`**: the amounts as today. While the balance is below 0, below them: "Đang nợ {số} từ {ngày}: {nguyên nhân}." and the order; without `debt` in the answer "Đang nợ {số}. Chưa tải được lý do.". The ledger gets the column "Đơn hàng". With `wallet.adjust` also the open items of this seller above the ledger, the buttons of section 6 and the link "Các điều chỉnh của ví này". "Xóa nợ" is always on here, because the wallet does not know the open payouts; the text of `ADJUSTMENT_PAYOUT_OPEN` says it after the try, as for a payout that is asked for in the meantime.
Below "Đang giữ", while `held_for_rulings` (field 4 of the balance, of `dispute-contract` in M7) is above 0: "Trong đó {số} chờ trả tiền mặt theo phán quyết." It is a part of the held amount. This line belongs to this change. The field comes with M7: when M7 is on `main` before the merge of this change, it is built here; otherwise M7, as the second to merge, adds it with the test named in task 3.6. The desk stands around the page with `key={seller}`.

Both new pages and the wallet: guest to the login, 403 without a call, `referrer: "no-referrer"`, `loading.tsx` with `PageSkeleton`.

## 8. The statement on `/admin/payments`

The id of the order is the typed one, or that of the payment found. By order the page reads payment and statement side by side; by payment one after the other.

| Payment | Statement | Page |
|---|---|---|
| found | any | the payment as today, then "Quyết toán đơn hàng" with the statement |
| not found | ok | "Đơn này không có thanh toán qua Agora." and the statement |
| not found | not found | "Không tìm thấy thanh toán." only |
| not found | failed | "Không tìm thấy thanh toán." and the failed statement |
| failed | any | as today, and the statement; by payment id none, because the order is not known |

An `unauthenticated` statement leads to the login, as a payment does. The refund quote stays as today and is read only for a payment that was found.

The refund button and its desk do not change.

`StatementView`:

| State | Content |
|---|---|
| ok | "Người bán" (link with `wallet.view`), one row for each total with `walletTransactionType`, "Tỷ lệ hoa hồng" when it is above 0, "Trong đó trả bằng xu" when it is above 0, "Người bán thực nhận" = `net`; with entries "Tiền của đơn": "Hết giữ từ {thời gian}" or "Tiền của đơn này còn đang bị giữ". No reason: the order can still be returned, or with M7 is disputed |
| cash | "Người bán đã nhận {số} tiền mặt của đơn này. Khoản này không đi qua ví." and, when above 0, "Đã trả lại người mua {số} tiền mặt." |
| other sellers | with `otherSellerIds`: "Đơn này còn có bút toán của người bán khác:" and each id, a link to the wallet with `wallet.view`. Their amounts are not shown here, and the net is the one of this seller only |
| entries | the table "Bút toán của đơn": type, amount, status, time, reference; oldest first as sent |
| no entries | "Đơn này không có bút toán nào qua ví." |
| not found | "Đơn chưa được quyết toán." |
| failed | "Chưa tải được quyết toán. Vui lòng thử lại sau." |

Amounts of the statement are written as the wallet rows are (`walletMoney`, with the minus before the sign of the currency).

## 9. Areas

```ts
page("Tài chính", "/admin/wallets", "Ví người bán", ["wallet.view"]),
page("Tài chính", "/admin/debts", "Nợ của người bán", ["wallet.view"]),
page("Tài chính", "/admin/adjustments", "Điều chỉnh ví", ["wallet.adjust"]),
```

They stand after the wallet, so a member with `wallet.view` still starts there. The permission itself and its label come with the contract.

## 10. Accessibility and small screens

Each field has a label, its error is tied to it by `aria-describedby`, each group of radios is a `fieldset` with a `legend`. A disabled "Duyệt" names its reason by `aria-describedby`. The badge and the sign of an amount are text and not colour only. Tables scroll inside their card. Focus returns to the button after a dialog, as `Modal` does today.

## 11. Decisions

- **Buttons follow the state of the row and not the tab.** The search shows payouts of every state.
- **Three scenarios of `admin-payout-queue-ui` keep their older titles**, because a changed requirement may drop none: "Complete is disabled when the money is gone" is now about "Duyệt", "The reject dialog needs a reason" also about a failure, and "A resolved row shows the account number of the server" about the mask in every view.
- **Typed reasons go.** See the contract, settled Q1.
- **The staff view of the cash hold of M7 is here.** M7 leaves the payout queue and the wallet page to M8. Without it a payout that is held by a ruling would read as one that can only be rejected, and the seller would read that his money is gone.
- **The list has one address field for the state.** "Unclaimed" is a view like the others, although the contract has a flag for it.
- **No claim on a payout before the transfer.** Two members can open the same dialog and each transfer. The second reads that the payout was already handled, and the statement of the bank has the same code twice; the owner accepted that no warning names it. A "being paid by" mark would need a state that the plan does not have; today one person pays.
- **The statement asks for `payment.view` only**, as the contract says. A member with `payment.view` and without `wallet.view` now sees what the seller earned with this order.
- **The balance in PROCESSING is the one of the last read.** A refund between the read and the transfer is not seen. Asking again when the dialog opens would only make the gap smaller, and the seller is then in debt, as the contract says.
- **The buttons stay on the own payout.** `payment` refuses, and the text says who can go on. Hiding them would be a second place for the same rule.
- **The open items stand on the page of corrections and not on a page of their own.** They are where a correction begins, with the same permission.
- **A line opens with its whole batch taken back.** Only the nightly run knows a smaller fault, and then an item names it. The number comes from the server, and the page turns its sign.
- **The form of a correction never shows the balance after it.** That would be a calculation of the app. It shows the balance that the service sent.
- **The balance belongs to the opening of the form.** Reading it at the sending would always fit and protect nothing.

## 12. Risks

| Risk | Answer |
|---|---|
| M7 changes `areas.ts` and its two tests | M8 adds lines in the block "Tài chính" only; the later merge keeps both |
| The rows of new refusals reach `main` before the texts | the order of the contract: 1, 8, 2, 3 |
| The e2e page objects hold the older buttons | change 9 takes the texts of section 5 |
| A proposed amount is booked without a look at the order | it is a proposal of the nightly run; the confirmation names it with the target, and the next run reports the order again when it was wrong |
| M7 is not on `main` when this change merges | the line of `held_for_rulings` waits for the second to merge; the texts of this change are true for a hold of M7 already |
| A member closes the form after a lost answer and starts again with a new key | the text says to read the corrections of this seller first, and the wallet links to them. `payment` also refuses the same batch or item a second time. A repayment or a write-off from a page that was not read again is refused by its balance; from a page that was, a repayment can be booked twice, and a write-off has only the limit of the debt |
| The same transfer is booked twice after the balance was read again | not stopped. The form shows the latest corrections after the refusal and says so; the runbook has the way back |

## 13. Owner questions

None is open. Q1, Q2, Q5, P1 and W1 to W3 of the contract ("Settled by the owner") decide texts and forms of this change.
