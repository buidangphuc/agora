# promotion-admin-vouchers Specification

## Purpose
Lets an admin stop a platform voucher, move its end date or raise its quota, with an audit entry before each change.

## Requirements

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

### Requirement: Admin can move the end date or raise the quota
The system SHALL let an admin change only `ends_at` and raise `quota` of an active voucher. A new quota SHALL be non-zero, at least `used` and at least the current quota; a voucher whose current quota is 0 (unlimited) SHALL NOT receive a finite quota. All validation SHALL run before the audit append, so refused calls write no audit entry. The quota check and the update SHALL be one conditional UPDATE, atomic against a concurrent `ValidateAndReserve`.

#### Scenario: V8 raise quota
- **WHEN** an admin calls `UpdateVoucher` with `quota=150` on SALE10 whose quota is 100 and used is 40
- **THEN** the system SHALL return the voucher with `quota=150`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherRaiseQuotaOnlyChangesQuotaAuditedOnce_V8_V8a_V8b`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherUpdateRaiseQuota_V8`

#### Scenario: V8a raise quota leaves other fields
- **WHEN** an admin calls `UpdateVoucher` with `quota=150`
- **THEN** discount, min spend, max discount, scope and `ends_at` SHALL be unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherRaiseQuotaOnlyChangesQuotaAuditedOnce_V8_V8a_V8b`

#### Scenario: V8b raise quota is audited once
- **WHEN** an admin calls `UpdateVoucher` with `quota=150`
- **THEN** the system SHALL write exactly one `voucher.update` audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherRaiseQuotaOnlyChangesQuotaAuditedOnce_V8_V8a_V8b`

#### Scenario: V9 move end date
- **WHEN** an admin calls `UpdateVoucher` with an `ends_at` later than `starts_at` and later than now
- **THEN** the system SHALL return the voucher with the new `ends_at`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherMoveEndDate_V9_V9c`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherUpdateMoveEndsAt_V9`

#### Scenario: V9a new end date reopens the window
- **WHEN** `ValidateAndReserve` is called after the old end date and before the new one
- **THEN** the system SHALL return `valid=true`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_admin_test.go` `TestUpdateVoucher_V9_V9a_moveEndDateReopensWindow`

#### Scenario: V9b ends_at at or before now is refused
- **WHEN** an admin calls `UpdateVoucher` with `ends_at` before the current time or exactly equal to it
- **THEN** the system SHALL return `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherEndsAtNotInFutureIsInvalid_V9b`

#### Scenario: V9c ends_at one second after now is accepted
- **WHEN** an admin calls `UpdateVoucher` with `ends_at` = now + 1 second
- **THEN** the system SHALL return the voucher with that `ends_at`
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_admin_test.go` `TestUpdateVoucher_V9b_V9c_endsAtBoundaryAgainstNow`

#### Scenario: V10 quota below used is refused
- **WHEN** an admin calls `UpdateVoucher` with `quota=30` on a voucher with `used=40`
- **THEN** the system SHALL return `INVALID_ARGUMENT` and leave the voucher unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherQuotaRulesRefused_V10_V10a_V11_V16a`

#### Scenario: V10a refused quota writes no audit
- **WHEN** an admin calls `UpdateVoucher` with `quota=30` on a voucher with `used=40`
- **THEN** the system SHALL write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherQuotaRulesRefused_V10_V10a_V11_V16a`

