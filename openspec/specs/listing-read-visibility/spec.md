# listing-read-visibility Specification

## Purpose
Defines who can see draft and rejected listings, in listing reads and in search, so that unpublished items are
private to their seller.

## Requirements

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

### Requirement: Search returns published listings unless the seller asks for their own drafts

`SearchListings` and `Suggest` SHALL return only published listings by default, and hits, totals and facets SHALL
agree. A search for drafts SHALL be allowed only for a user whose `seller_id` filter is their own id. Otherwise it
SHALL answer `permission_denied`, or `unauthenticated` for an anonymous caller. Saved-search RPCs SHALL require an
authenticated user.

#### Scenario: Search hides drafts by default

- **WHEN** a seller creates a draft listing with a unique title and an anonymous client searches for that title
- **THEN** the search returns no hit for the draft

#### Scenario: A user cannot search another seller's drafts

- **WHEN** a logged-in buyer searches with status draft and another seller's `seller_id`
- **THEN** the gateway answers HTTP 403
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/visibility_handler_test.go` `TestSearchListings_VisibilityPolicy`

#### Scenario: Saved searches require a signed-in user

- **WHEN** an anonymous client calls `SaveSearch` through the gateway
- **THEN** the gateway answers HTTP 401
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/saved_search_auth_test.go` `TestSavedSearchCallerIdentity_Matrix`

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

### Requirement: Listings are listed newest first

`ListListings` SHALL order listings by creation time, newest first, and by id, descending, when the times are equal. Its cursor
SHALL be opaque and carry the creation time at microsecond precision and the id of the last listing of the page. A cursor that
is not of that form SHALL return `InvalidArgument`.

#### Scenario: The newest listing comes first
- **WHEN** three listings are created one after the other and their ids sort in another order
- **THEN** the list starts with the newest and ends with the oldest
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/listing_newest_first_test.go` `TestListReturnsNewestFirst`

#### Scenario: Equal creation times page without gaps or repeats
- **WHEN** listings that share a creation time, and others one microsecond apart, are paged two at a time
- **THEN** every listing is returned exactly once, in the specified order
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/listing_newest_first_test.go` `TestListPagesThroughEqualCreationTimes`

#### Scenario: A malformed list cursor is refused
- **WHEN** a client calls `ListListings` with a listing id, a time without an id or random text as cursor
- **THEN** the call returns `InvalidArgument`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/listing_newest_first_test.go` `TestListRefusesMalformedCursor`, `contexts/catalog/listing/internal/rpc/listing_batch_test.go` `TestListListingsMalformedCursor`

#### Scenario: The list is served by an index
- **WHEN** the migrations have run
- **THEN** `listings` has an index on `(status, created_at DESC, id DESC)`
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/migrations_pg_test.go` `TestNewestFirstIndexExists`
