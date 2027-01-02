## MODIFIED Requirements

### Requirement: The returns tab lists the disputes of the order

The returns tab SHALL show each dispute of `ListOrderDisputes` inside the card of the refund of its return, with a status tag, the ruling when set in words addressed to the buyer ("Agora đồng ý với bạn" or "Agora đồng ý với người bán"), the reason and the resolution text; it offers and hides no button. A dispute without a card SHALL stand in the section below the cards, in the order of the server. Without such a dispute the section SHALL NOT be drawn. The entry SHALL say nothing about money: the card of the refund in the same tab names the cash that the seller has to pay and the xu that come back (`undo-screens`). A failure of that call SHALL hide only the dispute section content behind "Không tải được danh sách khiếu nại." and SHALL leave the order, items and returns rendered. Dispute text SHALL be rendered as text, never as HTML.

#### Scenario: Disputes are listed with status and ruling
- **WHEN** the server returns two disputes, one RESOLVED with ruling BUYER_FAVOUR and resolution "Hoàn tiền", one REJECTED
- **THEN** the section shows two entries in the returned order, the first with "Đã giải quyết", "Agora đồng ý với bạn" and "Hoàn tiền", the second with "Đã từ chối" and no ruling
- **VERIFIED BY**: `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `lists disputes with status and ruling in server order`

#### Scenario: Order has no disputes
- **WHEN** `ListOrderDisputes` returns an empty list
- **THEN** neither the heading "Khiếu nại" nor a text about disputes is drawn
- **VERIFIED BY**: `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `draws nothing without a dispute`

#### Scenario: Dispute list failure leaves the order page intact
- **WHEN** `ListOrderDisputes` fails with `UNAVAILABLE`, or answers `PERMISSION_DENIED`
- **THEN** the order page still renders the items and the returns and the dispute section shows "Không tải được danh sách khiếu nại." without server error text
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/disputes.test.ts` `listOrderDisputes maps failures to an error result`

#### Scenario: Markup in a dispute is shown as text
- **WHEN** a dispute reason is `<img src=x onerror=alert(1)>`
- **THEN** the section shows that exact string as text and renders no `img` element
- **VERIFIED BY**: `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `renders dispute text as text`

#### Scenario: COD claims: The refund and not the dispute tells the money
- **WHEN** a dispute won by the buyer names a cash return, then one refunded online
- **THEN** neither entry has a sentence about money or xu, and the card of the first says that Agora requires the seller to pay the cash
- **VERIFIED BY**: `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `says nothing about money`, `apps/buyer/src/features/order/UndoSection.test.tsx` `names the cash of a ruling`

#### Scenario: Dispute stands with its refund
- **WHEN** the order has a dispute of a return that has a card and one of a return without a card
- **THEN** the first stands inside that card and the second in the section below
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `stands inside the card of its refund`, `leaves no separate list when every dispute has its card`

### Requirement: Staff rule on a dispute with an amount

The panel SHALL offer only the transitions the server allows: for OPEN "Bắt đầu điều tra" and "Từ chối"; for INVESTIGATING "Cập nhật ghi chú", "Giải quyết" and "Từ chối"; for RESOLVED and REJECTED no action. After a successful action the panel SHALL show that dispute's detail at `/admin/disputes?dispute=<id>` (loaded through `GetDispute`) with its new status and the actions of that status, whatever the list filter was. Each action SHALL call `ResolveDispute` once with the target status, the note as `resolution` and, for "Giải quyết", the chosen ruling. "Giải quyết" SHALL be refused locally until a ruling is chosen. The note SHALL say that the buyer reads it.

With "Người mua thắng" the form SHALL ask for "Số tiền người mua được nhận", filled with the `award_limit` of the dispute, and SHALL send it as `awarded_value`; when `award_fixed` is set the amount SHALL stand as text and cannot be changed. A value that is not a whole number from 1 to the limit SHALL be refused locally. Every other action SHALL send 0. The form SHALL take no limit from anywhere else. The ruling SHALL first show the confirmation "Xác nhận người mua thắng và được nhận <amount>? Đơn trả trực tuyến sẽ được hoàn tiền. Với đơn tiền mặt, người bán phải trả người mua và ví của người bán bị giữ đến khi người mua xác nhận.", and the call SHALL be sent only after "Xác nhận". When the amount is the whole limit and is not fixed, the confirmation SHALL end with "Đây là toàn bộ khoản có thể hoàn; số cuối cùng được tính lại khi áp dụng phán quyết.".

"Từ chối", in a row, in the detail and at the end of a settled case, and "Giải quyết" with "Người bán thắng" SHALL also first show a confirmation, in the same inline `alertdialog` with "Xác nhận" and "Hủy", and the call SHALL be sent only after "Xác nhận". A refusal SHALL ask "Từ chối khiếu nại này? Khiếu nại sẽ đóng và người mua đọc được ghi chú xử lý.", a ruling for the seller "Xác nhận người bán thắng? Khiếu nại sẽ đóng và người mua không được nhận thêm tiền.". The confirmation SHALL take the focus, and "Hủy" SHALL give it back to the button that opened it. A changed ruling, note or amount, and "Giải quyết" that is not accepted, SHALL close an open confirmation. "Bắt đầu điều tra" and "Cập nhật ghi chú" SHALL send without one.

A ruling SHALL be given only in the detail of a dispute; "Giải quyết" in a row of the list SHALL open it. The detail of a dispute SHALL show above the form the card of its return from `ListOrderUndos` for the reader staff, without buttons. When the card cannot be read, the page SHALL say "Chưa tải được phần hoàn và trả." and SHALL keep the form. When the refund of the return is in UNDO_DONE while the dispute is OPEN or INVESTIGATING, the form SHALL read "Người mua đã xác nhận nhận tiền. Chỉ còn việc đóng khiếu nại." and SHALL offer the note and "Từ chối" and nothing else.

#### Scenario: Actions offered per status
- **WHEN** the panel renders one dispute each in OPEN, INVESTIGATING, RESOLVED and REJECTED
- **THEN** OPEN shows "Bắt đầu điều tra" and "Từ chối" but no "Giải quyết"; INVESTIGATING shows "Cập nhật ghi chú", "Giải quyết" and "Từ chối"; RESOLVED and REJECTED show no action
- **VERIFIED BY**: `apps/admin/src/features/dispute/domain/allowedActions.test.ts` `offers the server state machine only`

#### Scenario: Start investigating
- **WHEN** an admin clicks "Bắt đầu điều tra" on an OPEN dispute
- **THEN** `ResolveDispute` is called once with `status = INVESTIGATING`, and the panel shows that dispute's detail at `?dispute=<id>` with "Đang điều tra" and the actions "Cập nhật ghi chú", "Giải quyết" and "Từ chối"
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `resolveDisputeAction moves OPEN to INVESTIGATING`; `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows the dispute detail with its new status after an action`

#### Scenario: Ruling is required
- **WHEN** an admin clicks "Giải quyết" on an INVESTIGATING dispute without choosing a ruling
- **THEN** the panel shows "Vui lòng chọn phán quyết." and `ResolveDispute` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `requires a ruling`

#### Scenario: Buyer-favour needs confirmation
- **WHEN** an admin picks "Người mua thắng" on a dispute with the limit 200000, leaves the amount and clicks "Giải quyết"
- **THEN** the panel shows "Xác nhận người mua thắng và được nhận 200.000đ? Đơn trả trực tuyến sẽ được hoàn tiền. Với đơn tiền mặt, người bán phải trả người mua và ví của người bán bị giữ đến khi người mua xác nhận. Đây là toàn bộ khoản có thể hoàn; số cuối cùng được tính lại khi áp dụng phán quyết." and `ResolveDispute` is called only after "Xác nhận", with `status = RESOLVED`, `ruling = BUYER_FAVOUR` and `awarded_value = 200000`; "Hủy" sends nothing
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `confirms a buyer-favour ruling with its amount before sending`

#### Scenario: Dispute award: A part is awarded
- **WHEN** an admin types 120000 for a limit of 200000, and in other tries 0, 200001, 1,5 and nothing
- **THEN** the first is confirmed without the sentence about the whole and sent as 120000, and the others show "Số tiền phải từ 1đ đến 200.000đ." with zero calls
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `sends the awarded part and refuses an amount outside the limit`

#### Scenario: Dispute award: Cash that is decided is ruled as a whole
- **WHEN** the dispute has `award_fixed` and the limit 75290, and the admin picks "Người mua thắng"
- **THEN** "75.290đ" stands as text without a field, the confirmation has no sentence about a later calculation, and the call carries 75290
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows a fixed award as text`

#### Scenario: Dispute detail: The buyer confirmed the cash meanwhile
- **WHEN** an admin opens a dispute in OPEN and one in INVESTIGATING whose refund is in UNDO_DONE, and ends the second with a note
- **THEN** both read "Người mua đã xác nhận nhận tiền. Chỉ còn việc đóng khiếu nại." and offer only "Từ chối", without a ruling or an amount, and after "Xác nhận" of the refusal one call carries `status = REJECTED`, no ruling and an award of 0
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `offers only the end of a case that is settled`, `apps/admin/src/features/dispute/domain/allowedActions.test.ts` `offers the server state machine only`

#### Scenario: Dispute detail: A ruling is given below the card
- **WHEN** an admin sees an INVESTIGATING dispute in the list and clicks "Giải quyết" there
- **THEN** the dispute opens at `/admin/disputes?dispute=<id>`, the row asked for no ruling, and `ResolveDispute` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `opens the dispute to rule on it`

#### Scenario: Dispute award: The server refuses the amount
- **WHEN** `ResolveDispute` answers `INVALID_ARGUMENT` with the reason AWARD_INVALID and the limit 150000, and then the same with `award_fixed`
- **THEN** the action returns "Số tiền phải từ 1đ đến 150.000đ." and then "Khoản tiền mặt này chỉ xử được trọn 150.000đ.", and the dispute keeps its status and the typed amount
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `names the limit of a refused award`; `apps/admin/src/features/admin/refusals.contract.test.ts` `$reason has its own text`

#### Scenario: Dispute detail: The card of the return stands above the form
- **WHEN** the detail of a dispute is opened whose return is in IN_DISPUTE beside another return of the order, and again while `ListOrderUndos` fails
- **THEN** the first shows only the card of the disputed return in the words for staff and without a button, and the second says "Chưa tải được phần hoàn và trả." and still offers the actions of the status
- **VERIFIED BY**: `apps/admin/src/app/admin/disputes/page.test.tsx` `shows the card of the disputed return above the form`, `apps/admin/src/app/admin/disputes/page.test.tsx` `a failed read of the card keeps the form`

#### Scenario: Seller-favour and reject send the right payload
- **WHEN** an admin resolves with "Người bán thắng" and confirms, then rejects another dispute with a note and confirms
- **THEN** the first call has `status = RESOLVED`, `ruling = SELLER_FAVOUR`; the second has `status = REJECTED` and no ruling; both carry an award of 0
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `sends seller-favour and reject payloads`

#### Scenario: Server refuses the transition
- **WHEN** `ResolveDispute` answers `FAILED_PRECONDITION`, or `INVALID_ARGUMENT` without the reason AWARD_INVALID
- **THEN** the action returns "Không thể chuyển khiếu nại sang trạng thái này." without the server error text, and the panel shows it while the dispute keeps its status and actions
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `maps a refused transition`; `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows an action error and keeps the status`

#### Scenario: Audit service is down
- **WHEN** `ResolveDispute` answers `UNAVAILABLE`
- **THEN** the action returns "Hệ thống kiểm toán tạm thời không khả dụng. Chưa có thay đổi nào được lưu.", and the panel shows it while the dispute keeps its status and actions
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `maps UNAVAILABLE to the audit-down message`; `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows an action error and keeps the status`

