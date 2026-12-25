## ADDED Requirements

### Requirement: Provider callbacks have a plain route of their own

`gateway` SHALL take GET and POST at `/api/payments/callback/{provider}` from anyone, with a body of at most 64 KiB, and SHALL send the method, raw query, headers and body to `PaymentService/HandleProviderCallback` as the service principal `service-gateway` with the scope `payment.callback`. The headers `Authorization`, `Cookie`, `Connection`, `Forwarded` and `Proxy-Authorization` SHALL NOT be sent on. The answer SHALL be the status, content type and body that payment returned; an unknown provider SHALL answer 404 and every other failure 503, without its cause. The route SHALL have its own rate limit (`CALLBACK_RATE_LIMIT_RPS`, `CALLBACK_RATE_LIMIT_BURST`). `HandleProviderCallback` SHALL NOT be routed for browsers.

#### Scenario: Provider callback edge: the request reaches payment as it came
- **WHEN** a provider posts a signed query, a signature header and a body, and the request also carries a cookie, a token and principal headers
- **THEN** payment receives the query, header and body unchanged, without cookie and token, from `service-gateway`, and the provider gets the answer that payment built
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestAProviderCallbackReachesPaymentAsItCame`

#### Scenario: Provider callback edge: the route fails closed
- **WHEN** the body is larger than 64 KiB, the provider is unknown, or payment fails
- **THEN** the answers are 413 without a call to payment, 404, and 503 without the cause
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestAProviderCallbackFailsClosed`

#### Scenario: Provider callback edge: the route has its own limit
- **WHEN** callbacks from one address use up their limit
- **THEN** the next callback answers 429 and the same address can still use the other routes
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestProviderCallbacksHaveTheirOwnLimit`

#### Scenario: Provider callback edge: the internal call is not routed
- **WHEN** an anonymous caller, a buyer or an admin calls `PaymentService/HandleProviderCallback` through the gateway
- **THEN** the call is not forwarded to payment
- **VERIFIED BY**: `edge/gateway/internal/edge/rpc_classification_test.go` `TestEveryContractRPCIsEitherRoutedOrInternal`