#### Scenario: V11 quota lowered is refused
- **WHEN** an admin calls `UpdateVoucher` with a quota above `used` but lower than the current quota
- **THEN** the system SHALL return `INVALID_ARGUMENT`, leave the voucher unchanged and write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherQuotaRulesRefused_V10_V10a_V11_V16a`

#### Scenario: V12 fully used voucher with the same quota and a new end date is accepted
- **WHEN** an admin calls `UpdateVoucher` with `quota=100` and a valid `ends_at` on a fully used voucher with quota 100 and used 100
- **THEN** the system SHALL accept the call because the new quota is at least `used` and at least the current quota
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherFullyUsedSameQuotaWithNewEndDate_V12_V12b_V12c`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherUpdateQuotaEqualToCurrentWithEndsAt_V12b`

#### Scenario: V12a same quota and no end date is nothing to change
- **WHEN** an admin calls `UpdateVoucher` with `quota` equal to the current quota and no `ends_at`
- **THEN** the system SHALL return `INVALID_ARGUMENT` with message "nothing to change" and write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherSameQuotaNoEndDateIsNothingToChange_V12a`

#### Scenario: V12b quota equal to current with ends_at
- **WHEN** an admin calls `UpdateVoucher` with `quota` equal to the current quota and a valid `ends_at`
- **THEN** the system SHALL return the voucher with the new `ends_at` and `quota` unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherFullyUsedSameQuotaWithNewEndDate_V12_V12b_V12c`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherUpdateQuotaEqualToCurrentWithEndsAt_V12b`

#### Scenario: V12c quota equal to current with ends_at is audited once
- **WHEN** an admin calls `UpdateVoucher` with `quota` equal to the current quota and a valid `ends_at`
- **THEN** the system SHALL write exactly one `voucher.update` audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherFullyUsedSameQuotaWithNewEndDate_V12_V12b_V12c`

#### Scenario: V12d quota greater than used and greater than current
- **WHEN** an admin calls `UpdateVoucher` with `quota=101` on a voucher with quota 100 and used 100
- **THEN** the system SHALL return the voucher with `quota=101`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherQuotaOneAboveFullyUsed_V12d`

#### Scenario: V13 end date not after start is refused
- **WHEN** an admin calls `UpdateVoucher` with `ends_at` equal to or before `starts_at`
- **THEN** the system SHALL return `INVALID_ARGUMENT` with no audit entry and the voucher unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_admin_test.go` `TestUpdateVoucher_V13_endsAtNotAfterStartsAtRefused`

#### Scenario: V14 nothing to change
- **WHEN** an admin calls `UpdateVoucher` with neither `ends_at` nor `quota`
- **THEN** the system SHALL return `INVALID_ARGUMENT` and write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherNeitherFieldIsInvalid_V14`

#### Scenario: V15 inactive voucher cannot be edited
- **WHEN** an admin calls `UpdateVoucher` on an inactive voucher
- **THEN** the system SHALL return `FAILED_PRECONDITION` with no audit entry and the voucher unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherInactiveIsFailedPrecondition_V15`

#### Scenario: V15a unknown voucher on update
- **WHEN** an admin calls `UpdateVoucher` with an id that does not exist
- **THEN** the system SHALL return `NOT_FOUND` and write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherUnknownIsNotFoundWithoutAudit_V15a`

#### Scenario: V16 money fields are never altered by an update
- **WHEN** any successful `UpdateVoucher` is applied
- **THEN** the stored discount type, discount value, min spend, max discount and scope SHALL be identical before and after
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_admin_test.go` `TestUpdateVoucher_V16_moneyFieldsNeverAltered`, `contexts/growth/promotion/internal/store/voucher_update_invariants_test.go` `TestPostgresVoucherUpdateKeepsMoneyAndScopeForEveryInput_V16`

#### Scenario: V16a quota zero is refused
- **WHEN** an admin calls `UpdateVoucher` with `quota=0`
- **THEN** the system SHALL return `INVALID_ARGUMENT` and write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherQuotaRulesRefused_V10_V10a_V11_V16a`

