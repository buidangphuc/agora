# undo-screens Specification

## Purpose
Says how the buyer, seller and admin app show everything that takes back an order, and what they do when a read fails.

## Requirements

### Requirement: One list shows everything that takes back an order

The order page of the buyer, of the seller and of staff SHALL show every cancel, return and goodwill refund of the order with one card, read with one `ListOrderUndos`, whether the order was paid online or in cash. The card SHALL show the kind, the word and the sentence of the stage for its reader, the reasons, the money and the xu in one format, and a button for exactly the actions that the answer allows. No app SHALL derive a stage, an amount, a deadline or a right to act from other fields, or join `payment` for it.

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

- **WHEN** the source test looks in the three apps for a comparison of a money or booking state, for a status that decides a button of a return, and for money of a refund that is written by hand
- **THEN** it finds none, and a new one fails the test with its file and line
- **VERIFIED BY**: `packages/web/contract/src/views/no-own-rules.test.ts` `the apps hold no rule about undos`

#### Scenario: Undo feedback: One refund reads the same online and in cash

- **GIVEN** two orders of one listing, one paid online and one in cash, both delivered
- **WHEN** the buyer returns the same part of both, the seller approves and refunds both, and in cash pays and the buyer confirms
- **THEN** both pages show "Trả hàng" with the same amounts and "Đã duyệt" on the way, and end in "Tiền đã về" for the first and "Đã xong" for the second, for the buyer and for the seller
- **VERIFIED BY**: `e2e/tests/e2e/features/order/undo_feedback.feature` `Undo feedback: One refund reads the same online and in cash`

### Requirement: A form shows the quote and computes nothing

The forms for a return, a cancel and a goodwill refund and the confirmation of a refund SHALL show the money, the xu and the limit of `QuoteUndo`. They SHALL ask when they open and after a change of the amount, SHALL ignore an answer that belongs to an older amount, and SHALL let the person send only while the quote shown is the one for the amount in the field. A refused quote SHALL show its reason. A quote that fails SHALL say "Chưa tính được số tiền hoàn." and SHALL NOT be replaced by an amount of the app.

#### Scenario: Undo forms: The quote follows the amount

- **WHEN** a buyer opens the form, types 82396, then 50000 before the first answer came, and the answer for 82396 arrives last
- **THEN** the form asked for all that is left at first, shows the parts for 50000, and the button was off until they came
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

- **WHEN** the amount is refused with `REFUND_AMOUNT_INVALID` or `REFUND_ABOVE_REST` although its quote was accepted
- **THEN** the form stays open with the text of the reason and a new quote, and one call was made
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `asks again when the call is refused`, `apps/admin/src/features/finance/GoodwillRefundForm.test.tsx` `asks again when the call is refused`

### Requirement: A failed read is not an empty list

When the undos of an order cannot be read, each app SHALL say "Chưa tải được phần hoàn và trả." with a way to try again, SHALL NOT say that there is no request, and SHALL offer neither a new return, nor a cancel, nor any act on an undo. The rest of the page SHALL stay.

#### Scenario: Undo screens: An outage of the list

- **WHEN** `ListOrderUndos` fails with unavailable, a timeout and permission denied on the order page of each app
- **THEN** the message is shown, "Chưa có yêu cầu" and every button of an undo are missing, and items, address and tracking are shown
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `a failed read of the undos offers nothing`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `a failed read of the undos offers nothing`, `apps/seller/src/lib/gateway/undos.test.ts` `a failed read with code %s is unavailable, not an empty list`, `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `a failed read of the undos offers nothing`

### Requirement: A return is offered when the server allows it

The buyer app SHALL offer "Yêu cầu trả hàng" exactly when `ListOrderUndos` answers REQUEST_RETURN, once, in the header of the order page, also after a rejected return and after a refund of a part, with the limit of the quote. For a COMPLETED order with a window it SHALL show "Có thể trả hàng đến <date>" while a return is offered, and "Đã hết thời hạn trả hàng" only once the window has ended. The refusals RETURN_WINDOW_CLOSED, ORDER_NOT_DELIVERED, ORDER_NOT_RETURNABLE, NOTHING_TO_RETURN and REFUND_AMOUNT_INVALID SHALL keep their fixed Vietnamese texts.

#### Scenario: Undo screens: The offer follows the answer

- **WHEN** the detail of an order on the road, a delivered, a completed and a cancelled one is rendered with and without REQUEST_RETURN in the answer, and with a rejected return in the list
- **THEN** the button is shown once, in the header, exactly with the action, also beside the rejected return, and never without it
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers a return as the answer says`, `apps/buyer/src/features/order/UndoSection.test.tsx` `leaves the offer of a return to the header of the page`