#### Scenario: Resolve times out
- **WHEN** `ResolveDispute` does not answer within 5 s
- **THEN** the action returns "Chưa rõ thao tác đã được lưu hay chưa. Vui lòng tải lại trang để xem trạng thái hiện tại." (not the audit-down text) and revalidates `/admin/disputes`
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `maps a resolve timeout to the unknown-state message`

#### Scenario: Non-admin cannot call the action
- **WHEN** the resolve server action runs for a principal without `dispute.decide`
- **THEN** it returns a refusal and `ResolveDispute` is called zero times
- **VERIFIED BY**: `apps/admin/src/features/dispute/actions.test.ts` `refuses a non-admin before calling the gateway`

#### Scenario: Double click on a resolve sends one request
- **WHEN** an admin clicks "Xác nhận" twice before the call returns
- **THEN** `ResolveDispute` is called exactly once
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `is single-flight`

#### Scenario: Admin investigates and rules for the buyer in the browser
- **WHEN** an admin opens the OPEN dispute created by the buyer at `/admin/disputes?dispute=<id>`, clicks "Bắt đầu điều tra", and on the same detail (now "Đang điều tra") picks "Người mua thắng", leaves the amount, clicks "Giải quyết" and "Xác nhận"
- **THEN** the dispute detail shows "Đã giải quyết" and, after the buyer reloads the order, the returns tab shows the refund as accepted ("Đã chấp nhận hoàn" or a later stage) and the dispute shows "Agora đồng ý với bạn"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/dispute_cases_ui.feature` `Admin investigates and rules for the buyer in the browser`

#### Scenario: Seller-favour ruling in the browser
- **WHEN** an admin opens an INVESTIGATING return-linked dispute at `/admin/disputes?dispute=<id>` and resolves it with "Người bán thắng" and "Xác nhận"
- **THEN** the buyer's order shows the dispute "Đã giải quyết" with "Agora đồng ý với người bán", and the card of the return shows the stage that `order` answers, without an amount of the ruling
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/disputes.test.ts` `maps SELLER_FAVOUR ruling text`; `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `lists disputes with status and ruling in server order`, `words a ruling for the seller to the buyer`

#### Scenario: Admin cannot skip investigation in the browser
- **WHEN** an admin opens an OPEN dispute in the browser
- **THEN** the row shows "Bắt đầu điều tra" and "Từ chối" and no "Giải quyết" button
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `offers only OPEN transitions on an open dispute`

#### Scenario: Dispute decision: A refusal asks first
- **WHEN** an admin clicks "Từ chối" in a row of the list and in the detail, clicks "Hủy", clicks "Từ chối" again and "Xác nhận"
- **THEN** each click shows the confirmation of the refusal with the focus, "Hủy" sends nothing and gives the focus back to "Từ chối", and only "Xác nhận" sends `status = REJECTED` once
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `asks before refusing, from the list and from the detail`

#### Scenario: Dispute decision: A ruling for the seller asks first
- **WHEN** an admin picks "Người bán thắng" and clicks "Giải quyết"
- **THEN** the confirmation of the ruling for the seller is shown with the focus, "Hủy" sends nothing and gives the focus back, and only "Xác nhận" sends `status = RESOLVED`, `ruling = SELLER_FAVOUR`
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `asks before ruling for the seller`

#### Scenario: Dispute decision: A change closes the confirmation
- **WHEN** a confirmation is open and the admin changes the ruling, the note or the amount, or clicks "Giải quyết" without a ruling
- **THEN** the confirmation closes and nothing is sent
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `closes an open confirmation when the ruling, note or amount changes`

#### Scenario: Dispute decision: Investigating and the note do not ask
- **WHEN** a confirmation is open and the admin clicks "Cập nhật ghi chú"
- **THEN** the note is sent at once and the confirmation closes
- **VERIFIED BY**: `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `updates the note without a confirmation and drops an open one`, `apps/admin/src/features/admin/DisputeCasesPanel.test.tsx` `shows the dispute detail with its new status after an action`
