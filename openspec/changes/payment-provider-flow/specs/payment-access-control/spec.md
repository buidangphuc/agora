## ADDED Requirements

### Requirement: A payment attempt belongs to its buyer

`StartPayment` SHALL be for a user who is the buyer of every order; a visitor gets `UNAUTHENTICATED` and every other caller `PERMISSION_DENIED`, an admin included. `GetPaymentAttempt` SHALL answer the buyer of the attempt and an admin. `CompleteMockPayment` SHALL be for the buyer of the attempt only and SHALL be refused with `FAILED_PRECONDITION` without the mock provider. `HandleProviderCallback` SHALL require a service principal with the scope `payment.callback`.

#### Scenario: Provider payment access: only the buyer starts a payment
- **WHEN** a visitor, another buyer, an admin and a service start a payment for a buyer's order, and the buyer includes a foreign order
- **THEN** the visitor gets `UNAUTHENTICATED`, the others get `PERMISSION_DENIED`, and only the buyer's own orders open an attempt
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestStartPaymentIsForTheBuyerOfEveryOrder`

#### Scenario: Provider payment access: an attempt is read by its buyer or an admin
- **WHEN** the buyer, an admin, a visitor and another buyer read an attempt
- **THEN** the buyer and the admin get it, the visitor gets `UNAUTHENTICATED` and the other buyer `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestAnAttemptIsReadByItsBuyerOrAnAdmin`

#### Scenario: Provider payment access: only the buyer completes a mock payment
- **WHEN** another buyer or an admin completes the mock payment of an attempt, or the service runs without `MOCK_DATA`
- **THEN** the call fails with `PERMISSION_DENIED`, or with `FAILED_PRECONDITION` without the mock provider
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestOnlyTheBuyerCompletesAMockPaymentAndOnlyWithMockData`

#### Scenario: Provider payment access: a callback comes only from the gateway
- **WHEN** a user with the scope name, an admin, or a service without the scope calls `HandleProviderCallback` with a validly signed request
- **THEN** each gets `PERMISSION_DENIED` and nothing is settled; the gateway principal gets the answer of the adapter
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/attempt_test.go` `TestAProviderCallbackComesOnlyFromTheGateway`
