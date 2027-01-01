## MODIFIED Requirements

### Requirement: Buyer and seller read the parts of a return

`ListOrderUndos` SHALL answer the cash and the xu of a return of an order that was never paid online, and to the seller and staff the voucher part; before the refund is decided they SHALL be the parts it would have now, marked as estimated. The seller SHALL read the cash to give back and, in the confirmation of the refund, the xu and the platform voucher that leave the wallet. The buyer SHALL read which xu came back. The notice that the seller owes the cash SHALL name the xu; the one that he reports it as paid SHALL name the cash alone.

#### Scenario: CPS-13 The parts are known before the return is valued
- **WHEN** a seller lists a pending return of 50000 of an order with 60000 dong cash and 40000 xu, after a decided one of 50000
- **THEN** its row has 30000 money and 20000 xu, both estimated, with the channel SELLER_CASH, and the return of an order paid online has the same parts with the channel PROVIDER
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cod_return_parts_test.go` `TestAReturnShowsItsPartsBeforeItIsDecided`

#### Scenario: CPS-14 The seller reads the cash to give back
- **WHEN** the seller opens an approved return with 30000 cash and 20000 xu, and one without xu
- **THEN** the confirmation of the first names 30000 cash and the 20000 xu that leave the wallet for the buyer, and the second shows no xu
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the cash the seller owes and the part that Agora returns`

#### Scenario: CPS-15 The buyer reads that the xu came back
- **WHEN** the buyer opens a decided return with 20000 xu that `promotion` took back into the account, and one that is not decided yet, and the decision of the first is told
- **THEN** the first says that 20000 xu are back, the second does not, and the notice of the decision names 20000 xu
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `says which xu came back`, `contexts/messaging/notification/internal/events/undo_notices_test.go` `TestEveryUndoEventGivesTheNoticesOfTheTable`

#### Scenario: CPS-16 A cash-on-delivery sale and its return move the share end to end
- **WHEN** a cash-on-delivery order with 10000 xu is completed and a return of 50000 is decided and its cash reported as paid
- **THEN** the seller first has 10000 and then less by the xu of the return, and the buyer has these xu back without a word of the seller
- **VERIFIED BY**: `e2e/tests/e2e/features/payment/cod_platform_share.feature` `CPS-16 A cash-on-delivery sale and its return move the share end to end`
