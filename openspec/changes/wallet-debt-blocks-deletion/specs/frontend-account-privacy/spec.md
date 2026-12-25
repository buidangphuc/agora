## MODIFIED Requirements

### Requirement: The user requests and cancels account deletion

The deletion card SHALL read `GetAccountDeletionStatus`. With nothing pending it SHALL offer "Xóa tài khoản", which
opens a modal asking for the password and calling `RequestAccountDeletion` with that password only. On success it SHALL
show the pending panel with `erase_after` formatted `vi-VN` and a "Hủy yêu cầu xóa" button calling
`CancelAccountDeletion`. On `FAILED_PRECONDITION` it SHALL name every blocker in Vietnamese from its reason and keep the account unchanged. The
password SHALL NOT be stored, logged or returned to the page.

#### Scenario: PV16 Confirming with the password schedules deletion
- **WHEN** a buyer with no open obligations enters the correct password in the deletion modal and confirms
- **THEN** the page shows the pending panel with an erase time 48 h (within 5 s) after the request and the "Hủy yêu cầu xóa" button
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `request deletion sends only the password`
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/account_privacy_ui.feature` `PV16 Confirming with the password schedules deletion`

#### Scenario: PV17 Wrong password schedules nothing
- **WHEN** the gateway answers `PermissionDenied` to `RequestAccountDeletion`
- **THEN** the modal stays open with "Mật khẩu không đúng.", the password field is cleared and the status read still shows nothing pending
- **VERIFIED BY**: `apps/buyer/src/features/privacy/DeleteAccountModal.test.tsx` `wrong password keeps the modal open and clears the field`
- **VERIFIED BY**: `apps/buyer/src/features/privacy/DeleteAccountModal.test.tsx` `PV17 wrong password keeps the modal open and clears the field`

#### Scenario: PV18 Empty password is blocked locally
- **WHEN** the user clicks confirm with an empty password
- **THEN** the confirm button is disabled and 0 gateway calls are made
- **VERIFIED BY**: `apps/buyer/src/features/privacy/DeleteAccountModal.test.tsx` `confirm is disabled for an empty password`

#### Scenario: PV19 An open obligation shows the reason
- **WHEN** the gateway answers `FailedPrecondition` with the reasons `OPEN_ORDERS`, `WALLET_BALANCE` and `PENDING_PAYOUTS`
- **THEN** the modal shows "Chưa thể xóa tài khoản: còn đơn hàng chưa hoàn tất, còn số dư trong ví, còn lệnh rút tiền đang chờ." and no text of the server, no pending panel appears and the account stays usable
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `[PV19 An open obligation shows the reason] maps the reasons %j to Vietnamese`; `apps/buyer/src/features/privacy/DeleteAccountModal.test.tsx` `PV19 a blocker is shown with the prefix and the field is cleared`; `apps/buyer/src/features/privacy/DeletionCard.test.tsx` `PV19 a refused request shows no pending panel`; `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionOpenOrderBlocks`; `contexts/identity/identity/internal/rpc/privacy_deletion_blocked_test.go` `TestRequestAccountDeletionBlockedRevokesNothing`; `contexts/identity/identity/internal/upstream/obligations_test.go` `TestObligationsClientMapsCountersAndUserID`; `contexts/ordering/order/internal/rpc/user_obligations_test.go` `TestGetUserObligationsCounts`

#### Scenario: PV20 Obligation service outage fails closed
- **WHEN** the gateway answers `Unavailable` to `RequestAccountDeletion`
- **THEN** the modal shows "Chưa kiểm tra được đơn hàng và số dư của bạn. Vui lòng thử lại sau." and no pending panel appears
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `maps Unavailable on request deletion`

#### Scenario: PV21 Pending deletion can be cancelled
- **WHEN** a user whose deletion is pending clicks "Hủy yêu cầu xóa" and confirms
- **THEN** `CancelAccountDeletion` is called once, the panel returns to the "Xóa tài khoản" offer and the toast "Đã hủy yêu cầu xóa tài khoản." shows
- **VERIFIED BY**: `apps/buyer/src/features/privacy/DeletionCard.test.tsx` `PV23 pending state hides the delete offer and shows the vi-VN erase time`; `apps/buyer/src/features/privacy/DeletionCard.test.tsx` `PV21 cancel returns to the delete offer`; `apps/buyer/src/lib/gateway/privacy.test.ts` `[PV22 Cancel with nothing pending is explained] calls CancelAccountDeletion once and propagates errors`; `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestCancelAccountDeletionWithinWindow`; `edge/gateway/internal/edge/privacy_deletion_test.go` `TestIdentityAccountDeletionSignedInUserReachesTheRpc`; `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueIgnoresCancelledAccount`

#### Scenario: PV22 Cancel with nothing pending is explained
- **WHEN** `CancelAccountDeletion` fails `FailedPrecondition` because the window already ended or was cancelled elsewhere
- **THEN** the action returns "Không có yêu cầu xóa tài khoản đang chờ." and the page re-reads the status
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `maps FailedPrecondition on cancel`

#### Scenario: PV23 A repeated request keeps the original time
- **WHEN** a user with deletion pending opens the page in a second tab and sees the pending panel
- **THEN** the second tab offers only the cancel button and no "Xóa tài khoản" button
- **VERIFIED BY**: `apps/buyer/src/features/privacy/DeletionCard.test.tsx` `pending state hides the delete offer`

#### Scenario: PV24 The password never leaves the action
- **WHEN** `requestDeletionAction` runs with success or failure
- **THEN** its return value, the logs and the revalidated page contain 0 occurrences of the password
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `never returns or logs the password`

#### Scenario: PV25 Double submit makes one request
- **WHEN** the user clicks confirm twice while the first call is pending
- **THEN** `RequestAccountDeletion` is called once
- **VERIFIED BY**: `apps/buyer/src/features/privacy/DeleteAccountModal.test.tsx` `blocks a double submit`

#### Scenario: PV31 Deletion by a session without rights is refused
- **WHEN** `RequestAccountDeletion` answers `Unauthenticated`
- **THEN** the modal shows "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại." and no pending panel appears
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `maps Unauthenticated on every action`

#### Scenario: PV31 A wallet debt is explained
- **WHEN** the gateway answers `FailedPrecondition` with the reason `WALLET_DEBT`
- **THEN** the modal shows "Chưa thể xóa tài khoản: ví đang nợ tiền hoàn cho người mua." without an amount
- **VERIFIED BY**: `apps/buyer/src/features/privacy/actions.test.ts` `[PV19 An open obligation shows the reason] maps the reasons %j to Vietnamese`
