# undo-screens Specification

## Purpose
Says how the buyer, seller and admin app show everything that takes back an order, and what they do when a read fails.

## Requirements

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

### Requirement: A form shows the quote and computes nothing

The forms for a return, a cancel and a goodwill refund and the confirmation of a refund SHALL show the money, the xu and the limit of `QuoteUndo`. They SHALL ask when they open and after a change of what is asked for: the kind, the reason, the units or the amount of a return, the amounts of a goodwill refund. They SHALL ignore an answer that belongs to an older content, and SHALL send only while the quote shown is the one for the content of the form, except the unchanged content of a lost answer, which goes with its key. While something is missing, a press of the button SHALL name it at its field and call nothing. The units that can still be returned, the highest amount without goods and whether a return of goods is blocked SHALL come from an ask for what is left, which SHALL be repeated after every refusal. The form of a return SHALL say why the shipping fee is not in the amount when one is left. It SHALL say beside the choice without goods, before anything is sent, that the fee is not part of it and that no return of goods can be requested after it. When a return of goods is blocked, that choice SHALL be off with a sentence that says why, and the other SHALL be chosen. A refused quote SHALL show its reason. A quote that fails SHALL say "Chưa tính được số tiền hoàn." and SHALL NOT be replaced by an amount of the app.

#### Scenario: Undo forms: The quote follows the amount

- **WHEN** a buyer opens the form, chooses one unit as defective, then two before the first answer came, and the answer for one arrives last
- **THEN** the form asked only what is left at first, shows the parts for two units, and the button was off until they came
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `the quote follows the amount`

#### Scenario: Undo forms: A failed quote is not guessed

- **WHEN** the quote of the return, of the cancel, of the confirmation of the seller and of the goodwill form fails, and in another case is refused
- **THEN** each says that the amount could not be computed and offers to try again, or shows the reason of the refusal; no amount is shown and nothing can be sent
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `a failed quote is not guessed`, `apps/buyer/src/features/order/CancelDialog.test.tsx` `a failed quote is not guessed`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `a failed quote is not guessed`, `apps/admin/src/features/finance/GoodwillRefundForm.test.tsx` `a failed quote is not guessed`

#### Scenario: Undo forms: A cancel names what comes back

- **WHEN** the buyer opens the dialog on a paid order of which a part was given back, on a cash order with xu, and on an online order that is not paid
- **THEN** the first names the money and xu that are left, the second says that nothing was charged and names the xu, and the third says that Agora received no payment and gives back what was sent
- **VERIFIED BY**: `apps/buyer/src/features/order/CancelDialog.test.tsx` `names what comes back`

#### Scenario: Undo forms: The world changed in between

- **WHEN** the call is refused with `RETURN_UNITS_TAKEN`, `CLAIMED_WITHOUT_GOODS`, `REFUND_AMOUNT_INVALID` or `REFUND_ABOVE_REST` although its quote was accepted
- **THEN** the form stays open with the text of the reason, asks again what is left, and shows the new limit, for a return of which one of two units was claimed in another window "Còn trả được 1", and after a claim without goods in another window the choice of a return off; one call was made
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `asks again when the call is refused`, `apps/admin/src/features/finance/GoodwillRefundForm.test.tsx` `asks again when the call is refused`

#### Scenario: Undo forms: A claim worth nothing promises no money

- **WHEN** staff open the confirmation of a claim with 0 money and 0 xu, online and in cash, and of a cash claim that gives only xu
- **THEN** the first two say why no money comes back, and none of them names 0 in cash
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `says that a claim worth nothing gives no money`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `names only the xu when a cash order gives no money`

#### Scenario: Return lines: The reason changes the amount

- **WHEN** a buyer chooses all units as defective, then out of a change of mind, and then the kind without goods
- **THEN** the first quote names the shipping fee in the amount, the second says when the fee comes back, the third empties the reason and the units and asks for an amount, and each quote was asked with the content that the form shows
- **AND** without goods the limit reads 397000 before a reason and for every reason, and the sentences about the fee and about a later return stand below the choice
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `the reason changes the amount`

#### Scenario: Return lines: A blocked return is explained

