## MODIFIED Requirements

### Requirement: The seller order page shows the settlement breakdown

`/seller/orders/[id]` SHALL show, for an order that has settled into the seller's wallet, a "Đối soát thanh toán" card
with the amount credited, the commission and its rate, the commission returned by refunds, the refunds deducted,
the xu and the platform voucher part taken back and the compensation by Agora, each of the last three only when it is not 0, and
the net, each formatted as integer VND, using only the values returned by `PaymentService.GetOrderSettlement`. The
page SHALL request the settlement only after the existing ownership check passes. For an order that has not settled
the card SHALL say so, and a failed settlement call SHALL affect only the card.

#### Scenario: Breakdown of a settled order

- **WHEN** the owning seller opens `/seller/orders/[id]` of an order paid online with items_subtotal 300 000,
  shipping 30 000 and shop voucher 20 000 (credited 310 000, commission 14 000 at 500 bps)
- **THEN** the card shows "₫310.000" as credited, "₫14.000" as commission labelled "5%", "₫296.000" as net, and
  commission returned and refunds deducted as "₫0"
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_SellerReadsTheBreakdownOfASettledOrder`; `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestCommissionSettlement_BooksFivePercentOnSubtotalMinusShopVoucher`; `edge/gateway/internal/edge/payment_settlement_test.go` `TestGetOrderSettlementForwardsSellerReadAndBreakdown`; `apps/seller/src/lib/gateway/payment.test.ts` `Breakdown of a settled order: maps amounts and rate bps to percent, 2 s timeout`; `apps/seller/src/features/seller/OrderSettlementCard.test.tsx` `Breakdown of a settled order: renders credited, commission with rate, net and zero refunds`; `apps/seller/src/lib/gateway/payment.contract.test.ts` `getOrderSettlement reads a generated GetOrderSettlementResponse`

#### Scenario: Breakdown after a partial refund

- **WHEN** the owning seller opens the order page after a 40% partial return refund has been paid
  (commission_reversed 5 600, refund_deducted 124 000)
- **THEN** the card shows commission returned "₫5.600", refunds deducted "₫124.000" and net "₫177.600", equal to
  the response `net`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_BreakdownReflectsAPartialRefund`; `contexts/payment/payment/internal/store/commission_settlement_test.go` `TestReversal_PartialRefundReturnsProportionOfCommission`; `apps/seller/src/features/seller/OrderSettlementCard.test.tsx` `Breakdown after a partial refund: renders commission returned, refunds deducted and net`

#### Scenario: Zero commission is shown, not hidden

- **WHEN** the response has commission 0 and commission_rate_bps 0 (an order settled before commission existed)
- **THEN** the card shows commission "₫0" with rate "0%" and net equal to credited
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderSettlementCard.test.tsx` `Zero commission is shown, not hidden: renders 0% and a zero amount`

#### Scenario: Unsettled order shows the not-settled state

- **WHEN** the owning seller opens the page of a cash-on-delivery order, whose `GetOrderSettlement` returns NOT_FOUND
- **THEN** the card shows "Đơn chưa được đối soát vào ví" and no amount rows, and the rest of the order page renders
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderSettlementCard.test.tsx` `Unsettled order shows the not-settled state: message and no amount rows`, `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_UnsettledOrderIsNotFound`

#### Scenario: Settlement service failure degrades only the card

- **WHEN** `GetOrderSettlement` fails with UNAVAILABLE or exceeds the 2 s timeout while the order itself loads
- **THEN** the card shows an error alert "Không tải được đối soát thanh toán" with a "Thử lại" link, the order items,
  totals and tabs still render, and the page responds 200
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `settlement error degrades only the card`

#### Scenario: Another seller's order is not found and nothing is fetched

- **WHEN** a seller opens `/seller/orders/[id]` of an order that belongs to a different seller
- **THEN** the response is the not-found page and no `GetOrderSettlement` call is made
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `another seller's order is not found and nothing is fetched`, `contexts/payment/payment/internal/rpc/get_order_settlement_test.go` `TestGetOrderSettlement_AnotherSellerAndABuyerGetNotFound`

#### Scenario: Guest cannot see the breakdown

- **WHEN** a visitor without a session requests `/seller/orders/[id]`
- **THEN** the visitor is redirected to login and the response contains no settlement amounts
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `[Param-less layout uses the x-pathname header] uses x-pathname header`

#### Scenario: Large amounts keep integer precision

- **WHEN** the response holds credited 9 007 199 254 740 000 (below 2^53) and commission 450 359 962 737 000
- **THEN** the card renders both exactly as formatted integer VND with no fractional digit
- **VERIFIED BY**: `apps/seller/src/lib/gateway/payment.test.ts` `maps int64 settlement amounts without rounding`

#### Scenario: Balanced ledger: The rows add up to the net

- **WHEN** the seller opens an order with a platform voucher after a goodwill refund that Agora bears
- **THEN** the card has the rows "Thu hồi hỗ trợ mã giảm giá sàn" and "Agora bù khoản hoàn", and all rows add up to the net
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderSettlementCard.test.tsx` `adds up to the net with a voucher part and a compensation`

### Requirement: The wallet ledger shows Vietnamese type labels

The `/seller/wallet` ledger Table SHALL show a Vietnamese label for each wallet transaction type: ORDER_SETTLEMENT
"Thanh toán đơn hàng", PAYOUT "Rút tiền", REFUND_DEDUCTION "Hoàn tiền cho người mua", COMMISSION "Phí hoa hồng",
COMMISSION_REVERSAL "Hoàn phí hoa hồng", SUBSCRIPTION_FEE "Phí gói người bán", AD_SPEND "Chi phí quảng cáo",
PLATFORM_VOUCHER_CLAWBACK "Thu hồi hỗ trợ mã giảm giá sàn", COMPENSATION "Agora bù khoản hoàn". The status SHALL read "Đang xử lý", "Hoàn tất" or "Bị từ chối". A type or
status that this build does not know SHALL be shown as "Không xác định".

#### Scenario: Commission rows are labelled

- **WHEN** the seller opens `/seller/wallet` after an order settled with commission 14 000
- **THEN** the ledger shows a row "Thanh toán đơn hàng" and a row "Phí hoa hồng" with amount "-₫14.000", and the text
  "COMMISSION" appears in no cell
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger rows show Vietnamese types and statuses`

#### Scenario: Every known type has a label

- **WHEN** the label function receives each named value of `WalletTransactionType` and of `WalletEntryStatus`
- **THEN** it returns a Vietnamese label of its own for each
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `has its own Vietnamese label for every value of the contract`

#### Scenario: Unknown or empty type falls back

- **WHEN** a ledger entry has a type or status that this build does not know, or none
- **THEN** the cell shows "Không xác định" and the page does not error
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Ledger load failure keeps the existing error state

- **WHEN** `ListLedgerEntries` fails while the wallet page loads
- **THEN** the page shows "Không tải được lịch sử giao dịch" with "Thử lại" and no label is rendered from stale data
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger error keeps the retry state`

#### Scenario: Guest cannot see the ledger

- **WHEN** a visitor without a session requests `/seller/wallet`
- **THEN** the visitor is redirected to login and the response contains no ledger rows
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `guest is redirected to login`
