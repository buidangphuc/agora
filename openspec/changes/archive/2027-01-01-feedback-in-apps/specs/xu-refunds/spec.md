## MODIFIED Requirements

### Requirement: The buyer reads where each part went

The notices of a refund and of a cancelled order SHALL name, for an order with xu, the xu that go back, and SHALL NOT promise money for an order of 0 dong. The order page SHALL say that the xu go to the xu account. The list on the order page of the buyer and of the seller SHALL show the money and the xu of each refund (`undo-screens`).

#### Scenario: XUR-13 The messages name money and xu
- **WHEN** refunds of orders paid with money, with both and with xu alone are announced
- **THEN** each message names only the parts that were used
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestEveryUndoEventGivesTheNoticesOfTheTable`, `packages/web/contract/src/views/notifications.test.ts` `leaves out an optional phrase in %s`

#### Scenario: XUR-14 The order page shows both parts of a refund
- **WHEN** the buyer opens an order with a refund of 30000 dong and 20000 xu and one of xu alone
- **THEN** the first shows both parts and the second its xu without an amount of money
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `shows the money and the xu of each refund`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the money and the xu of a refund`
