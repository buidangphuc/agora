# admin-payout-queue-ui Specification

## Purpose
The admin app lists the payout requests of sellers by status and lets an administrator complete or reject a pending one, with the full account number shown only in the confirm step.

## Requirements

### Requirement: An administrator resolves payouts on /admin/payouts

The admin app SHALL have the page `/admin/payouts` and the menu item "Yêu cầu rút tiền" for `payout.view`; a row SHALL offer a decision only with `payout.decide`, and the seller id SHALL link to the wallet with `wallet.view`. The page SHALL list the payouts of one status (default PENDING) from `ListPayouts`, oldest first, with the seller id, the amount, the bank, the account name, the account number (masked by the page for a PENDING payout, shown as the server sent it for every other status), the request date in Vietnam time and the seller balance, a status filter, and a "Trang sau" link while there is a next page; an empty list reads "Không có yêu cầu rút tiền nào.". With `payout.decide`, a PENDING row SHALL offer "Hoàn tất" and "Từ chối". "Hoàn tất" SHALL open a dialog that shows the full account number and the button "Xác nhận đã chuyển tiền"; success shows the toast "Đã hoàn tất yêu cầu rút tiền.". "Từ chối" SHALL open a dialog with the required field "Lý do từ chối" (at most 200 characters) and the button "Xác nhận từ chối"; success shows the toast "Đã từ chối yêu cầu rút tiền.". When the answer says `already_resolved`, the page SHALL NOT show the success toast: it SHALL say "Yêu cầu rút tiền này đã được xử lý." and read the list again. Both dialogs SHALL have the button "Huỷ". Bank details SHALL NOT appear in a URL or a log. The page SHALL NOT calculate money: `can_complete` decides whether "Hoàn tất" is enabled.

#### Scenario: Payout queue: An admin completes one payout and rejects the other
- **WHEN** a verified seller requests payouts of 100000 and 150000 in the browser, and a member with `payout.view` and `payout.decide` completes the first and rejects the second with "Sai số tài khoản"
- **THEN** the ledger holds one COMPLETED debit of 100000, one REJECTED debit of 150000 and one return of 150000, no payout is pending, the audit log holds one `payment.resolve_payout` event per payout, the seller sees the reason, and completing the first payout again changes nothing and answers `already_resolved`
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`

#### Scenario: Payout queue: Complete is disabled when the money is gone
- **WHEN** a PENDING row has `can_complete` false
- **THEN** "Hoàn tất" is disabled with an explanation and "Từ chối" is enabled
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `disables complete with an explanation when the balance is short`

#### Scenario: Payout queue: The reject dialog needs a reason
- **WHEN** a member with `payout.decide` confirms the reject dialog with an empty reason
- **THEN** the dialog shows an error and no request is sent
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `does not reject without a reason`

#### Scenario: Payout queue: A payout resolved elsewhere is reported as handled
- **WHEN** a resolve is refused with the reason `PAYOUT_NOT_PENDING`
- **THEN** the page reads the list again and says that the payout "đã được xử lý"
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `closes the dialog and says that the payout was handled elsewhere`

#### Scenario: Payout queue: A second admin with the same outcome learns that the payout was handled
- **WHEN** two members with `payout.decide` have the same PENDING row open, one completes it, and the other completes it too; the same for two rejections
- **THEN** the second member reads that the payout "đã được xử lý" instead of the success toast
- **VERIFIED BY**: `apps/admin/src/lib/gateway/payouts.test.ts` `reports a repeated %s as handled`, `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`

#### Scenario: Payout queue: A resolved row shows the account number of the server
- **WHEN** the COMPLETED or REJECTED list holds the account numbers "******6789" and "Đã xóa" (an erased seller)
- **THEN** the page shows both texts unchanged
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `shows the account number of a %s payout as the server sent it`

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

A row whose seller is banned SHALL show the badge "Người bán bị khoá". With `payout.decide`, "Hoàn tất" SHALL open a dialog that says that the account is banned and whose button is "Giải ngân cho người bị khoá"; only this button SHALL send `release_banned`. When the server answers `SELLER_BANNED` for another row, the page SHALL say that the seller was banned in the meantime and reload the list.

#### Scenario: Payout queue: The money of a banned seller
- **WHEN** a seller with a payout request is banned, and a member with `payout.decide` completes it on the page
- **THEN** the row has the badge, the dialog asks for the release, and afterwards the payout is completed and the audit log has the release
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: The money of a banned seller`

#### Scenario: Payout queue: The release is sent only from its dialog
- **WHEN** a row without and a row with the ban are completed
- **THEN** only the second call holds `release_banned`
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutRowControls.test.tsx` `sends the release only for a banned seller`