#### Scenario: Undo screens: The window stays readable

- **WHEN** a completed order is shown with REQUEST_RETURN one day before and without it at the end of its return window, one without a window, and one that has no time of delivery while its window is open
- **THEN** the first shows the date, the second "Đã hết thời hạn trả hàng", and the last two neither
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `return action and window text inside the window`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `window closed text replaces the return action`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `completed order without window shows no return deadline`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `no closed text while the window is open`

#### Scenario: Undo screens: A refused request is explained

- **WHEN** `CreateReturnRequest` is refused with each of the five reasons, and for an order of another buyer
- **THEN** the action answers the fixed text of the reason, and the generic text for the last
- **VERIFIED BY**: `apps/buyer/src/features/order/returns.actions.test.ts` `window closed refusal is explained`, `apps/buyer/src/features/order/returns.actions.test.ts` `foreign order return is refused`

### Requirement: Staff work from one page

The admin app SHALL offer `/admin/undos` "Việc cần xử lý" with `return.view` or `refund.view`. It SHALL show the queues that `ListUndoWork` counts for the member, each with its count and its oldest age, and the rows of the open one, oldest first, with the sentence for staff, the time since when each waits, a mark when it is late, and the allowed actions. "Ghi sổ lại" SHALL ask for a confirmation and `refund.decide` and call `RetryUndoBooking` once. A stuck transfer SHALL link to the refunds of its order. The page SHALL send no referrer and hold no id of a person in its address.

#### Scenario: Undo work: Queues, counts and age

- **WHEN** a member with both rights opens the page with 3 refused undos, one of them since 3 days, 1000 claims that wait and an empty queue
- **THEN** the tabs read the counts 3, "1000+" and 0 with the oldest age of each queue that has work, the refused ones are listed oldest first with "3 ngày" and "Quá hạn", and a page without open work says so
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `shows queues with count and age`

#### Scenario: Undo work: Asking payment again

- **WHEN** a member with `refund.decide` confirms "Ghi sổ lại", clicks twice, and the next time the call is refused with `UNDO_NOT_REPEATABLE` or the audit is down
- **THEN** one call was made and the list is read again; the refusals show their text and claim nothing, also when the row of the act is gone when the refusal arrives
- **VERIFIED BY**: `apps/admin/src/features/undos/UndoWorkView.test.tsx` `asks payment again once`, `apps/admin/src/features/undos/UndoWorkView.test.tsx` `keeps the text of a refused act when its row goes`, `apps/admin/src/features/undos/actions.test.ts` `claims nothing when the answer is`

#### Scenario: Undo work: Each right sees its part

- **WHEN** a member with `return.view`, one with `refund.view`, one with `order.view` and a guest open the page, and the first calls the action of "Ghi sổ lại"
- **THEN** the first two see only their queues and no action of the other right, the third sees "Không có quyền", the guest the login, and the call is refused without reaching the gateway
- **VERIFIED BY**: `apps/admin/src/app/admin/undos/page.test.tsx` `shows each right its part`, `apps/admin/src/features/undos/actions.test.ts` `asks for refund.decide`

#### Scenario: Undo work: A failed queue claims nothing

- **WHEN** the rows of a queue cannot be read, and in another case the whole call fails
- **THEN** the page says "Chưa tải được danh sách này." and never that nothing waits
- **VERIFIED BY**: `apps/admin/src/app/admin/undos/page.test.tsx` `a failed queue claims nothing`

#### Scenario: Undo work: Staff find a return that waits

- **GIVEN** a member with `return.view` and `return.decide` who is signed in to the admin app
- **WHEN** a buyer asks for a return through the app, and right after it the member opens the work page and approves it there
- **THEN** the return was in the queue of the claims that wait, and afterwards it is not, the audit entry `return.admin_status_update` of this return has the id of the member and not the timer as its author, and the buyer reads "Đã duyệt"
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/undo_work.feature` `Undo work: Staff find a return that waits`
