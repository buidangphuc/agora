## MODIFIED Requirements

### Requirement: The seller ads page lists campaigns from the service

`/seller/ads` SHALL list the signed-in seller's ad campaigns from `SponsoredService.ListMyAdCampaigns`, 20 per page
with the page in the URL, each row showing the listing title, bid, budget, spent, remaining budget, impressions,
paid clicks, free clicks and a status label, all money as integer VND. The list SHALL survive a reload and SHALL include a campaign
immediately after it is created. A failed list call SHALL affect only the list.

#### Scenario: Campaigns persist after reload

- **WHEN** a seller who created a campaign with budget 50 000 and bid 1 000 reloads `/seller/ads`
- **THEN** the table shows one row with "1.000đ" bid, "50.000đ" budget, "0đ" spent, "50.000đ" remaining, 0 impressions, 0 paid clicks, 0 free clicks and "Đang chạy"
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestListMyAdCampaignsReturnsOwnNewestFirstWithCounters`; `apps/seller/src/lib/gateway/promotion.contract.test.ts` `listMyAdCampaigns reads a generated ListMyAdCampaignsResponse`; `apps/seller/src/features/seller/AdCampaignTable.columns.test.tsx` `shows every money column and counter`

#### Scenario: Spend and counters come from the service

- **WHEN** a buyer's click has charged the campaign once at bid 1 000 and the seller opens `/seller/ads`
- **THEN** the row shows "1.000đ" spent, "49.000đ" remaining, 1 paid click and at least 1 impression
- **VERIFIED BY**: `contexts/growth/promotion/internal/sponsored/sponsored_click_test.go` `TestRecordClickChargesBidOnce`; `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestListMyAdCampaignsReturnsOwnNewestFirstWithCounters`; `apps/seller/src/lib/gateway/promotion.contract.test.ts` `listMyAdCampaigns reads a generated ListMyAdCampaignsResponse`; `apps/seller/src/features/seller/AdCampaignTable.columns.test.tsx` `shows every money column and counter`

#### Scenario: Seller with no campaign sees an empty state

- **WHEN** a seller with no campaigns opens `/seller/ads`
- **THEN** the table shows "Chưa có chiến dịch nào" and the create form is still rendered
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `renders empty state`

#### Scenario: Campaigns are paged at 20

- **WHEN** a seller has 21 campaigns and opens `/seller/ads` and then `/seller/ads?page=2`
- **THEN** the first page shows 20 rows and the second shows 1 row
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `pages campaigns at 20`

#### Scenario: List failure degrades only the list

- **WHEN** `ListMyAdCampaigns` fails with UNAVAILABLE or exceeds the 2 s timeout
- **THEN** the list shows an error alert "Không tải được chiến dịch" with a "Thử lại" link, the create form renders, and the page responds 200
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `list error degrades only the list`

#### Scenario: Guest and non-seller are not authorized to open the page

- **WHEN** an unauthenticated guest (401) opens `/seller/ads`, and separately a signed-in buyer without `listing.write` opens it
- **THEN** the guest is redirected to the login page with `/seller/ads` as the return path, the buyer sees no campaign data, and no `ListMyAdCampaigns` call is made for either
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `non-seller without listing.write sees no data and no list call is made`, `apps/seller/src/app/seller/layout.test.tsx` `uses x-pathname header`

### Requirement: A seller can pause and resume a campaign

Each campaign row SHALL offer "Tạm dừng" when the status is ACTIVE and "Tiếp tục" when it is PAUSED, calling
`PauseAdCampaign` or `ResumeAdCampaign` through a Server Action that returns `{ ok, error?, data? }`, shows a
pending state, is disabled while pending, toasts the outcome and refreshes the row from the service response. A
campaign in `PAUSED_BUDGET` SHALL show "Hết ngân sách" with the resume button disabled, and an ENDED campaign
SHALL show no action. A campaign of another seller SHALL NOT be actionable: the service returns NOT_FOUND and the
UI reports "Không tìm thấy chiến dịch.".

#### Scenario: Pause an active campaign

- **WHEN** the seller activates "Tạm dừng" on an ACTIVE campaign
- **THEN** the row status becomes "Tạm dừng" and the button becomes "Tiếp tục", still so after reload, and the campaign is no longer served to buyers
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_ads_ui.feature` `Pause an active campaign`

#### Scenario: Resume a paused campaign

