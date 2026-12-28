## MODIFIED Requirements

### Requirement: Only an admin reads and resolves the flags

`OrderService.ListSellerCodFlags` SHALL return the flags of the requested status, OPEN or RESOLVED, oldest first and paged, each with its counts, the start of the window and up to 20
of the seller's latest SETTLED_OUTSIDE returns (return, order, amount, time). `ResolveSellerCodFlag` SHALL close an OPEN flag with the outcome DISMISSED or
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

### Requirement: The cases screen shows the flags

`/admin/cod-flags` SHALL list the flags to a holder of `cod_flag.view`, OPEN by default, with the seller, both counts, the share, the start of the window, the latest settled returns and for a caller with `admin` a link to that
seller on `/admin/users`, where the admin restricts, suspends or bans. An OPEN flag SHALL offer "Bỏ qua" and "Đã xử lý"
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
