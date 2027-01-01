# admin-finance-lookup-ui Specification

## Purpose
The pages where the finance team looks up one payment, one seller wallet and the open xu of buyers.

## Requirements

### Requirement: Staff look up one payment and refund it

`/admin/payments` SHALL have a form with the choice "Mã đơn hàng" or "Mã thanh toán" and an id, kept in the address as `order` or `payment`, and SHALL call `GetPayment` only when an id is given. It SHALL show order, buyer id, method, status, amount, xu, refunded amount and each refund with source, amount, reason, time and provider status, and below it the statement of the order. An id that finds neither a payment nor a statement SHALL show "Không tìm thấy thanh toán." and keep the form. Without a session the page SHALL go to the login, and without `payment.view` show the 403 result with no call. The page SHALL send no referrer.

With `payment.refund`, and only while `QuoteUndo` accepts a goodwill refund of the order, the page SHALL offer "Hoàn tiền". The form SHALL call `OrderService.CreateGoodwillRefund` with the order of the payment, an amount of goods and one of shipping, each in whole đồng and with a sum above 0, a required note and a required answer to "Ai chịu khoản hoàn này?" with "Người bán" and "Agora", of which none is chosen before, and SHALL ask for a confirmation that names both amounts and the choice. It SHALL show the goods and the shipping that are left and the money and xu of the amounts typed, both from `QuoteUndo`, and SHALL compute none of them; when `order` refuses, the form SHALL name what is left, or say to cancel the order. The form SHALL take one refund id when it is opened and send the same id on every repeat until the refund succeeded or the form is closed and opened again. The action SHALL check id, amounts, note and choice before a call. After a success it SHALL say that the refund was accepted and SHALL NOT say that money was refunded: for the channel PROVIDER it appears once `payment` has booked it; for SELLER_CASH the text SHALL name the cash that the seller owes and the claim `return_id`, or say that the buyer gets xu back when no money is owed. The page SHALL read the payment again after a success, a refusal, a conflict, an unavailable answer or no answer, and after an unavailable answer or no answer it SHALL say to repeat in the open form, or to reload and check the refunds before a new refund. An open form SHALL stay open, with its reason and its refund id, when that read fails or `QuoteUndo` no longer accepts a refund. The list of refunds SHALL name the reason of each refund in words.

#### Scenario: Payment lookup: By order and by payment
- **WHEN** a member opens the page without an id, with an order id, with a payment id and with an unknown id
- **THEN** no call is made, then one call of `GetPayment` with the matching field each, and the last shows "Không tìm thấy thanh toán." with the form
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `looks up by order or payment id`

#### Scenario: Payment lookup: Who may open it
- **WHEN** a guest, a person without `payment.view`, and a member without `wallet.view` open it
- **THEN** the first goes to the login, the second sees the 403 result with no call, and the third sees the payment with the statement of its order and no link to the wallet
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `needs payment.view for the payment and the statement`

#### Scenario: Payment lookup: A repeat is the same refund
- **WHEN** a refund ends in a timeout and the member confirms again, and after a success opens the form once more
- **THEN** the first two calls carry the same refund id and the third another one
- **VERIFIED BY**: `apps/admin/src/features/finance/GoodwillRefundForm.test.tsx` `keeps the refund id until it succeeded`

#### Scenario: Payment lookup: The open form survives the read
- **WHEN** a refund ends without an answer and the page, read again, gets a quote that fails or is refused, or no payment or no order
- **THEN** the form stays open with the advice to repeat, and the repeat carries the same refund id and order
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `keeps the open goodwill form and its id`, `apps/admin/src/app/admin/orders/[orderId]/page.test.tsx` `keeps the open goodwill form and its id`

