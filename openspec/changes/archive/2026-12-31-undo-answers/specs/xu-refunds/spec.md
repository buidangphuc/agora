## MODIFIED Requirements

### Requirement: A refund returns money and xu in the proportion used

The value of a payment SHALL be its `amount` plus its `xu_amount`, and every requested refund amount SHALL be a part of that value. `order` SHALL compute the split of an undo with `undocalc`: with b the value of the undos before it and v its own value, its xu are `floor(xu_amount * (b + v) / value) - floor(xu_amount * b / value)` and its money v minus these xu. `payment` SHALL add the money and the xu that the undo names under the lock of the payment row, without a split of its own, and SHALL refuse an undo whose money or xu are above what is left (`undo-booking`). The remainder SHALL be the value minus both refunded parts, and the payment SHALL read `REFUNDED` when both parts are fully refunded and `PARTIALLY_REFUNDED` before that. A payment without xu SHALL be refunded as before.

#### Scenario: XUR-1 Any split of refunds closes both parts
- **WHEN** a payment of any money and xu is refunded in any number of parts until nothing is left
- **THEN** the parts sum to its money and its xu, and no single part is negative
- **VERIFIED BY**: `packages/go/pkg/undocalc/undocalc_test.go` `TestAnySplitClosesBothParts`

#### Scenario: XUR-2 Two refunds of a mixed payment return both parts
- **WHEN** a payment of 60000 dong and 40000 xu is refunded 50000 twice at the same time
- **THEN** each refund applies 30000 dong and 20000 xu, and the payment reads `REFUNDED` with 60000 dong and 40000 xu refunded
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestTwoRefundsAtOnceReturnBothParts`

#### Scenario: XUR-3 A payment of xu alone is refunded
- **WHEN** a payment of 0 dong and 100000 xu gets a refund of 30000 and a cancel
- **THEN** the first applies 30000 xu and no money, and the cancel applies the other 70000 xu
- **VERIFIED BY**: `contexts/payment/payment/internal/store/xu_refund_pg_test.go` `TestAPaymentOfXuAloneIsRefunded`
