# payment-access-control Specification

## Purpose
Defines when the mock payment path is available, so that it can never settle real orders outside local and test
environments.

## Requirements

### Requirement: Mock payments are opt-in

`ProcessMockPayment` SHALL be refused with `failed_precondition` unless `payment` runs with `MOCK_DATA` naming the `payment-provider` adapter (see `payment-service-runtime`). The local compose stack enables it. `MOCK_PAYMENTS` SHALL NOT enable it.

#### Scenario: The local stack settles a checkout through the mock payment

- **WHEN** a buyer places an order on the local stack and pays with the mock payment
- **THEN** the payment succeeds and the order becomes paid
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/plp_settlement_credit.feature` `Paying an order credits its seller with the paid amount`; `contexts/payment/payment/internal/rpc/mock_gate_test.go` `TestMockDataProviderSettlesThroughRealPath`

#### Scenario: A stack without the adapter refuses the mock payment

- **WHEN** `payment` runs with `MOCK_DATA` empty and a buyer calls `ProcessMockPayment`
- **THEN** the call fails with `failed_precondition` and the order stays pending
- **VERIFIED BY**: `payment` `internal/rpc` `TestProcessMockPayment_DisabledByDefault`

### Requirement: Payouts require the seller scope

`RequestPayout` SHALL require the caller to hold `listing.write`, in addition to acting on
their own wallet. A caller without it SHALL get `PERMISSION_DENIED` and no payout SHALL be recorded.

#### Scenario: A buyer cannot request a payout

- **WHEN** a logged-in buyer, who holds no `listing.write`, calls `RequestPayout` for their own id through the
  gateway
- **THEN** the call fails with `permission_denied` and the buyer's wallet ledger has no `PAYOUT` entry
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_access_test.go` `TestPayoutRequiresListingWrite`

#### Scenario: A seller can still request a payout

- **WHEN** a seller with an available balance calls `RequestPayout` for part of it through the gateway
- **THEN** a `PAYOUT` entry for that amount appears in the seller's wallet ledger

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
