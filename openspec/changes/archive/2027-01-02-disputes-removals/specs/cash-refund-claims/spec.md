## MODIFIED Requirements

### Requirement: Open cash keeps the money of the order and the right to dispute

While an undo of an order is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED, `order` SHALL NOT write `OrderReturnsClosed` for it while the order is COMPLETED. A CANCELLED order is released without regard to it (`order-receipt-completion`). The buyer SHALL be able to dispute the return from 3 days after the approval in SELLER_OWES, again from 3 days after each rejected dispute, and once for each report for 7 days in SELLER_SAYS_PAID (`dispute-holds`).

#### Scenario: Cash refund: A silent seller can be disputed and is not paid out

- **GIVEN** a completed cash-on-delivery order with xu whose approved return the seller ignores
- **WHEN** the sweep decides the refund after its deadline and runs again 30 days later
- **THEN** the return allows DISPUTE from the third day after the approval, and no `OrderReturnsClosed` exists for the order
- **AND** the event is written with the first run after the buyer confirmed the cash
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestASilentSellerCanBeDisputedAndIsNotPaidOut`

#### Scenario: Cash refund: The seller cannot open the dispute

- **WHEN** a caller who is not the buyer of the order calls `CreateDispute` for a return with owed cash
- **THEN** permission is denied as today with `NOT_FOUND`, and the state of the cash does not change
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnForeignOrderNoReturnRead`
