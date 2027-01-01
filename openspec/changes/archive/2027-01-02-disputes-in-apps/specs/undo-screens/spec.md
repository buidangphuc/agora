## MODIFIED Requirements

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
