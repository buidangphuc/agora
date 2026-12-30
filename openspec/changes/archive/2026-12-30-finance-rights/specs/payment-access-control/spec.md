## RENAMED Requirements

- FROM: `### Requirement: Provider refunds are for administrators`
- TO: `### Requirement: Provider refunds are for the refund permissions`

## MODIFIED Requirements

### Requirement: A payment attempt belongs to its buyer

`StartPayment` SHALL be for a user who is the buyer of every order; a visitor gets `UNAUTHENTICATED` and every other caller `PERMISSION_DENIED`, staff included. `GetPaymentAttempt` SHALL answer the buyer of the attempt and a user with `payment.view`. `CompleteMockPayment` SHALL be for the buyer of the attempt only and SHALL be refused with `FAILED_PRECONDITION` without the mock provider. `HandleProviderCallback` SHALL require a service principal with the scope `payment.callback`.

#### Scenario: Provider payment access: only the buyer starts a payment
- **WHEN** a visitor, another buyer, a member of the staff and a service start a payment for a buyer's order, and the buyer includes a foreign order
- **THEN** the visitor gets `UNAUTHENTICATED`, the others get `PERMISSION_DENIED`, and only the buyer's own orders open an attempt
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestStartPaymentIsForTheBuyerOfEveryOrder`

#### Scenario: Provider payment access: an attempt is read by its buyer or an admin
- **WHEN** the buyer, a member with `payment.view`, a visitor and another buyer read an attempt
- **THEN** the buyer and the member get it, the visitor gets `UNAUTHENTICATED` and the other buyer `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestAnAttemptIsReadByItsBuyerOrAnAdmin`

#### Scenario: Provider payment access: only the buyer completes a mock payment
- **WHEN** another buyer or a member of the staff completes the mock payment of an attempt, or the service runs without `MOCK_DATA`
- **THEN** the call fails with `PERMISSION_DENIED`, or with `FAILED_PRECONDITION` without the mock provider
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestOnlyTheBuyerCompletesAMockPaymentAndOnlyWithMockData`

#### Scenario: Provider payment access: a callback comes only from the gateway
- **WHEN** a user with the scope name, a member of the staff, or a service without the scope calls `HandleProviderCallback` with a validly signed request
- **THEN** each gets `PERMISSION_DENIED` and nothing is settled; the gateway principal gets the answer of the adapter
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestAProviderCallbackComesOnlyFromTheGateway`

### Requirement: Provider refunds are for the refund permissions

`ListProviderRefunds` and `ResolveProviderRefund` SHALL require `refund.view` and `refund.decide` of a principal of type user; a visitor gets `UNAUTHENTICATED`, every other caller `PERMISSION_DENIED`. A decision SHALL write the audit event `payment.refund_resolve` first; when the audit write fails, the call SHALL fail with `UNAVAILABLE` and change nothing. The list SHALL be paged, oldest first, and filtered by status or to money that fits no order.

#### Scenario: Provider refund access: only an admin sees and decides
- **WHEN** a visitor, a buyer, a seller and a service list provider refunds or decide one
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestOnlyAnAdminSeesAndDecidesProviderRefunds`

#### Scenario: Provider refund access: a decision is audited first
- **WHEN** a member with `refund.decide` decides a refund while audit is down, and again when it is up
- **THEN** the first call fails with `UNAVAILABLE` and the refund stays FAILED; the second writes one event with the decision and the amount
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestARefundDecisionIsAuditedFirst`

#### Scenario: Provider refund access: a malformed decision changes nothing
- **WHEN** a decision has no id, no resolution, no note for a payment by hand, or names an unknown refund
- **THEN** it fails with `INVALID_ARGUMENT` or `NOT_FOUND` and no audit event is written
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/provider_refund_test.go` `TestAMalformedRefundDecisionChangesNothing`

#### Scenario: Provider refund access: the list is paged and filtered
- **WHEN** a member with `refund.view` reads 3 refunds two at a time, only the unmatched ones, or sends a bad cursor
- **THEN** the pages hold 2 and 1 rows, the filter returns the unmatched ones, and the bad cursor is refused
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestTheRefundListIsPagedAndFiltered`
