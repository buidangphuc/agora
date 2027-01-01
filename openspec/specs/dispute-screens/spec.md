# dispute-screens Specification

## Purpose
What buyers and sellers read about a dispute on the refund card and the wallet page, and how a dispute holds and moves the money end to end.

## Requirements

### Requirement: Both parties read a dispute on the card of its refund

While a dispute is open, the card of the return SHALL read "Đang khiếu nại" for buyer and seller with the disputed amount, and SHALL keep the steps of the cash that the answer allows: "Đã nhận tiền" for the buyer and "Đã trả" for the seller. The seller SHALL read "Tiền của đơn này được giữ đến khi có kết quả." exactly when the answer has `order_money_held`. The card SHALL be complete when the list of disputes cannot be read. The seller app SHALL show neither what the buyer wrote nor the note of staff, and SHALL make no call about disputes.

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

#### Scenario: Dispute card: The seller does not read the complaint

- **WHEN** the seller opens an order whose return is disputed
- **THEN** the card names the amount, and the source of the seller app names no call of `EngagementService` about disputes
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `shows a dispute without the words of the buyer`

### Requirement: The seller reads why his money is held

The wallet page of the seller SHALL show below "Đang giữ" the line "Trong đó <amount> chờ bạn trả tiền mặt theo phán quyết." exactly while `held_for_rulings` is above 0, as a part of the held amount and not beside it. The reason of the hold SHALL read "Tiền của đơn hàng được giữ đến khi đơn hoàn tất, hết hạn trả hàng và không còn khiếu nại.". A payout that is refused because the money is held SHALL point to this place and SHALL NOT name a single cause.

#### Scenario: Wallet hold: The part of a ruling is named

- **WHEN** the wallet has 500000 held of which 75290 wait for a ruled cash, and in another case nothing does
- **THEN** the first shows "500.000đ" under "Đang giữ" and the line with 75.290đ, and the second shows the held amount and the reason without the line
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/page.test.tsx` `names the part that waits for a ruled cash`

#### Scenario: Wallet hold: A refused payout points to the reason

- **WHEN** `RequestPayout` is refused with `FUNDS_ON_HOLD`
- **THEN** the form reads "Số tiền này đang được giữ nên chưa thể rút. Xem lý do ở mục Đang giữ."
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `a payout refused with reason %s shows its own message`

### Requirement: A dispute holds and moves the money end to end

Through the gateway and the three apps an open dispute SHALL hold the money, and its end SHALL move it, for an order paid online and for cash, and each person SHALL be told once.

#### Scenario: Disputes: A rejected return is disputed and a part is awarded

- **GIVEN** an order of 500000 paid online whose return of 200000 the seller rejected
- **WHEN** the buyer disputes it in the browser, staff find it in the queue "Đang khiếu nại", investigate and award 120000
- **THEN** before the ruling both parties read "Đang khiếu nại" without a dispute button, the seller reads that the money of the order is held and has one notice 130
- **AND** after it both cards name 200.000đ asked and 120.000đ awarded by the ruling, the buyer has one notice 131, the seller one 132, and neither has 106 or 107
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: A rejected return is disputed and a part is awarded`

#### Scenario: Disputes: A ruling on reported cash holds the wallet until the buyer confirms

- **GIVEN** a seller with a credited online sale, and a cash return that he decided and reported as paid
- **WHEN** the buyer disputes it and staff rule for the buyer
- **THEN** the refund is in SELLER_OWES_RULED, `held_for_rulings` is the cash of the refund, the wallet page names it, and the notices 133 and 134 exist once
- **AND** after the buyer confirmed the cash `held_for_rulings` is 0 and the line is gone
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: A ruling on reported cash holds the wallet until the buyer confirms`

#### Scenario: Disputes: A lost dispute ends the cash and cannot be repeated

- **GIVEN** a cash return that the seller reported as paid and the buyer disputes
- **WHEN** staff rule for the seller
- **THEN** the refund is in UNDO_DONE, the notices 135 and 136 exist once, and a second `CreateDispute` for the return fails with `FAILED_PRECONDITION`
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: A lost dispute ends the cash and cannot be repeated`

#### Scenario: Disputes: An open dispute stops both account deletions

- **GIVEN** a completed cash order whose rejected return the buyer disputes
- **WHEN** buyer and seller ask for the deletion of their accounts, and the buyer again after staff rejected the dispute
- **THEN** the first two fail with the reason OPEN_RETURNS and no other, and the last is accepted
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: An open dispute stops both account deletions`

#### Scenario: Disputes: A dispute needs a return

- **WHEN** a buyer calls `CreateDispute` for an order with a rejected return without naming the return
- **THEN** the call fails with `INVALID_ARGUMENT`, the return is still in RETURN_REJECTED and allows DISPUTE
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: A dispute needs a return`
