## MODIFIED Requirements

### Requirement: Mixed promotion RPCs separate staff from sellers

`CreateVoucher` with `VOUCHER_SCOPE_SHOP` SHALL need `listing.write`, whatever staff permission the caller holds; `seller_id` SHALL be the caller, and WHEN the caller also holds `voucher.edit`, THE SYSTEM SHALL write `voucher.admin_create` first. `CreateCampaign` SHALL take the staff branch (no ownership check, the `idempotency_key` rule, the audit event first) with `campaign.edit`, and otherwise the seller branch with `listing.write`. `CreateAdCampaign` SHALL have no staff branch. Any other caller SHALL receive `permission_denied`.

#### Scenario: Staff promotion: A voucher member has no shop
- **WHEN** a voucher member without `listing.write` calls `CreateVoucher` with SHOP scope
- **THEN** it fails with `permission_denied` and no voucher exists
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestAShopVoucherNeedsSellerRights`

#### Scenario: Staff promotion: A voucher member runs no campaign
- **WHEN** a voucher member calls `CreateCampaign`
- **THEN** it fails with `permission_denied`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestVoucherEditOpensNoCampaign`

#### Scenario: Staff promotion: Old scopes take the seller path
- **WHEN** a token with `admin`, `promotion.admin` and `listing.write` but without `campaign.edit` calls `CreateCampaign` for the listing of another seller
- **THEN** it fails with `permission_denied`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestOldAdminScopesTakeTheSellerPathOfCampaigns`

#### Scenario: Staff promotion: Ads are unchanged
- **WHEN** the owner of the marketplace and a member with only `voucher.edit` and `campaign.edit` call `CreateAdCampaign` for the listing of a seller
- **THEN** both fail with `permission_denied` and no audit event is written
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestNoStaffPermissionOpensAds`
