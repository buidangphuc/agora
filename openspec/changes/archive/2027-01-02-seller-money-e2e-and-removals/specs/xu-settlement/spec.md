## MODIFIED Requirements

### Requirement: The seller of an order with xu is paid in full

A payment SHALL store the `xu_amount` of its order. The credit of a seller SHALL be the amount of the payment plus its `xu_amount` plus the platform voucher share. A credit of 0 SHALL write no entry and SHALL NOT be an error. The commission SHALL stay on items minus shop discount. `GetOrderStatement` SHALL name the xu part as `xu_credited`. A provider SHALL be asked only for the money.

#### Scenario: XUS-6 The same order with and without xu gives the seller the same
- **WHEN** orders of 100000 dong are paid with money, with 60000 dong and 40000 xu, and with 100000 xu
- **THEN** each seller has the same credit, the same commission and the same net
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestTheSellerGetsTheSameWithAndWithoutXu`

#### Scenario: XUS-7 A voucher that covers the order is credited
- **WHEN** a platform voucher of 100000 covers an order, and a shop voucher covers another one
- **THEN** the first seller is credited 100000 and pays the commission, the second has no entry, and nothing is parked
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/zero_total_test.go` `TestAnOrderCoveredByAVoucherIsCredited`

#### Scenario: XUS-8 The provider is asked only for the money
- **WHEN** a buyer starts a payment for an order of 60000 dong and 40000 xu
- **THEN** the attempt is over 60000 dong and the payment stores 40000 xu
- **VERIFIED BY**: `contexts/payment/payment/internal/payment/attempt_test.go` `TestAnAttemptAsksOnlyForTheMoney`

#### Scenario: XUS-9 The seller reads the xu part of a settlement
- **WHEN** the seller of an order of 60000 dong and 40000 xu reads its statement
- **THEN** the total of `ORDER_SETTLEMENT` is 100000 and `xu_credited` is 40000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_figures_test.go` `TestAStatementNamesTheXuPart`
