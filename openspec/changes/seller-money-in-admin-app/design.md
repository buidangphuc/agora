# Tech design: seller-money-in-admin-app

`A` = `apps/admin/src`, `V` = `packages/web/contract/src/views`. Read at `3b676138f` on 2027-01-01. States, guards, refusals, rights, events and shared words are in [seller-money-contract/design.md](../seller-money-contract/design.md), called "the contract" here; it is right where the two differ. This change has no table, event, notice or transaction of its own.

## 1. What the code does today

- `A/lib/gateway/payouts.ts:17` knows PENDING, COMPLETED and REJECTED. An address with another status shows PENDING (`A/features/admin/domain/payoutParams.ts:32`), so a payout in PROCESSING would be in no list.
- `PayoutsView.tsx:80` masks the number only for PENDING; for the other states it prints the text of the server. The contract gives the full number for PROCESSING too, so the table would print it.
- `PayoutRowControls.tsx` draws its buttons only on the list PENDING and reads `canComplete`, which is false for every other state.
- `A/app/admin/payments/page.tsx:58` reads the settlement only after a payment was found, and only with `wallet.view`. A cash order without a payment never shows figures.
- `listPayouts` already gets the balance and the ban of the seller for every state; `payment` fills both for each row (`payout_queue.go`).
- `bankReferenceError` (`A/features/admin/domain/refundParams.ts`) checks only a length, and a refund may keep that.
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
| `A/lib/gateway/adjustments.ts`, `debts.ts` | new |
| `A/lib/gateway/payments.ts` | `getSettlement` is replaced by `getOrderStatement`; nothing in the app calls `GetOrderSettlement` any more |
| `A/lib/gateway/wallets.ts` | the debt of the balance; `batchId` and `orderId` of a line; `toLedgerRow` is exported and the statement uses it |
| `A/features/admin/PayoutsView.tsx`, new `PayoutsTable.tsx` | the page; the table, shared with the search |
| `A/features/admin/PayoutRowControls.tsx` | the buttons by state; one dialog at a time |
| new `A/features/admin/PayoutDialogs.tsx` | the five dialogs |
| new `A/features/admin/PayoutSearch.tsx` | the form that posts, and its result |
| `A/features/admin/payoutActions.ts`, `domain/payoutParams.ts` | actions, views, checks |
| new `A/features/finance/StatementView.tsx` | the statement; the function `Settlement` of `PaymentView.tsx` goes |
| new `A/features/finance/AdjustmentDesk.tsx`, `adjustmentActions.ts`, `domain/adjustment.ts` | provider, form, buttons, action, checks |
| new `A/features/finance/DebtsView.tsx`, `AdjustmentsView.tsx`; `WalletView.tsx` | |
| new `A/app/admin/debts/{page,loading}.tsx`, `A/app/admin/adjustments/{page,loading}.tsx`; `payouts`, `wallets`, `payments` `page.tsx` | |
| new `A/domain/moneyIds.ts` | the character checks of a bank reference, a batch and a subject (section 4) |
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
  bankReference: string; failure: PayoutFailure; rejectReason: PayoutRejectReason; unclaimed: boolean;
  sellerBalance: number; canApprove: boolean; sellerBanned: boolean;
  xuIncome: number; xuSharePercent: number; needsReview: boolean;
}
export type PayoutDecision =
  | { outcome: "APPROVED"; releaseBanned: boolean }
  | { outcome: "COMPLETED"; bankReference: string }
  | { outcome: "FAILED"; failure: PayoutFailure }
  | { outcome: "REJECTED"; rejectReason: PayoutRejectReason };
export type ResolvePayoutStatus =
  | "ok" | "handled" | "changed" | "reference_differs" | "money_is_back" | "account_erased" | "balance_short" | "seller_banned"
  | "not_booked" | "refused" | "not_found" | "unauthenticated" | "forbidden" | "unavailable" | "unknown";
export function listPayouts(view: PayoutView, cursor: string): Promise<ListPayoutsResult>;          // 20 rows
export function findPayouts(bankReference: string): Promise<ListPayoutsResult>;                     // 100 rows
export function resolvePayout(payoutId: string, decision: PayoutDecision): Promise<ResolvePayoutStatus>;

