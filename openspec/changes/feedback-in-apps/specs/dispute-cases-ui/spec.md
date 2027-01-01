## MODIFIED Requirements

### Requirement: A buyer escalates an escalable return to Agora

On the buyer's order detail the returns tab SHALL show the escalate button on a return card if and only if the answer of `ListOrderUndos` allows DISPUTE for it and no dispute with that `return_id` is OPEN or INVESTIGATING. The button and the title of its modal SHALL read "Khiếu nại lên Agora" for a rejected return and "Chưa nhận được tiền" in the stages SELLER_OWES_CASH and SELLER_SAYS_PAID, and the modal SHALL describe that case. Submitting the modal SHALL call `CreateDispute` once with `order_id`, `defendant_id` = the order's `sellerId`, `return_id` and the trimmed reason, and SHALL show the new dispute with status "Đang chờ xử lý". The reason SHALL be required and at most 1000 characters, checked before any call. A server refusal (`FAILED_PRECONDITION`, `ALREADY_EXISTS`, `PERMISSION_DENIED`, `NOT_FOUND`, `INVALID_ARGUMENT`, `UNAVAILABLE` or a 5 s timeout) SHALL be shown in the modal as the matching Vietnamese message from the proposal copy table, SHALL keep the typed reason in the field and SHALL NOT show a dispute. A buyer MAY escalate the same return again after its dispute is RESOLVED or REJECTED while DISPUTE is allowed. The order page SHALL be read again after every answer of `CreateDispute`, also a refusal, and after an outage. When the disputes of the order could not be read, the button SHALL follow the answer alone, and a refusal says that a dispute exists.

#### Scenario: Button is shown on an escalable return
- **WHEN** the buyer opens the returns tab of an order whose return allows DISPUTE and has no open dispute
- **THEN** the return card shows one "Khiếu nại lên Agora" button
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `shows the escalate button when DISPUTE is allowed and no dispute is open`

#### Scenario: Button is hidden when the return cannot be escalated
- **WHEN** the answer does not allow DISPUTE for the return
- **THEN** the return card shows no "Khiếu nại lên Agora" button
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `hides the escalate button when DISPUTE is not allowed`

#### Scenario: Button is hidden while a dispute is open for the return
- **WHEN** DISPUTE is allowed and a dispute with that `return_id` is OPEN or INVESTIGATING
- **THEN** the return card shows no escalate button and the dispute section shows that dispute
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `[Button is hidden while a dispute is open for the return] hides the escalate button while a dispute is %s`

#### Scenario: A closed dispute does not hide the button forever
- **WHEN** DISPUTE is allowed and the return's disputes are one REJECTED and one RESOLVED, none OPEN or INVESTIGATING
- **THEN** the return card shows the escalate button again
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `shows the escalate button after a closed dispute`

#### Scenario: Escalation creates a dispute
- **WHEN** the buyer enters the reason "Người bán từ chối vô lý" and submits
- **THEN** `CreateDispute` is called exactly once with `orderId`, `defendantId` equal to the order's `sellerId`, the `returnId` and that reason, and the dispute section shows one entry with "Đang chờ xử lý"
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `createDisputeAction sends order, seller and return ids`; `apps/buyer/src/features/order/UndoSection.test.tsx` `shows the created dispute as Đang chờ xử lý`

#### Scenario: Blank reason is refused locally
- **WHEN** the buyer submits a reason that is empty or only spaces
- **THEN** the modal shows "Vui lòng nhập lý do khiếu nại." and `CreateDispute` is called zero times
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `refuses a blank reason without a call`

