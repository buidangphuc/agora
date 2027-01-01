## MODIFIED Requirements

### Requirement: A goodwill refund of a cash order is a claim on the cash

For an order that was never paid online `order` SHALL write, in the transaction of the refund, a return of kind REFUND_ONLY that is already REFUND_DECIDED, and the undo SHALL have the channel SELLER_CASH and carry its return id. The cash SHALL follow `cash-refund-claims`, and the buyer SHALL be able to dispute it from 3 days after the decision. No `ReturnChanged` SHALL be written for this claim. The kind of its undo, GOODWILL, and not the kind of the claim SHALL tell it from a claim without goods that a buyer asked for. The cash that a seller reports for it SHALL count for his flag when he decided the refund himself, and SHALL NOT when staff did (`seller-cod-flags`).

#### Scenario: Goodwill: A cash refund is owed by the seller

- **WHEN** staff give back 20000 of the goods of a completed cash order of 392000 dong and 37000 xu
- **THEN** one return of kind REFUND_ONLY exists with the state SELLER_OWES, the seller owes 18276, 1724 xu go back to the buyer at once, and no event says that a return was asked for
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestACashGoodwillIsAClaimOnTheCash`

#### Scenario: Goodwill: The cash is followed to its end

- **WHEN** the seller reports the cash of a goodwill refund and the buyer confirms it, and the buyer of another one that stays owed asks for a dispute 2 days and 3 days after the decision
- **THEN** the first ends in CASH_DONE, and the second cannot be disputed on day 2 and can on day 3
- **VERIFIED BY**: `contexts/ordering/order/internal/order/goodwill_test.go` `TestTheCashOfAGoodwillIsFollowedToItsEnd`

#### Scenario: Goodwill: A cash refund in two browsers

- **WHEN** a member with `order.view` and `payment.refund` refunds a completed cash order on its page, the seller reports the cash and the buyer confirms it
- **THEN** the buyer sees "Hoàn tiền thiện chí" with the cash, and the claim ends as done
- **VERIFIED BY**: `e2e/tests/e2e/features/order/goodwill_refund.feature` `Goodwill: Staff refund a cash order and the buyer confirms`

#### Scenario: Goodwill: Staff cannot answer a claim that nobody asked for

- **WHEN** a goodwill refund in cash and a claim without goods of a buyer are shown to the buyer, the seller and staff
- **THEN** the first reads "Hoàn tiền thiện chí" and no app offers to approve or to reject it, and the second reads "Hoàn tiền, không trả hàng" and can be approved and rejected
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `names a goodwill refund and offers only its cash steps`; `apps/buyer/src/features/order/UndoSection.test.tsx` `names a goodwill refund and offers only its cash steps`; `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `names a goodwill refund and offers only its cash steps`
