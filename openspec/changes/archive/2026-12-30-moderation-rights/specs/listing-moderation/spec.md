## ADDED Requirements

### Requirement: An edit never overwrites a newer status

`UpdateListing` SHALL apply only if the listing's status and `updated_at` are unchanged since the service loaded it. Otherwise it SHALL return `FAILED_PRECONDITION`, leave the listing unchanged and write no `ListingChanged` event.

#### Scenario: Moderation: An owner edit that races a ban or a hold keeps the locked status
- **GIVEN** an owner edit has loaded a `published` listing and is screening it
- **WHEN** the listing is banned, and in a second case held with all listings of its seller, before the edit is stored
- **THEN** the edit is rejected with `FailedPrecondition`, the stored status stays `banned` or `held`, and no `ListingChanged` with status published is written for the edit
- **VERIFIED BY**: `contexts/catalog/listing/internal/store/listing_moderation_pg_test.go` `TestOwnerUpdateRacingABanOrASellerHoldKeepsTheLockedStatus_Postgres`

## REMOVED Requirements

### Requirement: An admin edit never overwrites a newer status
**Reason**: There is no admin path of `UpdateListing` any more.
**Migration**: See "An edit never overwrites a newer status".

## MODIFIED Requirements

### Requirement: Admin moderates a listing

`ListingService.ModerateListing` SHALL require a user with the staff permission `moderation.decide`, which the scope `admin` does not replace, validate the request (`INVALID_ARGUMENT`), load the listing (`NOT_FOUND`), check the transition, write one `audit` event `listing.moderate` before changing anything, then update the status and `moderation` fields and enqueue `ListingChanged(UPDATED)` in one transaction that applies only if the listing's status and `updated_at` are unchanged since the load; otherwise it SHALL return `FAILED_PRECONDITION` and change nothing. The `ListingChanged` payload SHALL carry `moderation.reason` and `decided_at` but never the note or the screen flags. `APPROVE` SHALL be allowed only from `PENDING_REVIEW`; it leads to `PUBLISHED`, or, WHILE the seller may not sell, to `HELD` with the prior status `published` and the reason that blocks, decided under the lock of the seller. `REJECT` and `BAN` SHALL be allowed from `PENDING_REVIEW`, `PUBLISHED` or `HELD` (the prior status is cleared, so the listing never returns) and SHALL require a `reason` of the enum `ModerationReason`: `PROHIBITED_ITEM`, `COUNTERFEIT`, `SCAM`, `MISLEADING`, `INAPPROPRIATE`, `DUPLICATE` or `OTHER`. `SELLER_ENFORCEMENT` and `SHOP_NOT_ACTIVE` are set by the server only: a request that gives one of them, or a value outside the enum, SHALL return `INVALID_ARGUMENT`. Every other source status and decision (`DRAFT`, `REJECTED`, `BANNED`, and `APPROVE` of `HELD`) SHALL return `FAILED_PRECONDITION`. A `note` longer than 500 characters SHALL return `INVALID_ARGUMENT`. The audit event SHALL carry `actor_id` = the moderator's verified principal id, `target_type` `listing`, `target_id` the listing id and metadata `seller_id`, `decision`, `reason_code`, `note`, `from_status`, `to_status`. An audit failure or timeout SHALL return `UNAVAILABLE` and change nothing. `UPSTREAM_AUDIT_ADDR` is required in every `ENV`, so there is no unset-upstream mode.

#### Scenario: Moderation: Approve publishes a pending listing
- **WHEN** a moderator calls ModerateListing with `APPROVE` on a `pending_review` listing
- **THEN** the response listing has status `published`, `moderation.decided_at` is set, and one `ListingChanged(UPDATED)` outbox row carries status `published`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateApprovePublishes`

#### Scenario: Moderation: Reject records reason and note for the seller
- **WHEN** a moderator calls ModerateListing with `REJECT`, reason code `counterfeit` and note `Fake logo` on a `pending_review` listing
- **THEN** the stored status is `rejected`, `moderation.reason` is `COUNTERFEIT`, `moderation.note` is `Fake logo`, and one `ListingChanged(UPDATED)` outbox row carries status `rejected`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateRejectRecordsReason`

