# admin-finance-lookup-ui Specification

## Purpose
The pages where the finance team looks up one payment, one seller wallet and the open xu of buyers.

## Requirements

### Requirement: Staff look up one payment and refund it

`/admin/payments` SHALL have a form with the choice "Mã đơn hàng" or "Mã thanh toán" and an id, kept in the address as `order` or `payment`, and SHALL call `GetPayment` only when an id is given. It SHALL show order, buyer id, method, status, amount, xu, refunded amount and each refund with source, amount, reason, time and provider status; with `wallet.view` also the settlement of the order. An id that finds nothing SHALL show "Không tìm thấy thanh toán." and keep the form. Without a session the page SHALL go to the login, and without `payment.view` show the 403 result with no call. The page SHALL send no referrer.

With `payment.refund`, and only while `QuoteUndo` accepts a goodwill refund of the order, the page SHALL offer "Hoàn tiền". The form SHALL call `OrderService.CreateGoodwillRefund` with the order of the payment, an amount of goods and one of shipping, each in whole đồng and with a sum above 0, a required note and a required answer to "Ai chịu khoản hoàn này?" with "Người bán" and "Agora", of which none is chosen before, and SHALL ask for a confirmation that names both amounts and the choice. It SHALL show the goods and the shipping that are left and the money and xu of the amounts typed, both from `QuoteUndo`, and SHALL compute none of them; when `order` refuses, the form SHALL name what is left, or say to cancel the order. The form SHALL take one refund id when it is opened and send the same id on every repeat until the refund succeeded or the form is closed and opened again. The action SHALL check id, amounts, note and choice before a call. After a success it SHALL say that the refund was accepted and SHALL NOT say that money was refunded: for the channel PROVIDER it appears once `payment` has booked it; for SELLER_CASH the text SHALL name the cash that the seller owes and the claim `return_id`, or say that the buyer gets xu back when no money is owed. The page SHALL read the payment again after a success, a refusal, a conflict, an unavailable answer or no answer, and after an unavailable answer or no answer it SHALL say to repeat in the open form, or to reload and check the refunds before a new refund. An open form SHALL stay open, with its reason and its refund id, when that read fails or `QuoteUndo` no longer accepts a refund. The list of refunds SHALL name the reason of each refund in words.

#### Scenario: Payment lookup: By order and by payment
- **WHEN** a member opens the page without an id, with an order id, with a payment id and with an unknown id
- **THEN** no call is made, then one call with the matching field each, and the last shows "Không tìm thấy thanh toán." with the form
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `looks up by order or payment id`

#### Scenario: Payment lookup: Who may open it
- **WHEN** a guest, a person without `payment.view`, and a member without `wallet.view` open it
- **THEN** the first goes to the login, the second sees the 403 result with no call, and the third sees the payment without the settlement and without a call for it
- **VERIFIED BY**: `apps/admin/src/app/admin/payments/page.test.tsx` `needs payment.view and shows the settlement only with wallet.view`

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

`/admin/wallets` SHALL have a form for the id of a seller, kept in the address as `seller`, and SHALL call `GetWalletBalance` and `ListLedgerEntries` only when an id is given. It SHALL show balance, money that can be paid out, held money, and the ledger, newest first as the service sends it, 20 rows to a page, with the Vietnamese name of each type and status. A failure of one of the two calls SHALL show a message in its place and keep the other part. Session, 403 and referrer SHALL be as on the payment page, for `wallet.view`. The seller id of a payout row SHALL link here.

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

### Requirement: The open xu have a page

`/admin/xu` SHALL show what the card on the voucher page showed, for `xu.view`, and say so when the numbers could not be loaded.

#### Scenario: Xu page: Numbers and failure
- **WHEN** a member with `xu.view` opens the page and the call succeeds, and again when it fails
- **THEN** the page shows the numbers, and then a message without a zero
- **VERIFIED BY**: `apps/admin/src/app/admin/xu/page.test.tsx` `shows the numbers or a message`
