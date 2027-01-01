# admin-payout-queue-ui Specification

## Purpose
The admin app lists the payout requests of sellers by status and lets an administrator complete or reject a pending one, with the full account number shown only in the confirm step.

## Requirements

### Requirement: An administrator resolves payouts on /admin/payouts

The admin app SHALL have the page `/admin/payouts` and the menu item "Yêu cầu rút tiền" for `payout.view`; a row SHALL offer a decision only with `payout.decide`, and the seller id SHALL link to the wallet with `wallet.view`. The page SHALL list the payouts of one view from `ListPayouts`, oldest first, with a "Trang sau" link while there is a next page: "Chờ duyệt" (default), "Cần chuyển tiền", "Đã chuyển tiền", "Không thành công", "Đã từ chối" and "Tiền trả về không có chủ". A row SHALL show the seller id, the amount, the bank, the account name, the account number and the request date in Vietnam time; a payout to approve also the seller balance; one to transfer also the time of the approval and its age, its transfer code, and the seller balance with the badge "Ví đang âm" below 0 or else "Tiền đang bị giữ" when the answer says that the money is short; one that was transferred or failed also the day of the transfer and the transfer code; one that failed or was rejected also its reason in words. The page SHALL mask the account number in every view and show it in full only in the dialogs "Duyệt" and "Đã chuyển tiền". An erased account SHALL read "Đã xóa". An empty list reads "Không có yêu cầu rút tiền nào.".

The decisions SHALL follow the state of the row. PENDING SHALL offer "Duyệt" and "Từ chối"; PROCESSING "Đã chuyển tiền" and "Chuyển không thành công"; COMPLETED "Ngân hàng trả lại tiền"; FAILED and REJECTED nothing. "Đã chuyển tiền" SHALL show the transfer code of the payout with a button that copies it and SHALL have one confirmation and no field: nobody types a reference. While the seller balance is below 0, or the money that is left does not cover what is held, its dialog SHALL say which of the two it is and SHALL name "Chuyển không thành công" with the reason "Agora đã dừng lệnh trước khi chuyển" as the way to stop; it SHALL NOT block the record of a transfer that was made. "Từ chối" and "Chuyển không thành công" SHALL need a reason from the list of the contract, of which none is chosen before; no reason is typed. Each dialog SHALL say where the money goes and SHALL have the button "Huỷ". Only a payout whose transfer was recorded SHALL read as transferred. A payout that the money does not cover SHALL NOT read as one that can only be rejected, because a hold can end: the page SHALL say that the money was refunded or is on hold and SHALL send staff to the wallet.

When the answer says `already_resolved`, the page SHALL NOT show the success toast: it SHALL say "Yêu cầu rút tiền này đã được xử lý." and read the list again. When the state changed in the meantime, it SHALL say so and read the list again. When the payout had failed and its money is back, the dialog SHALL stay open with the transfer code, say that the money is in the wallet, or with Agora when the seller was erased by then, and say to take the amount out of the wallet if the transfer was made and the money is there. When `payment` refuses the payout of the member's own shop, the dialog SHALL stay open and say that another member has to decide. When no answer comes, the dialog SHALL stay open with its values and claim nothing. Bank details and transfer codes SHALL NOT appear in a URL or a log. The page SHALL NOT calculate money: `can_approve` decides whether "Duyệt" is enabled.

#### Scenario: Payout queue: An admin completes one payout and rejects the other
- **WHEN** a verified seller requests payouts of 100000 and 150000 in the browser, and a member with `payout.view` and `payout.decide` approves the first, confirms its transfer, and rejects the second with the reason "thông tin tài khoản nhận tiền chưa đúng"
- **THEN** the first has a transfer code after the approval and reads as transferred only after the confirmation, the balance falls by 100000 only, no payout is pending, and the seller reads the code of the first and the reason of the second
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`

#### Scenario: Payout queue: Each state offers its own steps
- **WHEN** a member with `payout.decide` sees a row of each of the five states and one of a state that the page does not know
- **THEN** PENDING has "Duyệt" and "Từ chối", PROCESSING "Đã chuyển tiền" and "Chuyển không thành công", COMPLETED "Ngân hàng trả lại tiền", and the other three have no button
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `offers the steps of each state`

#### Scenario: Payout queue: An approved payout waits in its own list
- **WHEN** a member opens `/admin/payouts?status=processing`, and then an address with an unknown status
- **THEN** the first lists the payouts in PROCESSING with the age of the approval, the second the payouts to approve
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `lists the payouts to transfer with their age`, `apps/admin/src/features/admin/domain/payoutParams.test.ts` `reads the view %s`

#### Scenario: Payout queue: A resolved row shows the account number of the server
- **WHEN** the service sends "0123456789" for a PENDING and a PROCESSING row, "******6789" for a COMPLETED one, and an erased account
- **THEN** the table shows "******6789" for the first three, for the COMPLETED one as the server sent it, and "Đã xóa" for the last, and the full number appears when "Duyệt" or "Đã chuyển tiền" is opened and in no other dialog
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `masks the account number in every view`, `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `shows the full number only to approve and to pay`

