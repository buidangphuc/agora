## ADDED Requirements

### Requirement: Provider refunds are for administrators

`ListProviderRefunds` and `ResolveProviderRefund` SHALL require the scope `admin`; a visitor gets `UNAUTHENTICATED`, every other caller `PERMISSION_DENIED`. A decision SHALL write the audit event `payment.refund_resolve` first; when the audit write fails, the call SHALL fail with `UNAVAILABLE` and change nothing. The list SHALL be paged, oldest first, and filtered by status or to money that fits no order.

#### Scenario: Provider refund access: only an admin sees and decides
- **WHEN** a visitor, a buyer, a seller and a service list provider refunds or decide one
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestOnlyAnAdminSeesAndDecidesProviderRefunds`

#### Scenario: Provider refund access: a decision is audited first
- **WHEN** an admin decides a refund while audit is down, and again when it is up
- **THEN** the first call fails with `UNAVAILABLE` and the refund stays FAILED; the second writes one event with the decision and the amount
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestARefundDecisionIsAuditedFirst`

#### Scenario: Provider refund access: a malformed decision changes nothing
- **WHEN** a decision has no id, no resolution, no note for a payment by hand, or names an unknown refund
- **THEN** it fails with `INVALID_ARGUMENT` or `NOT_FOUND` and no audit event is written
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestAMalformedRefundDecisionChangesNothing`

#### Scenario: Provider refund access: the list is paged and filtered
- **WHEN** an admin reads 3 refunds two at a time, only the unmatched ones, or sends a bad cursor
- **THEN** the pages hold 2 and 1 rows, the filter returns the unmatched ones, and the bad cursor is refused
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestTheRefundListIsPagedAndFiltered`
