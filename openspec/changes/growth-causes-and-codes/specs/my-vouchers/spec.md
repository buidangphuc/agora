## MODIFIED Requirements

### Requirement: A buyer saves a public voucher

`VoucherService.SaveVoucher` SHALL keep a voucher for the calling user and return it with `saved` true. `UnsaveVoucher` SHALL remove it. Both SHALL require a USER principal and no scope, take the user from the principal, and answer a repeat with success. Only a voucher that is active, has no `owner_user_id` and has not ended SHALL be saved: a voucher bound to another user or an unknown id SHALL get `NOT_FOUND`, an own bound voucher `FAILED_PRECONDITION` with the reason `VOUCHER_BOUND_TO_YOU`, a stopped one with `VOUCHER_INACTIVE` and an ended one with `VOUCHER_ENDED`. A user SHALL hold at most 100 saves of vouchers that are active and have not ended; one more SHALL get `FAILED_PRECONDITION` with the reason `VOUCHER_SAVE_LIMIT`. Saving SHALL reserve no quota.

#### Scenario: Saved vouchers: A saved voucher is listed until it is removed
- **WHEN** a buyer saves a public voucher twice, lists their vouchers, removes it twice and lists again
- **THEN** every call succeeds, the first list has the voucher once with `saved` true, the second list is empty, and `used` of the voucher is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_save_test.go` `TestASavedVoucherIsListedUntilItIsRemoved`

#### Scenario: Saved vouchers: Only a public running voucher can be saved
- **WHEN** a visitor, a service and a buyer try to save, and the buyer picks a voucher of another buyer, an own bound voucher, an unknown id, a stopped voucher and one that has ended
- **THEN** the visitor gets `UNAUTHENTICATED`, the service `PERMISSION_DENIED`, the first and third voucher `NOT_FOUND`, the own bound voucher `FAILED_PRECONDITION` with `VOUCHER_BOUND_TO_YOU`, the stopped one `VOUCHER_INACTIVE`, the ended one `VOUCHER_ENDED`, and nothing is saved
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_save_test.go` `TestOnlyAPublicRunningVoucherCanBeSaved`

#### Scenario: Saved vouchers: A user keeps at most 100
- **WHEN** a buyer with 100 saves saves another voucher and one of the 100 again
- **THEN** the first call gets `FAILED_PRECONDITION` with `VOUCHER_SAVE_LIMIT` and the second succeeds
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_save_test.go` `TestAUserKeepsAtMost100Saves`

#### Scenario: Saved vouchers: Dead saves do not fill the limit
- **WHEN** a buyer has 100 saves, one of those vouchers is stopped and another one ends, and the buyer saves two more
- **THEN** both are saved and the two dead saves are gone
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_save_pg_test.go` `TestDeadSavesDoNotFillTheLimit`

#### Scenario: Saved vouchers: A buyer saves and uses a voucher in the browser
- **WHEN** a signed-in buyer presses "Lưu" on a voucher of `/vouchers` and reloads the page
- **THEN** the voucher is in "Voucher của bạn" with "Đã lưu", and an order placed with it gets the discount
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/saved_vouchers.feature` `A buyer saves a voucher, uses it, and an admin deletes it`