#### Scenario: Payout queue: Complete is disabled when the money is gone
- **WHEN** a PENDING row has `can_approve` false, once with an account that exists and once with an erased one
- **THEN** "Duyệt" is disabled, the explanation in the first case says that the money was refunded or is on hold and links to the wallet, and does not say that only a rejection is left, it names the erased account in the second, and "Từ chối" is enabled
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `disables the approval with its explanation`

#### Scenario: Payout queue: A transfer is confirmed with one button
- **WHEN** a member opens "Đã chuyển tiền" for a payout with the code "AGR0TEST0TEST01", copies it, once in a browser that refuses the clipboard, and confirms
- **THEN** the dialog has no field, the clipboard holds the code or the dialog says to select it, and one call has the outcome COMPLETED and no reference
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `gives the transfer code and confirms with one button`

#### Scenario: Payout queue: The reject dialog needs a reason
- **WHEN** a member confirms "Từ chối" and "Chuyển không thành công" without a choice, and opens both lists
- **THEN** each dialog shows an error and sends nothing, the first list has the five reasons of a rejection, the second the five failures without the return by the bank, and none is chosen before; a forged call of the action without a known reason is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `needs a reason from the list`, `apps/admin/src/features/admin/payoutActions.test.ts` `checks the reasons before a call`

#### Scenario: Payout queue: The bank returns a payout
- **WHEN** a member confirms "Ngân hàng trả lại tiền" on a COMPLETED row
- **THEN** one call has the outcome FAILED with the code RETURNED_BY_BANK, and the dialog had named the transfer code and the day of the transfer
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `records that the bank returned the money`, `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The bank returns a payout that was paid`

#### Scenario: Payout queue: A payout resolved elsewhere is reported as handled
- **WHEN** a decision is refused with the reason `PAYOUT_STATE_CHANGED`
- **THEN** the dialog closes, the page reads the list again and says that the payout changed its state
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `closes the dialog and says that the payout was handled elsewhere`

#### Scenario: Payout queue: A second admin with the same outcome learns that the payout was handled
- **WHEN** two members with `payout.decide` have the same row open, one decides, and the other decides the same; for each of the four outcomes
- **THEN** the second member reads that the payout "đã được xử lý" instead of the success toast
- **VERIFIED BY**: `apps/admin/src/lib/gateway/payouts.test.ts` `reports a repeated %s as handled`, `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`

#### Scenario: Payout queue: A wallet below zero is shown before the transfer
- **WHEN** a payout of 200000 was approved, a refund then brings the wallet to -200000, and a member opens "Cần chuyển tiền" and the dialog "Đã chuyển tiền"; and again with a balance of 0
- **THEN** the first row shows the balance with "Ví đang âm" and the dialog says that the wallet is 200000 below zero and names the reason "Agora đã dừng lệnh trước khi chuyển" as the way to stop, the transfer can still be recorded, and the second has neither badge nor warning
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `marks a wallet below zero before the transfer`, `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `warns about a wallet below zero before a transfer is recorded`

#### Scenario: Payout queue: Money that is held since the approval is shown before the transfer
- **WHEN** a row in PROCESSING has a balance of 69517 and the answer says that the money is short, and another one has the same balance and is covered
- **THEN** the first row shows "Tiền đang bị giữ" and its dialog says that less is left than what is held and names the reason "Agora đã dừng lệnh trước khi chuyển" as the way to stop, the transfer can still be recorded, and the second has neither badge nor warning
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `warns about held money before a transfer is recorded`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `marks money that is held since the approval`

#### Scenario: Payout queue: A transfer that meets money that is back keeps its dialog
- **WHEN** a colleague recorded "Chuyển không thành công", and a member with the older page confirms the transfer and is refused with `PAYOUT_MONEY_IS_BACK`
- **THEN** the dialog stays open with the transfer code and says that the money is back in the wallet, or with Agora for a seller who was erased by then, and must be taken out of the wallet if the transfer was made and the money is there, it offers no second try, and the list is read again when it is closed
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `keeps the dialog when the money is already back`, `apps/admin/src/lib/gateway/payouts.test.ts` `names every refusal of a payout`

#### Scenario: Payout queue: Nobody decides the own payout
- **WHEN** a member with `payout.decide` decides the payout of the own shop, for each of the four outcomes, and `payment` answers `PERMISSION_DENIED`
- **THEN** the dialog stays open with its values, says that another member has to do it and has to hear of a transfer that was made, and claims no change
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `says that nobody decides the own payout`, `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `keeps the values when the own payout is refused`

