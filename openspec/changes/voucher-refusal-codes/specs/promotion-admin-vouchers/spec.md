## REMOVED Requirements

### Requirement: Admin app screens for stop and edit

**Reason**: The scenario V28b kept the English text of every refusal but one. Each refusal now has its own Vietnamese text; the other scenarios are unchanged.

**Migration**: Replaced by "Admin app screens for stop and edit, and the buyer text of a refusal" in this capability.

## ADDED Requirements

### Requirement: Admin app screens for stop and edit, and the buyer text of a refusal
The admin app SHALL let an admin stop a voucher and edit its end date and quota from `/admin/vouchers`, and the buyer app SHALL tell the buyer a stopped voucher no longer applies. Only sessions holding both `admin` and `promotion.admin` SHALL reach the voucher screens and run their server actions.

#### Scenario: V28 stop from the list
- **WHEN** an admin confirms "Stop" on an active voucher in the admin app
- **THEN** the voucher row SHALL show status "stopped" after refresh

#### Scenario: V28a buyer sees a stopped voucher as not applicable
- **WHEN** a buyer applies the stopped code in checkout in the buyer app
- **THEN** both VoucherModal components (`apps/buyer/src/features/order` and `src/features/voucher`) SHALL show "Mã giảm giá đã ngừng áp dụng." and no raw reason string
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `V28a: a code refused with reason inactive shows the Vietnamese text in the modal and the toast, never the raw reason`, `apps/buyer/src/features/order/VoucherModal.test.tsx` `V28a: a platform quote refused with reason inactive shows the Vietnamese text and no raw reason`

#### Scenario: V28b other refusals have their own Vietnamese text
- **WHEN** the buyer applies a code refused with a refusal other than `VOUCHER_REFUSAL_INACTIVE`, for example `VOUCHER_REFUSAL_EXPIRED`
- **THEN** the modal SHALL show the Vietnamese text of that refusal, here "Mã giảm giá đã hết hạn."
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VoucherModal.test.tsx` `V28b: a refusal other than inactive has its own Vietnamese text`, `apps/buyer/src/features/order/VoucherModal.test.tsx` `V28b: a refusal other than inactive has its own Vietnamese text`

#### Scenario: V29 edit end date and quota
- **WHEN** an admin saves a new end date and a higher quota on the voucher detail screen
- **THEN** the detail screen SHALL show the new end date and quota

#### Scenario: V29a money fields read-only
- **WHEN** an admin opens the edit screen
- **THEN** discount, min spend, max discount and scope SHALL be read-only
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherActions.test.tsx` `V29a offers no input for discount, min spend, max discount or scope`

#### Scenario: V30 edit validation shown on the field
- **WHEN** an admin enters a quota below the used count or below the current quota, or an end date not after the start date
- **THEN** the form SHALL show an error on that field and send no request
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherActions.test.tsx` `V30 shows the quota error for a quota below the current one`

#### Scenario: V30a quota field hidden for unlimited vouchers
- **WHEN** an admin opens the edit form of a voucher whose quota is 0 (unlimited)
- **THEN** the form SHALL not render the quota field
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherActions.test.tsx` `V30a does not render the quota field for an unlimited voucher`

#### Scenario: V31 stopped voucher has no edit
- **WHEN** an admin opens a stopped voucher
- **THEN** the Stop and Edit controls SHALL be absent
- **VERIFIED BY**: `apps/admin/src/app/admin/vouchers/[code]/page.test.tsx` `V31 a stopped voucher shows state Đã ngừng and no Stop or Edit control`

#### Scenario: V32 non-admin sees no controls
- **WHEN** a signed-in user without scope admin opens `/admin/vouchers`
- **THEN** the app SHALL show the forbidden screen with no Stop or Edit control
- **VERIFIED BY**: `apps/admin/src/app/admin/vouchers/page.test.tsx` `V32 a non-admin sees the forbidden screen with no Stop or Edit control`

#### Scenario: V32a admin token without promotion.admin is refused
- **WHEN** a session holding `admin` but not `promotion.admin` opens `/admin/vouchers`, `/admin/vouchers/new` or a voucher detail, or runs the create, stop or edit action
- **THEN** the app SHALL show the forbidden screen or return the forbidden result, and SHALL send no request to the gateway
- **VERIFIED BY**: apps/admin `src/app/admin/vouchers/**/page.test.tsx` and `src/features/vouchers/actions.test.ts` "(admin token without promotion.admin)"

#### Scenario: V33 create dialog no longer claims immutability
- **WHEN** an admin opens the create confirmation dialog
- **THEN** the dialog text SHALL NOT state that a voucher cannot be changed after creation
- **VERIFIED BY**: `apps/admin/src/features/vouchers/CreateVoucherForm.test.tsx` `V33 the confirmation dialog does not claim the voucher is immutable`

## MODIFIED Requirements

### Requirement: Admin can stop a platform voucher
The system SHALL let an admin deactivate a voucher so that no new reservation is placed on it, while existing holds still commit and release. Validation (admin scope, existing voucher) SHALL run before the audit append, so a refused call writes no audit entry.

#### Scenario: V1 stop blocks new checkouts
- **WHEN** an admin calls `DeactivateVoucher` for voucher SALE10
- **THEN** the system SHALL return the voucher with `active=false` and a non-empty `deactivated_at`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_admin_test.go` `TestDeactivateVoucher_V4_V1_stopReturnsInactive`

#### Scenario: V1a next reservation is refused
- **WHEN** `ValidateAndReserve` is called for SALE10 after the stop
- **THEN** the system SHALL return `valid=false, refusal=VOUCHER_REFUSAL_INACTIVE`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_inactive_test.go` `TestValidateAndReserve_V1a_inactiveRefusedWithReason`, `TestValidateAndReserve_V1b_inactiveCreatesNoHold`; `edge/gateway/internal/edge/promotion_admin_test.go` `TestV6_AdminDeactivateVoucherForwarded`; `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherReturnsInactiveWithTimestamp_V1`

#### Scenario: V1b no hold is created
- **WHEN** `ValidateAndReserve` is refused with `VOUCHER_REFUSAL_INACTIVE`
- **THEN** the system SHALL create no reservation row for that reservation id
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_inactive_test.go` `TestValidateAndReserve_V1b_inactiveCreatesNoHold`

#### Scenario: V1c inactive wins over expired
- **WHEN** `ValidateAndReserve` is called for an inactive voucher whose `ends_at` is also in the past
- **THEN** the system SHALL return `refusal=VOUCHER_REFUSAL_INACTIVE`, not `VOUCHER_REFUSAL_EXPIRED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_inactive_test.go` `TestValidateAndReserve_V1c_inactiveWinsOverExpiredAndOtherRules`

#### Scenario: V2 existing hold still commits
- **WHEN** an order already holding SALE10 reserved before the stop calls `CommitReservation`
- **THEN** the system SHALL return `committed=true` and increase `used` by 1
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_reservation_integrity_test.go` `TestPostgresReservationHeldBeforeDeactivationStillCommitsAndReleases`

#### Scenario: V3 existing hold still releases
- **WHEN** an order already holding SALE10 reserved before the stop calls `ReleaseReservation`
- **THEN** the system SHALL return `released=true` with `used` unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_reservation_integrity_test.go` `TestPostgresReservationHeldBeforeDeactivationStillCommitsAndReleases`

#### Scenario: V4 stopping twice is a no-op
- **WHEN** an admin calls `DeactivateVoucher` on an already inactive voucher
- **THEN** the system SHALL return the voucher with the original `deactivated_at`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherTwiceKeepsOriginalTimestampAuditedPerCall_V4_V4a`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherDeactivateTwiceKeepsOriginalTimestamp_V4`

#### Scenario: V4a stopping twice is audited per call
- **WHEN** an admin calls `DeactivateVoucher` on an already inactive voucher
- **THEN** the system SHALL write exactly one `voucher.deactivate` audit entry for that call
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherTwiceKeepsOriginalTimestampAuditedPerCall_V4_V4a`

#### Scenario: V5 unknown voucher is NOT_FOUND
- **WHEN** an admin calls `DeactivateVoucher` with an id that does not exist
- **THEN** the system SHALL return `NOT_FOUND`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherUnknownIsNotFoundWithoutAudit_V5_V5a`

#### Scenario: V5a unknown voucher writes no audit
- **WHEN** an admin calls `DeactivateVoucher` with an id that does not exist
- **THEN** the system SHALL write no audit entry because validation precedes the audit append
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherUnknownIsNotFoundWithoutAudit_V5_V5a`

#### Scenario: V6 non-admin cannot stop
- **WHEN** a seller or buyer token calls `DeactivateVoucher`
- **THEN** the system SHALL return `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherNonAdminDeniedLeavesNoTrace_V6_V6a`

#### Scenario: V6a non-admin stop leaves no trace
- **WHEN** a seller or buyer token calls `DeactivateVoucher`
- **THEN** the system SHALL write no audit entry and leave the voucher row unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestDeactivateVoucherNonAdminDeniedLeavesNoTrace_V6_V6a`

#### Scenario: V7 anonymous cannot stop or update
- **WHEN** a request without a token calls `DeactivateVoucher` or `UpdateVoucher` through the gateway
- **THEN** the gateway SHALL return `UNAUTHENTICATED`
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_admin_test.go` `TestV7_AnonymousCannotStopOrUpdate_NoUpstreamCall`

#### Scenario: V7a anonymous request does not reach promotion
- **WHEN** a request without a token calls `DeactivateVoucher` or `UpdateVoucher` through the gateway
- **THEN** `promotion` SHALL receive no call
- **VERIFIED BY**: `gateway` `internal/edge` `TestV7_AnonymousCannotStopOrUpdate_NoUpstreamCall`

#### Scenario: V7b buyer token cannot stop or update through the gateway
- **WHEN** a buyer token calls `DeactivateVoucher` or `UpdateVoucher` through the gateway
- **THEN** the gateway SHALL return `PERMISSION_DENIED`
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_admin_test.go` `TestV6_V7b_V17_NonAdminDeniedAtEdge_NoUpstreamCall`
