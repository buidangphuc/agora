# checkout-xu-ui Specification

## Purpose
Defines how a buyer uses xu at the checkout and follows them afterwards, who may spend them, and how unusual income from xu becomes visible before a seller is paid out.

## Requirements

### Requirement: Xu can be spent after a first purchase with money

`CreateOrder` with an `xu_amount` above 0 SHALL fail with `FAILED_PRECONDITION` and the reason `XU_FIRST_PURCHASE_NEEDED` unless the buyer has a `COMPLETED` order with a `total_amount` above 0, and SHALL then reserve and hold nothing. `PreviewCheckout` SHALL answer such a buyer with `xu_usable` 0 and the refusal `FIRST_PURCHASE_NEEDED`, next to the balance.

#### Scenario: CXU-1 Only a completed purchase with money unlocks xu
- **WHEN** a buyer sends a checkout with xu without any order, with a completed order that a voucher paid in full, with an open order that costs money, and with a completed one that cost money
- **THEN** the first three are refused with `XU_FIRST_PURCHASE_NEEDED` and hold no xu and no stock, and the last one is placed
- **VERIFIED BY**: `contexts/ordering/order/internal/order/xu_first_purchase_test.go` `TestOnlyACompletedMoneyPurchaseUnlocksXu`

#### Scenario: CXU-2 The preview and the refusal give the reason
- **WHEN** a new buyer with xu previews a checkout with xu and then sends it
- **THEN** the preview has the balance, 0 usable xu, the refusal and a total without xu, and the call fails with the reason
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/xu_first_purchase_test.go` `TestTheCheckoutSaysThatAFirstPurchaseIsNeeded`

### Requirement: The checkout offers xu as one switch

The step "Thanh toán" SHALL show a switch "Dùng xu" with the balance and the amount it would take off, off at the start, and keep the choice as `xu=1` in the URL. It SHALL take every number from `PreviewCheckout`. Without a usable amount it SHALL show no switch and say why: no xu yet, a first purchase with money is needed, or xu cannot be read now. The summary and the order groups SHALL list the rows in the order of the calculation: subtotal, discounts, shipping, xu, rest to pay.

#### Scenario: CXU-3 The switch shows what it takes off
- **WHEN** a buyer opens the payment step with xu for a part of the total, with xu for all of it, without xu, without a first purchase, and while promotion is down
- **THEN** the first two show the balance and the amount, and the others show their reason without a switch
- **VERIFIED BY**: `apps/buyer/src/features/order/XuSwitch.test.tsx` `shows the balance and what the switch takes off`, `apps/buyer/src/features/order/XuSwitch.test.tsx` `says why xu cannot be used`

#### Scenario: CXU-4 The choice stays in the URL and reaches the preview
- **WHEN** the buyer turns the switch on, goes to the next step and back, and turns it off
- **THEN** the URL carries `xu=1` until it is off, and the preview is asked with xu only while it is there
- **VERIFIED BY**: `apps/buyer/src/features/order/XuSwitch.test.tsx` `keeps the choice in the URL`, `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `asks the preview for xu only when the buyer chose them`

#### Scenario: CXU-5 The rows add up to the rest to pay
- **WHEN** a checkout has a bundle discount, a voucher, a shipping fee and xu, and another one has no xu
- **THEN** the rows of the first add up to the rest to pay, in the summary and in each group, and the second shows no xu row
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderSummary.test.tsx` `lists xu before the rest to pay and the rows add up`, `apps/buyer/src/features/order/CheckoutGroups.test.tsx` `shows the xu of each order`

### Requirement: A checkout of 0 dong asks for no payment

When the total is 0 the checkout SHALL hide the payment methods and say "Đơn này không cần thanh toán". After the placement the buyer SHALL land on the order, or on the list for several, and SHALL be sent to the payment page only for an order that still costs money. The order page SHALL say "Đang xác nhận đơn" while such an order is pending, without a payment action.

#### Scenario: CXU-6 A free checkout skips the payment
- **WHEN** xu pay a checkout in full, once for one shop, once for two, and once for one of two shops with an online method
- **THEN** the methods are hidden for the first two, which lead to the order and to the list, and the third leads to the payment of the order that costs money
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/(summary)/page.test.tsx` `hides the payment methods of a checkout of 0 dong`, `apps/buyer/src/features/order/actions.test.ts` `leads a free checkout to its orders and a mixed one to the payment`

#### Scenario: CXU-7 A free order is being confirmed until it is paid
- **WHEN** the buyer opens a pending order of 0 dong and later the paid one
- **THEN** the first says "Đang xác nhận đơn" without a payment action, and the second does not
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `says that a free order is being confirmed until it is paid`

### Requirement: The buyer books what was shown

The form SHALL send the `xu_amount` and the total of the preview. `XU_SHORT`, `XU_AMOUNT_CHANGED` and `XU_FIRST_PURCHASE_NEEDED` SHALL load the preview again and tell the buyer what changed, without an order.

#### Scenario: CXU-8 Another balance or price is not booked silently
- **WHEN** the placement fails with each of the three reasons
- **THEN** the buyer reads the reason in Vietnamese, the preview is loaded again and no order page opens
- **VERIFIED BY**: `apps/buyer/src/features/order/actions.test.ts` `asks for a new preview when the xu or the total changed`, `apps/buyer/src/features/order/PlaceOrderForm.test.tsx` `sends the xu and the total of the preview`

