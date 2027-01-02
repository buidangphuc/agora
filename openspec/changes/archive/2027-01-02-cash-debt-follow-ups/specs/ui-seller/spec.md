## MODIFIED Requirements

### Requirement: The seller order page shows the settlement breakdown

`/seller/orders/[id]` SHALL show a card "Đối soát thanh toán" with the statement of the order, using only the values of
`PaymentService.GetOrderStatement`: one row for each total with its Vietnamese label and its sign, the commission with its rate, as "₫0" when a sale had none,
the net "Thực nhận qua ví", the part that the buyer paid with xu when it is not 0, whether the money of the order is still
held while the net is above 0, and then each line, oldest first. For a released order the card SHALL say that the hold of the order has ended and point to the wallet, and SHALL NOT say that the money is no longer held, because a cash debt holds money of any order. For a cash order the card SHALL say how much cash the
seller received, and how much of it is known to be given back, and that it did not go through the wallet. Amounts SHALL be formatted as
integer VND, and the app SHALL NOT add them up. The page SHALL request the statement only after the existing ownership check passes. For an
order that `payment` has nothing about, the card SHALL say that it has not settled. A failed call SHALL say that the statement could not be loaded, SHALL show no amount, and SHALL
affect only the card.

#### Scenario: Breakdown of a settled order

- **WHEN** the owning seller opens `/seller/orders/[id]` of an order paid online with items_subtotal 300 000,
  shipping 30 000 and shop voucher 20 000 (credited 310 000, commission 14 000 at 500 bps) that was released on 5/1/2027
- **THEN** the card shows "Thanh toán đơn hàng" "₫310.000", "Phí hoa hồng (5%)" "-₫14.000", "Thực nhận qua ví" "₫296.000" and
  "Tiền của đơn này đã hết thời gian giữ từ 5/1/2027. Xem số tiền còn bị giữ ở trang ví.", and the table "Bút toán của đơn" has the two lines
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
- **THEN** the first says "Tiền của đơn này trong ví còn đang bị giữ.", the second that its hold has ended, since which day, and where to see what is still held, and the third neither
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