#### Scenario: Moderation: Ban takes down a published listing
- **WHEN** a moderator calls ModerateListing with `BAN` and reason code `prohibited_item` on a `published` listing
- **THEN** the stored status is `banned` and one `ListingChanged(UPDATED)` outbox row carries status `banned`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateBanPublished`

#### Scenario: Moderation: Reject of a published listing from a report
- **WHEN** a moderator calls ModerateListing with `REJECT` and reason code `misleading` on a `published` listing
- **THEN** the stored status is `rejected` and an anonymous GetListing returns `NotFound`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateRejectPublished`

#### Scenario: Moderation: Audit event is written first
- **WHEN** a moderator calls ModerateListing and the audit write is recorded by a fake writer
- **THEN** the fake receives one `listing.moderate` call before the transaction starts, with the stored owner id as `seller_id` and `from_status` `pending_review`, `to_status` `rejected`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateAuditPrecedesChange`

#### Scenario: Moderation: Audit down refuses the decision
- **WHEN** `audit` returns an error, and in a second case a deadline-exceeded, while a moderator calls ModerateListing
- **THEN** each case returns `Unavailable`, the stored status is unchanged and no outbox row is written
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingAuditDownUnavailableNoChange`

#### Scenario: Moderation: No audit upstream configured
- **WHEN** settings load with `ENV=local` and `UPSTREAM_AUDIT_ADDR` unset (everything else valid)
- **THEN** `Load` returns an error naming `UPSTREAM_AUDIT_ADDR`, so the service never starts without an audit upstream and no moderation can run unaudited
- **VERIFIED BY**: `listing` `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`

#### Scenario: Moderation: Approve of a held listing is refused
- **WHEN** a moderator calls ModerateListing with `APPROVE` on a `held` listing
- **THEN** the RPC returns `FailedPrecondition`, the stored status stays `held` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateHeldFailedPreconditionNoAudit`

#### Scenario: Moderation: Approve of a rejected listing is refused
- **WHEN** a moderator calls ModerateListing with `APPROVE` on a `rejected` listing
- **THEN** the RPC returns `FailedPrecondition` and the stored status stays `rejected`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateApproveRejectedFailedPrecondition`

#### Scenario: Moderation: Approve of a banned listing is refused
- **WHEN** a moderator calls ModerateListing with `APPROVE` on a `banned` listing
- **THEN** the RPC returns `FailedPrecondition` and the stored status stays `banned`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateApproveBannedFailedPrecondition`

#### Scenario: Moderation: Concurrent decision applies once
- **WHEN** two moderators call ModerateListing on the same `pending_review` listing, one `APPROVE` and one `REJECT`, and both pass the transition check before either transaction runs
- **THEN** exactly one call succeeds, the other returns `FailedPrecondition`, the stored status is the winner's `to_status` and exactly 1 `ListingChanged(UPDATED)` outbox row is written
- **VERIFIED BY**: `listing` `internal/store` `TestModerateTxConditionalOnLoadedStatus`

#### Scenario: Moderation: Seller edit between check and decision is refused
- **WHEN** the seller's UpdateListing commits after a moderator's ModerateListing loaded the listing and before its `ModerateTx` runs
- **THEN** the moderator call returns `FailedPrecondition`, the stored status is `pending_review` and no moderation outbox row is written
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateStaleLoadFailedPrecondition`

#### Scenario: Moderation: ListingChanged carries no note or flags
- **WHEN** a moderator rejects a `pending_review` listing with the keyword flag `replica` using the reason `COUNTERFEIT` and note `Fake logo`
- **THEN** the `ListingChanged(UPDATED)` outbox payload has `moderation.reason` `COUNTERFEIT`, an empty `moderation.note` and an empty `moderation.flags`
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingEventStripsNoteAndFlags`

#### Scenario: Moderation: Second decision on a decided listing is refused
- **WHEN** a moderator calls ModerateListing with `REJECT` twice on the same `pending_review` listing
- **THEN** the second call returns `FailedPrecondition` and the fake audit writer holds exactly 1 event
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateTwiceSecondRefused`

