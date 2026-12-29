## MODIFIED Requirements

### Requirement: The payout queue shows the income from xu

`ListPayouts` SHALL give for each row the xu income of the seller in the last 30 days, online and cash on delivery, less what refunds took back, and its share of his sales in basis points. It SHALL mark a row when the share is at least `PAYOUT_XU_REVIEW_PERCENT` and the income at least `PAYOUT_XU_REVIEW_MIN`. It SHALL read them with one query per page and SHALL NOT change what `ResolvePayout` accepts. A percent outside 1 to 100 or a minimum below 0 SHALL stop the start. The admin app SHALL show the numbers and "Cần kiểm tra" with a link to the seller.

#### Scenario: CXU-11 A row is marked at both limits
- **WHEN** sellers have xu income at, just below and above each limit, one only from cash on delivery, one with a refunded sale and one from 31 days ago
- **THEN** only the rows that reach both limits are marked, and refunded and older income does not count
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_income_test.go` `TestXuIncomeCountsTheWindowLessRefunds`, `contexts/payment/payment/internal/payment/xu_review_test.go` `TestAPayoutIsMarkedAtBothLimits`

#### Scenario: CXU-12 The admin sees the mark
- **WHEN** a member with `payout.view` opens the queue with a marked and an unmarked payout
- **THEN** the first shows its xu income, the share and "Cần kiểm tra" with a link to the seller, the second is not marked, and both can be completed
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `marks a payout with a high income from xu`

#### Scenario: CXU-13 A wrong limit stops the start
- **WHEN** `payment` starts with a percent of 0 or 101, or with a negative minimum
- **THEN** it fails with the name of the setting
- **VERIFIED BY**: `contexts/payment/payment/internal/config/xu_review_test.go` `TestTheXuReviewLimitsAreChecked`

### Requirement: Admins see the movement of xu

`GetXuLiability` SHALL also give the xu held by open checkouts now, and the xu spent, returned and expired in the last 30 days, all as positive sums over all users. The page `/admin/xu` SHALL show them to `xu.view`. `promotion` SHALL count booked xu by kind and report the holds of open checkouts older than 30 minutes; `order` SHALL report the orders and the returns whose xu wait to go back for more than one hour, and an alert SHALL fire on them. No metric SHALL carry an id.

#### Scenario: CXU-14 The report matches the entries
- **WHEN** xu are earned, spent on a placed order, held by an open checkout, returned and expired, and one spend is older than 30 days
- **THEN** each sum equals the entries of its kind in the window, and the open checkout is held
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_report_test.go` `TestTheXuReportMatchesTheEntries`, `apps/admin/src/app/admin/xu/page.test.tsx` `shows the numbers or a message`

#### Scenario: CXU-15 Xu that wait too long raise an alert
- **WHEN** a cancelled order and a return owe xu for two hours, and another return for ten minutes
- **THEN** the gauges of `order` read 1 and 1, the alert fires after its delay, and without old rows it does not fire
- **VERIFIED BY**: `contexts/ordering/order/internal/store/xu_owed_metrics_test.go` `TestTheOwedXuGaugeCountsOnlyOldRows`, `infra/observability/tests/test_xu_owed_alert.py` `test_xu_that_wait_too_long_fire`

#### Scenario: CXU-16 Booked xu are counted without an id
- **WHEN** xu are earned, spent and returned, and a hold of an open checkout is 40 minutes old
- **THEN** the counters rise by the amounts per kind, one old hold is reported, and the only attribute is the kind
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/xu_metrics_test.go` `TestXuMetricsCarryOnlyTheKind`

#### Scenario: CXU-17 A buyer pays with xu in the browser and cancels
- **WHEN** a buyer with xu and a first purchase turns on "Dùng xu", places an order of 0 dong and cancels it
- **THEN** no payment page opens, the order becomes paid, and after the cancel the buyer has the same xu again
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/checkout_xu_ui.feature` `CXU-17 A buyer pays with xu in the browser and cancels`