- **WHEN** the form opens for an order with a pending claim without goods, for one whose claim was rejected and for one with a goodwill refund
- **THEN** the first has the choice of a return off, reads "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.", has the other kind chosen with its limit and no list of quantities, and the other two offer both kinds
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `a blocked return is explained`; `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `offers both kinds after`

#### Scenario: Return lines: The card says what a claim without goods excludes

- **WHEN** the buyer, the seller and staff open an order with a pending claim of 397000 without goods, staff also in the queue and on the work page
- **THEN** each reads beside the amount that the shipping fee is not part of it and that no further return of goods can be requested, and staff that a goodwill refund gives the fee
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `says what a claim without goods excludes`, `packages/web/ui/src/adapters/UndoCard.test.tsx` `titles a claim without goods and says what it excludes`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `says what a claim without goods excludes`, `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `says what a claim without goods excludes`

### Requirement: A failed read is not an empty list

When the undos of an order cannot be read, each app SHALL say "Chưa tải được phần hoàn và trả." with a way to try again, SHALL NOT say that there is no request, and SHALL offer neither a new return, nor a cancel, nor any act on an undo. The rest of the page SHALL stay.

#### Scenario: Undo screens: An outage of the list

- **WHEN** `ListOrderUndos` fails with unavailable, a timeout and permission denied on the order page of each app
- **THEN** the message is shown, "Chưa có yêu cầu" and every button of an undo are missing, and items, address and tracking are shown
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `a failed read of the undos offers nothing`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `a failed read of the undos offers nothing`, `apps/seller/src/lib/gateway/undos.test.ts` `a failed read with code %s is unavailable, not an empty list`, `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `a failed read of the undos offers nothing`

### Requirement: A return is offered when the server allows it

The buyer app SHALL offer "Yêu cầu trả hàng" exactly when `ListOrderUndos` answers REQUEST_RETURN, once, in the header of the order page, also after a rejected return and after a refund of a part, with the limit of the quote. While a claim without goods stands, which is one that is neither rejected nor closed, the same button SHALL read "Yêu cầu hoàn thêm tiền". For a COMPLETED order with a window it SHALL show "Có thể gửi yêu cầu trả hàng / hoàn tiền đến <date>" while REQUEST_RETURN is offered, which is true for a claim of either kind, and "Đã hết thời hạn trả hàng" only once the window has ended. The refusals RETURN_WINDOW_CLOSED, ORDER_NOT_DELIVERED, ORDER_NOT_RETURNABLE, NOTHING_TO_RETURN, REFUND_AMOUNT_INVALID, CLAIMED_WITHOUT_GOODS, RETURN_UNITS_TAKEN and REQUEST_KEY_TAKEN SHALL each have a fixed Vietnamese text.

#### Scenario: Undo screens: The offer follows the answer

- **WHEN** the detail of an order on the road, a delivered, a completed and a cancelled one is rendered with and without REQUEST_RETURN in the answer, and with a rejected return in the list
- **THEN** the button is shown once, in the header, exactly with the action, also beside the rejected return, and never without it
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers a return as the answer says`, `apps/buyer/src/features/order/UndoSection.test.tsx` `leaves the offer of a return to the header of the page`

#### Scenario: Undo screens: A claim without goods leaves only money to ask for

- **WHEN** a completed order with REQUEST_RETURN has a claim without goods that waits, is refunded, is in dispute or is rejected, or a refunded claim with goods
- **THEN** the button reads "Yêu cầu hoàn thêm tiền" for the first three and "Yêu cầu trả hàng" for the others
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `asks only for more money while a claim without goods stands (%s)`, `apps/buyer/src/lib/gateway/undos.contract.test.ts` `reads whether a claim without goods stands (kind %i, stage %i)`

#### Scenario: Undo screens: The window stays readable

- **WHEN** a completed order is shown with REQUEST_RETURN one day before and without it at the end of its return window, one without a window, and one that has no time of delivery while its window is open
- **THEN** the first shows "Có thể gửi yêu cầu trả hàng / hoàn tiền đến" with the date, the second "Đã hết thời hạn trả hàng", and the last two neither
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `return action and window text inside the window`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `window closed text replaces the return action`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `completed order without window shows no return deadline`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `no closed text while the window is open`

#### Scenario: Undo screens: A refused request is explained