#### Scenario: Payment lookup: Wrong amounts
- **WHEN** an amount is negative, a fraction or not a number, both are 0, or the note is empty
- **THEN** the form says so and no call is made; a forged action call with such values is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/finance/GoodwillRefundForm.test.tsx` `refuses a wrong amount or an empty note`; `apps/admin/src/features/finance/goodwillActions.test.ts` `checks the values before a call`

#### Scenario: Payment lookup: A cash order
- **WHEN** the answer has the channel SELLER_CASH with 20000 of money and a return id, and another has no money
- **THEN** the first text says that the seller has to pay 20.000đ in cash and names the claim, the second says that the buyer gets xu back
- **VERIFIED BY**: `apps/admin/src/features/finance/goodwillActions.test.ts` `says who pays the cash of a cash order`

#### Scenario: Payment lookup: A refusal names what is left
- **WHEN** `order` refuses with `REFUND_ABOVE_REST`, `goods_left` 97000 and `shipping_left` 32000, and another refund with `CANCEL_ORDER_INSTEAD`
- **THEN** the first text names 97.000đ of goods and 32.000đ of shipping, the second says to cancel the order, and the form keeps its values
- **VERIFIED BY**: `apps/admin/src/features/finance/goodwillActions.test.ts` `names what is left and when to cancel`

#### Scenario: Payment lookup: Refund in the browser
- **WHEN** a member with `payment.view` and `payment.refund` looks up the paid order of a buyer and refunds a part of its goods
- **THEN** the page says that the refund was accepted, lists it after a reload in the settle window, and the payment is partially refunded
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/finance_team.feature` `Finance team: Refunds a part of a payment`

#### Scenario: Payment lookup: Who bears the refund

- **WHEN** a member sends the form without a choice, and then with "Agora"
- **THEN** the first says that the choice is missing and no call is made; the second sends the bearer AGORA, and the answer says that Agora pays the amount back to the seller
- **VERIFIED BY**: `apps/admin/src/features/finance/GoodwillRefundForm.test.tsx` `needs a choice of who bears the refund`, `apps/admin/src/features/finance/goodwillActions.test.ts` `sends who bears the refund`

### Requirement: Staff look up the wallet of one seller

`/admin/wallets` SHALL have a form for the id of a seller, kept in the address as `seller`, and SHALL call `GetWalletBalance` and `ListLedgerEntries` only when an id is given. It SHALL show balance, money that can be paid out, held money, and the ledger, newest first as the service sends it, 20 rows to a page, with the Vietnamese name of each type and status and the order of a line that has one. While the balance is below 0 it SHALL also show the debt with the day it began, its cause and its order; when the answer has no cause it SHALL show the amount of the debt and say that the reason could not be loaded. While `held_for_rulings` is above 0, the part of the held money that waits for cash which a ruling gave a buyer SHALL stand below the held money as a part of it. A failure of one of the calls SHALL show a message in its place and keep the other part. Session, 403 and referrer SHALL be as on the payment page, for `wallet.view`. The seller id of a payout row SHALL link here.

#### Scenario: Wallet lookup: Balance and ledger
- **WHEN** a member opens the page without an id, then with the id of a seller with 21 entries, and follows "Trang sau"
- **THEN** no call is made, then the three amounts and 20 rows are shown, then the last row
- **VERIFIED BY**: `apps/admin/src/app/admin/wallets/page.test.tsx` `shows balance and ledger of one seller`

#### Scenario: Wallet lookup: One part fails
- **WHEN** the ledger call fails and the balance call succeeds
- **THEN** the balance is shown and the ledger says that it could not be loaded, and no zero is shown for a failed balance in the opposite case
- **VERIFIED BY**: `apps/admin/src/app/admin/wallets/page.test.tsx` `keeps the part that loaded`

#### Scenario: Wallet lookup: Every type has a name
- **WHEN** each value of the types and statuses of the contract is shown
- **THEN** each has a Vietnamese name
- **VERIFIED BY**: `apps/admin/src/features/finance/domain/ledgerLabels.contract.test.ts` `names every type and status`

