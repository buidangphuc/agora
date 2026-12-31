## MODIFIED Requirements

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