// features/admin/payoutActions.ts
export type PayoutActionResult = { ok: true; message: string } | { ok: false; error: string; handled?: true; stale?: true };
export function approvePayoutAction(payoutId: string, releaseBanned?: boolean): Promise<PayoutActionResult>;
export function payPayoutAction(payoutId: string, bankReference: string): Promise<PayoutActionResult>;
export function failPayoutAction(payoutId: string, failure: PayoutFailure): Promise<PayoutActionResult>;
export function rejectPayoutAction(payoutId: string, reason: PayoutRejectReason): Promise<PayoutActionResult>;
export interface PayoutSearchState { reference: string; rows: PayoutRow[] | null; more: boolean; error: string }
export function findPayoutsAction(previous: PayoutSearchState, form: FormData): Promise<PayoutSearchState>;

// lib/gateway/wallets.ts
export interface WalletDebtView { cause: SellerDebtCause; orderId: string; openedAt: string }
// SellerBalanceResult "ok" gets debt: WalletDebtView | null; LedgerRow gets batchId and orderId

// lib/gateway/debts.ts
export interface DebtRow { id: string; sellerId: string; amount: number; peak: number; cause: SellerDebtCause; orderId: string; openedAt: string; openPayouts: number }
export function listSellerDebts(cursor: string): Promise<ListDebtsResult>;

// lib/gateway/adjustments.ts
export interface ReconciliationItemRef { rule: ReconciliationRule; subjectId: string }
export interface AdjustmentInput {
  key: string; sellerId: string; amount: number; reason: AdjustmentReason; note: string;
  batchId?: string; item?: ReconciliationItemRef; alsoSettles?: ReconciliationItemRef[]; bankReference?: string;
}
export type CreateAdjustmentResult =
  | { status: "ok"; alreadyBooked: boolean; settledItems: ReconciliationItemRef[] }
  | { status: "key_taken" | "target_unknown" | "already_made" | "booking_missing" | "payout_open" | "reference_taken" | "above_debt" | "seller_erased" | "invalid" | "forbidden" | "unauthenticated" | "unavailable" | "unknown" };
export function createAdjustment(input: AdjustmentInput): Promise<CreateAdjustmentResult>;
export function listAdjustments(sellerId: string, cursor: string): Promise<ListAdjustmentsResult>;

// features/finance/domain/adjustment.ts
export type AdjustmentTarget =
  | { kind: "line"; sellerId: string; batchId: string; type: WalletTransactionType; amount: number }
  | { kind: "wallet"; sellerId: string }
  | { kind: "repaid" | "written_off"; sellerId: string; debt: number };

