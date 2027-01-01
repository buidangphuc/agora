## MODIFIED Requirements

### Requirement: An administrator resolves payouts on /admin/payouts

The admin app SHALL have the page `/admin/payouts` and the menu item "Yêu cầu rút tiền" for `payout.view`; a row SHALL offer a decision only with `payout.decide`, and the seller id SHALL link to the wallet with `wallet.view`. The page SHALL list the payouts of one view from `ListPayouts`, oldest first, with a "Trang sau" link while there is a next page: "Chờ duyệt" (default), "Cần chuyển tiền", "Đã chuyển tiền", "Không thành công", "Đã từ chối" and "Tiền trả về không có chủ". A row SHALL show the seller id, the amount, the bank, the account name, the account number and the request date in Vietnam time; a payout to approve also the seller balance; one to transfer also the time of the approval and its age, and the seller balance with the badge "Ví đang âm" below 0; one that was transferred or failed also the day of the transfer and the bank reference; one that failed or was rejected also its reason in words. The page SHALL mask the account number in every view and show it in full only in the dialogs "Duyệt" and "Đã chuyển tiền". An erased account SHALL read "Đã xóa". An empty list reads "Không có yêu cầu rút tiền nào.".

The decisions SHALL follow the state of the row. PENDING SHALL offer "Duyệt" and "Từ chối"; PROCESSING "Đã chuyển tiền" and "Chuyển không thành công"; COMPLETED "Ngân hàng trả lại tiền"; FAILED and REJECTED nothing. "Đã chuyển tiền" SHALL need a bank reference of 1 to 64 characters of `[A-Za-z0-9._:/-]` after trimming. While the seller balance is below 0, its dialog SHALL say so and SHALL name "Chuyển không thành công" with the reason "Agora đã dừng lệnh trước khi chuyển" as the way to stop; it SHALL NOT block the record of a transfer that was made. "Từ chối" and "Chuyển không thành công" SHALL need a reason from the list of the contract, of which none is chosen before; no reason is typed. Each dialog SHALL say where the money goes and SHALL have the button "Huỷ". Only a payout whose transfer was recorded SHALL read as transferred.

When the answer says `already_resolved`, the page SHALL NOT show the success toast: it SHALL say "Yêu cầu rút tiền này đã được xử lý." and read the list again. When the state changed in the meantime, it SHALL say so and read the list again. When the payout was recorded with another bank reference, the dialog SHALL stay open and say to check whether the money was transferred twice. When the payout had failed and its money is back in the wallet, the dialog SHALL stay open with the typed reference and say to take the amount out of the wallet if the transfer was made. When `payment` refuses the payout of the member's own shop, the dialog SHALL stay open and say that another member has to decide. When no answer comes, the dialog SHALL stay open with its values and claim nothing. Bank details and bank references SHALL NOT appear in a URL or a log. The page SHALL NOT calculate money: `can_approve` decides whether "Duyệt" is enabled.

#### Scenario: Payout queue: An admin completes one payout and rejects the other
- **WHEN** a verified seller requests payouts of 100000 and 150000 in the browser, and a member with `payout.view` and `payout.decide` approves the first, records its transfer with a bank reference, and rejects the second with the reason "thông tin tài khoản nhận tiền chưa đúng"
- **THEN** the first reads as transferred only after the reference was given, the balance falls by 100000 only, no payout is pending, and the seller reads the reference of the first and the reason of the second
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
- **THEN** "Duyệt" is disabled, the explanation names the balance in the first case and the erased account in the second, and "Từ chối" is enabled
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `disables the approval with its explanation`

#### Scenario: Payout queue: A transfer needs its bank reference
- **WHEN** a member confirms "Đã chuyển tiền" with an empty reference, with one of 65 characters, with "FT TEST 1", and with " FT-TEST-1 "
- **THEN** the first three show an error each and send nothing, the last sends "FT-TEST-1" once; a forged call of the action with one of the first three is refused before a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `needs a bank reference to record a transfer`, `apps/admin/src/features/admin/payoutActions.test.ts` `checks the reference and the reasons before a call`

#### Scenario: Payout queue: The reject dialog needs a reason
- **WHEN** a member confirms "Từ chối" and "Chuyển không thành công" without a choice, and opens both lists
- **THEN** each dialog shows an error and sends nothing, the first list has the five reasons of a rejection, the second the five failures without the return by the bank, and none is chosen before
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `needs a reason from the list`

#### Scenario: Payout queue: The bank returns a payout
- **WHEN** a member confirms "Ngân hàng trả lại tiền" on a COMPLETED row
- **THEN** one call has the outcome FAILED with the code RETURNED_BY_BANK, and the dialog had named the reference and the day of the transfer
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `records that the bank returned the money`, `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The bank returns a payout that was paid`

#### Scenario: Payout queue: A payout resolved elsewhere is reported as handled
- **WHEN** a decision is refused with the reason `PAYOUT_STATE_CHANGED`
- **THEN** the dialog closes, the page reads the list again and says that the payout changed its state
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `closes the dialog and says that the payout was handled elsewhere`

#### Scenario: Payout queue: A second admin with the same outcome learns that the payout was handled
- **WHEN** two members with `payout.decide` have the same row open, one decides, and the other decides the same; for each of the four outcomes
- **THEN** the second member reads that the payout "đã được xử lý" instead of the success toast
- **VERIFIED BY**: `apps/admin/src/lib/gateway/payouts.test.ts` `reports a repeated %s as handled`, `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`

#### Scenario: Payout queue: Two references for one payout are not passed over
- **WHEN** a second member records a transfer that a colleague recorded with another reference
- **THEN** the dialog stays open, says to check whether the money was transferred twice, offers no second try, and the list is read again when it is closed
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `keeps the warning about a second transfer on the screen`, `apps/admin/src/lib/gateway/payouts.test.ts` `names every refusal of a payout`

#### Scenario: Payout queue: A wallet below zero is shown before the transfer
- **WHEN** a payout of 200000 was approved, a refund then brings the wallet to -200000, and a member opens "Cần chuyển tiền" and the dialog "Đã chuyển tiền"; and again with a balance of 0
- **THEN** the first row shows the balance with "Ví đang âm" and the dialog says that the wallet is 200000 below zero and names the reason "Agora đã dừng lệnh trước khi chuyển" as the way to stop, the transfer can still be recorded, and the second has neither badge nor warning
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `marks a wallet below zero before the transfer`, `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `warns about a wallet below zero before a transfer is recorded`

#### Scenario: Payout queue: A transfer that meets money that is back keeps its reference
- **WHEN** a colleague recorded "Chuyển không thành công", and a member with the older page records the transfer with "FT-TEST-1" and is refused with `PAYOUT_MONEY_IS_BACK`
- **THEN** the dialog stays open with "FT-TEST-1" and says that the money is back in the wallet and must be taken out if the transfer was made, it offers no second try, and the list is read again when it is closed
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `keeps the reference when the money is already back`, `apps/admin/src/lib/gateway/payouts.test.ts` `names every refusal of a payout`

#### Scenario: Payout queue: Nobody decides the own payout
- **WHEN** a member with `payout.decide` decides the payout of the own shop, for each of the four outcomes, and `payment` answers `PERMISSION_DENIED`
- **THEN** the dialog stays open with its values, says that another member has to do it and that a reference of a transfer goes to that member, and claims no change
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `says that nobody decides the own payout`, `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `keeps the values when the own payout is refused`

#### Scenario: Payout queue: A lost answer keeps the reference
- **WHEN** the call of a transfer ends without an answer, and the member confirms again
- **THEN** the dialog stayed open with the typed reference and claimed nothing, the list was not read in between, and the second call has the same reference
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `repeats the same reference after a lost answer`, `apps/admin/src/features/admin/payoutActions.test.ts` `does not claim a result when none arrived`

#### Scenario: Payout queue: An unavailable audit log blocks the resolve
- **WHEN** a resolve fails with `UNAVAILABLE`
- **THEN** the dialog stays open with an error and the row stays in the list
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `an unavailable audit log keeps the payout pending`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `keeps the dialog open with the error when the resolve is unavailable`

#### Scenario: Payout queue: A caller without the admin scope sees no payout
- **WHEN** a signed-in user without `payout.view` opens `/admin/payouts`
- **THEN** the page shows "Không có quyền" and `ListPayouts` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/layout.test.tsx` `shows Không có quyền to a signed-in user without the admin scope`, `apps/admin/src/app/admin/payouts/page.test.tsx` `does not list payouts without payout.view`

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

## ADDED Requirements

### Requirement: Staff find a payout by its bank reference

The page `/admin/payouts` SHALL have a form for a bank reference that posts, also before the scripts of the page have loaded. It SHALL list the payouts with this reference in every state, at most 100, with their state and the steps that the state offers. The reference SHALL NOT enter the address. A search that fails SHALL say so and SHALL NOT say that nothing was found. After a decision in the result the search SHALL run again.

#### Scenario: Payout search: A returned transfer is found weeks later
- **WHEN** a member searches the reference of a bulk transfer that paid two payouts, one of which the bank returned earlier
- **THEN** both are listed, the COMPLETED one offers "Ngân hàng trả lại tiền" and the FAILED one nothing, and after the decision the search is made again with the same reference
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutSearch.test.tsx` `finds the payouts of one reference and reads them again after a decision`

#### Scenario: Payout search: The reference stays out of the address
- **WHEN** the server draws the form and a member submits it
- **THEN** the method of the form is POST, and no link, redirect or address on the page holds the reference
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutSearch.test.tsx` `posts the reference and puts it into no address`

#### Scenario: Payout search: Nothing found is not a failure
- **WHEN** a search finds nothing, another fails, one is empty, one has a space inside, and one is refused because the member has no `payout.view` (403)
- **THEN** the first says that no payout has this reference, the second that the result could not be loaded, the third asks for a reference, the fourth names the allowed characters, and none of the last three makes a call
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutSearch.test.tsx` `tells an empty result from a failed search`, `apps/admin/src/features/admin/payoutActions.test.ts` `searches only with payout.view and a reference`

### Requirement: Money that came back without an owner has its own list

The view "Tiền trả về không có chủ" SHALL list the payouts whose money went back to Agora because the seller was erased, with state, reason, bank reference and day of the transfer. It SHALL say that the money is with Agora and cannot be paid out yet, and SHALL offer no decision. The dialogs of a payout whose account is erased SHALL say that the money goes to Agora and not to a wallet.

#### Scenario: Unclaimed money: The list
- **WHEN** a member with `payout.decide` opens the view with one payout that the bank returned after the erasure of its seller
- **THEN** one call asks for unclaimed money, the row reads "Đã xóa" for the account and shows its reason and reference, and no button is drawn
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `lists the money without an owner`

#### Scenario: Unclaimed money: Before the decision
- **WHEN** a member opens "Ngân hàng trả lại tiền" for a payout with an erased account, and for another one
- **THEN** the first dialog says that the money goes to Agora, the second that it goes back into the wallet
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `says where the money of an erased seller goes`

#### Scenario: Unclaimed money: A failed or forbidden read
- **WHEN** the read of the view fails, and a member without `payout.view` opens it
- **THEN** the first says that the list could not be loaded and not that there is no such money, the second sees the 403 result and no call is made
- **VERIFIED BY**: `apps/admin/src/app/admin/payouts/page.test.tsx` `tells a failed list of unclaimed money from an empty one`
