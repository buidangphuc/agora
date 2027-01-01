## MODIFIED Requirements

### Requirement: The buyer reads where each part went

The notifications of a refund and of a cancelled paid order SHALL carry the money and the xu as parameters of their own, each only when it is above 0, so that the words of the reader say where each part goes and promise no money for an order of 0 dong. The refunds on the order page of the buyer and of the seller SHALL show the money and the xu of each refund.

#### Scenario: XUR-13 The messages name money and xu
- **WHEN** refunds of orders paid with money, with both and with xu alone are announced
- **THEN** each notice carries only the parts that were used
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestEveryUndoEventGivesTheNoticesOfTheTable`

#### Scenario: XUR-14 The order page shows both parts of a refund
- **WHEN** the buyer opens an order with a refund of 30000 dong and 20000 xu and one of xu alone
- **THEN** the first shows both parts and the second its xu without an amount of money
- **VERIFIED BY**: `apps/buyer/src/features/payment/OrderRefunds.test.tsx` `shows the money and the xu of each refund`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the money and the xu of a refund`
