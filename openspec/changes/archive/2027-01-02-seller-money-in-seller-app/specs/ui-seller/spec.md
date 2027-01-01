## MODIFIED Requirements

### Requirement: The seller order page shows the settlement breakdown

`/seller/orders/[id]` SHALL show a card "Đối soát thanh toán" with the statement of the order, using only the values of
`PaymentService.GetOrderStatement`: one row for each total with its Vietnamese label and its sign, the commission with its rate, as "₫0" when a sale had none,
the net "Thực nhận qua ví", the part that the buyer paid with xu when it is not 0, whether the money of the order is still
held while the net is above 0, and then each line, oldest first. For a cash order the card SHALL say how much cash the
seller received, and how much of it is known to be given back, and that it did not go through the wallet. Amounts SHALL be formatted as
integer VND, and the app SHALL NOT add them up. The page SHALL request the statement only after the existing ownership check passes. For an
order that `payment` has nothing about, the card SHALL say that it has not settled. A failed call SHALL say that the statement could not be loaded, SHALL show no amount, and SHALL
affect only the card.

#### Scenario: Breakdown of a settled order

- **WHEN** the owning seller opens `/seller/orders/[id]` of an order paid online with items_subtotal 300 000,
  shipping 30 000 and shop voucher 20 000 (credited 310 000, commission 14 000 at 500 bps) that was released on 5/1/2027
- **THEN** the card shows "Thanh toán đơn hàng" "₫310.000", "Phí hoa hồng (5%)" "-₫14.000", "Thực nhận qua ví" "₫296.000" and
  "Tiền của đơn này không còn bị giữ từ 5/1/2027.", and the table "Bút toán của đơn" has the two lines
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestTheSellerReadsTheStatement`; `edge/gateway/internal/edge/seller_money_test.go` `TestTheStatementReachesPaymentWithTheCaller`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the statement of an order with a limit of 2 s`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows the totals, the net and the lines of an order`; `apps/seller/src/lib/gateway/payment.contract.test.ts` `getOrderStatement reads a generated GetOrderStatementResponse`

#### Scenario: Breakdown after a partial refund

- **WHEN** the owning seller opens the order page after a 40% partial return refund has been booked
  (commission returned 5 600, refund 124 000)
- **THEN** the card shows "Hoàn phí hoa hồng" "₫5.600", "Hoàn tiền cho người mua" "-₫124.000" and the net "₫177.600", equal to
  the `net` of the answer
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestTheStatementOfTheWorkedOrder`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows what a partial refund took and gave back`

#### Scenario: Zero commission is shown, not hidden

- **WHEN** the answer has the credit of a sale, no COMMISSION among its totals and commission_rate_bps 0
- **THEN** the card shows "Phí hoa hồng (0%)" with "₫0" and a net equal to the credit
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows a sale without a commission with 0% and a zero amount`

#### Scenario: Seller wallet: A cash order says what the seller has in hand

- **WHEN** the seller opens a completed cash order of 500 000 without xu and voucher, and one of which 100 000 was given back in cash
- **THEN** the first card says "Bạn đã nhận ₫500.000 tiền mặt của đơn này. Khoản này không đi qua ví." and "Đơn này không có bút toán nào qua ví.", without a net, the second also says "Bạn đã trả lại người mua ₫100.000 tiền mặt.", and neither says "Đơn chưa được đối soát vào ví"
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheCashOfAnOrderStandsBesideItsLines`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `says what the seller of a cash order has in hand`

#### Scenario: Seller wallet: A cash order with xu has both

- **WHEN** the seller opens a completed cash order for which Agora credited a part that the buyer paid with xu
- **THEN** the card has the sentence about the cash, the row "Agora trả phần xu và mã giảm giá sàn", the net of the wallet alone, and the part paid with xu
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestACashOrderWithXuAndVoucherHasLinesAndCash`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `keeps the cash out of the net of the wallet`

#### Scenario: Seller wallet: The card says whether the money is held

- **WHEN** the seller opens an order with a net above 0 that is not released, one that is, and one that was refunded as a whole
- **THEN** the first says "Tiền của đơn này trong ví còn đang bị giữ.", the second that it is no longer held and since which day, and the third neither
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheStatementSaysWhenTheOrderWasReleased`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `says whether the money of the order is held`

#### Scenario: Seller wallet: An order that was booked for the wrong seller shows its correction

- **WHEN** the sale of an order was booked for another seller, and the owning seller opens the order after Agora credited him 296 000 by a correction
- **THEN** the card has the one row "Agora sửa bút toán" "₫296.000" and the same net, no row for a commission, and nothing about the other seller
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows an order that has only a correction`

#### Scenario: Unsettled order shows the not-settled state

- **WHEN** the owning seller opens the page of an order that is paid and not credited yet, whose `GetOrderStatement` returns NOT_FOUND
- **THEN** the card shows "Đơn chưa được đối soát vào ví" and no amount rows, and the rest of the order page renders
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `says that an order has not settled and shows no amount`

#### Scenario: Settlement service failure degrades only the card

- **WHEN** `GetOrderStatement` fails with UNAVAILABLE or exceeds the 2 s timeout while the order itself loads
- **THEN** the card shows an error alert "Chưa tải được đối soát thanh toán" with a "Thử lại" link and no amount, the order items,
  totals and tabs still render, and the page responds 200
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `a failed statement degrades only the card`; `apps/seller/src/lib/gateway/payment.test.ts` `a statement that fails or takes too long is unavailable`

#### Scenario: Another seller's order is not found and nothing is fetched

- **WHEN** a seller opens `/seller/orders/[id]` of an order that belongs to a different seller
- **THEN** the response is the not-found page and no `GetOrderStatement` call is made
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `another seller's order is not found and nothing is fetched`, `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestWhoReadsAStatement`

#### Scenario: Guest cannot see the breakdown

- **WHEN** a visitor without a session requests `/seller/orders/[id]`
- **THEN** the visitor is redirected to login and the response contains no settlement amounts
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `[Param-less layout uses the x-pathname header] uses x-pathname header`

#### Scenario: Large amounts keep integer precision

- **WHEN** the response holds a credit of 9 007 199 254 740 000 (below 2^53) and a commission of -450 359 962 737 000
- **THEN** the card renders both exactly as formatted integer VND with no fractional digit
- **VERIFIED BY**: `apps/seller/src/lib/gateway/payment.test.ts` `maps int64 amounts of a statement without rounding`

#### Scenario: Balanced ledger: The rows add up to the net

- **WHEN** the seller opens an order with a platform voucher after a goodwill refund that Agora bears
- **THEN** the card has the rows "Thu hồi hỗ trợ mã giảm giá sàn" and "Agora bù khoản hoàn", and all rows add up to the net
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `adds up to the net with a voucher part and a compensation`

### Requirement: The wallet ledger shows Vietnamese type labels

The `/seller/wallet` ledger Table SHALL show every line of the wallet, newest first, 20 to a page, with the cursor of
`ListLedgerEntries`, and SHALL NOT end before the last line. A line about an order SHALL link to that order; a line without one SHALL have no link. The Table SHALL show a Vietnamese label for each wallet transaction type: ORDER_SETTLEMENT
"Thanh toán đơn hàng", PAYOUT "Rút tiền", REFUND_DEDUCTION "Hoàn tiền cho người mua", COMMISSION "Phí hoa hồng",
COMMISSION_REVERSAL "Hoàn phí hoa hồng", SUBSCRIPTION_FEE "Phí gói người bán", AD_SPEND "Chi phí quảng cáo",
PLATFORM_VOUCHER_CLAWBACK "Thu hồi hỗ trợ mã giảm giá sàn", COMPENSATION "Agora bù khoản hoàn", ADJUSTMENT "Agora sửa bút toán", DEBT_REPAID "Chuyển khoản để trả nợ", DEBT_WRITTEN_OFF "Agora xóa nợ". The status SHALL read "Đang xử lý", "Hoàn tất", "Bị từ chối" or "Không thành công". A type or
status that this build does not know SHALL be shown as "Không xác định".

#### Scenario: Commission rows are labelled

- **WHEN** the seller opens `/seller/wallet` after an order settled with commission 14 000
- **THEN** the ledger shows a row "Thanh toán đơn hàng" and a row "Phí hoa hồng" with amount "-₫14.000", and the text
  "COMMISSION" appears in no cell
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger rows show Vietnamese types and statuses`

#### Scenario: Seller wallet: The ledger goes on after its first page

- **WHEN** a seller with 45 lines opens the wallet on the second page of the payout history and presses "Trang sau" of the ledger twice
- **THEN** the pages have 20, 20 and 5 lines, each page asks with the cursor of the one before, the last has no "Trang sau", "Trang đầu" leads to the first, and the payout history stays on its second page
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `the ledger goes on with the cursor of the server`

#### Scenario: Seller wallet: A line leads to its order

- **WHEN** the ledger has a refund of an order, a correction of an order, a payout and a repayment
- **THEN** the first two link to `/seller/orders/<order>` and name the order, and the other two have no link
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `a line links to its order`; `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestALineNamesItsBatchAndItsOrder`

#### Scenario: Every known type has a label

- **WHEN** the label function receives each named value of `WalletTransactionType` and of `WalletEntryStatus`
- **THEN** it returns a Vietnamese label of its own for each
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `has its own Vietnamese label for every value of the contract`

#### Scenario: Unknown or empty type falls back

- **WHEN** a ledger entry has a type or status that this build does not know, or none
- **THEN** the cell shows "Không xác định" and the page does not error
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Ledger load failure keeps the existing error state

- **WHEN** `ListLedgerEntries` fails while the wallet page loads, or refuses the cursor in the address
- **THEN** the page shows "Không tải được lịch sử giao dịch" with "Thử lại", which leads to the first page, says nowhere that there are no lines, and no label is rendered from stale data
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger error keeps the retry state`

#### Scenario: Guest cannot see the ledger

- **WHEN** a visitor without a session requests `/seller/wallet`
- **THEN** the visitor is redirected to login and the response contains no ledger rows
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `guest is redirected to login`

### Requirement: The wallet shows the payout history

`/seller/wallet` SHALL list the seller's payouts from `ListPayoutHistory`, newest first, with the amount, the bank, the request date and the status in Vietnamese ("Đang chờ", "Đang xử lý", "Đã chuyển tiền", "Không thành công", "Bị từ chối"). A rejected and a failed payout SHALL show the reason in the words of its code. A payout that was transferred SHALL show the day of the transfer and the transfer code, also when the bank returned the money later; no other payout, an approved one with a code included, SHALL show them or say that money was transferred. The page SHALL NOT show the account number. A failure to load the history SHALL show an `Alert` and SHALL NOT hide the balance or the ledger.

#### Scenario: Seller payout: The history shows the status and the reject reason
- **WHEN** a seller with a completed payout and a payout rejected with the reason WRONG_ACCOUNT opens the wallet
- **THEN** the history shows both rows, the second with "Bị từ chối" and "Lý do: thông tin tài khoản nhận tiền chưa đúng."
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `lists the payouts with their status and reject reason`

