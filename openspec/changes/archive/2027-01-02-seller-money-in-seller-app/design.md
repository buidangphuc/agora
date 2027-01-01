# Tech design: seller-money-in-seller-app

`S` = `apps/seller/src`, `V` = `packages/web/contract/src/views`. Read on 2027-01-01 with `main` at `0b4efec27` merged. States, rights, events, notices and shared words are in [seller-money-contract/design.md](../seller-money-contract/design.md), called "the contract" here; it is right where the two differ. This change has no table, batch, event, notice, refusal or transaction of its own.

## 1. What the code does today

- `S/lib/gateway/payment.ts` `listLedgerEntries` asks for 30 lines and drops `next_cursor`. The page cuts these 30 into pages and writes their number in the title as if it were all.
- `getWalletBalance` and `listLedgerEntries` answer zeros and an empty list on a failure unless the caller passes `throwOnError`. Only the wallet page calls them, and it passes it.
- `S/features/seller/PayoutHistoryCard.tsx` shows a typed reason, only for REJECTED.
- `S/features/seller/OrderSettlementCard.tsx` draws the named sums of `GetOrderSettlement`. That call is NOT_FOUND for a cash order, for ever.
- `SellerPagination` has the mode `cursor`, which `/seller/orders` uses with `?cursor=&page=`.
- `notificationHref` leaves `/seller/wallet` as it is, so the links of the contract work. No test says so.

## 2. Hard constraints

- [ ] HC-1 (FE-0007): `page.tsx` reads, components draw from props, `domain/` is pure.
- [ ] HC-2 (FE-0010): only files under `S/lib/gateway` call the gateway.
- [ ] HC-3: words of a type, a status, a cause or a reason come from `V` through `labelOf`. The other texts stand in section 5.
- [ ] HC-4: components of the catalog only, no new colour.
- [ ] HC-5: no batch id or line id is taken apart. The order of a line is `order_id`.

## 3. Files

| File | What |
|---|---|
| `S/lib/gateway/payment.ts` | section 4; `getOrderSettlement`, `ViewOrderSettlement` and `throwOnError` go |
| new `S/features/seller/WalletDebtCard.tsx` | the debt |
| new `S/features/seller/WalletLedgerCard.tsx` | title, table, pages and failed state of the ledger; moved out of the page |
| new `S/features/seller/WalletEntryTable.tsx` | the table of lines for the ledger and the statement, `formatSignedAmount`, and `OrderLink` |
| `S/features/seller/PayoutHistoryCard.tsx`, `domain/payout.ts` | reason, transfer; `payoutReason` |
| new `S/features/seller/OrderStatementCard.tsx` | the statement and its skeleton; `OrderSettlementCard.tsx` and its test go |
| `S/app/seller/wallet/page.tsx` | one line for the debt card, one for the ledger card; the columns go. The block with "Có thể rút", "Đang giữ" and "Đang nợ" is not touched |
| `S/app/seller/orders/[id]/{page,loading}.tsx` | the new card in the place of the old one |
| `S/app/seller/notifications/page.tsx` | the description |

## 4. Types

```ts
export interface ViewWalletEntry { id: string; sellerId: string; type: WalletTransactionType; amount: number; status: WalletEntryStatus; createdAt: string; orderId: string }
export interface ViewWalletDebt { cause: SellerDebtCause; orderId: string; since: string }
export interface ViewWalletBalance { balance: number; withdrawable: number; held: number; debt: ViewWalletDebt | null }
export interface LedgerPage { entries: ViewWalletEntry[]; nextCursor: string }
export function getWalletBalance(sellerId: string): Promise<ViewWalletBalance>;
export function listLedgerEntries(sellerId: string, cursor: string): Promise<LedgerPage>;

export interface ViewPayout { id: string; amount: number; bankCode: string; status: PayoutStatusName; failure: PayoutFailure; rejectReason: PayoutRejectReason; createdAt: string; paidAt: string; transferCode: string }
export function listPayoutHistory(sellerId: string): Promise<ViewPayout[]>;

export interface ViewStatement {
  entries: ViewWalletEntry[];
  totals: { type: WalletTransactionType; amount: number }[];
  net: number;
  commissionRatePercent: number;
  xuCredited: number;
  releasedAt: string;
  cash: { received: number; givenBack: number } | null;
}
export type StatementRead = { status: "ok"; statement: ViewStatement } | { status: "none" } | { status: "unavailable" };
export function getOrderStatement(orderId: string): Promise<StatementRead>;
```

