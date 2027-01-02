## MODIFIED Requirements

### Requirement: A buyer disputes what the answer allows

On the buyer's order detail the returns tab SHALL show the escalate button on a return card if and only if the answer of `ListOrderUndos` allows DISPUTE for it. The list of disputes SHALL NOT decide it, whether it was read or not. The button and the title of its modal SHALL read "Khiếu nại lên Agora" for a rejected return and "Chưa nhận được tiền" in the stages SELLER_OWES_CASH and SELLER_SAYS_PAID, and the modal SHALL describe that case. Submitting the modal SHALL call `CreateDispute` once with the order, the return, the reason code, the trimmed note and the keys of at most 5 pictures of evidence, and the order page SHALL be read again after every answer, also a refusal, and after an outage. A reason code SHALL be chosen from the eight codes of the contract; the note SHALL be required with "Khác" and hold at most 1000 characters, both checked before any call. Nothing SHALL be sent while a picture is still uploading. A server refusal (`FAILED_PRECONDITION`, `ALREADY_EXISTS`, `PERMISSION_DENIED`, `NOT_FOUND`, `INVALID_ARGUMENT`, `UNAVAILABLE` or a 5 s timeout) SHALL be shown in the modal as its fixed Vietnamese message, SHALL keep the modal open with the chosen code, the note and the pictures, also when the page that was read again no longer offers the button, and SHALL NOT show a dispute of its own making.

#### Scenario: Button is shown on an escalable return
- **WHEN** the buyer opens the returns tab of an order whose return allows DISPUTE
- **THEN** the return card shows one "Khiếu nại lên Agora" button
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `shows the escalate button when DISPUTE is allowed`

#### Scenario: Button is hidden when the return cannot be escalated
- **WHEN** the answer does not allow DISPUTE for the return, among them one in IN_DISPUTE
- **THEN** the return card shows no escalate button
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `hides the escalate button when DISPUTE is not allowed`

#### Scenario: The list of disputes decides nothing
- **WHEN** DISPUTE is allowed and the list has an OPEN dispute of this return, a closed one, or could not be read, and in another case DISPUTE is not allowed and the list has only closed disputes
- **THEN** the button is shown in the first three cases and hidden in the last
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `follows the answer and not the list of disputes`

#### Scenario: Escalation creates a dispute
- **WHEN** the buyer chooses "Khác", enters "Người bán từ chối vô lý" and submits
- **THEN** `CreateDispute` is called exactly once with the order, the return, OTHER and that note, the modal closes, the page is read again, and the list that was read shows the dispute with "Đang chờ xử lý"
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `createDisputeAction sends the order, the return and the reason`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `[Escalation creates a dispute] sends the trimmed reason once and closes`; `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `lists disputes with status and ruling in server order`

#### Scenario: Blank reason is refused locally
- **WHEN** the buyer submits without a code, or with "Khác" and an empty or blank note
- **THEN** the modal shows "Vui lòng chọn lý do." or "Nhập mô tả khi chọn lý do khác." and `CreateDispute` is called zero times
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `refuses a blank reason without a call`

#### Scenario: Reason at the length limit
- **WHEN** the buyer types 1001 characters into the note
- **THEN** the box holds 1000 characters and those are sent to `CreateDispute`
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `accepts 1000 characters and holds no more`

#### Scenario: Server says the return cannot be escalated
- **WHEN** `CreateDispute` answers `FAILED_PRECONDITION` with the reason DISPUTE_NOT_ALLOWED
- **THEN** the modal shows "Khoản này không còn khiếu nại được. Hãy tải lại trang để xem trạng thái mới." and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps FAILED_PRECONDITION to the cannot-escalate message`; `apps/buyer/src/features/dispute/actions.test.ts` `revalidates the order after %s`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: A dispute already exists for the return
- **WHEN** `CreateDispute` answers `ALREADY_EXISTS` with the reason DISPUTE_OPEN
- **THEN** the action returns "Khoản này đã có khiếu nại đang xử lý." and revalidates `/account/orders/<id>` so the order's disputes are reloaded, and the modal shows that message
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps ALREADY_EXISTS and revalidates the order`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: Buyer is not a party
- **WHEN** `CreateDispute` answers permission denied (`PERMISSION_DENIED`) because the session may not write
- **THEN** the modal shows "Bạn không có quyền khiếu nại đơn hàng này." and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps PERMISSION_DENIED`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: Return or order not found
- **WHEN** `CreateDispute` answers `NOT_FOUND` (unknown return, a return of another order, or an order the caller cannot see)
- **THEN** the action returns "Không tìm thấy đơn hàng hoặc yêu cầu trả hàng này." without the server error text, and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps NOT_FOUND to the not-found message`

#### Scenario: Server refuses the input
- **WHEN** `CreateDispute` answers `INVALID_ARGUMENT`, for example for a character that the server does not store
- **THEN** the action returns "Không gửi được khiếu nại. Vui lòng tải lại trang và thử lại." without the server error text, and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps INVALID_ARGUMENT to the reload message`

#### Scenario: Gateway outage on create
- **WHEN** `CreateDispute` fails with `UNAVAILABLE` or times out after 5 s
- **THEN** the action returns "Không gửi được khiếu nại. Vui lòng thử lại sau." without the server error text, and the modal shows it with the reason still in the field
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps outage and never forwards err.message`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: Double click sends one request
- **WHEN** the buyer clicks "Gửi khiếu nại" twice before the first call returns
- **THEN** `CreateDispute` is called exactly once and the submit button is disabled until it returns
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `is single-flight`

#### Scenario: Dispute buttons: A try that failed is repeated in the same form
- **GIVEN** the first `CreateDispute` answers `UNAVAILABLE`, and the page that was read again offers no DISPUTE
- **WHEN** the buyer submits the modal again
- **THEN** the modal was still open with the typed reason, a second call is made, and its answer is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `keeps the form of a failed dispute open when the offer goes`

#### Scenario: Buyer escalates a rejected return in the browser
- **WHEN** a buyer with a rejected return that allows DISPUTE taps "Khiếu nại lên Agora", types a reason and submits
- **THEN** the order detail shows a dispute with "Đang chờ xử lý", and the card turns to "Đang khiếu nại" without a dispute button
- **VERIFIED BY**: `e2e/tests/e2e/features/order/dispute_holds.feature` `Disputes: A rejected return is disputed and a part is awarded`

#### Scenario: COD claims: The button names the missing money
- **WHEN** the buyer opens the returns tab with a return whose cash is owed and with a rejected one, both with DISPUTE
- **THEN** the button reads "Chưa nhận được tiền" for the first and "Khiếu nại lên Agora" for the second, and the modal does not say that the buyer disagrees with a decision in the first
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `names the claim of an escalable return`