#### Scenario: V16b unlimited voucher cannot become finite
- **WHEN** an admin calls `UpdateVoucher` with `quota=500` on a voucher whose current quota is 0
- **THEN** the system SHALL return `INVALID_ARGUMENT` and leave the quota at 0
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherUnlimitedCannotBecomeFiniteButEndDateMoves_V16b_V16c`

#### Scenario: V16c unlimited voucher end date can move
- **WHEN** an admin calls `UpdateVoucher` with only a valid `ends_at` on a voucher whose quota is 0
- **THEN** the system SHALL return the voucher with the new `ends_at` and quota 0
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherUnlimitedCannotBecomeFiniteButEndDateMoves_V16b_V16c`

#### Scenario: V16d race with a concurrent reservation
- **WHEN** `UpdateVoucher` with `quota=Q` runs concurrently with commits that make `used` exceed `Q` before the conditional UPDATE
- **THEN** the system SHALL return `INVALID_ARGUMENT` and the stored `quota` SHALL never be below `used`
- **VERIFIED BY**: `promotion` `internal/store` `TestPostgresVoucherUpdateAgainstConcurrentReservationsNeverBreaksQuotaInvariant_V16d`
- **VERIFIED BY**: `promotion` `internal/store` `TestPostgresVoucherConcurrentUpdatesNeverLowerQuotaBelowUsed_V16d`

#### Scenario: V16e lost race keeps the audit entry
- **WHEN** an `UpdateVoucher` loses the race of V16d after its audit append
- **THEN** the `voucher.update` audit entry SHALL remain and record the attempt (assumption, flagged for the human in LOCK.md)
- **VERIFIED BY**: `promotion` `internal/voucher` `TestUpdateVoucher_V16d_V16e_lostRaceIsInvalidKeepsAuditAndNeverBelowUsed`

#### Scenario: V16f concurrent deactivate during update
- **WHEN** a `DeactivateVoucher` commits between the validation and the conditional UPDATE of an `UpdateVoucher`
- **THEN** the conditional UPDATE, which also requires `active=true`, SHALL match no row and the call SHALL return `FAILED_PRECONDITION`
- **VERIFIED BY**: `promotion` `internal/store` `TestPostgresVoucherConcurrentDeactivateAndUpdateStayConsistent_V16f`
- **VERIFIED BY**: `promotion` `internal/voucher` `TestUpdateVoucher_V16f_deactivateBetweenValidationAndUpdateIsFailedPrecondition`

#### Scenario: V16g error precedence
- **WHEN** an admin write fails several checks at once
- **THEN** the system SHALL return the first applicable code in the order `UNAUTHENTICATED`, `PERMISSION_DENIED`, `NOT_FOUND`, `FAILED_PRECONDITION`, `INVALID_ARGUMENT`
- **VERIFIED BY**: `promotion` `internal/voucher` `TestUpdateVoucher_V16g_errorPrecedence`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestUpdateVoucherFailedPreconditionBeatsInvalidArgument_V16g`

#### Scenario: V17 non-admin cannot edit
- **WHEN** a seller token calls `UpdateVoucher`
- **THEN** the system SHALL return `PERMISSION_DENIED` and write no audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherNonAdminDeniedWithoutAudit_V17_V27a`

### Requirement: Duplicate voucher code is reported as ALREADY_EXISTS
The system SHALL return `ALREADY_EXISTS` when `CreateVoucher` is called with a code already in use. The duplicate-code pre-check SHALL run before the audit append, so a refused create writes no audit entry.

#### Scenario: V18 taken code is refused with an error
- **WHEN** an admin calls `CreateVoucher` with code SALE10 that already exists
- **THEN** the system SHALL return `ALREADY_EXISTS` with a message naming the code field, never `INTERNAL`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_duplicate_test.go` `TestCreateVoucherTypedDuplicateMapsToAlreadyExistsNamingCode_V18_V18c`, `contexts/growth/promotion/internal/store/voucher_duplicate_test.go` `TestPostgresVoucherCreateDuplicateCodeIsTyped_V18`

#### Scenario: V18a duplicate writes no audit
- **WHEN** an admin calls `CreateVoucher` with code SALE10 that already exists
- **THEN** the system SHALL write no audit entry and leave the existing voucher unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_admin_test.go` `TestCreateVoucher_V18_V18a_duplicateCodeRefusedWithoutAudit`

#### Scenario: V18b duplicate race has one winner
- **WHEN** two concurrent `CreateVoucher` calls use the same new code
- **THEN** exactly one SHALL succeed
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_duplicate_test.go` `TestPostgresVoucherCreateRaceOneWinnerTypedLoser_V18b_V18c`

#### Scenario: V18c duplicate race loser gets ALREADY_EXISTS
- **WHEN** two concurrent `CreateVoucher` calls use the same new code and one fails on the unique constraint
- **THEN** the failing call SHALL return `ALREADY_EXISTS`, never `INTERNAL`
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_duplicate_test.go` `TestPostgresVoucherCreateRaceOneWinnerTypedLoser_V18b_V18c`

#### Scenario: V19 gateway keeps the code
- **WHEN** the same duplicate call goes through the gateway
- **THEN** the gateway SHALL return Connect code `already_exists`, not `internal`
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_unavailable_test.go` `TestV19_DuplicateCreateKeepsAlreadyExists`

#### Scenario: V20 admin UI shows the duplicate message
- **WHEN** an admin submits the create form with a taken code in the admin app
- **THEN** the form SHALL show "code already exists" on the code field
- **VERIFIED BY**: `apps/admin/src/features/vouchers/CreateVoucherForm.test.tsx` `V20 shows the duplicate message on the code field and returns to the form`

#### Scenario: V20a no voucher added on duplicate
- **WHEN** an admin submits the create form with a taken code in the admin app
- **THEN** the voucher list SHALL contain no additional row
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_duplicate_test.go` `TestPostgresVoucherCreateDuplicateCodeIsTyped_V18`

### Requirement: Audit-down and promotion-down are distinguishable
The system SHALL fail closed on every admin voucher write and SHALL tell the browser which dependency is down. Invalid input SHALL be refused with its own code even while audit is down.

#### Scenario: V21 audit down on any admin voucher write
- **WHEN** `audit` is unavailable and an admin calls `CreateVoucher`, `DeactivateVoucher` or `UpdateVoucher` with valid input
- **THEN** `promotion` SHALL return `UNAVAILABLE` with `ErrorInfo{domain:"promotion.platform", reason:"AUDIT_UNAVAILABLE"}`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_audit_unavailable_test.go` `TestAdminVoucherWritesAuditDownUnavailableWithReason_V21_V21a`

#### Scenario: V21a audit down changes nothing
- **WHEN** `audit` is unavailable and an admin calls any admin voucher write with valid input
- **THEN** the system SHALL create or change no row
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_audit_unavailable_test.go` `TestAdminVoucherWritesAuditDownUnavailableWithReason_V21_V21a`

#### Scenario: V21b audit down with invalid input
- **WHEN** `audit` is unavailable and an admin calls `UpdateVoucher` with `quota=0`, or `CreateVoucher` with a taken code, or `DeactivateVoucher` with an unknown id
- **THEN** the system SHALL return `INVALID_ARGUMENT`, `ALREADY_EXISTS` or `NOT_FOUND` respectively and write nothing
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_audit_unavailable_test.go` `TestAdminVoucherWritesAuditDownInvalidInputKeepsOwnCode_V21b`

#### Scenario: V22 audit written before the change
- **WHEN** an admin write passes validation
- **THEN** the audit entry (`voucher.platform_create`, `voucher.deactivate` or `voucher.update`) SHALL be appended before the voucher row is written, with the admin id as actor and the voucher code as target
- **VERIFIED BY**: `promotion` `internal/voucher` `TestDeactivateVoucher_V22_auditBeforeWriteWithActorAndCode`
- **VERIFIED BY**: `promotion` `internal/voucher` `TestUpdateVoucher_V22_auditBeforeWriteWithActorAndCode`

#### Scenario: V23 gateway keeps the audit reason
- **WHEN** the gateway receives an upstream `UNAVAILABLE` carrying `ErrorInfo` reason `AUDIT_UNAVAILABLE`
- **THEN** it SHALL return Connect `unavailable` with `ErrorInfo` reason `AUDIT_UNAVAILABLE` and the message of the `msgServiceUnavailable` constant in `edge/gateway/internal/edge/forward.go` ("service unavailable")
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_unavailable_test.go` `TestV23_AuditUnavailableReasonKept_V23a_RawMessageDropped`