- The three wallet reads reject on any failure. The page uses `Promise.allSettled`, as today.
- `getOrderStatement` never rejects: NOT_FOUND is `none`, everything else, the limit of 2 s included, is `unavailable`. This is the form of `listOrderUndos`, and it keeps the page of an order, which M6 changes too, to one line for the read.
- A missing time is an empty text. Days are `formatDate`, in Vietnam time.
- `resolution_reason` is no longer read, so the removals can take it away.

## 5. Pages

Amounts keep `formatPrice` ("₫310.000"), the notation of wallet rows (`undo-words`); an amount below 0 is "-₫14.000".

### `/seller/wallet`

From top to bottom: the notice about the identity check, the amounts, **the debt**, the payout history, the ledger.

**Debt card**, `Alert` of type warning, `data-testid="wallet-debt"`, drawn only when the balance was read and is below 0:

| Part | Text |
|---|---|
| title | "Đang nợ {amount} từ {ngày}"; without `debt` "Đang nợ {amount}" |
| cause | "Lý do: {sellerDebtCause}." and, with an order, the link "Đơn #{8 characters}"; without `debt` "Chưa tải được lý do." |
| what next | "Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy liên hệ Agora." |

{amount} is the balance with its sign turned, never the peak. A `debt` beside a balance of 0 or more is not drawn.

A repayment or a write-off may cover a part of the debt. The card then stays with the smaller amount and the same day and cause, and the ledger has the line "Chuyển khoản để trả nợ" or "Agora xóa nợ". A repayment above the debt ends the card, and the rest is in the balance; the line has the whole amount. No text of the page says that a debt is gone; the card is only absent from a balance of 0.

| Balance read | Balance | `debt` | Page |
|---|---|---|---|
| failed | – | – | "Không tải được số dư ví." with "Thử lại"; no debt card, no amount, no payout button |
| ok | 0 or more | any | no debt card |
| ok | below 0 | set | the card with day and cause |
| ok | below 0 | unset | the card with "Chưa tải được lý do." |
| ok | below 0 | a cause that this build does not know | "Lý do: chưa rõ lý do." |

**Payout history**, newest first, 10 to a page by `?payouts=`, as today:

| Column | Content |
|---|---|
| Số tiền, Ngân hàng, Ngày yêu cầu | as today |
| Trạng thái | `Tag` with `payoutStatus`; for FAILED "Lý do: {payoutFailure}.", for REJECTED "Lý do: {payoutRejectReason}." |
| Chuyển khoản | `paidAt`, and below it "Mã chuyển khoản: {transferCode}"; "–" without `paidAt`, also when the payout has a code already |

| Status | Reason | Transfer |
|---|---|---|
| PENDING, PROCESSING, REJECTED | only REJECTED | "–" |
| COMPLETED | – | day and code |
| FAILED before the transfer | yes | "–" |
| FAILED, returned by the bank | "ngân hàng trả lại tiền sau khi chuyển" | day and code stay: the seller needs them to ask his bank |

PROCESSING reads "Đang xử lý". Nothing on the page says that money was transferred before `paid_at` is set.

**Ledger**, title "Lịch sử giao dịch" without a number. Columns "Loại", "Số tiền", "Trạng thái", "Ngày", "Đơn hàng": the link "Đơn #{8 characters}" to `/seller/orders/{id}`, or "–" when the line has no order.

- Address: `?cursor=&page=&payouts=`. `page` is only the number that is shown, and counts as 1 without a cursor. "Trang đầu" and "Trang sau" keep `payouts`, and the pages of the history keep `cursor` and `page`.
- Empty: "Chưa có giao dịch nào"; behind a cursor "Không còn giao dịch nào".
- Failed: "Không tải được lịch sử giao dịch." with "Thử lại". The link leads to the first page, so a cursor that the server refuses does not fail again.

### `/seller/orders/[id]`, card "Đối soát thanh toán"

`data-testid="order-statement-card"`, in the place of today. The parts of an `ok` answer, in this order:

| Part | When | Content |
|---|---|---|
| cash | `cash` is set | "Bạn đã nhận {received} tiền mặt của đơn này. Khoản này không đi qua ví." |
| cash back | `givenBack` above 0 | "Bạn đã trả lại người mua {givenBack} tiền mặt." |
| totals | there are entries | one row for each total in the order of the server: `walletTransactionType` and the amount with its sign. COMMISSION reads "Phí hoa hồng ({rate}%)", the rate in Vietnamese notation ("2,5"). After ORDER_SETTLEMENT without a COMMISSION the row stands with "₫0", as today |
| net | there are entries | "Thực nhận qua ví" |
| xu | `xuCredited` above 0 | "Khi bán, người mua đã trả {amount} của đơn này bằng xu." It speaks of the sale, because a refund does not lower `xuCredited` |
| hold | `net` above 0 | with `releasedAt` "Tiền của đơn này không còn bị giữ từ {ngày}.", else "Tiền của đơn này trong ví còn đang bị giữ." |
| entries | there are entries | the table "Bút toán của đơn": "Loại", "Số tiền", "Trạng thái", "Ngày"; oldest first, as sent |
| no entries | none | "Đơn này không có bút toán nào qua ví." |

| Read | Card |
|---|---|
| `none` | "Đơn chưa được đối soát vào ví", no amount |
| `unavailable` | `Alert` "Chưa tải được đối soát thanh toán" with "Thử lại", no amount |

The statement is of one seller, the one who is logged in. `other_seller_ids` is for staff and is not read.

A sale that was booked for the wrong seller, step by step:

| Who | Before the corrections | After both |
|---|---|---|
| the seller of the order | `none`: "Đơn chưa được đối soát vào ví" | one row "Agora sửa bút toán" and the net; no commission row, because he has no ORDER_SETTLEMENT |
| the wrong seller | his wallet has the lines of the sale; their link leads to "not found", because the order is not his | the same, and the line "Agora sửa bút toán" |

### `/seller/notifications`

Description: "Đơn hàng, khoản hoàn, ví và tin nhắn của shop."

### Small screens and accessibility

Tables scroll inside their card, as today. The transfer code of 15 characters breaks inside its cell. Each link names its order, so links do not all read the same. The skeletons keep the height of the cards: the one of the statement stands in `OrderStatementCard.tsx`.

## 6. Queries

The app adds no query. The reads are `GetWalletBalance`, `ListLedgerEntries` (cursor of the server, 20 lines), `ListPayoutHistory`, `GetOrderStatement`; their indexes are in the contract. The cursor of the ledger is a position: a line that is booked while the seller turns the page shows the last line once more. No line is skipped, because lines are only added at the top.

## 7. Invariants and tests

- INV-1: a failed read draws no amount and no empty text. `wallet.test.tsx`, `OrderStatementCard.test.tsx`.
- INV-2: the ledger and the statement draw a line with the same component. `WalletEntryTable` is the only file with these columns.
- INV-3: every `PayoutStatus`, `PayoutFailure` and `PayoutRejectReason` has a text. `domain/payout.test.ts` walks the enums.
- INV-4: nothing under `S` names `GetOrderSettlement` or `resolutionReason`. Task 5.2.

`page.test.tsx` `shows the debt of a negative balance` and `shows what can be paid out and what is held`, and `accounts.test.tsx` `disables payout at zero balance`, keep their names: other main requirements name them.

## 8. Decisions

- **"Đang nợ" stays beside the amounts and the card repeats the figure.** The requirement that asks for it stays for M7, which also edits these lines. The card is the explanation.
- **The older texts "Không tải được …" of the wallet stay.** They say that the read failed. Only the card that is rewritten takes "Chưa tải được".
- **No number in the title of the ledger.** The pages do not need it, and a number of loaded lines was wrong.
- **"Thực nhận qua ví" and not "Thực nhận".** For a cash order the net is not what the seller received.
- **Only types that occur have a row, and the commission of a sale.** The other rows of today with "₫0" go: the statement is the list of what happened. A sale without a commission still says so, as the main requirement asks.
- **The hold names no reason.** M7 adds disputes to the reasons, and the sentence under the amounts of the wallet tells them.
- **The transfer code is on the page and in no notice.** Decided in the contract. It is shown only after the transfer: before that the seller would look for it in vain.
- **The page of an order stays closed to a seller who only has a wrong booking of it.** `payment` would give him his lines, but the page also shows the buyer and the goods. His wallet has the same lines, and the notice about the correction opens the wallet. The app cannot tell such a line from another one, so the link stays.

## 9. Risks

- M7 and M8 both extend the mocks of the balance in four tests. Whoever merges second adds the field of the other; `tsc` finds each place.
- M6 and M8 both change the page of an order. M8 touches the lines of the settlement only.

## Owner questions

None of its own.
