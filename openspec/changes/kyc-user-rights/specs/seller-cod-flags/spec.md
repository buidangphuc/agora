## MODIFIED Requirements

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
