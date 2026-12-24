# admin-payout-queue-ui Specification

## Purpose
The admin app lists the payout requests of sellers by status and lets an administrator complete or reject a pending one, with the full account number shown only in the confirm step.

## Requirements

### Requirement: An administrator resolves payouts on /admin/payouts

The admin app SHALL have the page `/admin/payouts` and the menu item "Yêu cầu rút tiền". The page SHALL list the payouts of one status (default PENDING) from `ListPayouts`, oldest first, with the seller id, the amount, the bank, the account name, the account number (masked by the page for a PENDING payout, shown as the server sent it for every other status), the request date in Vietnam time and the seller balance, a status filter, and a "Trang sau" link while there is a next page; an empty list reads "Không có yêu cầu rút tiền nào.". A PENDING row SHALL offer "Hoàn tất" and "Từ chối". "Hoàn tất" SHALL open a dialog that shows the full account number and the button "Xác nhận đã chuyển tiền"; success shows the toast "Đã hoàn tất yêu cầu rút tiền.". "Từ chối" SHALL open a dialog with the required field "Lý do từ chối" (at most 200 characters) and the button "Xác nhận từ chối"; success shows the toast "Đã từ chối yêu cầu rút tiền.". When the answer says `already_resolved`, the page SHALL NOT show the success toast: it SHALL say "Yêu cầu rút tiền này đã được xử lý." and read the list again. Both dialogs SHALL have the button "Huỷ". Bank details SHALL NOT appear in a URL or a log. The page SHALL NOT calculate money: `can_complete` decides whether "Hoàn tất" is enabled.

#### Scenario: Payout queue: An admin completes one payout and rejects the other
- **WHEN** a verified seller requests payouts of 100000 and 150000 in the browser, and an admin completes the first and rejects the second with "Sai số tài khoản"
- **THEN** the ledger holds one COMPLETED debit of 100000, one REJECTED debit of 150000 and one return of 150000, no payout is pending, the audit log holds one `payment.resolve_payout` event per payout, the seller sees the reason, and completing the first payout again changes nothing and answers `already_resolved`
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/payout_queue.feature` `Payout queue: An admin completes one payout and rejects the other`

#### Scenario: Payout queue: Complete is disabled when the money is gone
- **WHEN** a PENDING row has `can_complete` false
- **THEN** "Hoàn tất" is disabled with an explanation and "Từ chối" is enabled
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `disables complete with an explanation when the balance is short`

#### Scenario: Payout queue: The reject dialog needs a reason
- **WHEN** an admin confirms the reject dialog with an empty reason
- **THEN** the dialog shows an error and no request is sent
- **VERIFIED BY**: `apps/admin/src/features/admin/PayoutsView.test.tsx` `does not reject without a reason`

#### Scenario: Payout queue: A payout resolved elsewhere is reported as handled
- **WHEN** a resolve is refused with the reason `PAYOUT_NOT_PENDING`
- **THEN** the page reads the list again and says that the payout "đã được xử lý"
- **VERIFIED BY**: `apps/admin/src/features/admin/payoutActions.test.ts` `reports a payout resolved elsewhere and reloads the list`, `apps/admin/src/features/admin/PayoutsView.test.tsx` `closes the dialog and says that the payout was handled elsewhere`

#### Scenario: Payout queue: A second admin with the same outcome learns that the payout was handled
- **WHEN** two admins have the same PENDING row open, one completes it, and the other completes it too; the same for two rejections
- **THEN** the second admin reads that the payout "đã được xử lý" instead of the success toast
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
- **WHEN** a signed-in user without the scope `admin` opens `/admin/payouts`
- **THEN** the page shows "Không có quyền" and `ListPayouts` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/layout.test.tsx` `shows Không có quyền to a signed-in user without the admin scope`, `apps/admin/src/app/admin/payouts/page.test.tsx` `does not list payouts without the admin scope`