- **WHEN** the seller activates "Tiếp tục" on a PAUSED campaign whose remaining budget is at least its bid
- **THEN** the row status becomes "Đang chạy" and the button becomes "Tạm dừng", still so after reload
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_ads_ui.feature` `Pause an active campaign`

#### Scenario: Budget-exhausted campaign cannot resume

- **WHEN** a campaign has spent so that remaining budget (400đ) is below its bid (500đ or more) and the seller opens `/seller/ads`
- **THEN** the row shows "Hết ngân sách" and the resume button is disabled, and if the action is still forced the error toast reads "Ngân sách còn lại thấp hơn giá thầu, không thể tiếp tục chạy." and the status is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `resume maps FAILED_PRECONDITION to the budget message`

#### Scenario: Ended campaign has no action

- **WHEN** a campaign has status ENDED
- **THEN** its row shows "Đã kết thúc" and neither "Tạm dừng" nor "Tiếp tục" is rendered
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `ended row has no action`

#### Scenario: Double click issues one call

- **WHEN** the seller double-clicks "Tạm dừng"
- **THEN** the button is disabled after the first click and exactly one `PauseAdCampaign` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `double click pauses once`

#### Scenario: Another seller's campaign is not found

- **WHEN** seller B submits Pause or Resume with the id of seller A's campaign
- **THEN** the action returns `ok: false` with "Không tìm thấy chiến dịch.", A's campaign is unchanged, and B's list does not contain it
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestPauseAdCampaignOtherSellerNotFound`, `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestResumeAdCampaignOtherSellerNotFound`

### Requirement: The campaign form enforces the minimum bid

The create form and `createAdCampaignAction` SHALL reject a per-click bid below 500 VND, and a budget below the
bid, with a field error and without calling the service from the client path; a bid of exactly 500 VND SHALL be
accepted. Server INVALID_ARGUMENT SHALL still be shown as the form error.

#### Scenario: Bid below minimum is rejected

- **WHEN** the seller submits a campaign with bid 499
- **THEN** the field error "Giá thầu tối thiểu là 500đ." is shown and no `CreateAdCampaign` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `rejects bid below 500`

#### Scenario: Bid of exactly 500 is accepted

- **WHEN** the seller submits a campaign with bid 500 and budget 5 000
- **THEN** the campaign is created and appears in the list as "Đang chạy" with "500đ" bid
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `accepts bid of exactly 500 and keeps no client-only list (Bid of exactly 500 is accepted)`

#### Scenario: Ad form: budget below the bid is rejected

- **WHEN** the seller submits bid 1 000 and budget 800
- **THEN** the field error "Ngân sách phải lớn hơn hoặc bằng giá thầu." is shown and no call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `rejects budget below bid`

### Requirement: The seller order page shows the settlement breakdown

`/seller/orders/[id]` SHALL show a card "Đối soát thanh toán" with the statement of the order, using only the values of
`PaymentService.GetOrderStatement`: one row for each total with its Vietnamese label and its sign, the commission with its rate, as "0đ" when a sale had none,
the net "Thực nhận qua ví", the part that the buyer paid with xu when it is not 0, whether the money of the order is still
held while the net is above 0, and then each line, oldest first. For a cash order the card SHALL say how much cash the
seller received, and how much of it is known to be given back, and that it did not go through the wallet. Amounts SHALL be formatted as
integer VND, and the app SHALL NOT add them up. The page SHALL request the statement only after the existing ownership check passes. For an
order that `payment` has nothing about, the card SHALL say that it has not settled. A failed call SHALL say that the statement could not be loaded, SHALL show no amount, and SHALL
affect only the card.

#### Scenario: Breakdown of a settled order

- **WHEN** the owning seller opens `/seller/orders/[id]` of an order paid online with items_subtotal 300 000,
  shipping 30 000 and shop voucher 20 000 (credited 310 000, commission 14 000 at 500 bps) that was released on 5/1/2027
- **THEN** the card shows "Thanh toán đơn hàng" "310.000đ", "Phí hoa hồng (5%)" "-14.000đ", "Thực nhận qua ví" "296.000đ" and
  "Tiền của đơn này không còn bị giữ từ 5/1/2027.", and the table "Bút toán của đơn" has the two lines
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestTheSellerReadsTheStatement`; `edge/gateway/internal/edge/seller_money_test.go` `TestTheStatementReachesPaymentWithTheCaller`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the statement of an order with a limit of 2 s`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows the totals, the net and the lines of an order`; `apps/seller/src/lib/gateway/payment.contract.test.ts` `getOrderStatement reads a generated GetOrderStatementResponse`

#### Scenario: Breakdown after a partial refund

- **WHEN** the owning seller opens the order page after a 40% partial return refund has been booked
  (commission returned 5 600, refund 124 000)
- **THEN** the card shows "Hoàn phí hoa hồng" "5.600đ", "Hoàn tiền cho người mua" "-124.000đ" and the net "177.600đ", equal to
  the `net` of the answer
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestTheStatementOfTheWorkedOrder`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows what a partial refund took and gave back`

#### Scenario: Zero commission is shown, not hidden

- **WHEN** the answer has the credit of a sale, no COMMISSION among its totals and commission_rate_bps 0
- **THEN** the card shows "Phí hoa hồng (0%)" with "0đ" and a net equal to the credit
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows a sale without a commission with 0% and a zero amount`

#### Scenario: Seller wallet: A cash order says what the seller has in hand

- **WHEN** the seller opens a completed cash order of 500 000 without xu and voucher, and one of which 100 000 was given back in cash
- **THEN** the first card says "Bạn đã nhận 500.000đ tiền mặt của đơn này. Khoản này không đi qua ví." and "Đơn này không có bút toán nào qua ví.", without a net, the second also says "Bạn đã trả lại người mua 100.000đ tiền mặt.", and neither says "Đơn chưa được đối soát vào ví"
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
- **THEN** the card has the one row "Agora sửa bút toán" "296.000đ" and the same net, no row for a commission, and nothing about the other seller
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
- **THEN** the ledger shows a row "Thanh toán đơn hàng" and a row "Phí hoa hồng" with amount "-14.000đ", and the text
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

### Requirement: The listing form names a value over its limits

The listing form SHALL link a message to the field of a listing or a variant whose price is above 1,000,000,000,000, whose
initial stock is not a whole number from 0 to 2,147,483,647, or whose stock after the typed change is above 2,147,483,647, and
SHALL send no request. `saveListingAction` SHALL refuse such a price or initial stock before any call.

#### Scenario: The form names the listing price or stock over a maximum

- **WHEN** a seller submits 1000000000001 as the listing price, 2147483648 as the initial stock, or a change of a saved listing that makes its stock 2147483648, and then the maximum
- **THEN** the first submit shows "Giá tối đa là 1.000.000.000.000đ.", "Tồn kho tối đa là 2.147.483.647." or "Tồn kho sau điều chỉnh tối đa là 2.147.483.647." at the field and sends nothing, and the second submit is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.limits.test.tsx` `names the %s over the maximum and sends the maximum`

#### Scenario: The action refuses an initial stock outside the limits

- **WHEN** `saveListingAction` gets a new listing with stock 2147483648 or 1.5, and then with 2147483647
- **THEN** the first two return a message for the stock and call no service, and the last is sent unchanged
- **VERIFIED BY**: `apps/seller/src/features/listing/listingLimits.test.ts` `the initial stock %s is refused before any call`, `apps/seller/src/features/listing/listingLimits.test.ts` `the highest initial stock is sent unchanged`

#### Scenario: The form names the variant over a maximum

- **WHEN** a seller types 1000000000001 as the price or 2147483648 as the stock of the second variant and submits, and then types 1000000000000 or 2147483647
- **THEN** the first submit shows "Giá phân loại tối đa là 1.000.000.000.000đ." or "Tồn kho phân loại phải là số nguyên từ 0 đến 2.147.483.647." at that field only and sends nothing, and the second submit is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.variantLimits.test.tsx` `names a variant over the maximum at %s and sends the maximum`

#### Scenario: The form names a stock change over the maximum

- **WHEN** a seller adds 2, and then 1, to a saved variant with stock 2147483646
- **THEN** the first submit shows "Tồn kho sau điều chỉnh tối đa là 2.147.483.647." at the field and sends nothing, and the second submit sends the change of 1
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.variantLimits.test.tsx` `names a stock change that takes a saved variant over the maximum`

#### Scenario: The action refuses a variant stock outside the limits

- **WHEN** `saveListingAction` gets a new variant with stock 2147483648, 1.5 or -1, for a new and for a saved listing, and then with 2147483647
- **THEN** the first three return the message for the variant stock and call no service, and the last is sent unchanged
- **VERIFIED BY**: `apps/seller/src/features/listing/variantLimits.test.ts` `the stock of a new variant of a %s listing has a maximum`

### Requirement: The wallet explains a debt

While the balance of the seller is below 0, `/seller/wallet` SHALL show a card with the debt, the day on which it opened, its cause in words, a link to the order when the cause has one, and that the next sales will cover it. The amount SHALL be the balance and never the highest debt. After a repayment or a write-off of a part the card SHALL stay with the rest, and no text SHALL say that the debt is gone. When the answer has no cause, the card SHALL keep the amount and SHALL say that the reason could not be loaded. With a balance of 0 or more there SHALL be no card. When the balance cannot be read, the page SHALL say so and SHALL NOT say or suggest that there is no debt. A notice about the wallet SHALL open this page, and the description of the inbox SHALL name the wallet.

#### Scenario: Seller wallet: A debt names its cause and its order
- **WHEN** a seller has a balance of -199000 since 3/1/2027 because of the refund of an order
- **THEN** the card says "Đang nợ 199.000đ từ 3/1/2027", "Lý do: khoản hoàn cho người mua." with a link to the order, and "Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy liên hệ Agora."
- **VERIFIED BY**: `apps/seller/src/features/seller/WalletDebtCard.test.tsx` `names the debt, its day, its cause and its order`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the debt of a wallet`

#### Scenario: Seller wallet: A debt without its cause keeps its amount
- **WHEN** the balance is -199000 and the answer has no debt, and in another case a cause that this build does not know and no order
- **THEN** the first card says "Đang nợ 199.000đ" and "Chưa tải được lý do.", and the second "Lý do: chưa rõ lý do." without a link
- **VERIFIED BY**: `apps/seller/src/features/seller/WalletDebtCard.test.tsx` `keeps the amount when the cause is missing`

#### Scenario: Seller wallet: A part that is written off leaves the card
- **WHEN** Agora writes off 5000 of a debt of 20000
- **THEN** the card says "Đang nợ 15.000đ" with the same day and cause, and the ledger has the line "Agora xóa nợ" with "5.000đ"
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
