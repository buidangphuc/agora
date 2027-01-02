# seller-cod-flags Specification

## Purpose
When a seller with an unusual share of cash-on-delivery refunds gets a flag, and how staff read and close it.

## Requirements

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

### Requirement: Only an admin reads and resolves the flags

`OrderService.ListSellerCodFlags` SHALL return the flags of the requested status, OPEN or RESOLVED, oldest first and paged, each with its counts, the start of the window and up to 20
of the seller's latest returns with cash reported as paid or owed by a ruling (return, order, amount, the later of the two times). `ResolveSellerCodFlag` SHALL close an OPEN flag with the outcome DISMISSED or
ACTIONED and a note of 1 to 500 characters. The list SHALL require the staff permission `cod_flag.view` and the resolve
`cod_flag.decide`; the scopes `admin` and `order.admin` SHALL open neither. The resolve SHALL be audited first as
`return.cod_flag_resolve` on the seller, SHALL be a compare-and-set from OPEN and SHALL answer `FAILED_PRECONDITION` with reason `COD_FLAG_NOT_OPEN` for a
closed flag. Resolving SHALL NOT change the seller's account.

#### Scenario: COD claims: Callers without both admin scopes are refused
- **WHEN** an anonymous caller, a seller and a caller with `admin` only call both RPCs
- **THEN** the first gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_flags_test.go` `TestSellerFlagsNeedBothAdminScopes`

#### Scenario: COD claims: The admin sees the counts and the returns
- **WHEN** an admin lists the OPEN flags page by page
- **THEN** every flag appears once, oldest first, with its counts and the latest returns of its seller
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_flags_test.go` `TestAdminListsTheFlagsWithTheReturns`, `contexts/ordering/order/internal/store/cod_flags_test.go` `TestFlagsArePagedOldestFirst`

#### Scenario: COD claims: A resolve is audited first
- **WHEN** an admin resolves a flag, and then another while `audit` is down
- **THEN** the first is closed after one audit entry, and the second fails `UNAVAILABLE` and stays OPEN
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_flags_test.go` `TestResolveIsAuditedFirst`

#### Scenario: COD claims: A closed flag cannot be resolved again
- **WHEN** an admin resolves a flag that another admin closed
- **THEN** the call fails `FAILED_PRECONDITION` with `COD_FLAG_NOT_OPEN` and writes no audit entry
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_flags_test.go` `TestAClosedFlagIsRefused`, `contexts/ordering/order/internal/store/cod_flags_test.go` `TestOnlyOneResolveWins`

#### Scenario: COD claims: An invalid resolve is refused
- **WHEN** an admin sends no outcome, a blank note or a note of 501 characters
- **THEN** the call fails `INVALID_ARGUMENT` and the flag stays OPEN
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_flags_test.go` `TestAnInvalidResolveIsRefused`

### Requirement: The threshold is a setting

`order` SHALL read `COD_REFUND_FLAG_WINDOW` (default `720h`), `COD_REFUND_FLAG_MIN` (default 5) and `COD_REFUND_FLAG_PERCENT` (default 20). A malformed or
non-positive window, a minimum below 1 or a percentage outside 1 to 100 SHALL stop the start and name the key.

#### Scenario: COD claims: An invalid threshold stops the start
- **WHEN** the service starts with a window of `0s`, a minimum of 0 or a percentage of 101
- **THEN** the start fails and names the key
- **VERIFIED BY**: `contexts/ordering/order/internal/config/cod_flag_test.go` `TestInvalidFlagThresholdStopsTheStart`

#### Scenario: COD claims: The defaults apply
- **WHEN** no key is set
- **THEN** the window is 720 hours, the minimum 5 and the percentage 20
- **VERIFIED BY**: `contexts/ordering/order/internal/config/cod_flag_test.go` `TestFlagThresholdDefaults`

### Requirement: The cases screen shows the flags

`/admin/cod-flags` SHALL list the flags to a holder of `cod_flag.view`, OPEN by default, with the seller, both counts, the share, the start of the window, the latest settled returns and for a caller with `user.view` a link to that
seller on `/admin/users`, where a holder of `user.set_status` restricts, suspends or bans. An OPEN flag SHALL offer "Bỏ qua" and "Đã xử lý"
to a holder of `cod_flag.decide`, each with a required note.

#### Scenario: COD claims: The tab lists the open flags
- **WHEN** an admin opens the page
- **THEN** each row shows the seller, "5 / 24", "21%", the returns and the link to the user
- **VERIFIED BY**: `apps/admin/src/features/admin/CodFlagsView.test.tsx` `shows the counts, the share, the returns and the link to the seller`

#### Scenario: COD claims: A note is required
- **WHEN** an admin confirms a decision without a note
- **THEN** the dialog shows "Vui lòng nhập ghi chú." and nothing is sent
- **VERIFIED BY**: `apps/admin/src/features/admin/CodFlagsView.test.tsx` `asks for a note before it sends a decision`

#### Scenario: COD claims: A failed list shows a retry text
- **WHEN** the gateway does not answer
- **THEN** the page shows "Không tải được danh sách cảnh báo hoàn tiền COD. Vui lòng thử lại sau."
- **VERIFIED BY**: `apps/admin/src/app/admin/cod-flags/page.test.tsx` `shows the retry text when the list fails`

#### Scenario: COD claims: A disputed settlement reaches the admin end to end
- **WHEN** a seller settles a cash return, the buyer reports that no money came, and the admin opens the case and suspends the seller
- **THEN** the case shows the order, and the seller is suspended
- **VERIFIED BY**: `e2e/tests/e2e/features/order/cod_refund_claims.feature` `COD claims: A disputed settlement reaches the admin end to end`

#### Scenario: COD claims: Five settlements raise a flag end to end
- **WHEN** a seller settles the cash returns of five orders, and an admin lists the flags and dismisses the one of the seller
- **THEN** the flag shows 5 settled orders and leaves the open list
- **VERIFIED BY**: `contexts/ordering/order/internal/app/rpc_wiring_test.go` `TestRunRaisesASellerFlagAtTheFifthCashSettlementAndAnAdminDismissesIt`