#### Scenario: Reason at the length limit
- **WHEN** the buyer submits a reason of exactly 1000 characters, then one of 1001 characters
- **THEN** the 1000-character reason is sent to `CreateDispute` and the 1001-character reason shows "Lý do tối đa 1000 ký tự." with zero calls
- **VERIFIED BY**: `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `accepts 1000 characters and refuses 1001`

#### Scenario: Server says the return cannot be escalated
- **WHEN** `CreateDispute` answers `FAILED_PRECONDITION`
- **THEN** the modal shows "Yêu cầu trả hàng này chưa thể khiếu nại." and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps FAILED_PRECONDITION to the cannot-escalate message`; `apps/buyer/src/features/dispute/actions.test.ts` `revalidates the order after %s`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: A dispute already exists for the return
- **WHEN** `CreateDispute` answers `ALREADY_EXISTS`
- **THEN** the action returns "Yêu cầu trả hàng này đã có khiếu nại đang xử lý." and revalidates `/account/orders/<id>` so the order's disputes are reloaded, and the modal shows that message
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps ALREADY_EXISTS and revalidates the order`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: Buyer is not a party
- **WHEN** `CreateDispute` answers permission denied (`PERMISSION_DENIED`) for an order the caller is not a party to
- **THEN** the modal shows "Bạn không có quyền khiếu nại đơn hàng này." and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps PERMISSION_DENIED`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `shows a refusal message, keeps the reason and adds no entry`

#### Scenario: Return or order not found
- **WHEN** `CreateDispute` answers `NOT_FOUND` (unknown return, a return of another order, or an order the caller cannot see)
- **THEN** the action returns "Không tìm thấy đơn hàng hoặc yêu cầu trả hàng này." without the server error text, and no dispute entry is added
- **VERIFIED BY**: `apps/buyer/src/features/dispute/actions.test.ts` `maps NOT_FOUND to the not-found message`

#### Scenario: Server refuses the defendant
- **WHEN** `CreateDispute` answers `INVALID_ARGUMENT` (for example the order's seller changed under a stale page)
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

#### Scenario: Buyer escalates a rejected return in the browser
- **WHEN** a buyer with a rejected return that allows DISPUTE taps "Khiếu nại lên Agora", types a reason and submits
- **THEN** the order detail shows a dispute with "Đang chờ xử lý" and the button is gone
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `[Button is shown on an escalable return] shows the escalate button when DISPUTE is allowed and no dispute is open`; `apps/buyer/src/features/order/UndoSection.test.tsx` `[Escalation creates a dispute] shows the created dispute as Đang chờ xử lý and hides the button`; `apps/buyer/src/features/dispute/EscalateDisputeModal.test.tsx` `[Escalation creates a dispute] sends the trimmed reason with order, seller and return ids once`; `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeEscalatesRejectedReturn`; `contexts/community/engagement/internal/store/pgtest_dispute_test.go` `TestCreateDisputeUniqueOpenPerReturnConcurrent`; `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateRejectedOnShipped`

#### Scenario: COD claims: The button names the missing money
- **WHEN** the buyer opens the returns tab with a return whose cash is owed and with a rejected one, both with DISPUTE
- **THEN** the button reads "Chưa nhận được tiền" for the first and "Khiếu nại lên Agora" for the second, and the modal does not say that the buyer disagrees with a decision in the first
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `names the claim of an escalable return`

## ADDED Requirements

### Requirement: The returns tab lists the disputes of the order

The returns tab SHALL list the disputes returned by `ListOrderDisputes` for the order, newest first as the server returns them, each with status text, ruling text when set, the linked return and the resolution text. The entry SHALL say nothing about money: the card of the refund in the same tab names the cash that the seller has to pay and the xu that come back (`undo-screens`). A failure of that call SHALL hide only the dispute section content behind "Không tải được danh sách khiếu nại." and SHALL leave the order, items and returns rendered. Dispute text SHALL be rendered as text, never as HTML.

#### Scenario: Disputes are listed with status and ruling
- **WHEN** the server returns two disputes, one RESOLVED with ruling BUYER_FAVOUR and resolution "Hoàn tiền", one REJECTED
- **THEN** the section shows two entries in the returned order, the first with "Đã giải quyết", "Người mua thắng" and "Hoàn tiền", the second with "Đã từ chối" and no ruling
- **VERIFIED BY**: `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `lists disputes with status and ruling in server order`

#### Scenario: Order has no disputes
- **WHEN** `ListOrderDisputes` returns an empty list
- **THEN** the section shows "Chưa có khiếu nại"
- **VERIFIED BY**: `apps/buyer/src/features/dispute/OrderDisputeList.test.tsx` `shows the empty state`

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

## REMOVED Requirements

### Requirement: The order detail lists the order's disputes

**Reason**: The entry of a won dispute repeated what the seller owes in cash. The card of the refund says it now.

**Migration**: "The returns tab lists the disputes of the order" says the same without the sentence about money.
