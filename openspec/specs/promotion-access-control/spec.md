# promotion-access-control Specification

## Purpose
Defines who may preview, hold, commit and release voucher reservations, subscribe to seller plans, create sponsored
ad campaigns and read plan entitlements.

## Requirements

### Requirement: Voucher saga RPCs are service-only

`CommitReservation`, `ReleaseReservation` and `BindReservation` SHALL require a SERVICE principal holding `promotion.reserve`.
`ValidateAndReserve` from such a service SHALL be trusted as-is. From any other authenticated caller it SHALL be a
preview, and a preview SHALL be validate-only (it runs the validation and returns the discount but writes no reservation row and counts toward no quota or per-user limit): `buyer_id` SHALL be forced to the caller's own id, and `reservation_id` SHALL start with `preview:<caller
id>:`, otherwise the call SHALL fail with `permission_denied`. An anonymous caller SHALL receive `unauthenticated`.

#### Scenario: A buyer previews a voucher under their own namespace

- **WHEN** a logged-in buyer calls `ValidateAndReserve` through the gateway with `reservation_id` `preview:<own id>:<code>`
- **THEN** the call succeeds, the discount is computed for that buyer and no `voucher_reservations` row exists for that id
- **VERIFIED BY**: `promotion` `internal/rpc` `TestValidateAndReservePreviewWritesNothing`; `contexts/growth/promotion/internal/rpc/voucher_bind_test.go` `TestValidateAndReservePreviewWritesNothing`

#### Scenario: A buyer cannot hold a reservation outside the preview namespace

- **WHEN** a logged-in buyer calls `ValidateAndReserve` through the gateway with a `reservation_id` that does not start with `preview:<own id>:`
- **THEN** the gateway answers HTTP 403 and no row exists
- **VERIFIED BY**: `promotion` `internal/rpc` `TestValidateAndReservePreviewNamespaceDenied`; `contexts/growth/promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReservePreviewNamespaceDenied`, `contexts/growth/promotion/internal/rpc/voucher_scope_test.go` `TestValidateAndReserveAnonymousUnauthenticated`

#### Scenario: A voucher checkout still completes through the saga

- **WHEN** a buyer places an order with a valid voucher and pays
- **THEN** the order is paid with the voucher discount applied and the voucher redemption is committed
- **VERIFIED BY**: e2e `security/promotion_access.feature` `A voucher checkout still completes through the saga`

#### Scenario: A user or admin token cannot bind a reservation
- **WHEN** a principal of type `user` with scope `promotion.reserve`, and an admin principal, each call `BindReservation` for an existing hold
- **THEN** both calls return `PermissionDenied` and the hold stays unbound
- **VERIFIED BY**: `promotion` `internal/rpc` `TestBindReservationRequiresServicePrincipal`

#### Scenario: An anonymous caller cannot bind a reservation
- **WHEN** a call with no principal invokes `BindReservation`
- **THEN** the call returns `Unauthenticated`
- **VERIFIED BY**: `promotion` `internal/rpc` `TestBindReservationRequiresServicePrincipal`

### Requirement: Plan subscription and sponsored ads need seller rights

`Subscribe` and `CreateAdCampaign` SHALL require `listing.write`. `CreateAdCampaign` SHALL additionally require that
the caller owns the listing, unless the caller is an admin. A bid above `MAX_AD_BID` or a budget above
`MAX_AD_BUDGET` SHALL be rejected with `invalid_argument`. `GetEntitlements` SHALL return a seller's plan
entitlements only to that seller or to a SERVICE principal; any other caller SHALL receive `permission_denied`.

#### Scenario: A buyer cannot subscribe to a seller plan

- **WHEN** a logged-in buyer calls `Subscribe` through the gateway
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/subscription_billing_test.go` `TestSubscribeRequiresSellerScope`

#### Scenario: A seller cannot advertise another seller's listing

- **WHEN** a logged-in seller calls `CreateAdCampaign` through the gateway for a listing owned by another seller
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `contexts/growth/promotion/internal/sponsored/sponsored_serving_test.go` `TestCreateAdCampaignForeignListingDenied`, `contexts/growth/promotion/internal/rpc/promotion_admin_scope_test.go` `TestCreateAdCampaignBareAdminTakesSellerPath`

#### Scenario: An oversized ad bid is rejected

- **WHEN** a logged-in seller calls `CreateAdCampaign` for their own listing with a bid above the configured maximum
- **THEN** the gateway answers HTTP 400
- **VERIFIED BY**: `contexts/growth/promotion/internal/sponsored/sponsored_test.go` `TestCreateAdCampaignCaps`

#### Scenario: A seller cannot read another seller's entitlements

- **WHEN** a logged-in seller calls `GetEntitlements` through the gateway for another seller's id
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/authz_test.go` `TestSubscribeAndEntitlementsAuthz`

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
