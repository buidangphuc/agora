## MODIFIED Requirements

### Requirement: Unpublished listings are private to their owner

`GetListing` SHALL answer `not_found` for a draft or rejected listing unless the caller is its owner, a user with `moderation.view`, or a
service holding `listing.read`. `ListListings` SHALL return published listings when no status is given. A request
for draft or rejected listings SHALL require `moderation.view` or a service, and anyone else SHALL get `permission_denied`.

#### Scenario: A stranger cannot read a draft

- **WHEN** a buyer calls `GetListing` through the gateway for another seller's draft listing
- **THEN** the gateway answers HTTP 404
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_visibility_test.go` `TestGetListingVisibility`

#### Scenario: The owner can read their draft

- **WHEN** the seller who owns a draft listing calls `GetListing` for it through the gateway
- **THEN** the listing is returned with status draft

#### Scenario: Listing without a status returns only published listings

- **WHEN** an anonymous client calls `ListListings` through the gateway without a status filter
- **THEN** every returned listing has status published
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/pagination_test.go` `TestListByStatusExcludesOtherStatuses`, `contexts/catalog/listing/internal/rpc/listing_visibility_test.go` `TestListListingsVisibility`

### Requirement: Listing cards are read in one batch

`BatchGetListings` SHALL require the scope `listing.read`, as `GetListing` does, and SHALL be forwarded by the gateway for
anonymous callers. It SHALL accept at most 100 ids, repeats included, and SHALL answer `InvalidArgument` for more, before any
query. It SHALL return the listings in the order of the request, a repeated id once at its first place. An unknown id and a
listing that `GetListing` hides from the caller SHALL be left out without an error and without a difference between the two.
Each listing SHALL carry the fields that `GetListing` gives the same caller, except `description`, which SHALL be empty.

#### Scenario: A batch read keeps the order and leaves out hidden listings
- **WHEN** an anonymous caller asks for a published listing, another seller's draft, an unknown id, a rejected listing and a second published listing
- **THEN** the answer holds the two published listings in the order of the request, and nothing about the other three
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_batch_test.go` `TestBatchGetListingsKeepsOrderAndOmitsHidden`

#### Scenario: The owner gets their own draft in a batch read
- **WHEN** a seller asks for their own rejected listing and another seller's draft
- **THEN** the answer holds their own listing with its moderation reason and note and without screen flags, and not the other draft; a user with `moderation.view` and a service get both
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_batch_test.go` `TestBatchGetListingsOwnerAndStaff`

#### Scenario: A batch read is bounded
- **WHEN** a caller sends 100 ids, then 101 ids, then no id
- **THEN** the first call succeeds, the second returns `InvalidArgument` without a query, and the third returns an empty answer without a query
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_batch_test.go` `TestBatchGetListingsBounds`

#### Scenario: A repeated id comes back once and without its description
- **WHEN** a caller sends the same id twice and an empty id
- **THEN** the answer holds the listing once, with its variants and an empty `description`
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_batch_test.go` `TestBatchGetListingsRepeatedIDAndDescription`

#### Scenario: A guest reads cards through the gateway
- **WHEN** an anonymous client calls `BatchGetListings` through the gateway
- **THEN** the request reaches `listing` unchanged with the public scopes, and its answer is returned
- **VERIFIED BY**: `edge/gateway/internal/edge/listing_batch_test.go` `TestBatchGetListingsIsForwardedForGuests`