#### Scenario: Payout queue: A lost answer keeps the dialog
- **WHEN** the call of a transfer ends without an answer, and the member confirms again
- **THEN** the dialog stayed open and claimed nothing, the list was not read in between, and the second call is equal to the first
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `repeats the same call after a lost answer`, `apps/admin/src/features/admin/payoutActions.test.ts` `does not claim a result when none arrived`

#### Scenario: Payout queue: An unavailable audit log blocks the resolve
- **WHEN** a resolve fails with `UNAVAILABLE`
- **THEN** the dialog stays open with an error and the row stays in the list
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `an unavailable audit log keeps the payout pending`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `keeps the dialog open with the error when the resolve is unavailable`

#### Scenario: Payout queue: A caller without the admin scope sees no payout
- **WHEN** a signed-in user without `payout.view` opens `/admin/payouts`
- **THEN** the page shows "Không có quyền" and `ListPayouts` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/layout.test.tsx` `shows Không có quyền to a signed-in user without the admin scope`, `apps/admin/src/app/admin/payouts/page.test.tsx` `does not list payouts without payout.view`

### Requirement: An administrator follows refunds on the tab "Hoàn tiền"

The pages `/admin/payouts` ("Rút tiền", `payout.view`) and `/admin/payouts/refunds` ("Hoàn tiền", `refund.view`) SHALL be menu items of their own and SHALL show as tabs only what the person may open. The tab SHALL list provider refunds with the amount, the reason, the order, the provider transaction, the status with the tries and the reason of the last failure in words (never the code of the provider), the bank reference of a refund paid by hand, and the date, filtered by "Cần xử lý" (default, FAILED), "Tiền không khớp đơn" and "Tất cả", or by one order that the address names as `order`, in every status. With `refund.decide`, a FAILED row SHALL offer "Gửi lại" and "Đã trả thủ công"; the second SHALL open a dialog that needs a note and a bank reference of 1 to 64 characters. An answer that the refund was decided elsewhere or already paid SHALL close the dialog and read the list again; an outage SHALL keep it open and claim nothing.

#### Scenario: Refund tab: failed and unmatched money is listed
- **WHEN** the list holds a FAILED refund of an order and a returned second payment
- **THEN** both show their reason and status, and only the FAILED one offers a decision
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `lists failed and unmatched money and offers a decision only on a failed one`; `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists the failed refunds by default and forwards the filter`

#### Scenario: Refund tab: paying by hand needs a note
- **WHEN** a member with `refund.decide` confirms "Đã trả thủ công" with a bank reference and an empty note, and then with the same reference and "CK 123"
- **THEN** the first shows an error and sends nothing, the second records the payment
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `needs a note to record a payment by hand`; `apps/admin/src/features/admin/refundActions.test.ts` `needs a valid note to record a payment by hand`

#### Scenario: Refund tab: an outage claims nothing
- **WHEN** the decision fails because the provider or the audit log does not answer
- **THEN** the dialog stays open with the error and the list is not read again
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `keeps the dialog open with the error when nothing changed`; `apps/admin/src/features/admin/refundActions.test.ts` `claims nothing when the answer is`

#### Scenario: Refund tab: a caller without the admin scope sees nothing
- **WHEN** a signed-in user without `refund.view`, or a guest, opens the tab
- **THEN** the page shows "Không có quyền", or goes to the login, and no refund is read
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists nothing without refund.view or a session`

#### Scenario: Refund tab: a failed try reads in words
- **WHEN** rows have failed because of no answer, no provider and a refusal
- **THEN** each shows its number of tries and its Vietnamese reason, and no code
- **VERIFIED BY**: `apps/admin/src/features/admin/RefundsView.test.tsx` `writes the reason of a failed try in words`

