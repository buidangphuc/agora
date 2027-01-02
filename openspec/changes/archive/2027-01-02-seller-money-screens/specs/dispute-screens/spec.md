## REMOVED Requirements

### Requirement: Both parties read a dispute on the card of its refund

**Reason**: the seller now reads the record of a dispute beside the card.
**Migration**: "A disputed refund reads on its card for both parties" takes its place.

## ADDED Requirements

### Requirement: A disputed refund reads on its card for both parties

While a dispute is open, the card of the return SHALL read "Đang khiếu nại" for buyer and seller with the disputed amount, and SHALL keep the steps of the cash that the answer allows: "Đã nhận tiền" for the buyer and "Đã trả" for the seller. The seller SHALL read "Tiền của đơn này được giữ đến khi có kết quả." exactly when the answer has `order_money_held`. The card SHALL be complete when the list of disputes cannot be read. The card of the seller SHALL show neither what the buyer wrote nor the note of staff.

#### Scenario: Dispute card: The cash can still be settled

- **WHEN** the buyer and the seller open an order with cash in IN_DISPUTE that is owed, and one where it is reported
- **THEN** the buyer can confirm the cash of both, the seller can report only the first, nobody is offered a dispute, and both read "Người bán báo đã trả" only on the second
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `keeps the steps of the cash during a dispute`, `apps/seller/src/features/seller/SellerReturns.test.tsx` `keeps the report of the cash during a dispute`

#### Scenario: Dispute card: The seller reads that the money of the order waits

- **WHEN** the seller opens three orders in IN_DISPUTE: one paid online that is not released, one paid online that was released before, and one paid in cash, of which only the first has `order_money_held`
- **THEN** only the first reads "Tiền của đơn này được giữ đến khi có kết quả."
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `says that the money of the order is held only when the answer does`

#### Scenario: Dispute card: An outage of the disputes hides nothing of the refund

- **WHEN** the buyer opens an order in IN_DISPUTE while `ListOrderDisputes` fails
- **THEN** badge, sentence and steps of the card are shown, and only the history says "Không tải được danh sách khiếu nại."
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `draws the whole card when the disputes were not read`

#### Scenario: Dispute card: The card of the seller keeps to its sentence

- **WHEN** the seller opens an order whose return is disputed
- **THEN** the card names the amount and none of the words of the buyer
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `keeps the card of a dispute to its sentence`

### Requirement: The seller reads the record of a dispute

The returns tab of the seller SHALL show each dispute of the order, read with `ListOrderDisputes`, next to the card of its return (above the list when no card matches), with its state, its opening date, its ruling once there is one, and the reason code and words of the buyer. The seller app SHALL keep neither the evidence nor the note of staff of a dispute. A failed read SHALL show "Chưa tải được khiếu nại." with "Thử lại" and SHALL hide nothing of the refund.

#### Scenario: Seller dispute: The seller reads state, ruling and reason

- **WHEN** the returns tab of a resolved dispute is drawn
- **THEN** it reads "Đã giải quyết", "Phán quyết: Người mua thắng", "Lý do của người mua: Hàng hư hỏng" and the words of the buyer
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerDisputes.test.tsx` `shows the state, the ruling and the reason of the buyer`

#### Scenario: Seller dispute: Each record stands by its return

- **WHEN** an order has disputes on two returns
- **THEN** each record is drawn next to the card of its own return and not inside it
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `draws each record next to the card of its return`

#### Scenario: Seller dispute: Evidence and staff note are not kept

- **WHEN** `ListOrderDisputes` answers with evidence keys and a resolution
- **THEN** the read of the seller app holds neither
- **VERIFIED BY**: `apps/seller/src/lib/gateway/disputes.contract.test.ts` `keeps only what a seller reads of a dispute`

#### Scenario: Seller dispute: A failed read is said

- **WHEN** `ListOrderDisputes` fails
- **THEN** the tab reads "Chưa tải được khiếu nại." with "Thử lại"
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerDisputes.test.tsx` `offers a retry after a failed read`

### Requirement: The seller reports cash that a ruling made him owe

A card in `SELLER_OWES_RULED` that offers `REPORT_CASH_PAID` SHALL show "Đã trả", and its sentence SHALL say to press it after paying, and that the hold ends when the buyer confirms or their time to answer a report ends. A card in `SELLER_SAYS_PAID` SHALL name the deadline of the answer as the date on which the report ends by itself. The notice `SELLER_OWES_RULED_SELLER` SHALL name the same end of the hold as the card and the step "Đã trả", in Vietnamese and in English.

#### Scenario: Ruled cash: The seller reports the payment

- **WHEN** the seller opens a return in `SELLER_OWES_RULED` and confirms "Đã trả"
- **THEN** the sentence reads `Trả xong hãy bấm "Đã trả".` and `ReportCashPaid` is called once
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `lets the seller report the cash that a ruling made him owe`

#### Scenario: Ruled cash: The notice ends the hold as the card does
- **WHEN** the seller reads the notice of a cash that a ruling made him owe
- **THEN** it names the step "Đã trả" and says that the hold ends when the buyer confirms or their time to answer a report ends
- **VERIFIED BY**: `packages/web/contract/src/views/disputes.test.ts` `ends the hold of the notice as the card does and names the step`

#### Scenario: Ruled cash: A report without an answer has an end

- **WHEN** the card of a reported cash has a deadline
- **THEN** the seller reads that the report ends by itself on that date when the buyer does not answer
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `says when a report without an answer ends by itself`

#### Scenario: Ruled cash: A refused report keeps its dialog

- **WHEN** `ReportCashPaid` is refused
- **THEN** the dialog stays open with the error inside and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `reports the cash only after the confirmation, and shows a refusal`