#### Scenario: Wallet lookup: A debt and its cause
- **WHEN** a member opens the wallet of a seller with a balance of -20000 and a debt by a refund of an order, then one of -20000 without the debt in the answer, then one with a balance of 0, and last one whose balance fails
- **THEN** the first shows a debt of 20000 with the day, the cause in words and the order, the second the amount and "Chưa tải được lý do.", the third no debt, and the last says that the balance could not be loaded and nothing about a debt
- **VERIFIED BY**: `apps/admin/src/app/admin/wallets/page.test.tsx` `shows the debt with its cause`

#### Scenario: Wallet lookup: The part that waits for a ruling
- **WHEN** a member opens the wallet of a seller with 144807 held, of which 75290 waits for a ruling, then one with 144807 held and nothing for a ruling, and last one whose balance fails
- **THEN** the first says below the held money that 75290 of it waits for cash by a ruling, the second and the last say nothing about a ruling, and the last says that the balance could not be loaded
- **VERIFIED BY**: `apps/admin/src/app/admin/wallets/page.test.tsx` `names the part that waits for a ruling`, `apps/admin/src/lib/gateway/wallets.test.ts` `reads the debt of a balance below 0`

### Requirement: The open xu have a page

`/admin/xu` SHALL show what the card on the voucher page showed, for `xu.view`, and say so when the numbers could not be loaded.

#### Scenario: Xu page: Numbers and failure
- **WHEN** a member with `xu.view` opens the page and the call succeeds, and again when it fails
- **THEN** the page shows the numbers, and then a message without a zero
- **VERIFIED BY**: `apps/admin/src/app/admin/xu/page.test.tsx` `shows the numbers or a message`

### Requirement: Staff read the statement of an order, with or without a payment

`/admin/payments` SHALL show the statement of the order from `GetOrderStatement` for `payment.view`: by order id side by side with the payment, by payment id after the payment was found. When the order has a statement and no payment, the page SHALL say "Đơn này không có thanh toán qua Agora." and show the statement. The statement SHALL show one row for each total with its name in words, the rate of the commission, the part paid with xu, the net, whether the money of the order is still held, without naming a reason for the hold, and each entry with type, amount, status, time and reference, in the order of the service. For a cash order it SHALL name the cash in the hand of the seller and the cash given back, and SHALL say that it does not pass the wallet. It SHALL be of the one seller of the answer. When the answer names other sellers of the order, the page SHALL say "Đơn này còn có bút toán của người bán khác" with their ids and SHALL NOT show or add their amounts. It SHALL link to the wallet of a seller only with `wallet.view`. A statement that could not be loaded SHALL say so and SHALL NOT read as an order without entries; the payment stays on the page. The page SHALL NOT add up amounts.

#### Scenario: Order statement: Each pair of answers
- **WHEN** the payment is found, not found or fails, and the statement is found, not found or fails
- **THEN** the page shows each part that was found, says "Không tìm thấy thanh toán." alone only when neither exists, and says "Chưa tải được quyết toán. Vui lòng thử lại sau." for a statement that failed
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `shows the statement also without a payment`

#### Scenario: Order statement: Totals and entries
- **WHEN** the answer has a commission, its return and a deduction for a refund at 500 bps, four entries, and no time of release, and then the same with a time of release
- **THEN** each total and entry reads in words with the amount of the answer, the net is the one of the answer, the rate reads 5%, and the order reads as held and then as released
- **VERIFIED BY**: `apps/admin/src/features/finance/StatementView.test.tsx` `shows the totals and the entries of the answer`

#### Scenario: Order statement: A cash order
- **WHEN** the answer has no entry, 500000 of cash received and 20000 given back
- **THEN** the statement names both amounts as cash outside the wallet, the net reads 0, and it says that no entry passed the wallet
- **VERIFIED BY**: `apps/admin/src/features/finance/StatementView.test.tsx` `names the cash of a cash order`, `e2e/tests/e2e/features/seller/order_statement.feature` `Order statement: A cash order says what the seller has in hand`