#### Scenario: Moderation: Reject without a reason code is invalid
- **WHEN** a moderator calls ModerateListing with `REJECT` and no `reason`
- **THEN** the RPC returns `InvalidArgument` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingRejectNeedsReason`

#### Scenario: Moderation: Unknown reason code is invalid
- **WHEN** a moderator calls ModerateListing with `BAN` and reason code `because`
- **THEN** the RPC returns `InvalidArgument` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingUnknownReasonCode`

#### Scenario: Moderation: Note limit is 500 characters
- **WHEN** a moderator calls ModerateListing with a 500-character note, and in a second call a 501-character note
- **THEN** the first call succeeds and the second returns `InvalidArgument` with 0 audit events written for it
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingNoteBoundary500`

#### Scenario: Moderation: Unspecified decision is invalid
- **WHEN** a moderator calls ModerateListing with `MODERATION_DECISION_UNSPECIFIED`
- **THEN** the RPC returns `InvalidArgument`
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingUnspecifiedDecision`

#### Scenario: Moderation: Unknown listing writes no audit event
- **WHEN** a moderator calls ModerateListing with an id that does not exist
- **THEN** the RPC returns `NotFound` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateNotFoundNoAudit`

#### Scenario: Moderation: Invalid request on an unknown listing is invalid
- **WHEN** a moderator calls ModerateListing with `BAN`, reason code `because` and an id that does not exist
- **THEN** the RPC returns `InvalidArgument` (validation runs before the load) and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingValidatesBeforeLoad`

#### Scenario: Moderation: Seller cannot moderate
- **WHEN** a seller holding `listing.write` without `moderation.decide` calls ModerateListing on their own listing
- **THEN** the RPC returns `PermissionDenied`, the stored status is unchanged and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestModerateListingNonAdminDenied`

#### Scenario: Moderation: Admin who owns the listing is audited
- **WHEN** a moderator calls ModerateListing on a listing they own
- **THEN** the call is applied and the fake audit writer holds exactly 1 `listing.moderate` event with that moderator as `actor_id`
- **VERIFIED BY**: `listing` `internal/listing` `TestModerateAdminOwnListingAudited`

#### Scenario: Moderation: Decision flows end to end with audit
- **WHEN** a moderator rejects a seller's `pending_review` listing with reason `counterfeit` and note `Fake logo` through the gateway
- **THEN** `audit` holds exactly 1 event with `action` `listing.moderate`, the moderator id as `actor_id`, the listing id as `target_id` and metadata `decision` `reject`, and the seller's ListMyListings shows status `rejected` with reason `counterfeit`
- **VERIFIED BY**: e2e `tests/e2e/features/seller/listing_moderation.feature` "Moderation: Decision flows end to end with audit"

#### Scenario: Moderation: Moderation is refused while audit is down end to end
- **WHEN** `audit` is stopped and a moderator calls ModerateListing through the gateway
- **THEN** the call returns `unavailable`, and after `audit` restarts the listing is still `pending_review` and `audit` holds 0 `listing.moderate` events for it
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestModerateListingAuditDownUnavailableNoChange`

#### Scenario: Moderation: Rejected listing leaves search end to end
- **WHEN** a moderator approves a flagged listing and later bans it
- **THEN** a `search` query returns the listing after the approval and returns no hit for it within 60 s of the ban
- **VERIFIED BY**: e2e `tests/e2e/features/seller/listing_moderation.feature` "Moderation: Rejected listing leaves search end to end"

### Requirement: Admin reads the moderation queue

`ListingService.ListModerationQueue` SHALL require a user with the staff permission `moderation.view`, which the scope `admin` does not replace, and return the `PENDING_REVIEW` listings ordered by `submitted_at` ascending (id as tie-break), each item carrying the listing with its `moderation.flags` and `submitted_at`, using keyset pagination with the page size clamped like `ListListings`. It is a read and SHALL NOT write an audit event.

