# storefront-customisation Specification

## Purpose
Defines which listings a shop can feature: how many, whose, and in which order.

## Requirements

### Requirement: Featured products are checked against the listings of the shop owner

`SetFeaturedListings` SHALL accept only featured listing ids that are each non-empty, unique, and the id of an existing listing whose owner is the owner of the shop, using one batched lookup; it SHALL keep the given order. The number SHALL follow the plan of the owner, and SHALL be at most 6 where no plan source is configured. A foreign listing id and an unknown id SHALL produce the same INVALID_ARGUMENT response, and nothing SHALL be stored.

#### Scenario: Six owned listings are saved in the given order
- **WHEN** a seller owning listings A..F sets [C, A, F, B, E, D]
- **THEN** the ids are stored in that order
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetSixFeaturedSavedInOrder`

#### Scenario: A seventh featured listing is rejected
- **WHEN** no plan source is configured and a seller sets 7 owned listings
- **THEN** the call is refused and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetSevenFeaturedRejected`

#### Scenario: A listing owned by another seller is rejected
- **WHEN** a seller sets a list that holds a listing of another seller
- **THEN** the call returns INVALID_ARGUMENT and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetFeaturedForeignAndUnknownSameError`

#### Scenario: Unknown and foreign listing ids give the same answer
- **WHEN** a seller sets an id that does not exist, then an id of another seller
- **THEN** both calls fail with the same error and message
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetFeaturedForeignAndUnknownSameError`

#### Scenario: Duplicate or empty featured ids are rejected
- **WHEN** a seller sets [A, A], then [A, ""]
- **THEN** each call is refused and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetFeaturedDuplicateOrEmptyRejected`

#### Scenario: Featured lookup uses one batched read
- **WHEN** a seller sets 6 featured listings
- **THEN** exactly 1 listing read is made
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetFeaturedSingleBatchedLookup`

#### Scenario: Lookup failure stores nothing
- **WHEN** the listing read fails with a database error
- **THEN** the call fails with an error that is not INVALID_ARGUMENT and nothing is stored
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/featured_test.go` `TestSetFeaturedLookupErrorStoresNothing`