#### Scenario: Order statement: Entries of another seller
- **WHEN** the sale of an order was booked for the wrong seller and corrected for both, and the answer names the right seller with his entries and the other one by id; once for a member with and once for one without `wallet.view`
- **THEN** the net and the entries are those of the right seller, the page names the other one, and only the first member gets links to the two wallets
- **VERIFIED BY**: `apps/admin/src/features/finance/StatementView.test.tsx` `names the other sellers of an order`

#### Scenario: Order statement: Without the permission
- **WHEN** a member with `wallet.view` and without `payment.view` opens the page with an order id
- **THEN** the 403 result is shown, and neither the payment nor the statement is read
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `needs payment.view for the payment and the statement`

### Requirement: Staff see which sellers are in debt

`/admin/debts` "Nợ của người bán" SHALL list the open debts from `ListSellerDebts` for `wallet.view`, oldest first, 20 rows to a page with "Trang sau": seller with a link to the wallet, the debt now, its peak, the cause in words, the order and the day it began with its age. When payouts of this seller are not finished, it SHALL say "Có yêu cầu rút tiền chưa xong" with their sum and SHALL link to both lists, "Chờ duyệt" and "Cần chuyển tiền", because the sum counts both. "Xóa nợ" SHALL be disabled with its reason while the sum is above 0, because `payment` refuses it then. The links to an order and to the payouts SHALL need `order.view` and `payout.view`. An empty list SHALL read "Không có người bán nào đang nợ."; a failed read SHALL say "Chưa tải được danh sách nợ." and SHALL NOT read as an empty list. Session, 403 and referrer SHALL be as on the wallet page.

#### Scenario: Seller debts: The list
- **WHEN** a member with `wallet.view` opens the page with two debts, one of a seller with 150000 in open payouts, and then follows "Trang sau"
- **THEN** both rows show debt, peak, cause, order and age as sent, only the first names the unfinished payouts, with a link to each of the two lists when the member also has `payout.view`, no button is drawn, and the second call has the cursor of the first answer
- **VERIFIED BY**: `apps/admin/src/app/admin/debts/page.test.tsx` `lists the open debts with cause and age`

#### Scenario: Seller debts: A write-off waits for the payouts
- **WHEN** a member with `wallet.adjust` sees a debt of a seller with 150000 in open payouts and one of a seller without any
- **THEN** "Xóa nợ" is disabled in the first row with the reason tied to it and enabled in the second, and "Ghi nhận trả nợ" is enabled in both
- **VERIFIED BY**: `apps/admin/src/app/admin/debts/page.test.tsx` `disables the write-off while a payout is open`

#### Scenario: Seller debts: Empty and failed
- **WHEN** the list is empty, and then the read fails
- **THEN** the first says that no seller is in debt, the second that the list could not be loaded, with "Thử lại"
- **VERIFIED BY**: `apps/admin/src/app/admin/debts/page.test.tsx` `tells an empty list from a failed read`

#### Scenario: Seller debts: Who may open it
- **WHEN** a guest and a member without `wallet.view` open the page
- **THEN** the first goes to the login, the second sees the 403 result, and no call is made
- **VERIFIED BY**: `apps/admin/src/app/admin/debts/page.test.tsx` `calls nothing without wallet.view or a session`

### Requirement: Staff correct a wallet from an open item, a line or a debt

Only with `wallet.adjust` SHALL the pages offer a correction: "Sửa sai lệch" at an open item of the nightly comparison, on `/admin/adjustments` and in the wallet, "Sửa dòng này" at a line of the wallet, "Ghi nhận trả nợ" and "Xóa nợ" at a debt, and "Ghi nhận trả nợ" in the wallet also without a debt. The form SHALL open with seller, target, reason, direction and amount filled in: from the proposed amount of an item, from the amount of the whole batch of a line with its sign turned, and from the debt. Direction and amount of an item or a line and the amount of a debt MAY be changed; the amount SHALL be whole đồng above 0. There SHALL be no note and no bank reference, and no rule, subject or batch SHALL be typed. The form of a repayment SHALL say that what is above the debt stays in the wallet. Only when the target has an order, so not for a payout, a fee, a repayment or a write-off, SHALL the form offer the other open items of this seller and order with the rules SETTLEMENT_ENTRY, COD_SHARE and UNDO_BATCH as further items, none ticked before and at most 20, and SHALL say that only named items are settled. The form SHALL ask for a confirmation that names direction, amount, seller, target and each further item, and that says what the seller will read. The server action SHALL ask for `wallet.adjust` and check every value before a call.

The form SHALL show the balance of the wallet and send it with the correction: the one that the page showed when the form was opened, also after the page was read again, or, when the page showed none, one that the form reads at its opening. When `payment` answers that the balance changed, the form SHALL keep its values, read the balance again and after it the latest corrections of the seller, show both above the button, and SHALL NOT offer to go on while this read fails. For a repayment it SHALL then say that the system does not notice a transfer that is booked twice.

The form SHALL take one key when it is opened and keep it until the correction succeeded or the form is closed. When no answer came, the fields SHALL be locked, so that the repeat is the same call, and the page SHALL NOT say that the wallet was or was not changed. An open form SHALL stay open with its key and its values when the page is read again, also when that read fails or the row is gone. Each refusal of the contract SHALL have a text of its own, after which the values can be changed. After the booking the page SHALL list rule and subject of each item that the answer names as settled, until the member closes it, and not their number. The page SHALL NOT show a balance that it calculated.

#### Scenario: Wallet correction: From a line
- **WHEN** a member opens "Sửa dòng này" at the commission line of a sale whose batch moved 475000, changes the amount to 20000, and confirms
- **THEN** the form had opened with "Trừ khỏi ví" and 475000, the confirmation named direction, amount, seller and batch, and one call has the amount -20000, the reason WRONG_BOOKING, the batch of the line and the key
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `corrects the batch of a line`

#### Scenario: Wallet correction: For an item of the nightly comparison
- **WHEN** a member opens "Sửa sai lệch" at an item with the proposed amount -1000 and confirms without typing anything
- **THEN** one call has the seller, the item, -1000 and no batch, and the dialog then lists rule and subject of the settled item of the answer and has only "Đóng"
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `corrects an item of the comparison`

#### Scenario: Wallet correction: Further items are named
- **WHEN** a member corrects a line of an order with three other open items, one of them of ORDER_ZERO, and ticks two; another one corrects a line without ticking any; a third one while the read of the items fails
- **THEN** the form offered two items and none was ticked, the confirmation names both, the call has the two as `also_settles`, the result lists the items of the answer, and the other two calls have none, the last after the form said that the items could not be loaded
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `names the further items before and after the booking`

#### Scenario: Wallet correction: No further items without an order
- **WHEN** a member opens the form from a line of a payout, a fee, a repayment and a write-off, and from an item of PAYOUT_ENTRY
- **THEN** none of them offers further items or reads them, and a forged call of the action with a further item for such a target is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `offers further items only for a target with an order`, `apps/admin/src/features/finance/adjustmentActions.test.ts` `checks the values before a call`

#### Scenario: Wallet correction: Repayment and write-off
- **WHEN** a member opens a repayment of a debt of 20000 and confirms it as it was filled in, records another one with 30000, records one of 5000 in a wallet with a balance of 0, and writes off another debt as it was filled in
- **THEN** the form asked for no reference, the calls have DEBT_REPAID with 20000, 30000 and 5000 and the expected balances -20000, -20000 and 0, the last DEBT_WRITTEN_OFF with the whole debt, and none has a target
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `records a repayment and a write-off`

