## MODIFIED Requirements

### Requirement: Seller lists own shop vouchers

The "Voucher của shop" tab SHALL list only the caller's shop-scope vouchers of every state, fetched through
`VoucherService.ListMyShopVouchers` one cursor page (default 20) at a time, each row showing code, discount, used/quota
and a state label derived from `active`, `starts_at`, `ends_at`, `used` and `quota` as `typed-app-values` states.

#### Scenario: Vouchers of every state are listed with used and quota
- **WHEN** a seller who owns one active, one scheduled, one ended and one deactivated shop voucher opens the tab
- **THEN** four rows are shown with the labels Đang chạy, Chưa bắt đầu, Đã kết thúc and Đã ngừng and each row shows `used/quota`
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `Vouchers of every state are listed with used and quota: labels active/scheduled/ended/deactivated`, `contexts/growth/promotion/internal/store/voucher_seller_test.go` `TestListMyShopVouchersStore_SellerSeesOwnVouchersOfEveryState`

#### Scenario: Other sellers' vouchers are never shown
- **WHEN** seller A opens the tab while seller B owns a shop voucher and a platform voucher exists
- **THEN** no row for seller B's or the platform voucher is shown
- **VERIFIED BY**: `apps/seller/src/lib/gateway/promotion.test.ts` `Other sellers' vouchers are never shown: only the caller-scoped RPC with paging and no seller id`

#### Scenario: Empty list shows an empty state
- **WHEN** a seller with no shop vouchers opens the tab
- **THEN** an empty state with a "Tạo voucher" call to action is shown and no error is shown
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `Empty list shows an empty state: vouchers`

#### Scenario: Paging boundary at 21 vouchers
- **WHEN** a seller with 21 shop vouchers opens the tab
- **THEN** 20 rows are shown with a next-page control, and the next page shows 1 row
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/voucher_seller_test.go` `TestListMyShopVouchersStore_SecondPageHoldsTheTwentyFirst`, `apps/seller/src/app/seller/marketing/page.test.tsx` `Paging boundary at 21 vouchers: 20 rows with a next link, then 1 row without one`

#### Scenario: Principal without listing.write gets no vouchers
- **WHEN** a principal without scope `listing.write` requests the voucher tab data
- **THEN** access is denied and `ListMyShopVouchers` is not called
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `does not call ListMyShopVouchers without listing.write`

#### Scenario: Unknown cursor shows the retry state
- **WHEN** a seller opens the tab with a malformed `cursor` in the URL and the RPC answers INVALID_ARGUMENT
- **THEN** the retry state is shown and no rows are shown
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `shows the retry state for a malformed cursor`

### Requirement: Seller creates a shop voucher

The tab SHALL offer a create form that calls `VoucherService.CreateVoucher` with scope SHOP and never sends a seller id,
and SHALL show the new voucher in the list after success.

#### Scenario: Valid voucher is created and listed
- **WHEN** a seller submits code `GIAM10`, PERCENT 10, quota 100 and a window starting tomorrow
- **THEN** `CreateVoucher` is called once with scope SHOP and no seller id, and a row `GIAM10` with label Chưa bắt đầu appears in the list within 2 s

#### Scenario: Empty code is rejected before any call
- **WHEN** a seller submits the form with an empty code
- **THEN** an inline error "Vui lòng nhập mã voucher" is shown and no RPC is called
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/ShopVoucherForm.test.tsx` `rejects an empty code before any call`

#### Scenario: Window ending before it starts is rejected
- **WHEN** a seller submits an end time earlier than the start time
- **THEN** an inline error is shown and no RPC is called
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/ShopVoucherForm.test.tsx` `rejects an end before the start before any call`

#### Scenario: Duplicate code shows the server error
- **WHEN** a seller submits a code that already exists and the RPC answers ALREADY_EXISTS
- **THEN** an error "Mã voucher đã tồn tại" is shown, the form keeps its values and the list is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Duplicate code shows the server error: ALREADY_EXISTS answers Mã voucher đã tồn tại`

#### Scenario: Seller without listing.write cannot submit
- **WHEN** a principal without scope `listing.write` posts the create-voucher server action
- **THEN** the action answers a denied result and `CreateVoucher` is not called
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `marketing actions answer denied without listing.write`

### Requirement: Seller deactivates own shop voucher

Each non-deactivated row SHALL offer "Tắt voucher" that, after confirmation, calls `VoucherService.DeactivateMyShopVoucher`
with only the voucher id and then shows the row as Đã ngừng.

#### Scenario: Deactivating an active voucher
- **WHEN** a seller confirms "Tắt voucher" on an active voucher
- **THEN** the row shows Đã ngừng within 2 s and a buyer cannot apply that code at checkout preview
- **VERIFIED BY**: `contexts/growth/promotion/internal/voucher/voucher_seller_test.go` `TestDeactivateMyShopVoucher_SellerDeactivatesTheirVoucher`, `contexts/growth/promotion/internal/store/voucher_admin_test.go` `TestPostgresVoucherDeactivate_V1`

#### Scenario: Cancelling the confirmation changes nothing
- **WHEN** a seller opens the confirmation and chooses "Huỷ bỏ"
- **THEN** no RPC is called and the row state is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/marketing/VoucherTab.test.tsx` `cancelling the deactivate confirmation calls nothing`

#### Scenario: Deactivating twice is accepted
- **WHEN** a seller deactivates a voucher that is already deactivated, for example from a stale tab
- **THEN** the row shows Đã ngừng and no error is shown
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `deactivating an already deactivated voucher is accepted`

#### Scenario: Another seller's voucher id is denied
- **WHEN** a seller posts the deactivate action with a voucher id owned by another seller
- **THEN** the RPC answers PERMISSION_DENIED, the message "Không có quyền hoặc voucher không tồn tại" is shown, and the voucher stays active
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Another seller's voucher id is denied: message shown and nothing revalidated`; `contexts/growth/promotion/internal/rpc/voucher_seller_test.go` `TestDeactivateMyShopVoucherNotOwner_DeactivatingAnotherSellersVoucherIsDeniedLikeAnUnknownId`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`
