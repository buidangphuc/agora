## MODIFIED Requirements

### Requirement: The follow feed lists published listings of followed sellers

`seller_listings` SHALL be kept in step with `KAFKA_LISTING_TOPIC` by the `ListingEventHandler`, and `ListFollowedListings` SHALL return from it, for the caller only, the listings of the sellers the caller follows. A `ListingChanged` event whose listing is `PUBLISHED` (created or updated) SHALL upsert the row `(seller_id, listing_id)` with the event's `occurred_at` as `created_at`; the first `created_at` and a single owner per listing SHALL be kept on redelivery and on later updates. A `ListingChanged` with change type `DELETED`, or with any status other than `PUBLISHED`, SHALL remove the row; removing an unknown listing SHALL be a no-op. Any other event type SHALL be ignored with a nil result. An event with no listing id, or a published listing with no seller id, SHALL make the handler return an error (the consumer retries it and then parks it). The feed SHALL be ordered newest first (`created_at` descending, listing id descending on ties) with keyset paging that a new head row does not shift, the caller never sees a seller the caller does not follow, and a caller who follows nobody gets an empty feed with total 0. The behaviour and its tests exist on the branch and are moved, not rewritten, to the new packages.

#### Scenario: Engagement SDK: Published listing appears in the follower's feed
- **WHEN** buyer `buyer` follows seller `seller`, a `ListingChanged` for published listing `l1` of `seller` is consumed, and then one for published listing `lx` of a seller `buyer` does not follow
- **THEN** the feed of `buyer` is `[l1]` after the first event and still `[l1]` after the second
- **VERIFIED BY**: `engagement` `internal/events` `TestPublishedListingAppearsInFeed`

#### Scenario: Engagement SDK: Draft listing is not in the feed
- **WHEN** a `ListingChanged` with status DRAFT for a listing of a followed seller is consumed
- **THEN** the feed of the follower is empty
- **VERIFIED BY**: `engagement` `internal/events` `TestDraftListingIsNotInFeed`

#### Scenario: Engagement SDK: An update keeps the creation order
- **WHEN** `l1` is published at T, `l2` at T+1h, and then an UPDATED `ListingChanged` for `l1` arrives at T+2h
- **THEN** the feed is `[l2, l1]`
- **VERIFIED BY**: `engagement` `internal/events` `TestUpdateKeepsCreatedAtOrdering`

#### Scenario: Engagement SDK: Unpublish and delete remove the listing from the feed
- **WHEN** `l1`, `l2`, `l3` are published, `l1` becomes DRAFT through `ListingChanged`, `l2` becomes REJECTED through `ListingChanged`, then `l3` arrives as `DELETED` with a payload that still says published, and a delete of a never-seen `ghost` is consumed
- **THEN** the feed is `[l3]` after the first two, then empty, and the `ghost` delete returns nil
- **VERIFIED BY**: `engagement` `internal/events` `TestUnpublishAndDeleteRemoveFromFeed`

#### Scenario: Engagement SDK: Redelivery is idempotent
- **WHEN** the same published `ListingChanged` is consumed 3 times, and the same `DELETED` event twice
- **THEN** after the 3 deliveries the feed has one row and total 1, and after the deletes it is empty
- **VERIFIED BY**: `engagement` `internal/events` `TestRedeliveryIsIdempotent`

#### Scenario: Engagement SDK: Other event types are ignored and invalid ones fail
- **WHEN** an envelope of the type `platform.listing.v1.ListingStatusChanged`, which `listing` does not send, for a listing in the feed, bytes that are not an envelope, a `ListingChanged` with an empty listing id, and a published `ListingChanged` with an empty seller id are consumed
- **THEN** the first returns nil and leaves `seller_listings` unchanged, and each of the other three returns an error; the undecodable bytes are wrapped as `consume.Permanent`
- **VERIFIED BY**: `engagement` `internal/events` `TestIgnoredAndMalformedEvents`

#### Scenario: Engagement SDK: The feed lists followed sellers' listings newest first
- **WHEN** a user follows `seller_1` and `seller_2`, three of their listings and one of an unfollowed seller are indexed, and a second user who follows nobody lists the feed
- **THEN** the first user gets the three listings newest first with total 3, never the fourth, and the second user gets an empty list with total 0
- **VERIFIED BY**: `engagement` `internal/store` `TestFollows_FollowedListingsFeed`

#### Scenario: Engagement SDK: Feed order is stable across pages
- **WHEN** listings with equal `created_at` are indexed in an order that differs from both time and id order, the feed is read two rows at a time, and a newer listing is indexed between the pages
- **THEN** the pages follow `created_at` descending then listing id descending, no row is repeated or skipped, and a cursor `garbage` returns `ErrInvalidCursor`
- **VERIFIED BY**: `engagement` `internal/store` `TestFollows_FeedNewestFirstAndPaging`

#### Scenario: Engagement SDK: An upsert keeps the first creation time and a single owner
- **WHEN** a listing is upserted at T, again at T+1h, and then upserted for a second seller
- **THEN** its `created_at` stays T and the listing belongs to the second seller only
- **VERIFIED BY**: `engagement` `internal/store` `TestFollows_UpsertKeepsCreatedAtAndSingleOwner`

#### Scenario: Engagement SDK: The feed is self-scoped and needs the read scope
- **WHEN** user `u2`, who follows nobody, calls `ListFollowedListings` with a request that names `u1`'s page, and a user holding only `engagement:write` calls it
- **THEN** `u2` gets an empty list (the feed is read for the principal, never for a request-supplied id) and the write-only caller gets `PermissionDenied`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListFollowedListingsIsSelfScoped`

#### Scenario: Engagement SDK: A malformed feed cursor is InvalidArgument
- **WHEN** `ListFollowedListings` is called with cursor `garbage`
- **THEN** the call returns `InvalidArgument` with message `invalid cursor`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListFollowedListingsMalformedCursor`
