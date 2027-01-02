## MODIFIED Requirements

### Requirement: A high share of refunds outside the system raises one flag

When a seller reports the cash of a return as paid (`ReportCashPaid`), and when a ruling makes him owe cash, `order` SHALL count, in the same transaction, the seller's settled and delivered orders since the start of the
window. The window SHALL start at the later of now minus `COD_REFUND_FLAG_WINDOW` and the seller's last resolved flag. Settled orders are the distinct
orders with the undo of a return, or of a goodwill refund that the seller decided, whose cash was reported as paid after that start and before any ruling on it, and the orders whose cash a ruling made him owe after it, whoever decided the refund; each order SHALL count once. A goodwill refund that staff decided SHALL NOT count by a report, and neither SHALL a report that follows a ruling: its cash counts by the ruling, and is listed with the time of the ruling. Delivered orders are the distinct cash-on-delivery orders completed after it, plus the
settled orders not among them. With at least `COD_REFUND_FLAG_MIN` settled orders and a share above `COD_REFUND_FLAG_PERCENT` percent it SHALL create the
seller's OPEN flag, or refresh the counts of the one that exists. A seller SHALL have at most one OPEN flag. Settlements of one seller SHALL be
serialised. No penalty SHALL be automatic, and an online refund SHALL NOT count.

#### Scenario: COD claims: The flag needs enough orders
- **WHEN** a seller has settled 4 of 4 delivered cash orders
- **THEN** no flag exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestTheFlagNeedsEnoughOrdersAndAHighShare`

#### Scenario: COD claims: The flag needs a high share
- **WHEN** a seller settles the fifth of 25 delivered cash orders, and another the fifth of 24
- **THEN** the first has no flag and the second has one OPEN flag with the counts 5 and 24
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestTheFlagNeedsEnoughOrdersAndAHighShare`

#### Scenario: COD claims: Several returns of one order count once
- **WHEN** a seller settles five partial returns of one order
- **THEN** the settled count is 1 and no flag exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestPartialReturnsOfOneOrderCountOnce`

#### Scenario: COD claims: Settled orders that were never completed count as delivered
- **WHEN** a seller settles returns of five orders that are still SHIPPED
- **THEN** the flag has the counts 5 and 5
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestSettledOrdersStillShippedCountAsDelivered`

#### Scenario: COD claims: Two settlements at once leave one flag
- **WHEN** a seller with 3 settled orders settles two more at the same time
- **THEN** one OPEN flag exists and its settled count is 5
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestTwoSettlementsAtOnceLeaveOneFlag`

#### Scenario: COD claims: A resolved flag restarts the count
- **WHEN** an admin dismissed the flag and the seller settles one more order
- **THEN** no new flag exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestAResolvedFlagRestartsTheCount`

#### Scenario: Goodwill: A goodwill refund by staff does not raise the flag
- **WHEN** a seller reports the cash of five goodwill refunds that staff decided for five delivered cash orders
- **THEN** no flag exists, and none of them is listed with a flag that is raised later
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestAGoodwillRefundByStaffDoesNotRaiseTheFlag`

#### Scenario: Goodwill: Goodwill refunds of the seller raise the flag
- **WHEN** a seller decides goodwill refunds for the whole of five delivered cash orders himself and reports their cash
- **THEN** one OPEN flag with the counts 5 and 5 exists and lists the five
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestGoodwillRefundsOfTheSellerRaiseTheFlag`

#### Scenario: COD claims: Lost rulings raise the flag

- **WHEN** a seller who never reports anything loses rulings on the cash of five delivered cash orders, two of them goodwill refunds that staff decided
- **THEN** one OPEN flag with the counts 5 and 5 exists and lists the five with the times of the rulings
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestLostRulingsRaiseTheFlag`

#### Scenario: COD claims: A report and its ruling count once

- **WHEN** a seller reports the cash of four orders and loses a dispute about each of them
- **THEN** the settled count is 4 and no flag exists, and the fifth ruling, at the same time as a report of a sixth order, raises one flag without a deadlock
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestAReportAndItsRulingCountOnce`

#### Scenario: A report after a resolved ruling
- **WHEN** rulings on five orders raised a flag, staff resolved it, and the seller then reports the five as paid
- **THEN** no new flag exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestAReportAfterAResolvedRulingRaisesNoNewFlag`

#### Scenario: A report after a ruling keeps the listed time
- **WHEN** rulings raised a flag and the seller reports the cash as paid while it is open
- **THEN** the counts stay and each return is listed with the time of its ruling
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_flags_test.go` `TestAReportAfterARulingKeepsTheTimeOfTheRuling`
