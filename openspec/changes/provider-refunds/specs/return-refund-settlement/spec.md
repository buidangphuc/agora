## ADDED Requirements

### Requirement: The refund of a return is sent back through the provider

The refund that `payment` applies for a `ReturnRefunded` fact SHALL go back through the provider with the applied amount, once per return whatever the number of deliveries. A failed transfer SHALL NOT undo the return.

#### Scenario: Provider refund: a return refund is sent once with the applied amount
- **WHEN** the refund of 120000 for a return of an online order is delivered twice
- **THEN** the provider receives one refund of 120000 under the id `return:<return id>`, and no second one fails or is sent
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/provider_refund_test.go` `TestARefundOfAnOnlinePaymentGoesBackThroughTheProvider`
