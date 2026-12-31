## MODIFIED Requirements

### Requirement: A return takes the platform share back

`payment` SHALL book a return, or a goodwill refund in cash, once, from `UndoDecided` with channel SELLER_CASH, and take its xu plus its voucher share back in the batch of the undo, shown as one `COD_SHARE_REVERSAL` with the undo id as reference, when the order was completed; the completion SHALL write the batches of the undos that came first. A reversal of an order that was never completed SHALL book nothing. Inside the hold window the share minus its reversals SHALL be held.

#### Scenario: CPS-3 Every order of events ends with the same balance
- **WHEN** a sale with a share of 50000 is completed and two returns take 20000 and 30000 back, in every order of the three events and each twice
- **THEN** the seller has one credit, two reversals and a balance of 0
- **AND** a reversal of an order that is not completed books nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestCompletionAndReversalsCommute`

#### Scenario: CPS-4 A share is held and a reversed share is not
- **WHEN** a share of 50000 was credited while the order can still be returned and a return takes 20000 back
- **THEN** 30000 is held, and a payout of more than the rest is refused
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestAPlatformShareIsHeldUntilTheReturnsAreClosed`

#### Scenario: CPS-5 Every cash-on-delivery ending gives the seller the right share
- **WHEN** orders with cash only, with xu, and with xu and a platform voucher end by a cancel before shipping, by a completion, by a return before it, by a return after it, and by two partial returns
- **THEN** each seller has the share of what was not returned, and a cancelled order has no entry
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/cod_share_test.go` `TestEveryCodEndingGivesTheSellerTheRightShare`
