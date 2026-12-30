# moderation-staff-access Specification

## Purpose
Who of the staff reads and decides on listings, reports and reviews, and that only the seller edits a listing.

## Requirements

### Requirement: Listings have two moderation rights

`listing` SHALL ask a principal of type user for `moderation.view` in `ListModerationQueue` and for `moderation.decide` in `ModerateListing`. The scope `admin` alone SHALL open neither, and a service SHALL open neither, also with a permission name in its token. A listing that is not published, with its reason, note and screen flags, SHALL be readable by its owner without the flags, by a user with `moderation.view` and by a service with `listing.read`; for others it SHALL stay `NOT_FOUND`. `ListListings` with another status than published SHALL need `moderation.view` or a service. `ModerateListing` SHALL write its audit entry first for every caller.

#### Scenario: Moderation rights: One permission each
- **WHEN** a visitor, a seller, a token with `admin` only, a service with both names, and members with exactly one permission call the two RPCs
- **THEN** only the holder of the permission of the RPC gets an answer, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/staff_access_test.go` `TestEachModerationCallNeedsItsPermission`

#### Scenario: Moderation rights: Who reads a listing that is not on sale
- **WHEN** a draft, a held and a banned listing are read with `GetListing`, `BatchGetListings` and `ListListings` by a stranger, a token with `admin` only, members with `report.view` and with `moderation.view`, the owner and a service
- **THEN** only the member with `moderation.view` and the service see it with the flags, the owner sees it without them, and the others do not see it
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/staff_access_test.go` `TestOnlyModeratorsReadAListingThatIsNotOnSale`

#### Scenario: Moderation rights: Audited
- **WHEN** a member with `moderation.decide` approves, rejects and bans, and again while `audit` is down
- **THEN** the first three write one entry `listing.moderate` each with the id of the member before the change, and the others are `UNAVAILABLE` and change nothing
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/staff_access_test.go` `TestStaffModerationIsAuditedFirst`

### Requirement: Only the owner edits or deletes a listing

`UpdateListing` and `DeleteListing` SHALL need `listing.write` and SHALL change only a listing of the caller, for every caller. Neither the scope `admin` nor a staff permission SHALL open the listing of somebody else. An account with `admin` SHALL follow the rules of a seller on its own listings: status, screen, locks and stock. Neither call SHALL write an audit entry.

#### Scenario: Owner only: An admin is a stranger
- **WHEN** a token with `admin`, `listing.write` and every staff permission sends an update, a stock delta and a delete for the listing of a seller
- **THEN** each fails with `PERMISSION_DENIED`, the listing is unchanged, and no audit entry and no event is written
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/owner_only_test.go` `TestAnAdminCannotEditOrDeleteTheListingOfASeller`

#### Scenario: Owner only: The own listing of an admin
- **WHEN** an account with `admin` edits its own published listing with a prohibited word, and edits its own banned listing
- **THEN** the first waits for review and the second is refused, as for a seller
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/owner_only_test.go` `TestAnAdminFollowsTheSellerRulesOnTheOwnListing`

#### Scenario: Owner only: End to end
- **WHEN** the owner of the marketplace sends an update and a delete for the listing of a seller through the gateway
- **THEN** both answer HTTP 403, the listing is unchanged and the audit log holds no entry for it
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/listing_admin_audit.feature` `Owner only: An admin cannot edit or delete the listing of a seller`

### Requirement: Reports and reviews have two rights each

`engagement` SHALL ask a principal of type user for `report.view` in `ListReports`, `report.decide` in `ResolveReport`, `review.view` in `ListHiddenReviews` and `review.hide` in `HideReview` and `UnhideReview`. The scope `admin` alone SHALL open none of them, and a service SHALL open none of them. No report or review permission SHALL open a dispute call. The three calls that change something SHALL write their audit entry first for every caller.

#### Scenario: Report and review rights: One permission each
- **WHEN** a visitor, a buyer, a token with `admin` only, a service with all four names, and members with exactly one permission call the five RPCs
- **THEN** only the holder of the permission of the RPC gets an answer, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/staff_access_test.go` `TestEachReportAndReviewCallNeedsItsPermission`

#### Scenario: Report and review rights: Audited
- **WHEN** a member closes a report, hides a review and shows it again, and again while `audit` is down
- **THEN** the first three write one entry each with the id of the member before the change, and the others are `UNAVAILABLE` and change nothing
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/staff_access_test.go` `TestStaffReportAndReviewCallsAreAuditedFirst`

#### Scenario: Report and review rights: Disputes stay with the owner
- **WHEN** a member with all six moderation permissions calls `ListDisputes`, `ResolveDispute` and `GetDispute` of others
- **THEN** each is refused as for a buyer
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/staff_access_test.go` `TestModeratorsDoNotOpenDisputes`

### Requirement: The moderation team works end to end

A group with the six permissions SHALL be enough to work the listing queue, the reports and the reviews in the admin app, and SHALL open nothing else.

#### Scenario: Moderation team: Works a report
- **WHEN** a member of the group signs in, finds a flagged listing in the queue and approves it, bans a reported listing from the report page and closes the report
- **THEN** the first listing is on sale, the second is gone for visitors, the report is closed, and the audit log names the member for each decision
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/moderation_team.feature` `Moderation team: Works a report`

#### Scenario: Moderation team: Another team is refused
- **WHEN** a member of a voucher group opens the three pages and calls `ListModerationQueue`, `ListReports` and `HideReview`
- **THEN** each page says "Không có quyền" and each call answers HTTP 403
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/moderation_team.feature` `Moderation team: Another team is refused`

### Requirement: The catalogue holds the six permissions

The permission catalogue SHALL hold the six names in the area `moderation`, each that acts with its view. The owner SHALL hold all of them through the catalogue. No service scope SHALL have one of these names.

#### Scenario: Six permissions: Three places agree
- **WHEN** the catalogue file, the Go constants and the list of the admin app are compared
- **THEN** they are equal, none is missing or extra, and a new token of the owner holds the six names
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`; `apps/admin/src/domain/staffPermissions.contract.test.ts` `the labels cover the contract file`; `contexts/identity/identity/internal/authz/staff_scopes_test.go` `TestTheOwnerHoldsTheWholeCatalogue`
