## MODIFIED Requirements

### Requirement: A buyer lists their own vouchers

`VoucherService.ListMyVouchers` SHALL return the vouchers whose `owner_user_id` equals the caller principal id and the vouchers the caller saved, limited to those that are active, started (`starts_at` is null or not after now), not expired (`ends_at` is null or after now) and not exhausted (`used < quota` or `quota = 0`). Owned vouchers SHALL come before saved ones, each group ordered by `ends_at` ascending then code, at most 50 in all. `saved` SHALL be true exactly for the vouchers the caller saved. It SHALL take no user id. It SHALL require an authenticated principal and no scope. `gateway` SHALL route it for any signed-in principal (not in the admin-procedure map) and answer `UNAUTHENTICATED` for an anonymous caller. A voucher with a live hold stays listed.

#### Scenario: A signed-in buyer sees only their own vouchers
- **WHEN** buyer A holds a VOUCHER_KIND_NEW_USER voucher and buyer B holds another, and A calls `ListMyVouchers` through the gateway
- **THEN** the response has exactly A's voucher and no voucher whose `owner_user_id` is B
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_my_test.go` `TestGetVoucherOwnerOnly`, `TestListMyVouchersOwnerOnly`; `edge/gateway/internal/edge/q7_promotion_test.go` `TestListMyVouchersAnonymous`; `edge/gateway/internal/edge/edge_logging_test.go` `TestVerifiedCallerContextCarriesSDKPrincipal`; `apps/buyer/src/lib/gateway/promotion.test.ts` `W5 sends no user id in the request (the principal comes from the bearer)`

#### Scenario: An anonymous caller is refused
- **WHEN** `ListMyVouchers` is called through the gateway without a token
- **THEN** the response is `UNAUTHENTICATED` and `promotion` receives zero calls
- **VERIFIED BY**: `edge/gateway/internal/edge/q7_promotion_test.go` `TestListMyVouchersAnonymous`; unit `edge/gateway/internal/edge/q7_promotion_test.go` `TestListMyVouchersAnonymous`

#### Scenario: Any signed-in principal needs no scope
- **WHEN** a buyer token without `listing.write` or admin scopes calls `ListMyVouchers`
- **THEN** the call returns OK and the policy map of the gateway still has exactly its previous entries
- **VERIFIED BY**: unit `edge/gateway/internal/edge/q7_promotion_test.go` `TestAdminProceduresSetUnchanged`; `contexts/growth/promotion/internal/rpc/voucher_my_test.go` `TestListMyVouchersNoScope`

#### Scenario: Used, expired, inactive and not-yet-started vouchers are hidden
- **WHEN** the buyer owns four vouchers: one with `used = quota`, one with `ends_at` = now, one deactivated, one with `starts_at` one hour ahead
- **THEN** `ListMyVouchers` returns none of them; a voucher with `ends_at` one second ahead is returned
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/rpc/voucher_my_test.go` `TestListMyVouchersFilters`

#### Scenario: A buyer without vouchers gets an empty list
- **WHEN** a buyer who owns no voucher calls `ListMyVouchers`
- **THEN** the response has zero vouchers and status OK
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/rpc/voucher_my_test.go` `TestListMyVouchersEmpty`

#### Scenario: More than 50 vouchers are capped
- **WHEN** a buyer owns 60 active user-bound vouchers
- **THEN** the response has exactly 50 vouchers, soonest expiry first
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/store/voucher_my_test.go` `TestListByOwnerLimit`

#### Scenario: Saved vouchers follow the owned ones
- **WHEN** a buyer owns 2 vouchers and saved 60 public ones that end earlier, one more that is stopped, one that ended, one that is used up and one that starts later
- **THEN** the response has 50 vouchers: the 2 owned ones first with `saved` false, then 48 saved ones by end date with `saved` true, and none of the last four
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_save_pg_test.go` `TestSavedVouchersFollowTheOwnedOnes`

## ADDED Requirements

### Requirement: A buyer saves a public voucher

`VoucherService.SaveVoucher` SHALL keep a voucher for the calling user and return it with `saved` true. `UnsaveVoucher` SHALL remove it. Both SHALL require a USER principal and no scope, take the user from the principal, and answer a repeat with success. Only a voucher that is active, has no `owner_user_id` and has not ended SHALL be saved: a voucher bound to another user or an unknown id SHALL get `NOT_FOUND`, any other refusal `FAILED_PRECONDITION` with the reason `VOUCHER_NOT_SAVABLE`. A user SHALL hold at most 100 saves of vouchers that are active and have not ended; one more SHALL get `FAILED_PRECONDITION` with the reason `VOUCHER_SAVE_LIMIT`. Saving SHALL reserve no quota.

#### Scenario: Saved vouchers: A saved voucher is listed until it is removed
- **WHEN** a buyer saves a public voucher twice, lists their vouchers, removes it twice and lists again
- **THEN** every call succeeds, the first list has the voucher once with `saved` true, the second list is empty, and `used` of the voucher is unchanged
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/voucher_save_test.go` `TestASavedVoucherIsListedUntilItIsRemoved`

#### Scenario: Saved vouchers: Only a public running voucher can be saved
- **WHEN** a visitor, a service and a buyer try to save, and the buyer picks a voucher of another buyer, an own bound voucher, an unknown id, a stopped voucher and one that has ended
- **THEN** the visitor gets `UNAUTHENTICATED`, the service `PERMISSION_DENIED`, the first and third voucher `NOT_FOUND`, the others `FAILED_PRECONDITION` with `VOUCHER_NOT_SAVABLE`, and nothing is saved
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