- **WHEN** `CreateReturnRequest` is refused with each of the eight reasons, and for an order of another buyer
- **THEN** the action answers the fixed text of the reason, and the generic text for the last
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `window closed refusal is explained`, `apps/buyer/src/features/order/returns.actions.test.ts` `foreign order return is refused`

### Requirement: Staff work from one page

The admin app SHALL offer `/admin/undos` "Việc cần xử lý" with `return.view`, `refund.view` or `dispute.view`. It SHALL show the queues that `ListUndoWork` counts for the member, each with its count and its oldest age, and the rows of the open one, oldest first, with the sentence for staff, the time since when each waits, a mark when it is late, and the allowed actions. "Ghi sổ lại" SHALL ask for a confirmation and `refund.decide` and call `RetryUndoBooking` once. A stuck transfer SHALL link to the refunds of its order. A row of the queue "Đang khiếu nại" SHALL link to its dispute at `/admin/disputes?dispute=<id>`; a row whose dispute was not announced SHALL say so, SHALL NOT say that no dispute exists, and SHALL have no such link. "Đóng khoản giữ" SHALL be offered where the answer allows it, ask for `dispute.decide` and a note of 1 to 500 characters, and call `CloseDisputeHold` once. Before the note is asked, and again before the call, the disputes of the order SHALL be read with `ListOrderDisputes`. While a dispute of this return is OPEN or INVESTIGATING, the dialog SHALL read "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ." with a link to it, and while the read has failed "Chưa kiểm tra được khiếu nại. Hãy thử lại."; in both cases the hold SHALL NOT be closed. The page SHALL send no referrer and hold no id of a person in its address.

#### Scenario: Undo work: Queues, counts and age

- **WHEN** a member with both rights opens the page with 3 refused undos, one of them since 3 days, 1000 claims that wait and an empty queue
- **THEN** the tabs read the counts 3, "1000+" and 0 with the oldest age of each queue that has work, the refused ones are listed oldest first with "3 ngày" and "Quá hạn", and a page without open work says so
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `shows queues with count and age`

#### Scenario: Undo work: Asking payment again

- **WHEN** a member with `refund.decide` confirms "Ghi sổ lại", clicks twice, and the next time the call is refused with `UNDO_NOT_REPEATABLE` or the audit is down
- **THEN** one call was made and the list is read again; the refusals show their text and claim nothing, also when the row of the act is gone when the refusal arrives
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `asks payment again once`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `keeps the text of a refused act when its row goes`, `apps/admin/src/features/undos/actions.test.ts` `claims nothing when the answer is`

#### Scenario: Undo work: Each right sees its part

- **WHEN** a member with `return.view`, one with `refund.view`, one with `dispute.view`, one with `order.view` and a guest open the page, and the first calls the actions of "Ghi sổ lại" and "Đóng khoản giữ"
- **THEN** the first three see only the queues that the answer counts for them and no action of another right, the fourth sees "Không có quyền", the guest the login, and both calls are refused without reaching the gateway
- **VERIFIED BY**: `apps/admin/src/app/admin/undos/page.test.tsx` `shows each right its part`, `apps/admin/src/features/undos/actions.test.ts` `asks for refund.decide`, `apps/admin/src/features/undos/actions.test.ts` `asks for dispute.decide`

#### Scenario: Undo work: A failed queue claims nothing

- **WHEN** the rows of a queue cannot be read, and in another case the whole call fails
- **THEN** the page says "Chưa tải được danh sách này." and never that nothing waits
- **VERIFIED BY**: `apps/admin/src/app/admin/undos/page.test.tsx` `a failed queue claims nothing`

#### Scenario: Undo work: Staff find a return that waits

