# admin-refund-audit Specification

## Purpose
Admin refunds in `payment` are written to the audit log before they are applied, fail closed when audit is unavailable, and never double-refund on retry.

## Requirements

### Requirement: Admin refunds are audited before they are applied

When `PaymentService.RefundPayment` is called by a principal of type user holding `payment.refund`, the system SHALL write one `audit` event with `action=payment.admin_refund`, `target_type=payment`, `target_id` equal to the payment id, `actor_id` equal to the caller's id and `metadata` holding `order_id` and `amount`, and only then apply the refund. Calls that are refused before the audit write SHALL write no event.

#### Scenario: Admin refund writes one audit event and refunds
- **WHEN** a member with `payment.refund` and user id "adm-1" refunds 200000 of a PAID payment "P-1" of order "O-1" with a fresh refund id
- **THEN** the call returns success, the payment reads PARTIALLY_REFUNDED with refunded amount 200000, and exactly one audit event exists with action `payment.admin_refund`, target_type `payment`, target_id "P-1", actor_id "adm-1" and metadata `order_id`="O-1", `amount`="200000"
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundWritesAuditEvent`

#### Scenario: Audit is written before the refund
- **WHEN** a staff refund runs
- **THEN** the recorded call order is the audit write first and the refund second
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditBeforeRefund`

#### Scenario: Admin refund is audited end to end
- **WHEN** a member with `payment.refund` refunds 200000 of a PAID payment through the gateway
- **THEN** the call succeeds and QueryAuditLog by target_type `payment` and the payment id returns exactly one event with action `payment.admin_refund`, the member's user id as actor and metadata `amount`="200000"
- **VERIFIED BY**: e2e `features/payment/admin_refund_audit.feature` `Admin refund is audited`

#### Scenario: Admin who is the order's seller is audited
- **WHEN** a user holding `payment.refund` who is also the seller of the order refunds 200000 of a PAID payment
- **THEN** the call returns success and exactly one audit event exists with action `payment.admin_refund` and that user's id as actor
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminWhoIsSellerRefundIsAudited`

#### Scenario: Payment audit: Audit is called as the service principal
- **WHEN** the audit client sends WriteAuditEvent
- **THEN** the outgoing principal metadata is id `service-payment`, type `service`, scopes `audit.write`, and the caller's own principal metadata is absent
- **VERIFIED BY**: `payment` `internal/upstream` `TestAuditWriterUsesServicePrincipal`

#### Scenario: Reason is not copied into the audit event
- **WHEN** a member with `payment.refund` refunds with reason "buyer complaint 123"
- **THEN** the audit event metadata keys are exactly `order_id` and `amount`
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditMetadataKeys`

#### Scenario: Refusal before the audit write writes no event
- **WHEN** a member with `payment.refund` calls RefundPayment with an empty payment id, an invalid refund id, a non-positive amount, or an unknown payment id
- **THEN** the call returns `InvalidArgument` (first three) or `NotFound` (last) and no audit event is written
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundRefusedBeforeAuditWritesNothing`

#### Scenario: Unauthenticated caller writes no event
- **WHEN** a call to RefundPayment carries no principal
- **THEN** the call returns `Unauthenticated` and no audit event is written
- **VERIFIED BY**: `payment` `internal/rpc` `TestRefundPaymentAnonymousNoAudit`

### Requirement: Admin refunds fail closed when audit is unavailable

If the audit event cannot be written (`audit` returns an error or times out after 2 s), a `RefundPayment` by `payment.refund` SHALL return `Unavailable` with message `audit trail unavailable` and the payment status, refund rows and ledger SHALL be unchanged. `UPSTREAM_AUDIT_ADDR` SHALL be required in every ENV and an empty one SHALL refuse startup; there is no mode without an audit writer.

#### Scenario: Audit error leaves the ledger unchanged
- **WHEN** `audit` returns an error during a staff refund of a PAID payment
- **THEN** the call returns `Unavailable` with message `audit trail unavailable`, the payment still reads PAID with refunded amount 0 and 0 refunds, and the seller's REFUND_DEDUCTION entries are 0
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditErrorFailsClosed`