#### Scenario: Refund tab: one order
- **WHEN** a member opens the tab with an order in the address, and then removes that filter
- **THEN** only the transfers of this order are listed in every status, then the default filter applies again; an order without a transfer says that there is none
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/refunds/page.test.tsx` `lists the transfers of one order`

### Requirement: The payout queue shows a banned seller and asks for the release

A row in PENDING or PROCESSING whose seller is banned SHALL show the badge "Người bán bị khoá". With `payout.decide`, "Duyệt" SHALL open a dialog that says that the account is banned and whose button is "Giải ngân cho người bị khoá"; only this button SHALL send `release_banned`. The dialog "Đã chuyển tiền" of a banned seller SHALL say that staff who have not transferred yet can still stop the payout with "Chuyển không thành công". When the server answers `SELLER_BANNED` for another row, the page SHALL say that the seller was banned in the meantime and reload the list.

#### Scenario: Payout queue: The money of a banned seller
- **WHEN** a seller with a payout request is banned, and a member with `payout.decide` approves it on the page and records its transfer
- **THEN** the row has the badge, the dialog of the approval asks for the release, and afterwards the payout is completed and the audit log has the release once, at the approval
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The money of a banned seller`

#### Scenario: Payout queue: The release is sent only from its dialog
- **WHEN** a row without and a row with the ban are approved, and the transfer of a row with the ban is recorded
- **THEN** only the second call holds `release_banned`
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `sends the release only for a banned seller`

#### Scenario: Payout queue: A ban after the approval is shown before the transfer
- **WHEN** the seller of a PROCESSING row is banned and a member opens "Đã chuyển tiền"
- **THEN** the dialog warns about the ban and names the way to stop, and the transfer can still be recorded
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `warns about a ban before a transfer is recorded`

### Requirement: Staff find a payout by its transfer code

The page `/admin/payouts` SHALL have a form for a transfer code that posts, also before the scripts of the page have loaded. It SHALL show the payout with this code in whatever state it is, with the state and the steps that it offers. The code SHALL NOT enter the address. A search that fails SHALL say so and SHALL NOT say that nothing was found. After a decision in the result the search SHALL run again.

#### Scenario: Payout search: A returned transfer is found weeks later
- **WHEN** a member searches the code of a COMPLETED payout, in small letters, and records that the bank returned it, and then searches the code of one that the bank returned earlier
- **THEN** the first offers "Ngân hàng trả lại tiền", after the decision the search is made again with the same code and the row reads "Không thành công", and the last offers nothing
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutSearch.test.tsx` `finds the payout of a code and reads it again after a decision`

#### Scenario: Payout search: The code stays out of the address
- **WHEN** the server draws the form and a member submits it
- **THEN** the method of the form is POST, and no link, redirect or address on the page holds the code
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutSearch.test.tsx` `posts the code and puts it into no address`

#### Scenario: Payout search: Nothing found is not a failure
- **WHEN** a search finds nothing, another fails, one is empty, one has another form, and one is refused because the member has no `payout.view` (403)
- **THEN** the first says that no payout has this code, the second that the result could not be loaded, the third asks for a code, the fourth names its form, and none of the last three makes a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutSearch.test.tsx` `tells an empty result from a failed search`, `apps/admin/src/features/admin/payoutActions.test.ts` `searches only with payout.view and a code`

### Requirement: Money that came back without an owner has its own list

The view "Tiền trả về không có chủ" SHALL list the payouts whose money went back to Agora because the seller was erased, with state, reason, transfer code and day of the transfer. It SHALL say that the money is with Agora and cannot be paid out yet, and SHALL offer no decision. The dialogs of a payout whose account is erased SHALL say that the money goes to Agora and not to a wallet.

#### Scenario: Unclaimed money: The list
- **WHEN** a member with `payout.decide` opens the view with one payout that the bank returned after the erasure of its seller
- **THEN** one call asks for unclaimed money, the row reads "Đã xóa" for the account and shows its reason and code, and no button is drawn
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `lists the money without an owner`

#### Scenario: Unclaimed money: Before the decision
- **WHEN** a member opens "Ngân hàng trả lại tiền" for a payout with an erased account, and for another one
- **THEN** the first dialog says that the money goes to Agora, the second that it goes back into the wallet
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `says where the money of an erased seller goes`

#### Scenario: Unclaimed money: A failed or forbidden read
- **WHEN** the read of the view fails, and a member without `payout.view` opens it
- **THEN** the first says that the list could not be loaded and not that there is no such money, the second sees the 403 result and no call is made
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `tells a failed list of unclaimed money from an empty one`
