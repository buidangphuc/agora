## REMOVED Requirements

### Requirement: Promotion admin-only RPCs require admin and promotion.admin

**Reason**: Replaced by "Platform vouchers and campaigns ask for a staff permission".

**Migration**: The owner holds the new permissions; no caller needs both old scopes for these RPCs.

### Requirement: Mixed promotion RPCs take the admin path only with promotion.admin

**Reason**: Replaced by "Mixed promotion RPCs separate staff from sellers".

**Migration**: `CreateAdCampaign` keeps its rule in the new requirement.

## ADDED Requirements

### Requirement: Platform vouchers and campaigns ask for a staff permission

`promotion` SHALL serve `CreateVoucher` with `VOUCHER_SCOPE_PLATFORM` or `VOUCHER_SCOPE_UNSPECIFIED`, `UpdateVoucher`, `DeactivateVoucher` and `DeleteVoucher` only to a user principal with `voucher.edit`, `ListCampaigns` only with `campaign.view`, and `UpdateCampaign` and `CancelCampaign` only with `campaign.edit`. Any other authenticated caller, also one with `admin` and `promotion.admin` but without the permission, SHALL receive `permission_denied`; the call SHALL change nothing and write no audit event. An anonymous caller SHALL receive `unauthenticated`. Every mutation of this list SHALL write its audit event first.

#### Scenario: Staff promotion: Every RPC and every caller
- **WHEN** a voucher team, a campaign team, the owner, a seller, a buyer, a token with `admin` and `promotion.admin` only, a service and a visitor call each voucher and campaign RPC
- **THEN** each RPC serves exactly the callers of the table in `plans/core-entities/staff.md`, section 6, and the others get `permission_denied` or `unauthenticated`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestEveryPromotionRPCByCaller`

#### Scenario: Staff promotion: Every staff change is audited
- **WHEN** the voucher team and the campaign team make each change they may make
- **THEN** the audit writer was called once before each change with the id of the member
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestEveryStaffMutationIsAudited`

#### Scenario: Staff promotion: A refused call leaves no trace
- **WHEN** a campaign team calls `DeactivateVoucher` and a voucher team calls `CancelCampaign`
- **THEN** both fail with `permission_denied`, voucher and campaign are unchanged and nothing is audited
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestARefusedStaffCallChangesAndAuditsNothing`

### Requirement: Mixed promotion RPCs separate staff from sellers

`CreateVoucher` with `VOUCHER_SCOPE_SHOP` SHALL need `listing.write`, whatever staff permission the caller holds; `seller_id` SHALL be the caller, and WHEN the caller also holds `voucher.edit`, THE SYSTEM SHALL write `voucher.admin_create` first. `CreateCampaign` SHALL take the staff branch (no ownership check, the `idempotency_key` rule, the audit event first) with `campaign.edit`, and otherwise the seller branch with `listing.write`. `CreateAdCampaign` SHALL take its admin branch only with `promotion.admin`, as before. Any other caller SHALL receive `permission_denied`.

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
- **WHEN** a token with `promotion.admin` and one with only `voucher.edit` and `campaign.edit` call `CreateAdCampaign` for the listing of a seller
- **THEN** the first succeeds with an audit event and the second fails with `permission_denied`
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/staff_permission_test.go` `TestAdCampaignsKeepTheOldScope`