#### Scenario: Audit timeout is bounded and refuses the refund
- **WHEN** `audit` does not answer within the SDK audit write bound of 2 s during a staff refund
- **THEN** the call returns `Unavailable` within 3 s and no refund is applied
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundAuditTimeoutFailsClosed`

#### Scenario: Audit down refuses the admin refund end to end
- **WHEN** `audit` is stopped and a member with `payment.refund` refunds 200000 of a PAID payment through the gateway (the gateway forwards writes once, no retry)
- **THEN** the call fails with connect code `unavailable`, and after `audit` is started again the payment read by the buyer reads PAID with refunded amount 0 and `assert_no_event` for the payment passes
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_audit_test.go` `TestAdminRefundAuditErrorFailsClosed`; `contexts/payment/payment/internal/rpc/refund_audit_test.go` `TestAdminRefundAuditErrorLeavesLedgerUnchanged`; `contexts/payment/payment/internal/rpc/refund_audit_test.go` `TestAdminRefundAuditTimeoutFailsClosed`; `contexts/payment/payment/internal/upstream/audit_test.go` `TestAuditWriterUpstreamErrorIsReturned`

#### Scenario: Payment audit: no audit upstream configured
- **WHEN** `config.Load()` runs with `ENV=local` and `UPSTREAM_AUDIT_ADDR` empty, and again with `ENV=production`
- **THEN** each call returns an error naming `UPSTREAM_AUDIT_ADDR`, so no service without an audit writer can start
- **VERIFIED BY**: `payment` `internal/config` `TestUpstreamAddrsRequiredInEveryEnv`

### Requirement: A retried admin refund never double-refunds

The refund SHALL remain idempotent by `refund_id` and capped by the refundable remainder on the staff path, including after a failure that follows a successful audit write.

#### Scenario: Retry after audit success and refund failure refunds once
- **WHEN** a staff refund of 200000 with refund id "R-1" gets a successful audit write and then a failing ledger update (`Internal`), and the same request is retried with the ledger healthy
- **THEN** the first call returns `Internal`, the retry returns success, the payment reads refunded amount 200000 with 1 refund, the seller's REFUND_DEDUCTION entries are exactly -200000, and the audit trail holds 2 `payment.admin_refund` events for the payment
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundRetryAfterFailureRefundsOnce`

#### Scenario: Replay of an applied refund id does not move money again
- **WHEN** a member with `payment.refund` sends the same refund id and amount twice after the first succeeded
- **THEN** both calls return success with the same refund, the payment reads refunded amount 200000 with 1 refund, and the seller's REFUND_DEDUCTION entries are exactly -200000
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundReplayIsIdempotent`

#### Scenario: Refund above the remainder is refused on the admin path
- **WHEN** a member with `payment.refund` refunds 300001 of a payment with 300000 refundable remaining
- **THEN** the call returns `FailedPrecondition` and the payment's refunded amount is unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestAdminRefundExceedsRemainderRefused`

### Requirement: Seller refunds are not audited and not affected by audit availability

A refund by the order's seller (no `payment.refund`) SHALL make no audit call and SHALL NOT depend on `audit`. A caller who is neither the seller nor a holder of `payment.refund` SHALL be denied with `PermissionDenied` and no event.

#### Scenario: Seller refund writes no audit event
- **WHEN** the order's seller refunds 200000 of a PAID payment
- **THEN** the call returns success, the payment reads PARTIALLY_REFUNDED, and zero audit events exist for the payment
- **VERIFIED BY**: `payment` `internal/rpc` `TestSellerRefundWritesNoAudit`

#### Scenario: Seller refund succeeds while audit is down
- **WHEN** `audit` errors and the order's seller refunds 200000 of a PAID payment
- **THEN** the call returns success and the payment reads PARTIALLY_REFUNDED with refunded amount 200000
- **VERIFIED BY**: `payment` `internal/rpc` `TestSellerRefundIgnoresAuditOutage`

#### Scenario: Non-seller non-admin is denied without an event
- **WHEN** a USER principal that is not the order's seller and holds no `payment.refund` calls RefundPayment
- **THEN** the call returns `PermissionDenied`, no refund is applied and no audit event is written
- **VERIFIED BY**: `payment` `internal/rpc` `TestRefundPaymentNonSellerDeniedNoAudit`

#### Scenario: Non-admin buyer cannot trigger an admin audit
- **WHEN** the buyer of the payment calls RefundPayment
- **THEN** the call fails with connect code `permission_denied`, the payment is unchanged and `assert_no_event` for the payment passes
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/refund_audit_test.go` `TestRefundPaymentNonSellerDeniedNoAudit`