// features/finance/adjustmentActions.ts
export type AdjustmentActionResult = { ok: true; message: string; settledItems: ReconciliationItemRef[] } | { ok: false; error: string; unanswered?: true };
export function createAdjustmentAction(input: AdjustmentInput): Promise<AdjustmentActionResult>;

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
export function transferReferenceError(value: string): string | null;  // 1 to 64 characters
export function bookingIdError(value: string): string | null;          // a batch or a subject, 1 to 200
```

Both checks trim first and allow only `[A-Za-z0-9._:/-]`, as the contract says:

| Value | Reference | Subject |
|---|---|---|
| empty | Vui lòng nhập mã giao dịch ngân hàng. | Vui lòng nhập mã mục đối soát. |
| too long | Mã giao dịch ngân hàng tối đa 64 ký tự. | Mã mục đối soát tối đa 200 ký tự. |
| another character | Mã giao dịch ngân hàng chỉ gồm chữ không dấu, số và các ký tự . _ : / - | Mã mục đối soát chỉ gồm chữ không dấu, số và các ký tự . _ : / - |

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
| Số dư người bán | pending, processing, search | the balance as sent; "—" for a row of another state. In PROCESSING and below 0 with the badge "Ví đang âm" |
| Thu từ xu (30 ngày) | pending | as today, with "Cần kiểm tra" |
| Đã duyệt | processing | "{thời gian} ({tuổi})" from `approvedAt` and `ageText` |
| Ngày chuyển, Mã giao dịch | completed, failed, unclaimed, search | `paidAt`, `bankReference`; "—" when empty |
| Lý do | failed, rejected, unclaimed, search | `payoutFailure` or `payoutRejectReason` by the state, "—" for the others |
| Thao tác | pending, processing, completed, search | only with `payout.decide`, by the **state of the row** |

Masking a masked number gives the same text, so the page needs no rule by state. Below the filter "Tiền trả về không có chủ" stands: "Ngân hàng hoặc Agora đã trả lại các khoản này sau khi người bán xóa tài khoản. Tiền nằm ở Agora và chưa chi được."

Empty texts: "Không có yêu cầu rút tiền nào."; unclaimed "Không có khoản tiền nào không có chủ.". A failed read keeps the text of today.

### Buttons and dialogs

| State | Button | Dialog title | Inside | Confirm | Toast |
|---|---|---|---|---|---|
| PENDING | "Duyệt", off when `canApprove` is false | Duyệt yêu cầu rút tiền | "Sau khi duyệt, hãy chuyển tiền rồi ghi mã giao dịch ở mục Cần chuyển tiền."; amount, bank, **full number**, name | "Xác nhận duyệt" | "Đã duyệt yêu cầu rút tiền." |
| PENDING, banned | the same | the same | and the warning "Tài khoản người bán đã bị khoá. Chỉ giải ngân khi đã quyết định trả số tiền này." | "Giải ngân cho người bị khoá" | the same |
| PENDING | "Từ chối" | Từ chối yêu cầu rút tiền | money text; the five reject reasons | "Xác nhận từ chối" | "Đã từ chối yêu cầu rút tiền." |
| PROCESSING | "Đã chuyển tiền" | Ghi nhận đã chuyển tiền | "Chỉ xác nhận sau khi đã chuyển tiền tới tài khoản này."; amount, bank, **full number**, name; field "Mã giao dịch ngân hàng"; the two warnings below, each when it applies | "Xác nhận đã chuyển tiền" | "Đã ghi nhận chuyển tiền." |
| PROCESSING | "Chuyển không thành công" | Ghi nhận chuyển không thành công | money text; the failures 1 to 5 | "Xác nhận không thành công" | "Đã ghi nhận chuyển không thành công." |
| COMPLETED | "Ngân hàng trả lại tiền" | Ghi nhận ngân hàng trả lại tiền | amount, "Ngày chuyển", "Mã giao dịch"; money text | "Xác nhận tiền đã trở lại" | "Đã ghi nhận ngân hàng trả lại tiền." |
| FAILED, REJECTED, unknown | none | | | | |

- Every dialog has "Huỷ". One dialog of a row is open at a time.
- Money text: "Số tiền trở lại ví của người bán. Người bán đọc được lý do này." With `accountErased`: "Người bán đã xóa tài khoản, nên số tiền về Agora và nằm ở mục Tiền trả về không có chủ."
- Warning of a banned seller in PROCESSING: "Tài khoản người bán đang bị khoá. Nếu chưa chuyển tiền và không muốn chuyển nữa, hãy chọn Chuyển không thành công."
- Warning of a balance below 0 in PROCESSING: "Ví của người bán đang âm {số}. Nếu chưa chuyển tiền, hãy chọn Chuyển không thành công với lý do Agora đã dừng lệnh trước khi chuyển." The number is written without its minus. The transfer can still be recorded, because the money may have left already.
- Reasons are radios under the legend "Lý do (người bán đọc đúng câu này)", none chosen before, without UNSPECIFIED. Without a choice: "Vui lòng chọn lý do." and no call. RETURNED_BY_BANK is never in the list; its own dialog sends it.
- The reference is checked with `transferReferenceError`, in the dialog and again in the action.
- "Duyệt" is off with "Tài khoản nhận tiền đã bị xóa, chỉ có thể từ chối." when `accountErased`, else "Số dư người bán không đủ, chỉ có thể từ chối.". The page shows `canApprove` and computes nothing.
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
| `PAYOUT_REFERENCE_DIFFERS` | Yêu cầu này đã được ghi nhận với mã giao dịch khác. Hãy kiểm tra xem tiền có bị chuyển hai lần không. | **stays open**, confirm is off | read again when it closes |
| `PAYOUT_MONEY_IS_BACK` | Khoản này đã được ghi là không thành công và tiền đã trở lại ví người bán. Nếu bạn đã chuyển tiền, hãy giữ mã giao dịch và điều chỉnh ví để trừ lại số tiền này. | **stays open** with the typed reference, confirm is off | read again when it closes |
| `SELLER_BALANCE_SHORT` | as today | stays open | read again |
| `PERMISSION_DENIED` | Bạn không có quyền xử lý yêu cầu này. Không ai được tự xử lý yêu cầu rút tiền của mình; hãy nhờ một nhân viên khác. Nếu đã chuyển tiền, hãy đưa mã giao dịch cho người đó. | stays open with the typed reference or reason | not read |
| `PAYOUT_NOT_BOOKED`, refused, not found, audit or service down | as today | stays open | not read |
| no answer | as today: "Chưa nhận được kết quả. Vui lòng thử lại; gửi lại không xử lý hai lần." | stays open with the typed reference or reason | not read |

- A member without `payout.decide` is stopped by the action before a call, with the text of today. So `PERMISSION_DENIED` of `payment` nearly always means the own payout.
- The warnings about two transfers and about money that is back must not pass by as a toast, and reading the list at once would take the row, its dialog and the reference away. So both results are `stale`, and closing the dialog calls `router.refresh()`.
- After no answer the list is not read, for the same reason. The repeat is the same call, and `payment` answers it with `already_resolved`.

### Search

A form "Tìm theo mã giao dịch ngân hàng" with one field and "Tìm", drawn with `payout.view`.

- It is `<form action={action}>` of `useActionState(findPayoutsAction, …)`, as in `LoginForm.tsx`. React draws it as a POST, so the reference stays out of the address also before the scripts have loaded. A plain form with `onSubmit` would send a GET in that moment.
- The action checks `payout.view`, then `transferReferenceError`, then calls `findPayouts`.
- Result above the filter, under "Kết quả tìm": the table with the columns "search". More than 100 rows: "Chỉ hiện 100 yêu cầu đầu tiên.". None: "Không có yêu cầu rút tiền nào với mã giao dịch này.". Failure: "Chưa tải được kết quả. Vui lòng thử lại."
- After a decision in the result `PayoutRowControls` calls `onDone`, and the search runs again with the same reference. The list below is read again by the action.

## 6. Corrections

`AdjustmentDesk` is a provider around the whole page, like `GoodwillRefundForm`. It holds the one open form: target, key, values. Buttons below it call `open(target)`. So a row that goes away, or a read that fails, never drops an open form.

The key is `crypto.randomUUID()`, taken when the form opens and kept until success or until the form is closed.

| Opened by | Where | Target | Fields |
|---|---|---|---|
| "Sửa dòng này" | a line of `/admin/wallets` that has a `batchId` | `line` | direction, amount, further items, note. Shown: type, amount and batch of the line |
| "Điều chỉnh theo đối soát" | above the ledger of `/admin/wallets` | `wallet` | "Quy tắc đối soát" (the five of `reconciliationRule`), "Mã mục đối soát", direction, amount, further items, note |
| "Ghi nhận trả nợ" | a debt on `/admin/debts` and `/admin/wallets` | `repaid` | amount, "Mã giao dịch ngân hàng", note. Shown: the debt |
| "Xóa nợ" | the same | `written_off` | amount, note. Shown: the debt |

All buttons are drawn only with `wallet.adjust`. A batch is never typed: it comes from its line. The debt buttons stand in the wallet too, because the list of debts has no filter and a seller who repays is looked up by his wallet.

| Field | Check, in the form and again in the action | Text |
|---|---|---|
| direction | "Cộng vào ví" or "Trừ khỏi ví", none chosen before | Vui lòng chọn cộng hay trừ. |
| amount, "Số tiền (đồng)" | digits only, 1 to the largest safe integer. "1.000" and "-5" are refused and not read as 1 or 5 | Số tiền là số đồng nguyên, lớn hơn 0. |
| rule | one of the five | Vui lòng chọn quy tắc đối soát. |
| subject | `bookingIdError` | section 4 |
| further items | at most 20; each with a rule other than ORDER_ZERO and a subject; none twice and none equal to the item of the form | the texts of rule and subject at the row; Sai lệch này đã có trong biểu mẫu. |
| bank reference | `transferReferenceError` | section 4 |
| note, "Ghi chú (chỉ nhân viên đọc)" | 1 to 200 characters, trimmed | Vui lòng nhập ghi chú. / Ghi chú tối đa 200 ký tự. |

**Further items** are for one fault that shows under several rules. Legend "Sai lệch khác do cùng một lỗi (không bắt buộc)", with "Chỉ thêm khi điều chỉnh này sửa luôn sai lệch đó. Sai lệch không có ở đây vẫn được báo mỗi đêm."; "Thêm sai lệch" adds a row with rule and subject, "Bỏ sai lệch này" removes it. They go as `also_settles`. None is suggested: the page cannot read the open items.

The action also checks the key (`[A-Za-z0-9._:-]{1,64}`), the seller id, the batch with `bookingIdError`, that reason and target fit, that the two debt reasons have no further items, and that amount is above 0 for the two debt reasons. A wrong value: "Dữ liệu không hợp lệ; ví không thay đổi."

"Tiếp tục" leads to the confirmation, "Quay lại" back. Nothing is sent before it.

| Target | Title | Confirmation | Button |
|---|---|---|---|
| line | Điều chỉnh ví | "{Cộng/Trừ} {số tiền} {vào/khỏi} ví của người bán {id}, sửa bút toán {batch}?" | Xác nhận điều chỉnh |
| wallet | Điều chỉnh ví | "… , sửa sai lệch {quy tắc} {mã}?" | Xác nhận điều chỉnh |
| repaid | Ghi nhận trả nợ | "Người bán {id} đã chuyển khoản {số tiền} cho Agora với mã giao dịch {mã}?" | Xác nhận đã nhận tiền |
| written_off | Xóa nợ | "Agora xóa {số tiền} trong khoản nợ của người bán {id}?" | Xác nhận xóa nợ |

For a line also: "Nếu đối soát đang báo sai lệch của bút toán này, sai lệch đó được coi là đã sửa." With further items: "Các sai lệch cũng được coi là đã sửa:" and a list with `reconciliationRule` and subject of each.

Below each: "Người bán đọc được số tiền và lý do, không đọc được ghi chú. Bút toán không sửa hay xóa được."

| Answer | What staff see | Form |
|---|---|---|
| ok, no settled item | toast "Đã ghi điều chỉnh." | closes |
| ok, `already_booked`, no settled item | toast "Điều chỉnh này đã được ghi ở lần gửi trước." | closes |
| ok or `already_booked`, with settled items | the same sentence in the dialog, then "Đối soát hằng đêm sẽ không báo lại:" and a list with rule and subject of each item of the answer | shows only this and "Đóng" |
| each of the eight `ADJUSTMENT_*` | the text of the contract | back to the fields with the values |
| `PERMISSION_DENIED` | "Bạn không có quyền điều chỉnh ví này. Không ai được tự điều chỉnh ví của mình." | back to the fields |
| `INVALID_ARGUMENT` | "Dữ liệu không hợp lệ; ví không thay đổi." | back to the fields |
| service or audit down, timeout, no answer, a thrown action | "Chưa nhận được kết quả. Hãy bấm Gửi lại ngay trên biểu mẫu này để không ghi hai lần. Nếu đã đóng, hãy xem Điều chỉnh ví của người bán này trước khi ghi lại." | stays on the confirmation, locked: only "Gửi lại" and "Đóng" |

- Locked means that the repeat has the same key and the same content. Otherwise a correction that was booked and not answered would be refused as another one.
- The list of settled items is no toast: it can have 21 rows, and staff compare it with what they wanted to repair.
- After a clear refusal nothing was booked, so the same key may carry changed values.
- The action reads `/admin/wallets`, `/admin/debts`, `/admin/adjustments` and `/admin/payments` again after ok, `above_debt`, `already_made`, `reference_taken`, `payout_open` and no answer.

## 7. `/admin/debts`, `/admin/adjustments`, `/admin/wallets`

**`/admin/debts` "Nợ của người bán"**, `wallet.view`, `?cursor=`, oldest first, 20 rows.

| Column | Content |
|---|---|
| Người bán | id, link to the wallet |
| Đang nợ | `amount`; below it, when `openPayouts` is above 0: "Có yêu cầu rút tiền chưa xong ({số})", and with `payout.view` the links "Chờ duyệt" (`/admin/payouts?status=pending`) and "Cần chuyển tiền" (`?status=processing`), because the amount counts both states |
| Cao nhất | `peak` |
| Nguyên nhân | `sellerDebtCause`; the order id, a link with `order.view` |
| Từ | `openedAt` and "{tuổi}" |
| Thao tác | the two buttons, with `wallet.adjust` |

Empty: "Không có người bán nào đang nợ.". Failed: "Chưa tải được danh sách nợ." with "Thử lại" (`ReadFailure`), and not the empty text.

**`/admin/adjustments` "Điều chỉnh ví"**, `wallet.adjust`, `?seller=&cursor=`, newest first, 20 rows. A GET form "Mã người bán" with "Lọc", as on the wallet page. Columns: Thời gian, Người bán (link to the wallet), Số tiền (with its sign), Lý do (`adjustmentReason`), "Sửa cho" (the batch, or rule and subject, or "Khoản nợ"), Đơn hàng (link with `order.view`), Mã giao dịch, Ghi chú. An empty cell reads "—". The page has no form of its own and says: "Để ghi điều chỉnh, hãy mở ví của người bán." Empty: "Chưa có điều chỉnh nào.". Failed: "Chưa tải được danh sách điều chỉnh." with "Thử lại". Who entered a correction is not shown; the audit log has it.

**`/admin/wallets`**: the amounts as today. While the balance is below 0, below them: "Đang nợ {số} từ {ngày}: {nguyên nhân}." and the order; without `debt` in the answer "Đang nợ {số}. Chưa tải được lý do.". The ledger gets the column "Đơn hàng". With `wallet.adjust` also the buttons of section 6 and the link "Các điều chỉnh của ví này". The desk stands around the page with `key={seller}`.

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
| ok | "Người bán" (link with `wallet.view`), one row for each total with `walletTransactionType`, "Tỷ lệ hoa hồng" when it is above 0, "Trong đó trả bằng xu" when it is above 0, "Người bán thực nhận" = `net`; with entries "Tiền của đơn": "Hết giữ từ {thời gian}" or "Còn giữ vì đơn còn có thể trả hàng" |
| cash | "Người bán đã nhận {số} tiền mặt của đơn này. Khoản này không đi qua ví." and, when above 0, "Đã trả lại người mua {số} tiền mặt." |
| other sellers | with `otherSellerIds`: "Đơn này còn có bút toán của người bán khác:" and each id, a link to the wallet with `wallet.view`. Their amounts are not shown here, and the net is the one of this seller only |
| entries | the table "Bút toán của đơn": type, amount, status, time, reference; oldest first as sent |
| no entries | "Đơn này không có bút toán nào qua ví." |
| not found | "Đơn chưa được quyết toán." |
| failed | "Chưa tải được quyết toán. Vui lòng thử lại sau." |

Amounts keep `formatPrice`, the notation of all wallet rows (`undo-words`).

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
- **Typed reasons go.** See the contract, owner question Q1.
- **The list has one address field for the state.** "Unclaimed" is a view like the others, although the contract has a flag for it.
- **No claim on a payout before the transfer.** Two members can open the same dialog and each transfer. The second reference is refused with a warning. A "being paid by" mark would need a state that the plan does not have; today one person pays.
- **The statement asks for `payment.view` only**, as the contract says. A member with `payment.view` and without `wallet.view` now sees what the seller earned with this order.
- **The balance in PROCESSING is the one of the last read.** A refund between the read and the transfer is not seen. Asking again when the dialog opens would only make the gap smaller, and the seller is then in debt, as the contract says.
- **The buttons stay on the own payout.** `payment` refuses, and the text says who can go on. Hiding them would be a second place for the same rule.
- **Further items are typed and not picked.** A page with the open items of the nightly comparison is a non-goal; the runbook gives rule and subject.
- **The form of a correction never shows the balance after it.** That would be a calculation of the app.

## 12. Risks

| Risk | Answer |
|---|---|
| M7 changes `areas.ts` and its two tests | M8 adds lines in the block "Tài chính" only; the later merge keeps both |
| The rows of new refusals reach `main` before the texts | the order of the contract: 1, 8, 2, 3 |
| The e2e page objects hold the older buttons | change 9 takes the texts of section 5 |
| A subject of the nightly comparison is typed | the form takes no space and no other sign than the contract allows, so a pasted sentence or account line stops there; `payment` books only for a confirmed open item of this seller; the form keeps the values after the refusal |
| An item names a payout, a batch or a debt, and the form opens only from a wallet | the runbook of change 3 has the query that gives the seller |
| A member closes the form after a lost answer and starts again with a new key | the text says to read the corrections of this seller first, and the wallet links to them. `payment` also refuses the same batch, item or bank reference a second time; a write-off has only the limit of the debt |

## 13. Owner questions

None of its own. Q1 (fixed reasons), Q2 (money without an owner) and Q5 (the own payout) of the contract decide texts and the sixth view of this change.
