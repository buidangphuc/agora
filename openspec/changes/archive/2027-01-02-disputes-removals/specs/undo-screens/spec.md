## MODIFIED Requirements

### Requirement: One list shows everything that takes back an order

The order page of the buyer, of the seller and of staff SHALL show every cancel, return and goodwill refund of the order with one card, read with one `ListOrderUndos`, whether the order was paid online or in cash. The card SHALL show the kind, for a return whether goods come back and, when they do, each line with its product, its variant and its units, the word and the sentence of the stage for its reader, the reasons, the money and the xu in one format, the shipping fee when it is part of them, and a button for exactly the actions that the answer allows. No app SHALL derive a stage, an amount, a deadline or a right to act from other fields, or join `payment` for it.
The buyer and the seller app SHALL NOT decide anything by the status of a dispute.

#### Scenario: Undo screens: Every stage is drawn for its reader

- **WHEN** the list of each app is rendered for every stage, for an order paid online and one in cash
- **THEN** badge, sentence and facts are those of `packages/web/contract` for this reader, exactly the allowed actions have a button, and an unknown stage has a neutral text and no button
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `draws every stage for the buyer`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `draws every stage for the seller`, `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `draws every stage for staff`

#### Scenario: Undo screens: A claim without an amount can still be rejected

- **WHEN** the list has a claim whose parts are unknown beside a refund whose cash is owed
- **THEN** the claim reads "Chưa tính được số tiền hoàn." without an amount and without "0đ", the seller and staff get "Từ chối" for it and nothing else, and the other card is complete
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `a claim without an amount can still be rejected`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `a claim without an amount can still be rejected`, `apps/buyer/src/features/order/UndoSection.test.tsx` `a claim without an amount names none`

#### Scenario: Undo screens: A cancelled order says where the money is

- **WHEN** a buyer opens an order cancelled by staff, once paid and on its way back, once in cash with 5000 xu, once paid and given back in full before the cancel, and once online and never paid
- **THEN** the first reads the reason and that the amount is on its way to the method of payment, the second the reason, that nothing was charged and that 5000 xu come back, the third that everything was accepted for a refund before, the fourth that no payment was received and one that was sent comes back; none says that money arrived, and only the second says that nothing was charged
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a cancelled order says where the money is`

#### Scenario: Undo screens: The apps hold no rule of their own

- **WHEN** the source test looks in the three apps for a comparison of a money or booking state, for a status that decides a button of a return, in the buyer and seller app for the status of a dispute, for money of a refund that is written by hand, for a state of the stock, for a limit that is added up or compared, and for a price multiplied in a file about returns
- **THEN** it finds none, and a new one fails the test with its file and line
- **VERIFIED BY**: `packages/web/contract/src/views/no-own-rules.test.ts` `the apps hold no rule about undos`

#### Scenario: Undo feedback: One refund reads the same online and in cash

- **GIVEN** two orders of one listing, one paid online and one in cash, both delivered
- **WHEN** the buyer returns one of five units of both, the seller approves and refunds both, and in cash pays and the buyer confirms
- **THEN** both pages show "Trả hàng" with the same amounts and "Đã duyệt" on the way, and end in "Tiền đã về" for the first and "Đã xong" for the second, for the buyer and for the seller
- **VERIFIED BY**: `e2e/tests/e2e/features/order/undo_feedback.feature` `Undo feedback: One refund reads the same online and in cash`

#### Scenario: Return lines: Each app shows what comes back

- **WHEN** the list of each app is rendered with an open return of two lines, a decided one whose units went back in part, a claim without goods and a goodwill refund in cash, and for a member with `refund.view` alone
- **THEN** the first two name product, variant and units, the decided one also its values, the third reads "Hoàn tiền, không trả hàng" without a line, the last "Hoàn tiền thiện chí", and the member reads the number of units and no product
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `shows what comes back`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `shows what comes back`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `shows what comes back`

#### Scenario: Return lines: The fee is read before the answer

- **WHEN** the seller opens a pending claim of 429000 as defective of which 32000 is the fee, and staff the same claim in the queue, on the work page and on the order page, each also at 375 px
- **THEN** each reads the reason, whether goods come back, the lines, the amount and "Trong đó có 32.000đ phí vận chuyển." in the same row or card as the button that approves, before it is pressed, and the buyer reads the fee on his card
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `names the fee before the answer`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `names the claim and the fee at every width`, `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `names the claim and the fee at every width`, `apps/buyer/src/features/order/UndoSection.test.tsx` `names the fee`

#### Scenario: Return lines: A claim without goods is never called a return

- **WHEN** the seller and staff approve and reject a claim without goods, and act on one that has changed meanwhile
- **THEN** no toast, title, question or error of them says "trả hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `calls a claim without goods a request`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `calls a claim without goods a request`

#### Scenario: Return lines: One of two units comes back and is on sale again

- **GIVEN** a delivered order of two units of one product, paid online
- **WHEN** the buyer claims one unit as defective in the browser, the seller approves and refunds it and says that 1 can be sold again
- **THEN** the stock of the product is one higher than after the sale, and both pages name the product with 1 unit
- **VERIFIED BY**: `e2e/tests/e2e/features/order/return_lines.feature` `Return lines: One of two units comes back and is on sale again`

#### Scenario: Return lines: A parcel that never came is refunded without goods

- **GIVEN** an order that is marked as delivered, paid online, with a shipping fee
- **WHEN** its buyer claims all goods as not received, without goods, asks for a return of the same unit, and the seller approves and refunds the claim
- **THEN** the return is refused with `CLAIMED_WITHOUT_GOODS`, the payment reads PARTIALLY_REFUNDED with the goods and without the shipping fee, the stock does not change, and the seller is not asked what can be sold again
- **VERIFIED BY**: `e2e/tests/e2e/features/order/return_lines.feature` `Return lines: A parcel that never came is refunded without goods`