#### Scenario: Seller wallet: A paid payout names its day and its code
- **WHEN** the history has a payout that waits, one in PROCESSING with a transfer code and one that was transferred on 6/1/2027 with the code "AGR0TEST0TEST01"
- **THEN** only the third shows "6/1/2027" as the day of the transfer and "Mã chuyển khoản: AGR0TEST0TEST01", and the second reads "Đang xử lý"
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `names the day and the code of a transfer only after it was made`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the reasons and the transfer of a payout and drops the account details`

#### Scenario: Seller wallet: A failed payout says why
- **WHEN** one payout failed with NAME_MISMATCH and another was returned by the bank after its transfer
- **THEN** both read "Không thành công" with their own reason, and only the second still shows the day and the transfer code
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `says why a payout failed`; `apps/seller/src/features/seller/domain/payout.test.ts` `has a reason in words for every code`

#### Scenario: Seller payout: A failed history leaves the wallet usable
- **WHEN** `ListPayoutHistory` fails
- **THEN** the page shows an error for the history and still shows the balance and the ledger
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `a failed payout history leaves the balance and the ledger visible`

## ADDED Requirements

### Requirement: The wallet explains a debt

While the balance of the seller is below 0, `/seller/wallet` SHALL show a card with the debt, the day on which it opened, its cause in words, a link to the order when the cause has one, and that the next sales will cover it. The amount SHALL be the balance and never the highest debt. After a repayment or a write-off of a part the card SHALL stay with the rest, and no text SHALL say that the debt is gone. When the answer has no cause, the card SHALL keep the amount and SHALL say that the reason could not be loaded. With a balance of 0 or more there SHALL be no card. When the balance cannot be read, the page SHALL say so and SHALL NOT say or suggest that there is no debt. A notice about the wallet SHALL open this page, and the description of the inbox SHALL name the wallet.

#### Scenario: Seller wallet: A debt names its cause and its order
- **WHEN** a seller has a balance of -199000 since 3/1/2027 because of the refund of an order
- **THEN** the card says "Đang nợ ₫199.000 từ 3/1/2027", "Lý do: khoản hoàn cho người mua." with a link to the order, and "Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy liên hệ Agora."
- **VERIFIED BY**: `apps/seller/src/features/seller/WalletDebtCard.test.tsx` `names the debt, its day, its cause and its order`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the debt of a wallet`

#### Scenario: Seller wallet: A debt without its cause keeps its amount
- **WHEN** the balance is -199000 and the answer has no debt, and in another case a cause that this build does not know and no order
- **THEN** the first card says "Đang nợ ₫199.000" and "Chưa tải được lý do.", and the second "Lý do: chưa rõ lý do." without a link
- **VERIFIED BY**: `apps/seller/src/features/seller/WalletDebtCard.test.tsx` `keeps the amount when the cause is missing`

#### Scenario: Seller wallet: A part that is written off leaves the card
- **WHEN** Agora writes off 5000 of a debt of 20000
- **THEN** the card says "Đang nợ ₫15.000" with the same day and cause, and the ledger has the line "Agora xóa nợ" with "₫5.000"
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `keeps the debt card after a part was written off`

#### Scenario: Seller wallet: No debt, no card
- **WHEN** the balance is 0, or above 0
- **THEN** the page has no card about a debt
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `shows no debt card from a balance of 0`

#### Scenario: Seller wallet: A balance that was not read is not "no debt"
- **WHEN** `GetWalletBalance` fails and the other reads succeed
- **THEN** the page says "Không tải được số dư ví." with "Thử lại", shows no amount for it, no debt card and no payout button, and the payout history and the ledger stay
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `a failed balance does not read as no debt`

#### Scenario: Seller wallet: A notice about the wallet opens it
- **WHEN** the seller opens the inbox and follows a notice with the link `/seller/wallet`
- **THEN** the description of the inbox names the wallet, and the link is the wallet page of the seller app
- **VERIFIED BY**: `apps/seller/src/app/notificationLinks.contract.test.ts` `the notification link %s opens the page %s`; `apps/seller/src/app/seller/notifications/page.test.tsx` `names the wallet in its description`

#### Scenario: Seller wallet: Nobody reads the debt of another seller
- **WHEN** a seller opens `/seller/wallet?seller=<another seller>`, and a guest opens the page
- **THEN** every read names the id of the session, and the guest is redirected to login before any read
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `reads only the wallet of the session`, `apps/seller/src/app/seller/wallet/wallet.test.tsx` `guest is redirected to login`; `contexts/payment/payment/internal/rpc/debts_test.go` `TestDebtsNeedWalletView`