- **GIVEN** a member with `return.view` and `return.decide` who is signed in to the admin app
- **WHEN** a buyer asks for a return through the app, and right after it the member opens the work page and approves it there
- **THEN** the return was in the queue of the claims that wait, and afterwards it is not, the audit entry `return.admin_status_update` of this return has the id of the member and not the timer as its author, and the buyer reads "Đã duyệt"
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/undo_work.feature` `Undo work: Staff find a return that waits`

#### Scenario: Undo work: A dispute leads to its case

- **WHEN** the queue "Đang khiếu nại" holds a dispute that is 6 days old and late, one of 2 hours, and a hold of 30 hours whose dispute was not announced
- **THEN** the first two link to their dispute and the first reads "6 ngày" and "Quá hạn", and the third reads "Đã giữ tiền nhưng chưa nhận được thông báo về khiếu nại." and has no link to a dispute
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `links a dispute to its case and an unannounced one to none`

#### Scenario: Undo work: A stored dispute stops the close of its hold

- **GIVEN** a hold of 30 hours whose dispute was not announced
- **WHEN** a member opens "Đóng khoản giữ" while the order has an open dispute of this return, then while it has only a closed one and an open one of another return, and then while `ListOrderDisputes` fails
- **THEN** the first shows the link to that dispute and no "Xác nhận", the second asks for the note, and the third says "Chưa kiểm tra được khiếu nại. Hãy thử lại." with "Thử lại" and no "Xác nhận"
- **AND** the action makes no call of `CloseDisputeHold` when a dispute was stored, or the read fails, after the dialog was opened
- **AND** after that refusal the dialog reads the disputes again and shows the link or the failed read, without "Xác nhận"
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `looks for a dispute before a hold is closed`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `reads the dispute again after a refused close`, `apps/admin/src/features/undos/actions.test.ts` `closes no hold that has a dispute`, `apps/admin/src/lib/gateway/disputes.test.ts` `listOrderDisputes never reads a failure as no dispute`

#### Scenario: Undo work: A hold without a dispute is closed with a note

- **WHEN** no dispute of the return is open and a member with `dispute.decide` confirms "Đóng khoản giữ" with a blank note, with 501 characters, and with a note by a double click, and another time the call is refused with `DISPUTE_HOLD_NOT_CLOSABLE` or the audit is down
- **THEN** the first two are refused without a call, the third makes one call with the trimmed note and the lists are read again, and the refusals show their text and claim nothing
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `closes a hold once with its note`, `apps/admin/src/features/undos/actions.test.ts` `claims nothing when a hold is not closed`

### Requirement: A lost answer does not make a second request

The return form SHALL send one request key for one content, until the request is known to have arrived, and a new one for another content. Form, content and key SHALL outlive a failed read of the order or of its refunds. When no answer arrives, the form SHALL say that the result is not known and that sending again makes no second request, and SHALL NOT say that the request failed or succeeded. When a later read shows a claim that was not there before, the form SHALL close as after a success and drop the key. When a repeat is answered with a claim that has been decided or rejected already, the form SHALL say that it was sent before and has a result, and SHALL NOT say that it was sent now.

#### Scenario: Return lines: The same request is sent again

- **WHEN** the first answer is lost and the read of the page after it fails, once for the order and once for its refunds, and the buyer sends again
- **THEN** the form is still open with its units, both calls carry the same key, and the form closes with the success of the second
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `keeps the open return form and its key`

#### Scenario: Return lines: Another content is another request

- **WHEN** the buyer changes the units after a lost answer, and in another case closes the form, opens it again and sends what it still shows, also when what is left already counts the lost request
- **THEN** the first call after the change has a new key; the reopened form keeps kind, reason, units, amount, note and the message that the result is not known, and sends the key of the lost one
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `one content has one key`, `a lost request that is already counted can be sent again`

#### Scenario: Return lines: A request that arrived is not sent again

- **WHEN** the answer is lost, the next read of the page shows the claim, the seller rejects it, and the buyer opens the form and sends the same units with a better note; and in another case no read succeeds before he sends again, and the seller has rejected the claim meanwhile
- **THEN** the first form has closed and the later request has a new key and makes a new claim; the second says that the request was sent before and has a result, closes, and the next request has a new key
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `a request that arrived is not sent again`

#### Scenario: Return lines: No answer is not a failure

- **WHEN** the call ends with unavailable, a timeout and an exception, and then with a refusal
- **THEN** the first three say that the result is not known and keep the form, the last shows the text of its reason
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `no answer is not a failure`

#### Scenario: Return lines: A cut connection may have arrived

- **WHEN** the call that creates the claim fails with ABORTED, INTERNAL or CANCELLED
- **THEN** the answer of the action says that the result is unknown, as after UNAVAILABLE
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `does not know the result after`