#### Scenario: Wallet correction: Wrong values
- **WHEN** the amount is "1.000", "-5", "0", "1,5" or empty, or 21 further items are ticked
- **THEN** the form says so and no call is made; a forged call of the action with such a value, without an expected balance, with a wrong key, a subject with a space, a further item of ORDER_ZERO or PAYOUT_ENTRY or one that is the target, or a target that does not fit the reason is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/finance/domain/adjustment.test.ts` `refuses %s`, `apps/admin/src/features/finance/adjustmentActions.test.ts` `checks the values before a call`

#### Scenario: Wallet correction: The balance changed since the form opened
- **WHEN** a member opens a repayment at a balance of -20000, a colleague books the same 20000, the page is read again under the open form, and the member confirms; then once more after the new balance was loaded; and in another case the read of the new balance fails
- **THEN** the first call has the expected balance -20000 and is refused, the form shows the balance 0 and the repayment of the colleague above the button and says that a transfer booked twice is not noticed, the second call has the expected balance 0 and the same amount, and in the other case the form offers "Thử lại" and no way to go on
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `shows the latest corrections after the balance changed`

#### Scenario: Wallet correction: A page without a balance
- **WHEN** a member opens "Sửa sai lệch" on `/admin/adjustments`, and in another case at a line of a wallet whose balance could not be loaded
- **THEN** each form reads the balance and the latest corrections of the seller before it can go on, and the call has this balance
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `reads the balance when the page shows none`

#### Scenario: Wallet correction: The balance is read before the corrections

- **WHEN** a form reads the balance and the latest corrections, and a colleague books a repayment after the balance was answered
- **THEN** the corrections are asked for only after the balance has answered, the list has the repayment of the colleague, and the call carries the older balance, which `payment` refuses; when the balance fails, the corrections are not read
- **VERIFIED BY**: `apps/admin/src/features/finance/adjustmentActions.test.ts` `reads the balance before the corrections`

#### Scenario: Wallet correction: A lost answer is not booked twice
- **WHEN** a correction ends without an answer, the member repeats it, and after the success opens the form again
- **THEN** the fields were locked, both calls are equal with the same key, `already_booked` reads as booked by the earlier try with the settled items of the answer, and the new form has another key
- **VERIFIED BY**: `apps/admin/src/features/finance/AdjustmentDesk.test.tsx` `repeats the same correction after a lost answer`

#### Scenario: Wallet correction: The open form survives the read
- **WHEN** the form is open and the page is read again with a failed balance and ledger, or with a list of debts without this row
- **THEN** the form stays open with its values, and the call has the key from the opening
- **VERIFIED BY**: `apps/admin/src/app/admin/wallets/page.test.tsx` `keeps the open correction and its key`, `apps/admin/src/app/admin/debts/page.test.tsx` `keeps the open correction and its key`

#### Scenario: Wallet correction: Each refusal in words
- **WHEN** `payment` refuses with each of the nine reasons that start with `ADJUSTMENT_`, and with `PERMISSION_DENIED` for the own wallet
- **THEN** each has its own text, the form is back at its fields with the values, and no text says that the wallet was changed
- **VERIFIED BY**: `apps/admin/src/features/finance/adjustmentActions.test.ts` `names every refusal of a correction`

#### Scenario: Wallet correction: Only with the permission
- **WHEN** a member with `wallet.view` only opens a wallet in debt and the list of debts, and calls the action
- **THEN** no button of a correction is drawn, and the action is refused before a call
- **VERIFIED BY**: `apps/admin/src/app/admin/wallets/page.test.tsx` `draws no correction without wallet.adjust`, `apps/admin/src/app/admin/debts/page.test.tsx` `lists the open debts with cause and age`, `apps/admin/src/features/finance/adjustmentActions.test.ts` `asks for wallet.adjust`

#### Scenario: Wallet correction: In the browser
- **WHEN** a member takes more out of a wallet than it holds by correcting a line, and then writes off the whole debt from the list of debts
- **THEN** the debt appears in the list with the cause of a correction, and is gone after the write-off of all of it
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/wallet_corrections.feature` `Wallet corrections: A correction opens a debt and a write-off closes it`

### Requirement: Staff see the open items that a wallet can be corrected for