### Requirement: The buyer follows the xu of an order

The order list and the order page SHALL name the xu used. The cancel dialog and the return form SHALL name the money and the xu that come back before the buyer confirms, and the limit of a return SHALL be the order value. The xu page SHALL link spent and returned entries to their orders and give the rules: how to earn, 1 xu = 1 dong, 12 months, what a cancel gives back, never cash. An entry SHALL name its order only when it was spent on or returned from one.

#### Scenario: CXU-9 The order names its xu and what comes back
- **WHEN** the buyer opens the list, the page, the cancel dialog and the return form of orders with money and xu, with xu alone and without xu
- **THEN** each names only the parts that the order has, an unpaid order promises no money back, and an order of 0 dong can be returned up to its value
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `names the xu used on an order`, `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `names the money and the xu that a cancel gives back`, `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `limits a return by the order value and names both parts`

#### Scenario: CXU-10 The history leads to the order
- **WHEN** the buyer opens the xu page after spending xu, getting a part back and losing expired xu
- **THEN** the first two entries link the order, the third does not, and the five rules are there
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/xu/page.test.tsx` `links spent and returned xu to the order and gives the rules`, `contexts/growth/promotion/internal/rpc/xu_test.go` `TestAnXuEntryNamesItsOrder`

### Requirement: The payout queue shows the income from xu

`ListPayouts` SHALL give for each row the xu income of the seller in the last 30 days, online and cash on delivery, less what refunds took back, and its share of his sales in basis points. It SHALL mark a row when the share is at least `PAYOUT_XU_REVIEW_PERCENT` and the income at least `PAYOUT_XU_REVIEW_MIN`. It SHALL read them with one query per page and SHALL NOT change what `ResolvePayout` accepts. A percent outside 1 to 100 or a minimum below 0 SHALL stop the start. The admin app SHALL show the numbers and "Cần kiểm tra" with a link to the seller for the payouts to approve, in the list "Chờ duyệt"; the mark SHALL NOT block the approval.

#### Scenario: CXU-11 A row is marked at both limits
- **WHEN** sellers have xu income at, just below and above each limit, one only from cash on delivery, one with a refunded sale and one from 31 days ago
- **THEN** only the rows that reach both limits are marked, and refunded and older income does not count
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_income_test.go` `TestXuIncomeCountsTheWindowLessRefunds`, `contexts/payment/payment/internal/payment/xu_review_test.go` `TestAPayoutIsMarkedAtBothLimits`

#### Scenario: CXU-12 The admin sees the mark
- **WHEN** a member with `payout.view` opens the list of payouts to approve with a marked and an unmarked payout
- **THEN** the first shows its xu income, the share and "Cần kiểm tra" with a link to the seller, the second is not marked, and both can be approved
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `marks a payout with a high income from xu`

#### Scenario: CXU-13 A wrong limit stops the start
- **WHEN** `payment` starts with a percent of 0 or 101, or with a negative minimum
- **THEN** it fails with the name of the setting
- **VERIFIED BY**: `contexts/payment/payment/internal/config/xu_review_test.go` `TestTheXuReviewLimitsAreChecked`

### Requirement: Admins see the movement of xu

`GetXuLiability` SHALL also give the xu held by open checkouts now, and the xu spent, returned and expired in the last 30 days, all as positive sums over all users. The page `/admin/xu` SHALL show them to `xu.view`. `promotion` SHALL count booked xu by kind and report the holds of open checkouts older than 30 minutes; `order` SHALL report, per kind of undo, the cancels, returns and goodwill refunds whose xu wait to go back for more than one hour, and an alert SHALL fire on them. No metric SHALL carry an id.

#### Scenario: CXU-14 The report matches the entries
- **WHEN** xu are earned, spent on a placed order, held by an open checkout, returned and expired, and one spend is older than 30 days
- **THEN** each sum equals the entries of its kind in the window, and the open checkout is held
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_report_test.go` `TestTheXuReportMatchesTheEntries`, `apps/admin/src/app/admin/xu/page.test.tsx` `shows the numbers or a message`

#### Scenario: CXU-15 Xu that wait too long raise an alert
- **WHEN** a cancel, a return and a goodwill refund owe xu for two hours, and another cancel for ten minutes
- **THEN** the gauge of `order` reads 1 for each of the three kinds, the alert fires after its delay, and without old rows it does not fire
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_owed_metrics_test.go` `TestTheGaugeCountsOldOwedXuPerKind`, `infra/observability/tests/test_xu_owed_alert.py` `test_xu_that_wait_too_long_fire`

#### Scenario: CXU-16 Booked xu are counted without an id
- **WHEN** xu are earned, spent and returned, and a hold of an open checkout is 40 minutes old
- **THEN** the counters rise by the amounts per kind, one old hold is reported, and the only attribute is the kind
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_metrics_test.go` `TestXuMetricsCarryOnlyTheKind`

#### Scenario: CXU-17 A buyer pays with xu in the browser and cancels
- **WHEN** a buyer with xu and a first purchase turns on "Dùng xu", places an order of 0 dong and cancels it
- **THEN** no payment page opens, the order becomes paid, and after the cancel the buyer has the same xu again
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/checkout_xu_ui.feature` `CXU-17 A buyer pays with xu in the browser and cancels`