#### Scenario: V23a gateway never forwards the raw backend message
- **WHEN** the gateway sanitizes an upstream `UNAVAILABLE` carrying `ErrorInfo`
- **THEN** the response message SHALL NOT contain the upstream message text
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_unavailable_test.go` `TestV23_AuditUnavailableReasonKept_V23a_RawMessageDropped`

#### Scenario: V24 gateway reports promotion down
- **WHEN** `promotion` cannot be reached from the gateway on an admin voucher write
- **THEN** the gateway SHALL return Connect `unavailable` with `ErrorInfo{domain:"promotion.platform", reason:"PROMOTION_UNAVAILABLE"}`
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_unavailable_test.go` `TestV24_PromotionUnreachableReportsPromotionUnavailable`

#### Scenario: V25 upstream unavailable without ErrorInfo stays generic
- **WHEN** an upstream `UNAVAILABLE` carries no `ErrorInfo` and the upstream is not promotion
- **THEN** the gateway SHALL return `unavailable` with no `ErrorInfo` reason
- **VERIFIED BY**: `edge/gateway/internal/edge/promotion_unavailable_test.go` `TestV25_NonPromotionUnavailableHasNoReason`

#### Scenario: V26 admin UI audit-down message
- **WHEN** an admin submits create while `audit` is down
- **THEN** the admin app SHALL show "audit is down, nothing created"

#### Scenario: V26a admin UI audit-down message on stop and edit
- **WHEN** an admin submits stop or edit while `audit` is down
- **THEN** the admin app SHALL show "audit is down, nothing changed"
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherActions.test.tsx` `V26a shows the audit-down change message and keeps the form open`

#### Scenario: V27 admin UI promotion-down message
- **WHEN** an admin submits create while `promotion` is down
- **THEN** the admin app SHALL show "promotion is down, nothing created"
- **VERIFIED BY**: `apps/admin/src/features/vouchers/actions.test.ts` `V27 explains that nothing was created when promotion is down`

#### Scenario: V27b admin UI promotion-down on stop and edit
- **WHEN** an admin submits stop or edit while `promotion` is down
- **THEN** the admin app SHALL show "promotion is down, nothing changed"
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherActions.test.tsx` `V27b shows the promotion-down change message and keeps the form open`

#### Scenario: V27c the two messages differ
- **WHEN** the admin app shows either outage message
- **THEN** it SHALL NOT show the other message
- **VERIFIED BY**: `apps/admin/src/features/vouchers/actions.test.ts` `V27c the audit and promotion messages differ and never mention each other`

