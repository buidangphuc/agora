## MODIFIED Requirements

### Requirement: Listing status is owned by the server

`ListingService.CreateListing` and `UpdateListing`, when called by a seller, SHALL derive the stored status from the state machine and SHALL ignore the client-supplied `status` beyond `DRAFT` and a publish request (`PUBLISHED`). A seller-sent `REJECTED`, `BANNED`, `PENDING_REVIEW`, `HELD` or `UNSPECIFIED` SHALL never be stored and SHALL be treated as "status omitted", which is distinct from `DRAFT`: an omitted status SHALL keep a `PUBLISHED` listing `PUBLISHED` (re-screened on a content change) and a `DRAFT` listing `DRAFT`. A listing stored as `REJECTED` SHALL NOT become `PUBLISHED` by any seller write. A seller write or seller `DeleteListing` on a `BANNED` listing, or on a `HELD` listing whose reason is not `shop_not_active`, SHALL be refused with `FAILED_PRECONDITION`. A listing held with `shop_not_active` SHALL accept both: a clean content change keeps it `HELD`, one that needs review makes it `PENDING_REVIEW`, a request for `DRAFT` makes it `DRAFT`, and leaving `HELD` clears the prior status and the reason. A publish request SHALL also meet the rules of `shop-selling-rules`. An admin's own listing SHALL follow the seller rules (screen included) and SHALL still be audited as `listing.admin_update` on update; an admin editing another seller's listing SHALL keep its stored status. A seller write SHALL apply only if the row's status and `updated_at` are unchanged since the service read it, else `FAILED_PRECONDITION`. `moderation.screen_flags` SHALL be returned only to admins and service principals; the owner SHALL see `reason_code`, `note` and `decided_at`; any other caller SHALL see an empty `moderation`. A seller write to a `REJECTED` listing SHALL move it to `PENDING_REVIEW` (never auto-publish) once the contract slice has added that status; until then (task 1) it SHALL leave it `REJECTED`.

#### Scenario: Status ownership: Seller cannot un-reject by sending PUBLISHED
- **WHEN** a seller calls UpdateListing with `status=PUBLISHED` on their own listing whose stored status is `rejected`
- **THEN** the stored status is not `published` (it is `rejected` after task 1 and `pending_review` once the state machine lands) and `GetListing` by an anonymous caller returns `NotFound`
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventRejectedStaysUnpublished`

#### Scenario: Status ownership: Seller edit of a rejected listing goes to manual review
- **WHEN** a seller calls UpdateListing with any status on their own `rejected` listing
- **THEN** the stored status is `pending_review`, `submitted_at` is set, and the screen verdict does not change that status
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventRejectedGoesToPendingReview`

#### Scenario: Status ownership: Server-only statuses sent on create are ignored
- **WHEN** a seller calls CreateListing with `status` set to `REJECTED`, `BANNED`, `PENDING_REVIEW`, `HELD` or `UNSPECIFIED` in five separate calls
- **THEN** each response carries status `draft` and the stored row status is `draft`
- **VERIFIED BY**: `listing` `internal/rpc` `TestCreateListingServerOnlyStatusesStoredAsDraft`

#### Scenario: Status ownership: Seller cannot move a published listing into a server-only status
- **WHEN** a seller calls UpdateListing on their `published` listing with `status=BANNED` and the content is unchanged
- **THEN** the stored status stays `published` and the listing is unchanged
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventClientBannedIgnored`

#### Scenario: Status ownership: Status omitted keeps a published listing published
- **WHEN** a seller calls UpdateListing with `status` unset (`UNSPECIFIED`) changing only the price of their `published` listing
- **THEN** the stored status stays `published` (not `draft`) and one `ListingChanged(UPDATED)` outbox row carries status `published`
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingOmittedStatusKeepsPublished`

#### Scenario: Status ownership: Seller can withdraw a published listing to draft
- **WHEN** a seller calls UpdateListing with `status=DRAFT` on their `published` listing
- **THEN** the stored status is `draft` and one `ListingChanged(UPDATED)` outbox row carries status `draft`
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventPublishedToDraft`

#### Scenario: Status ownership: Banned listing refuses seller writes
- **WHEN** a seller calls UpdateListing on their own listing whose stored status is `banned`
- **THEN** the RPC returns `FailedPrecondition` and the row is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingBannedFailedPrecondition`