`/admin/adjustments` SHALL list the open items from `ListReconciliationItems` for `wallet.adjust` above the corrections, oldest first, 20 rows to a page with a cursor of its own, of all sellers or of the seller in the address, and `/admin/wallets` the first 20 of its seller, with the link "Xem thêm sai lệch" to the rest on `/admin/adjustments` when there are more. A row SHALL show the rule in words, the subject, the seller, the order, what the wallet lacks with its sign, and since when. It SHALL offer "Sửa sai lệch" only when the amount is not 0, the booking is not missing, no new comparison is needed, no other item of the order comes first, and the amount is not above 0 for a seller whose account is erased; otherwise it SHALL say in words what to do instead. An empty list SHALL read "Không có sai lệch nào cần điều chỉnh."; a failed read SHALL say "Chưa tải được các sai lệch.", SHALL NOT read as an empty list and SHALL leave the rest of the page.

#### Scenario: Open items: What each row offers
- **WHEN** the list has an item with -1000, one with 0, one whose booking is missing, one whose order was corrected after the comparison, one of ORDER_ZERO beside another open item of its order, and one with +1000 and one with -1000 of a seller whose account is erased
- **THEN** only the first and the last have the button, the others say that the wallet is right and a bug is to be reported, that the event has to be sent again, that the comparison has to run first, that the other item comes first, and that no money can be added for a deleted account
- **VERIFIED BY**: `apps/admin/src/features/finance/OpenItemsTable.test.tsx` `offers a correction only where one helps`

#### Scenario: Open items: In the list and in the wallet
- **WHEN** a member opens `/admin/adjustments` with 21 items, follows "Trang sau" of the items, and opens the wallet of one seller who has 21 items; and a member with `wallet.view` only opens the same wallet
- **THEN** the second call has the cursor of the first answer and the corrections stay on their page, the third names the seller and the wallet links to his further items, and for the last member no call is made and no item is drawn
- **VERIFIED BY**: `apps/admin/src/app/admin/adjustments/page.test.tsx` `pages the open items beside the corrections`, `apps/admin/src/app/admin/wallets/page.test.tsx` `shows the open items of the seller only with wallet.adjust`

#### Scenario: Open items: Empty and failed
- **WHEN** the list is empty, and then the read fails while the corrections load
- **THEN** the first says that there is nothing to correct, the second that the items could not be loaded, with "Thử lại", and the corrections stand below both
- **VERIFIED BY**: `apps/admin/src/app/admin/adjustments/page.test.tsx` `tells no open items from a failed read`

### Requirement: Staff read the corrections that were made

`/admin/adjustments` "Điều chỉnh ví" SHALL list the corrections from `ListAdjustments` for `wallet.adjust`, newest first, 20 rows to a page, of all sellers or of the seller in the address: time, seller, amount with its sign, reason in words, what it corrects and order. An empty list SHALL read "Chưa có điều chỉnh nào."; a failed read SHALL say "Chưa tải được danh sách điều chỉnh." and SHALL NOT read as an empty list. Session, 403 and referrer SHALL be as on the wallet page.

#### Scenario: Corrections: The list
- **WHEN** a member with `wallet.adjust` opens the page with a correction of a batch, one of an item, a repayment and a write-off, and then filters by one seller
- **THEN** each row reads its reason and what it corrects in words, an amount out of the wallet has a minus, and the second call names the seller
- **VERIFIED BY**: `apps/admin/src/app/admin/adjustments/page.test.tsx` `lists the corrections of all and of one seller`

#### Scenario: Corrections: Empty and failed
- **WHEN** the list is empty, and then the read fails
- **THEN** the first says that there is no correction yet, the second that the list could not be loaded, with "Thử lại"
- **VERIFIED BY**: `apps/admin/src/app/admin/adjustments/page.test.tsx` `tells an empty list from a failed read`

#### Scenario: Corrections: Who may open it
- **WHEN** a guest and a member with only `wallet.view` open the page
- **THEN** the first goes to the login, the second sees the 403 result, and no call is made
- **VERIFIED BY**: `apps/admin/src/app/admin/adjustments/page.test.tsx` `calls nothing without wallet.adjust or a session`
