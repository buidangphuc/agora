## MODIFIED Requirements

### Requirement: Admin app screens for the deletion

`/admin/vouchers` and the voucher page SHALL show "Xóa voucher" on a stopped or ended voucher and on no other. It SHALL open a dialog that names the code and says that the voucher leaves the lists, that placed orders keep their discount and that this cannot be undone. A refusal SHALL be shown in the dialog in Vietnamese. After a deletion from the voucher page the admin SHALL be on the list.

#### Scenario: Voucher delete: The control shows on finished vouchers only
- **WHEN** the list has a running, an upcoming, a used-up, a stopped and an ended voucher
- **THEN** only the last two rows have "Xóa voucher"
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `shows on stopped and ended vouchers only`

#### Scenario: Voucher delete: The admin confirms the deletion
- **WHEN** the admin presses "Xóa voucher", reads the dialog and confirms
- **THEN** `DeleteVoucher` runs once with the voucher id, the dialog closes, and the voucher page leads to the list
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `deletes once after the confirmation`, `returns to the list from the voucher page`

#### Scenario: Voucher delete: A refusal stays in the dialog
- **WHEN** the call fails because audit is down, because the voucher runs again or because it is gone
- **THEN** the dialog stays open with a Vietnamese text for that case
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `keeps the dialog open with the reason of a refusal`, `apps/admin/src/features/vouchers/actions.test.ts` `a refused deletion has a text for each reason`

#### Scenario: Voucher delete: A deleted voucher leaves the lists in the browser
- **WHEN** an admin stops and deletes a voucher that a buyer saved and used
- **THEN** it is neither in the admin list nor on `/vouchers` of the buyer, and the old order still shows its discount
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/saved_vouchers.feature` `A buyer saves a voucher, uses it, and an admin deletes it`