#### Scenario: Status ownership: Held listing refuses seller writes
- **WHEN** a seller calls UpdateListing on their own listing that is `held` for the account
- **THEN** the RPC returns `FailedPrecondition` and the row is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingHeldFailedPrecondition`

#### Scenario: Status ownership: Banned or held listing refuses seller delete
- **WHEN** the owner calls DeleteListing on their `banned` listing, and in a second case on their listing `held` for the account
- **THEN** each call returns `FailedPrecondition`, the row still exists with its status unchanged and no `ListingChanged(DELETED)` outbox row is written
- **VERIFIED BY**: `listing` `internal/rpc` `TestDeleteListingBannedOrHeldFailedPrecondition`

#### Scenario: Status ownership: Seller write racing a moderation decision is refused
- **WHEN** a seller's UpdateListing on their `pending_review` listing reaches the transaction after an admin's ModerateListing `BAN` committed between the seller's read and that transaction
- **THEN** the seller call returns `FailedPrecondition`, the stored status stays `banned` and no outbox row is written for the seller call
- **VERIFIED BY**: `listing` `internal/store` `TestUpdateTxConditionalOnLoadedStatus`

#### Scenario: Status ownership: Another seller still cannot edit the listing
- **WHEN** a seller who is not the owner and lacks the `admin` scope calls UpdateListing with `status=PUBLISHED` on a `pending_review` listing
- **THEN** the RPC returns `PermissionDenied` and the stored status is `pending_review`
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingNonOwnerNonAdminDeniedNoAudit`

#### Scenario: Status ownership: Admin UpdateListing cannot set status
- **WHEN** an admin calls UpdateListing with `status=PUBLISHED` on a `rejected` listing
- **THEN** the stored status stays `rejected` and the `listing.admin_update` audit event metadata `status` is `rejected`
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingAdminCannotSetStatus`

#### Scenario: Status ownership: Admin content edit does not re-screen
- **WHEN** an admin calls UpdateListing changing the title of another seller's `published` listing
- **THEN** the screen client receives 0 calls and the stored status stays `published`
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventAdminEditNoScreen`

#### Scenario: Status ownership: Admin's own listing goes through the screen
- **WHEN** an admin calls CreateListing with `status=PUBLISHED` for a listing they own whose title contains a prohibited term, then calls UpdateListing changing its description
- **THEN** the create stores `pending_review` with flag `keyword:<term>` (the screen ran), and the update writes exactly 1 `listing.admin_update` audit event
- **VERIFIED BY**: `listing` `internal/listing` `TestAdminOwnListingFollowsSellerPath`

#### Scenario: Status ownership: Pending listing is hidden from a stranger
- **WHEN** an anonymous caller calls GetListing on a `pending_review` listing
- **THEN** the RPC returns `NotFound`
- **VERIFIED BY**: `listing` `internal/rpc` `TestGetListingPendingReviewHiddenFromStranger`

#### Scenario: Status ownership: Owner sees status and reason but not flags
- **WHEN** the owner calls GetListing on their `rejected` listing that carries reason code `counterfeit`, note `Fake logo` and flag `keyword:replica`
- **THEN** the response has status `rejected`, `moderation.reason_code` `counterfeit`, `moderation.note` `Fake logo` and an empty `moderation.screen_flags`
- **VERIFIED BY**: `listing` `internal/rpc` `TestGetListingOwnerSeesReasonNotFlags`

#### Scenario: Status ownership: Admin sees screen flags
- **WHEN** an admin who is not the owner calls GetListing on a `pending_review` listing with flag `keyword:replica`
- **THEN** `moderation.screen_flags` is `["keyword:replica"]`
- **VERIFIED BY**: `listing` `internal/rpc` `TestGetListingAdminSeesFlags`

#### Scenario: Status ownership: Screen flags are hidden from non-owners
- **WHEN** an anonymous caller calls GetListing on a `published` listing whose stored `screen_flags` is non-empty
- **THEN** `moderation.screen_flags` is empty and `moderation.note` is empty in the response
- **VERIFIED BY**: `listing` `internal/rpc` `TestGetListingStripsModerationForStranger`