#### Scenario: V27a non-admin write is denied before audit
- **WHEN** a token without scope admin calls any admin voucher write
- **THEN** the system SHALL return `PERMISSION_DENIED` without writing an audit entry
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_admin_test.go` `TestUpdateVoucherNonAdminDeniedWithoutAudit_V17_V27a`, `contexts/growth/promotion/internal/rpc/audit_test.go` `TestCreateVoucherPlatformDeniedWritesNoAudit`

### Requirement: Gap rows closed
The documentation SHALL no longer list gaps G9, G10 and G11.

#### Scenario: V34 gaps removed
- **WHEN** a reader opens `docs/frontend/gaps.md` after this change
- **THEN** the file SHALL contain no row whose id is G9, G10 or G11
- **VERIFIED BY**: `tools/asdlc/tests/test_frontend_gaps_doc.py` `test_closed_gaps_stay_closed`

#### Scenario: V35 other gaps untouched
- **WHEN** a reader compares `docs/frontend/gaps.md` on the branch with the base this change is applied to
- **THEN** rows G9, G10 and G11 are removed, no row is added, and every remaining row is byte-identical to the base, without any other change
- **VERIFIED BY**: `tools/asdlc/tests/test_frontend_gaps_doc.py` `test_gaps_table_is_well_formed`

### Requirement: CreateVoucher refuses invalid terms

`CreateVoucher` SHALL return `INVALID_ARGUMENT` naming the field, before the duplicate-code check and before any audit append, when: `quota` is negative; `discount_type` is unspecified; `discount_value` is zero or negative; `discount_type` is percent and `discount_value` is outside 1..100; `ends_at` is before or equal to `starts_at`; `min_spend` is negative; or `max_discount` is negative. These checks apply to both PLATFORM and SHOP scope. Existing refusals (blank code, `per_user_limit` outside 0..1000, duplicate code) and the authorisation rule are unchanged, and authorisation SHALL run before these checks. `UpdateVoucher` already refuses a quota below `used`, an `ends_at` not after `starts_at` and an unchanged call, and sets no other term, so it is unchanged.

#### Scenario: Negative quota is refused
- **WHEN** an admin calls `CreateVoucher` with `quota = -1`, and again with 0 and with 1
- **THEN** the first fails `INVALID_ARGUMENT` naming `quota` and writes no row and no audit entry; 0 (unlimited) and 1 are created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNegativeQuota`

#### Scenario: Percent outside 1 to 100 is refused
- **WHEN** an admin creates a percent voucher with `discount_value` 0, 101, then 1 and 100
- **THEN** 0 and 101 fail `INVALID_ARGUMENT` and create nothing; 1 and 100 are created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherPercentBounds`

#### Scenario: Unspecified discount type is refused
- **WHEN** an admin calls `CreateVoucher` with `discount_type` unspecified
- **THEN** the call fails `INVALID_ARGUMENT` naming `discount_type` and creates nothing
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesUnspecifiedDiscountType`

#### Scenario: End not after start is refused
- **WHEN** an admin calls `CreateVoucher` with `ends_at` one second before `starts_at`, with `ends_at` equal to `starts_at`, and with `ends_at` one second after
- **THEN** the first two fail `INVALID_ARGUMENT` naming `ends_at` and create nothing; the third is created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherEndsNotAfterStartsRefused`

#### Scenario: Non-positive discount value is refused
- **WHEN** an admin calls `CreateVoucher` with a fixed discount and `discount_value` 0, then -1, then 1
- **THEN** 0 and -1 fail `INVALID_ARGUMENT` naming `discount_value` and create nothing; 1 is created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNonPositiveDiscountValue`

#### Scenario: Negative minimum spend is refused
- **WHEN** an admin calls `CreateVoucher` with `min_spend = -1`, and again with 0
- **THEN** the first fails `INVALID_ARGUMENT` naming `min_spend`; 0 is created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNegativeMinSpend`

#### Scenario: Negative maximum discount is refused
- **WHEN** an admin calls `CreateVoucher` with `max_discount = -1`, and again with 0 and with 1
- **THEN** the first fails `INVALID_ARGUMENT` naming `max_discount` and writes no row, no event and no audit entry; 0 (uncapped) and 1 are created
- **VERIFIED BY**: `promotion` `internal/voucher` `TestCreateVoucherRefusesNegativeMaxDiscount`

#### Scenario: A buyer gets PermissionDenied before validation
- **WHEN** a principal without `listing.write` or admin scope calls `CreateVoucher` with `quota = -1`
- **THEN** the call fails `PERMISSION_DENIED`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestPerUserFieldsKeepAuthz`

### Requirement: A voucher update is all or nothing

