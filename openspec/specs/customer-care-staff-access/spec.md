# customer-care-staff-access Specification

## Purpose
Who of the staff reads and decides disputes, and how the disputes of one user are listed.

## Requirements

### Requirement: Disputes have two staff rights

`engagement` SHALL ask a principal of type user for `dispute.view` in `ListDisputes` and for `dispute.decide` in `ResolveDispute`. The scope `admin` alone SHALL open neither, and a service SHALL open neither, also with a permission name in its token.

#### Scenario: Dispute rights: One permission each
- **WHEN** a visitor, a buyer, a token with `admin` only, a service with both names, and members with exactly one permission call the two RPCs
- **THEN** only the holder of the permission of the RPC gets an answer, the visitor gets `UNAUTHENTICATED` and all others `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/customer_care_test.go` `TestEachDisputeStaffCallNeedsItsPermission`

#### Scenario: Dispute rights: Audited
- **WHEN** a member with `dispute.decide` investigates, resolves and rejects, and again while `audit` is down
- **THEN** the first three write one entry `dispute.resolve` each with the id of the member before the change, and the others are `UNAVAILABLE` and change nothing
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/customer_care_test.go` `TestStaffDisputeDecisionsAreAuditedFirst`

### Requirement: Parties and staff read a dispute

`GetDispute` and `ListOrderDisputes` SHALL answer a party of the dispute or of the order who holds `engagement:read`, and a user with `dispute.view`, with or without `engagement:read`. The scope `admin` alone SHALL open neither. Every other caller SHALL get the answer of a stranger: `NOT_FOUND` for `GetDispute`, `PERMISSION_DENIED` for `ListOrderDisputes`.

#### Scenario: Dispute reads: Staff without the engagement scope
- **WHEN** a member who holds only `dispute.view` calls both RPCs for a dispute of others while `order` is down
- **THEN** both return the dispute and `order` receives no call
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/customer_care_test.go` `TestStaffReadDisputesWithTheViewPermissionAlone`

#### Scenario: Dispute reads: The scope admin opens nothing
- **WHEN** a token with `admin`, a member with `dispute.decide` only and a service with `dispute.view` read a dispute of others
- **THEN** each gets the answer of a stranger
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/customer_care_test.go` `TestOthersReadNoDisputeOfOthers`

### Requirement: Disputes are listed by user

`ListDisputes` with a `user_id` SHALL return only the disputes whose claimant or defendant is that user, filtered by `status` when it is specified and of every status when it is not, newest first with a cursor and the page limits of the unfiltered list. An empty `user_id` SHALL mean everybody.

#### Scenario: Dispute user filter: Both sides of a dispute
- **WHEN** a member lists with the id of a user who is claimant of one dispute and defendant of another
- **THEN** both are returned, newest first, and no dispute of others
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/customer_care_test.go` `TestListDisputesOfOneUser`

#### Scenario: Dispute user filter: Status and pages
- **WHEN** the list of one user is read with and without a status, page by page
- **THEN** every matching dispute appears once in creation order, and the query uses the indexes of claimant and defendant
- **VERIFIED BY**: `contexts/community/engagement/internal/store/pgtest_dispute_user_test.go` `TestListDisputesByUserPagesNewestFirst`; `contexts/community/engagement/internal/store/pgtest_dispute_user_test.go` `TestListDisputesByUserUsesThePartyIndexes`

### Requirement: The catalogue holds the two dispute permissions

The permission catalogue SHALL hold `dispute.view` and `dispute.decide` in the area `support`, `dispute.decide` sensitive and with `dispute.view` as its view. The owner SHALL hold both through the catalogue.

#### Scenario: Dispute permissions: Contract and constants agree
- **WHEN** the catalogue file and the Go constants are compared
- **THEN** they are equal and none is missing or extra
- **VERIFIED BY**: `packages/go/pkg/staffperm/catalogue_test.go` `TestCatalogueEqualsTheContractFile`
