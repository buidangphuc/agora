## ADDED Requirements

### Requirement: Admin can delete a finished platform voucher

`VoucherService.DeleteVoucher(voucher_id)` SHALL require the scopes `admin` and `promotion.admin` and write the audit event `voucher.delete` first; when audit is down it SHALL answer `UNAVAILABLE` with `AUDIT_UNAVAILABLE` and change nothing. It SHALL accept only a voucher that is not of a shop, has no `owner_user_id`, and is stopped or has ended; otherwise it SHALL answer `FAILED_PRECONDITION` with the reason `VOUCHER_NOT_DELETABLE` and write no audit event. An unknown or archived voucher SHALL get `NOT_FOUND`.

A voucher without a reservation SHALL be removed and its code SHALL be free again. A voucher with one SHALL be archived: `archived_at` is set, `active` is false, `ListVouchers` and the saves of buyers no longer hold it, `GetVoucher` answers `NOT_FOUND`, and its code stays taken. The response SHALL tell with `archived` which of the two happened.

The event SHALL hold `used`, which is `true` exactly when the voucher is archived: any reservation counts, also one whose order is placed but not yet counted in `Voucher.used`. The decision and the event SHALL be taken while the voucher row is locked, so a reservation that arrives during the deletion is either in both or refused.

#### Scenario: Voucher delete: An unused voucher is removed and its code is free
- **WHEN** an admin deletes a stopped platform voucher that nobody used, and creates a voucher with the same code
- **THEN** the response has `archived` false, one `voucher.delete` event names the code, the list no longer has the old voucher, and the new one is created
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestDeletingAnUnusedVoucherFreesItsCode`

#### Scenario: Voucher delete: A used voucher is archived
- **WHEN** an admin deletes a voucher that ended after one redemption, and the same reservation is replayed, a new one is tried, and the code is created again
- **THEN** the response has `archived` true, the replay gets the stored discount, the new reservation is refused as inactive, the lists and `GetVoucher` no longer show the voucher, and the code is `ALREADY_EXISTS`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestDeletingAUsedVoucherArchivesIt`

#### Scenario: Voucher delete: The audit event agrees with the decision
- **WHEN** an admin deletes a voucher without a reservation, one with a reservation that is not committed yet, and one that gets its first reservation just before the row is locked
- **THEN** the event of the first has `used` false and the response `archived` false, and the other two have `used` true and `archived` true
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_delete_test.go` `TestTheDeletionAuditFollowsTheReservations`, `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAReservationAndADeletionNeverMissEachOther`

#### Scenario: Voucher delete: Only a finished platform voucher can be deleted
- **WHEN** an admin tries to delete a running voucher, one that has not started, a stopped shop voucher, a stopped voucher of a buyer, an unknown id and an archived voucher
- **THEN** the first four get `FAILED_PRECONDITION` with `VOUCHER_NOT_DELETABLE`, the others `NOT_FOUND`, no audit event is written and nothing changes
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestOnlyAFinishedPlatformVoucherCanBeDeleted`

#### Scenario: Voucher delete: Only promotion.admin may delete
- **WHEN** a visitor, a seller and an admin without `promotion.admin` delete a stopped voucher
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and no audit event is written
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestOnlyAPromotionAdminDeletesAVoucher`

#### Scenario: Voucher delete: Audit down changes nothing
- **WHEN** an admin deletes a stopped voucher while audit is down
- **THEN** the call answers `UNAVAILABLE` with `AUDIT_UNAVAILABLE` and the voucher is still listed
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_delete_test.go` `TestNoVoucherIsDeletedWhileAuditIsDown`, `contexts/growth/promotion/internal/store/voucher_delete_pg_test.go` `TestAnUnconfirmedDeletionChangesNothing`

### Requirement: Admin app screens for the deletion

`/admin/vouchers` and the voucher page SHALL show "Xoá voucher" on a stopped or ended voucher and on no other. It SHALL open a dialog that names the code and says that the voucher leaves the lists, that placed orders keep their discount and that this cannot be undone. A refusal SHALL be shown in the dialog in Vietnamese. After a deletion from the voucher page the admin SHALL be on the list.

#### Scenario: Voucher delete: The control shows on finished vouchers only
- **WHEN** the list has a running, an upcoming, a used-up, a stopped and an ended voucher
- **THEN** only the last two rows have "Xoá voucher"
- **VERIFIED BY**: `apps/admin/src/features/vouchers/VoucherDelete.test.tsx` `shows on stopped and ended vouchers only`

#### Scenario: Voucher delete: The admin confirms the deletion
- **WHEN** the admin presses "Xoá voucher", reads the dialog and confirms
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