#### Scenario: Queue: Oldest submission first
- **WHEN** a moderator calls ListModerationQueue with 3 pending listings submitted at t1 < t2 < t3
- **THEN** the items are returned in the order t1, t2, t3 and each carries its `flags`
- **VERIFIED BY**: `listing` `internal/store` `TestListModerationQueueOrderedBySubmission`

#### Scenario: Queue: Only pending listings appear
- **WHEN** a moderator calls ListModerationQueue while the store holds one listing each in `draft`, `published`, `rejected`, `banned`, `held` and `pending_review`
- **THEN** the response holds exactly 1 item, the `pending_review` listing
- **VERIFIED BY**: `listing` `internal/store` `TestListModerationQueueOnlyPending`

#### Scenario: Queue: Pagination boundary
- **WHEN** a moderator calls ListModerationQueue with `page_size` 2 over 5 pending listings and follows `next_cursor`
- **THEN** the pages hold 2, 2 and 1 items, with no listing repeated or skipped, and the last page has an empty `next_cursor`
- **VERIFIED BY**: `listing` `internal/store` `TestListModerationQueueKeysetPages`

#### Scenario: Queue: Empty queue
- **WHEN** a moderator calls ListModerationQueue while no listing is `pending_review`
- **THEN** the response holds 0 items and an empty `next_cursor`
- **VERIFIED BY**: `listing` `internal/rpc` `TestListModerationQueueEmpty`

#### Scenario: Queue: Seller is denied
- **WHEN** a seller holding `listing.write` without `moderation.view` calls ListModerationQueue
- **THEN** the RPC returns `PermissionDenied`
- **VERIFIED BY**: `listing` `internal/rpc` `TestListModerationQueueNonAdminDenied`

#### Scenario: Queue: Reading the queue writes no audit event
- **WHEN** a moderator calls ListModerationQueue
- **THEN** the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestListModerationQueueNotAudited`

#### Scenario: Queue: Page latency at 10k pending
- **WHEN** a moderator requests a page of 50 from a queue of 10,000 pending listings
- **THEN** the query plan uses the partial `submitted_at` index and the p95 over 20 requests is at most 200 ms
- **VERIFIED BY**: `listing` `internal/store` `TestListModerationQueueIndexAndLatency`

### Requirement: The edge exposes the moderation RPCs to admins only

The gateway SHALL map `ListingService.ModerateListing` and `ListingService.ListModerationQueue` in `adminProcedures` to the staff permissions `moderation.decide` and `moderation.view`, answering anonymous callers `unauthenticated` and callers without the permission of the procedure, the scope `admin` alone included, `permission_denied`, and SHALL forward them to `listing`. `AIService.ScreenListing` SHALL NOT be routed by the gateway.

#### Scenario: Edge: Seller token gets 403 on moderation RPCs
- **WHEN** a seller token without a moderation permission calls ModerateListing and ListModerationQueue through the gateway
- **THEN** both return `permission_denied` and 0 upstream calls reach `listing`
- **VERIFIED BY**: `gateway` `internal/edge` `TestPolicyEdgeModerationAdminOnly`

#### Scenario: Edge: Anonymous gets 401 on moderation RPCs
- **WHEN** a request without credentials calls ModerateListing through the gateway
- **THEN** the response is `unauthenticated` and 0 upstream calls reach `listing`
- **VERIFIED BY**: `gateway` `internal/edge` `TestPolicyEdgeModerationAnonymousUnauthenticated`

#### Scenario: Edge: Admin token reaches listing
- **WHEN** a token with `moderation.view` calls ListModerationQueue through the gateway
- **THEN** the call is forwarded once and the upstream response is returned unchanged
- **VERIFIED BY**: `gateway` `internal/edge` `TestListingForwarderModerationForwards`

#### Scenario: Edge: ScreenListing is not routed
- **WHEN** the unrouted-procedure test enumerates the edge handlers
- **THEN** `AIService.ScreenListing` is absent from the routed set
- **VERIFIED BY**: `gateway` `internal/edge` `TestUnroutedScreenListing`
