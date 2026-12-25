## ADDED Requirements

### Requirement: A provider callback is logged without its content

The `edge.request` line of `/api/payments/callback/{provider}` SHALL name the route pattern, the status and the request id, and SHALL NOT contain the query, a header value or the body.

#### Scenario: Provider callback log: no query, header or body
- **WHEN** a callback with secrets in the query, a header and the body is handled
- **THEN** the log names `/api/payments/callback/{provider}` and contains none of the three values
- **VERIFIED BY**: `edge/gateway/internal/edge/payment_callback_test.go` `TestAProviderCallbackReachesPaymentAsItCame`
