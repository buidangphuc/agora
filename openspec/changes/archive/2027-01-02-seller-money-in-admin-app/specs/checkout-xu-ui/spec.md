## MODIFIED Requirements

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
