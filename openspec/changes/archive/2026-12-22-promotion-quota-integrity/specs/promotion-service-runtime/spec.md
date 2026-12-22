## MODIFIED Requirements

### Requirement: Authorization uses SDK auth with the existing rules

Handlers SHALL authorize with `auth.RequirePrincipal`, `auth.RequireScopes` and `auth.RequireService`, and the per-RPC rule SHALL stay exactly as before this change; the migration SHALL NOT widen any RPC. `CreateVoucher` with scope PLATFORM or unspecified SHALL need the exact scope `admin`. `CreateVoucher` with scope SHOP and `CreateCampaign` SHALL need `admin` or `listing.write`. `Subscribe` and `CreateAdCampaign` SHALL need exactly the scope `listing.write`; a principal holding `admin` without `listing.write` SHALL get `PermissionDenied`. `GetEntitlements` SHALL return the caller's own seller by default; a principal whose type is not `service` SHALL get `PermissionDenied` when `seller_id` names another seller, and a `service` principal MAY read any seller. `ValidateAndReserve` SHALL serve a `service` principal holding `promotion.reserve` with any reservation id; any other authenticated principal SHALL be served only when `reservation_id` starts with `preview:<its own id>:`, with `buyer_id` forced to its own id and no reservation row written (validate-only), and otherwise SHALL get `PermissionDenied`. `CommitReservation`, `ReleaseReservation`, `BindReservation` and the flash hold RPCs SHALL need a principal of type `service` holding the exact scope `promotion.reserve`. A caller with no principal or the anonymous principal SHALL get `Unauthenticated`; a caller without the required scope or type SHALL get `PermissionDenied`.

#### Scenario: Anonymous caller is unauthenticated
- **WHEN** an anonymous principal calls `CreateVoucher` and `ReserveFlashSaleStock`
- **THEN** both calls return `Unauthenticated`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestAnonymousIsUnauthenticated`

#### Scenario: A user holding the service scope is denied
- **WHEN** a principal of type `user` with scope `promotion.reserve` calls `CommitReservation`
- **THEN** the call returns `PermissionDenied`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestUserWithServiceScopeIsDenied`

#### Scenario: A seller cannot create a platform voucher
- **WHEN** a seller with scope `listing.write` creates a voucher with scope PLATFORM
- **THEN** the call returns `PermissionDenied` and no audit event is written
- **VERIFIED BY**: team-promotion `internal/rpc` `TestSellerCannotCreatePlatformVoucher`

#### Scenario: The order service principal is served
- **WHEN** a principal of type `service` with scope `promotion.reserve` calls `ReserveFlashSaleStock`
- **THEN** the call is served and returns the reserve outcome
- **VERIFIED BY**: team-promotion `internal/rpc` `TestOrderServicePrincipalIsServed`

#### Scenario: Public reads need no principal
- **WHEN** a call with no principal reads `GetVoucher`, `ListVouchers`, `GetActiveFlashSale`, `ListActiveCampaigns`, `GetFlashSaleStock`, `ListPlans` and `ListSponsoredSlots`
- **THEN** none of the calls returns `Unauthenticated`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestPublicReadsNeedNoPrincipal`

#### Scenario: A user reserving inside its own preview namespace is served
- **WHEN** a user principal `buyer-1` calls `ValidateAndReserve` with `reservation_id` `preview:buyer-1:abc` and `buyer_id` `someone-else`
- **THEN** the call is served, the response carries the voucher scope, the discount is computed for `buyer-1`, and no hold exists for `preview:buyer-1:abc`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewEchoesScope`, `TestValidateAndReservePreviewWritesNothing`

#### Scenario: A user reserving outside its preview namespace is PermissionDenied
- **WHEN** user principal `buyer-1` calls `ValidateAndReserve` once with `reservation_id` `preview:buyer-2:abc` (another user's namespace) and once with `order-1` (no namespace)
- **THEN** both calls return `PermissionDenied` and no hold exists for either id
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReservePreviewNamespaceDenied`

#### Scenario: A service principal is not bound to the preview namespace
- **WHEN** a service principal with scope `promotion.reserve` calls `ValidateAndReserve` with `reservation_id` `o1` and `buyer_id` `b1`
- **THEN** the call is served with `buyer_id` `b1` honoured and a hold stored under `o1`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveHandlerEchoesScope`

#### Scenario: BindReservation needs a service principal with the reserve scope
- **WHEN** a service principal holding only `listing.read` calls `BindReservation`
- **THEN** the call returns `PermissionDenied` and the hold stays unbound
- **VERIFIED BY**: team-promotion `internal/rpc` `TestBindReservationRequiresServicePrincipal`

#### Scenario: A service principal without the reserve scope is denied
- **WHEN** a service principal holding only `listing.read` calls `ValidateAndReserve` with `reservation_id` `o1`
- **THEN** the call returns `PermissionDenied` and no hold exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestValidateAndReserveServiceWithoutScopeDenied`

#### Scenario: Subscribe needs exactly listing.write
- **WHEN** a principal holding `listing.write`, and another holding only `admin`, each call `Subscribe` with a valid plan id
- **THEN** the first call is served and the second returns `PermissionDenied`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestSubscribeAdminWithoutListingWriteDenied`

#### Scenario: CreateAdCampaign needs exactly listing.write
- **WHEN** a principal holding only `admin` calls `CreateAdCampaign`
- **THEN** the call returns `PermissionDenied` and no audit event and no campaign exists
- **VERIFIED BY**: team-promotion `internal/rpc` `TestCreateAdCampaignAdminWithoutListingWriteDenied`

#### Scenario: Entitlements of another seller need a service principal
- **WHEN** a user `seller-1` reads `GetEntitlements` for `seller-2`, and a service principal reads the same
- **THEN** the user call returns `PermissionDenied`, the service call returns OK, and the user's call with no `seller_id` returns OK for `seller-1`
- **VERIFIED BY**: team-promotion `internal/rpc` `TestSubscribeAndEntitlementsAuthz`