`UpdateVoucher` SHALL write `ends_at`, `quota`, `per_user_limit` and `new_user_only` in one conditional UPDATE. When any condition or constraint refuses the write, none of the fields SHALL change.

#### Scenario: A failed update of several fields changes none
- **WHEN** an admin sends a valid `ends_at` and `quota` together with a `per_user_limit` that the database refuses
- **THEN** the call fails and `ends_at`, `quota` and `per_user_limit` are unchanged; the same request with an accepted limit changes all three
- **VERIFIED BY**: `promotion` `internal/voucher` `TestUpdateVoucherChangesAllFieldsOrNone`

#### Scenario: Per-user rules refused by kind leave the quota unchanged
- **WHEN** the store receives a valid quota with a per-user change for a VOUCHER_KIND_NEW_USER voucher
- **THEN** it refuses the write and neither field changes
- **VERIFIED BY**: `promotion` `internal/store` `TestPostgresVoucherUpdateRefusedByKindChangesNothing`

### Requirement: Admin app screens for stop and edit, and the buyer text of a refusal
The admin app SHALL let an admin stop a voucher and edit its end date and quota from `/admin/vouchers`, and the buyer app SHALL tell the buyer a stopped voucher no longer applies. Only sessions holding `voucher.view` SHALL reach the voucher screens, and only those holding `voucher.edit` SHALL run their server actions.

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
- **WHEN** a session holding `admin` and `promotion.admin` but no voucher permission opens `/admin/vouchers`, `/admin/vouchers/new` or a voucher detail, or runs the create, stop or edit action
- **THEN** the app SHALL show the forbidden screen or return the forbidden result, and SHALL send no request to the gateway
- **VERIFIED BY**: apps/admin `src/app/admin/vouchers/**/page.test.tsx` and `src/features/vouchers/actions.test.ts` "(admin token without promotion.admin)"

#### Scenario: V33 create dialog no longer claims immutability
- **WHEN** an admin opens the create confirmation dialog
- **THEN** the dialog text SHALL NOT state that a voucher cannot be changed after creation
- **VERIFIED BY**: `apps/admin/src/features/vouchers/CreateVoucherForm.test.tsx` `V33 the confirmation dialog does not claim the voucher is immutable`

### Requirement: Admin can delete a finished platform voucher

`VoucherService.DeleteVoucher(voucher_id)` SHALL require a user with `voucher.edit` and write the audit event `voucher.delete` first; when audit is down it SHALL answer `UNAVAILABLE` with `AUDIT_UNAVAILABLE` and change nothing. It SHALL accept only a voucher that is not of a shop, has no `owner_user_id`, and is stopped or has ended; otherwise it SHALL answer `FAILED_PRECONDITION` and write no audit event, with the reason `VOUCHER_OF_SHOP` for a voucher of a shop, `VOUCHER_BOUND` for a voucher with an owner and `VOUCHER_STILL_RUNNING` for one that runs or is still to start. An unknown or archived voucher SHALL get `NOT_FOUND`.

A voucher without a reservation SHALL be removed and its code SHALL be free again. A voucher with one SHALL be archived: `archived_at` is set, `active` is false, `ListVouchers` and the saves of buyers no longer hold it, `GetVoucher` answers `NOT_FOUND`, and its code stays taken. The response SHALL tell with `archived` which of the two happened.

The event SHALL hold `used`, which is `true` exactly when the voucher is archived: any reservation counts, also one whose order is placed but not yet counted in `Voucher.used`. The decision and the event SHALL be taken while the voucher row is locked, so a reservation that arrives during the deletion is either in both or refused.

#### Scenario: Voucher delete: An unused voucher is removed and its code is free
- **WHEN** an admin deletes a stopped platform voucher that nobody used, and creates a voucher with the same code
- **THEN** the response has `archived` false, one `voucher.delete` event names the code, the list no longer has the old voucher, and the new one is created
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestDeletingAnUnusedVoucherFreesItsCode`

#### Scenario: Voucher delete: A used voucher is archived
- **WHEN** an admin deletes a voucher that ended after one redemption, and the same reservation is replayed, a new one is tried, and the code is created again
- **THEN** the response has `archived` true, the replay gets the stored discount, the new reservation is refused as inactive, the lists and `GetVoucher` no longer show the voucher, and the code is `ALREADY_EXISTS`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestDeletingAUsedVoucherArchivesIt`

#### Scenario: Voucher delete: The audit event agrees with the decision
- **WHEN** an admin deletes a voucher without a reservation, one with a reservation that is not committed yet, and one that gets its first reservation just before the row is locked
- **THEN** the event of the first has `used` false and the response `archived` false, and the other two have `used` true and `archived` true
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_delete_test.go` `TestTheDeletionAuditFollowsTheReservations`, `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAReservationAndADeletionNeverMissEachOther`

#### Scenario: Voucher delete: Only a finished platform voucher can be deleted
- **WHEN** an admin tries to delete a running voucher, one that has not started, a stopped shop voucher, a stopped voucher of a buyer, an unknown id and an archived voucher
- **THEN** the running and the upcoming voucher get `FAILED_PRECONDITION` with `VOUCHER_STILL_RUNNING`, the shop one with `VOUCHER_OF_SHOP`, the bound one with `VOUCHER_BOUND`, the others `NOT_FOUND`, no audit event is written and nothing changes
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestOnlyAFinishedPlatformVoucherCanBeDeleted`

#### Scenario: Voucher delete: Only voucher.edit may delete
- **WHEN** a visitor, a seller and a member without `voucher.edit` delete a stopped voucher
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and no audit event is written
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestOnlyAPromotionAdminDeletesAVoucher`

#### Scenario: Voucher delete: Audit down changes nothing
- **WHEN** an admin deletes a stopped voucher while audit is down
- **THEN** the call answers `UNAVAILABLE` with `AUDIT_UNAVAILABLE` and the voucher is still listed
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestNoVoucherIsDeletedWhileAuditIsDown`, `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAnUnconfirmedDeletionChangesNothing`

### Requirement: Admin app screens for the deletion

`/admin/vouchers` and the voucher page SHALL show "Xóa voucher" on a stopped or ended voucher and on no other. It SHALL open a dialog that names the code and says that the voucher leaves the lists, that placed orders keep their discount and that this cannot be undone. A refusal SHALL be shown in the dialog in Vietnamese. After a deletion from the voucher page the admin SHALL be on the list.

#### Scenario: Voucher delete: The control shows on finished vouchers only
- **WHEN** the list has a running, an upcoming, a used-up, a stopped and an ended voucher
- **THEN** only the last two rows have "Xóa voucher"
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `shows on stopped and ended vouchers only`

#### Scenario: Voucher delete: The admin confirms the deletion
- **WHEN** the admin presses "Xóa voucher", reads the dialog and confirms
- **THEN** `DeleteVoucher` runs once with the voucher id, the dialog closes, and the voucher page leads to the list
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `deletes once after the confirmation`, `returns to the list from the voucher page`

#### Scenario: Voucher delete: A refusal stays in the dialog
- **WHEN** the call fails because audit is down, because the voucher runs again or because it is gone
- **THEN** the dialog stays open with a Vietnamese text for that case
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `keeps the dialog open with the reason of a refusal`, `apps/admin/src/features/vouchers/actions.test.ts` `a refused deletion has a text for each reason`

#### Scenario: Voucher delete: A deleted voucher leaves the lists in the browser
- **WHEN** an admin stops and deletes a voucher that a buyer saved and used
- **THEN** it is neither in the admin list nor on `/vouchers` of the buyer, and the old order still shows its discount
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/saved_vouchers.feature` `A buyer saves a voucher, uses it, and an admin deletes it`
