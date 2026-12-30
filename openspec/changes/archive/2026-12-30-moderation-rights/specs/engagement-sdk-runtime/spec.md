## MODIFIED Requirements

### Requirement: Principals come from the SDK and every RPC keeps its present gate

The server SHALL resolve the caller from the gateway-forwarded `x-principal-*` metadata with `sdk/auth`. Each of the 37 `EngagementService` RPCs SHALL have exactly the gate listed here:

| Gate | RPCs |
|---|---|
| `admin` (authenticated caller holding the `admin` scope; anonymous gets `Unauthenticated`, a caller without the scope `PermissionDenied`, both before request validation and before any upstream call) | `ResolveDispute`, `ListDisputes` |
| a staff permission (a principal of type user holding it, refused in the same way; the scope `admin` alone and a service open none) | `HideReview` and `UnhideReview` (`review.hide`), `ListHiddenReviews` (`review.view`), `ListReports` (`report.view`), `ResolveReport` (`report.decide`) |
| `engagement:write` (no principal gets `Unauthenticated`, a principal without the scope `PermissionDenied`, both before any store call) | `AddFavorite`, `RemoveFavorite`, `FollowSeller`, `UnfollowSeller`, `CreateReview`, `ReplyToReview`, `MarkReviewHelpful`, `AskQuestion`, `AnswerQuestion`, `CreateDispute`, `CreateReport`, `CreateCollection`, `AddToCollection`, `RemoveFromCollection` |
| `engagement:read` (same answers as above) | `IsFavorite`, `ListFavorites`, `IsFollowing`, `ListFollowedSellers`, `ListFollowedListings`, `GetDispute`, `ListOrderDisputes`, `ListCollections`, `ListCollectionItems` |
| none (public: no principal and no scope required, an anonymous caller is served) | `RecordView`, `GetRecentlyViewed`, `GetListingStats`, `ListReviews`, `GetListingRatingSummary`, `GetShopRatingSummary`, `ListQuestionsByListing` |

The 2 + 5 + 14 + 9 + 7 rows cover all 37 RPCs. Behaviour of the public RPCs for an anonymous caller stays as today: `RecordView` counts the view with an empty user id, `GetRecentlyViewed` returns an empty list with no error, the others do not look at the caller. The gates are enforced with `auth.RequireScopes` and `auth.RequireAdmin`-equivalent helpers over `sdk/auth`; the client-visible text of an auth refusal MAY differ from today's text (`no principal on context`, `insufficient_scope: missing ...`), the codes SHALL NOT. Dispute reads and creation SHALL stay limited to the parties of the order and to `admin`; a stranger SHALL get the `NotFound` or `PermissionDenied` answers listed in the error table requirement, never a dispute row. `is_shop_reply` SHALL be honoured only for the listing owner; any other caller gets an ordinary answer (no denial), and an unknown question stays `NotFound`.

#### Scenario: Engagement SDK: Anonymous caller is unauthenticated on admin RPCs
- **WHEN** a call without principal metadata reaches each of the seven `admin` and staff RPCs
- **THEN** each returns `Unauthenticated` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAdminRpcsRejectAnonymous`

#### Scenario: Engagement SDK: Non-admin is denied on admin RPCs
- **WHEN** a user principal with scope `user` calls each of the seven `admin` and staff RPCs with an invalid request body
- **THEN** each returns `PermissionDenied` (not `InvalidArgument`) and no upstream is called
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAdminRpcsDenyNonAdminBeforeValidation`

#### Scenario: Engagement SDK: Read scope alone cannot write
- **WHEN** a user principal holding only scope `engagement:read` calls each of the 14 `engagement:write` RPCs, and a user holding only `engagement:write` calls each of the 9 `engagement:read` RPCs, with valid requests
- **THEN** all 23 calls return `PermissionDenied`, no store call is made and no `FavoriteAdded` row exists
- **VERIFIED BY**: `engagement` `internal/rpc` `TestEngagementScopesAreEnforced`

#### Scenario: Engagement SDK: Anonymous caller is unauthenticated on scoped RPCs
- **WHEN** a call without principal metadata reaches each of the 14 `engagement:write` and 9 `engagement:read` RPCs
- **THEN** each returns `Unauthenticated` and no store call is made
- **VERIFIED BY**: `engagement` `internal/rpc` `TestScopedRpcsRejectAnonymous`

#### Scenario: Engagement SDK: Public RPCs serve anonymous callers
- **WHEN** a call without principal metadata and a call by a user holding no engagement scope reach each of `RecordView`, `GetRecentlyViewed`, `GetListingStats`, `ListReviews`, `GetListingRatingSummary`, `GetShopRatingSummary` and `ListQuestionsByListing` with a valid request
- **THEN** all 14 calls return OK, and the anonymous `GetRecentlyViewed` returns an empty list
- **VERIFIED BY**: `engagement` `internal/rpc` `TestPublicRpcsServeAnonymousCallers`

#### Scenario: Engagement SDK: Every RPC has a classified gate
- **WHEN** the methods of the generated `EngagementService` descriptor are compared with the gate table of this requirement
- **THEN** the descriptor has 37 methods, each appears in exactly one row (2 `admin`, 5 staff, 14 write, 9 read, 7 public), and an unclassified method fails the test
- **VERIFIED BY**: `engagement` `internal/rpc` `TestEveryRpcHasItsGate`

#### Scenario: Engagement SDK: A stranger cannot open or read a dispute
- **WHEN** a user who is neither buyer nor seller nor admin calls `CreateDispute` for the order, then `GetDispute` for an existing dispute of it, then `ListOrderDisputes` for the order
- **THEN** `CreateDispute` returns `NotFound` `order not found` and no dispute row exists, `GetDispute` returns `NotFound` `dispute not found` with the same code and text as for a missing id, and `ListOrderDisputes` returns `PermissionDenied` `not a party to this order`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestDisputePartiesOnly`

#### Scenario: Engagement SDK: A non-owner's shop reply is downgraded to an ordinary answer
- **WHEN** a seller who does not own the listing answers a question on it with `is_shop_reply` set
- **THEN** the call returns OK, the stored answer is not marked as a shop reply and the question has that one ordinary answer
- **VERIFIED BY**: `engagement` `internal/rpc` `TestShopReplyOwnerOnly`

### Requirement: Calls to order and audit carry a service principal

The order client and the audit connection SHALL be built with `upstream.NewClient` and `upstream.AsService` (the audit one through `auditx.Dial`), both with the principal id `service-engagement`, which the SDK sends verbatim and which the unmodified specs `review-moderation`, `dispute-audit` and `report-resolution` require. Every call to `order` (`GetOrder` for reviews, `GetOrder` and `GetReturn` for disputes) SHALL carry `x-principal-id=service-engagement`, `x-principal-type=service` and scope `order.read`; calls to `audit` SHALL carry `x-principal-id=service-engagement`, `x-principal-type=service` and scope `audit.write`; in both cases the inbound caller's principal SHALL NOT be forwarded. A call to `order` and a call to `audit` SHALL each be bounded by the SDK's fixed 2 s or the inbound deadline, whichever is earlier; no environment variable changes that bound.

#### Scenario: Engagement SDK: Order call carries the order.read service principal
- **WHEN** `CreateReview` is called by a user principal and verifies the order against a recording `order`
- **THEN** the recorded metadata has id `service-engagement`, type `service` and scope `order.read`, and the user id appears in no `x-principal-*` value
- **VERIFIED BY**: `engagement` `internal/upstream` `TestOrderCallCarriesServicePrincipal`

#### Scenario: Engagement SDK: Audit call carries the audit.write service principal
- **WHEN** a moderator calls `HideReview` against a recording `audit`
- **THEN** the recorded metadata has id `service-engagement`, type `service` and scope `audit.write`, and the moderator id appears only as the event's `actor_id`
- **VERIFIED BY**: `engagement` `internal/upstream` `TestAuditCallCarriesServicePrincipal`

#### Scenario: Engagement SDK: Return lookup carries the order.read service principal
- **WHEN** a buyer calls `CreateDispute` with a `return_id` against a recording `order`
- **THEN** the recorded `GetOrder` and `GetReturn` calls both carry id `service-engagement`, type `service` and scope `order.read`, and the buyer id appears in no `x-principal-*` value
- **VERIFIED BY**: `engagement` `internal/upstream` `TestReturnCallCarriesServicePrincipal`

#### Scenario: Engagement SDK: Slow order times out
- **WHEN** `order` does not answer within 2 s
- **THEN** the verifier returns an error within 2 s plus 500 ms and `CreateReview` returns `Unavailable` with 0 rows written
- **VERIFIED BY**: `engagement` `internal/upstream` `TestVerifyPurchaseTimeoutIsError`

### Requirement: Privileged actions run behind the audit gate

`HideReview`, `ResolveDispute` and `ResolveReport` SHALL call `auditx.Gate.Do` after authorization, validation, loading and transition checks, with the event they write today (`review.hide`, `dispute.resolve`, `report.resolve`, same actor, target and metadata keys), and SHALL run the state change only as the gate's action. When the audit write fails or times out, the RPC SHALL return `Unavailable` with the message `audit trail unavailable` and the state SHALL be unchanged. The write is bounded by the gate's fixed 2 s. `UPSTREAM_AUDIT_ADDR` is required in every `ENV`, so the gate always has a writer: no nil writer and no mode without an audit connection exists in the binary. The action's own error SHALL reach the caller unchanged, and a retry SHALL write a new audit event.

#### Scenario: Engagement SDK: Audit is written before the state change
- **WHEN** a moderator hides a review, resolves a dispute or closes a report against a recording audit and store
- **THEN** the recorder shows exactly one audit event before the one state change, with the existing action name and metadata keys
- **VERIFIED BY**: `engagement` `internal/engagement` `TestGateWritesAuditBeforeStateChange`

#### Scenario: Engagement SDK: Audit failure blocks hiding a review
- **WHEN** `audit` returns an error during `HideReview`
- **THEN** the call returns `Unavailable` with message `audit trail unavailable` and the review's `hidden_at` is NULL
- **VERIFIED BY**: `engagement` `internal/engagement` `TestHideReviewAuditFailureFailsClosedOnGate`

#### Scenario: Engagement SDK: Audit failure blocks resolving a dispute
- **WHEN** `audit` returns an error during `ResolveDispute` for an investigating dispute
- **THEN** the call returns `Unavailable` with message `audit trail unavailable`, the dispute keeps its status and no `DisputeResolved` row is enqueued
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveDisputeAuditFailureFailsClosedOnGate`

#### Scenario: Engagement SDK: Audit failure blocks closing a report
- **WHEN** `audit` returns an error during `ResolveReport` for an open report
- **THEN** the call returns `Unavailable` with message `audit trail unavailable` and the report stays `OPEN`
- **VERIFIED BY**: `engagement` `internal/engagement` `TestResolveReportAuditFailureFailsClosedOnGate`

#### Scenario: Engagement SDK: State change failure after audit is retryable
- **WHEN** the audit write succeeds, the store update fails, and the call is retried with a healthy store
- **THEN** the first call returns `Internal`, the retry returns OK, and two audit events exist for the target
- **VERIFIED BY**: `engagement` `internal/engagement` `TestGateActionErrorIsReturnedAndRetryWritesNewEvent`

#### Scenario: Engagement SDK: Audit write is bounded
- **WHEN** `audit` does not answer
- **THEN** the call returns `Unavailable` within 3 s (the gate's 2 s plus 1 s)
- **VERIFIED BY**: `engagement` `internal/upstream` `TestAuditWriterTimeoutIsBounded`

### Requirement: Engagement facts are written to the SDK outbox as full envelopes

Each fact (`FavoriteAdded`, `FavoriteRemoved`, `SellerFollowed`, `SellerUnfollowed`, `ReviewCreated`, `ReviewHidden`, `DisputeResolved`) SHALL be enqueued with `outbox.Store.EnqueueTx` inside the transaction of the change it announces, into table `engagement_outbox_events`. The row payload SHALL be the marshalled `platform.events.v1.EventEnvelope` with a fresh event id, `type` equal to the payload's full proto name, the caller as principal (absent when none), the request id, and `occurred_at`; the row's aggregate id SHALL be the record key (listing id, seller id, or dispute id) and its aggregate type `Listing`, `Seller` or `Dispute`. The service SHALL NOT write to the legacy `outbox` table. A failed business write SHALL leave no row. A call that changes no state SHALL write no row.

#### Scenario: Engagement SDK: Fact row carries the envelope
- **WHEN** buyer `u-1` favourites listing `L1` with request id `r-9`
- **THEN** one row exists with aggregate type `Listing`, aggregate id `L1`, and a payload that unmarshals to an `EventEnvelope` with type `platform.engagement.v1.FavoriteAdded`, principal `u-1` of type USER, request id `r-9` and a payload holding `u-1` and `L1`
- **VERIFIED BY**: `engagement` `internal/events` `TestFactRowBuildsEnvelope`

#### Scenario: Engagement SDK: A fact without a caller has no principal
- **WHEN** a fact is enqueued from a context that carries no principal (an anonymous caller)
- **THEN** the envelope has no principal and the request id of the context
- **VERIFIED BY**: `engagement` `internal/events` `TestFactRowWithoutPrincipalHasNone`

#### Scenario: Engagement SDK: Follow fact is keyed by seller
- **WHEN** a buyer follows seller `S1`
- **THEN** one `SellerFollowed` row exists with aggregate type `Seller` and aggregate id `S1`
- **VERIFIED BY**: `engagement` `internal/store` `TestFollowEnqueuesSellerKeyedFact`

#### Scenario: Engagement SDK: A rolled-back write leaves no fact
- **WHEN** `CreateReview` fails after the review insert inside its transaction
- **THEN** the reviews table has 0 new rows and `engagement_outbox_events` has 0 new rows
- **VERIFIED BY**: `engagement` `internal/store` `TestFactRolledBackWithBusinessWrite`

#### Scenario: Engagement SDK: A repeated favourite writes no second row
- **WHEN** a buyer adds the same listing to their favourites twice
- **THEN** exactly one `FavoriteAdded` row exists
- **VERIFIED BY**: `engagement` `internal/store` `TestRepeatedFavouriteWritesOneFact`

#### Scenario: Engagement SDK: Resolving a dispute writes one DisputeResolved row
- **WHEN** an admin resolves an investigating dispute `D1` with a ruling and a second admin resolves it at the same moment
- **THEN** one call succeeds, the other returns `FailedPrecondition`, and exactly one `DisputeResolved` row exists with aggregate type `Dispute`, aggregate id `D1`, status, ruling and the resolver id of the winner
- **VERIFIED BY**: `engagement` `internal/store` `TestResolveWithEventEnqueuesOneDisputeResolved`

#### Scenario: Engagement SDK: Hiding a review writes ReviewHidden without moderator data
- **WHEN** a moderator hides review `R1` of listing `L1`
- **THEN** one `ReviewHidden` row keyed by `L1` exists whose payload holds `review_id`, `listing_id` and `hidden_at` and no reviewer id or review text, and hiding it again writes none
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewEnqueuesReviewHiddenOnce`

#### Scenario: Engagement SDK: The legacy outbox is not written
- **WHEN** any fact is written
- **THEN** the row count of the legacy `outbox` table is unchanged
- **VERIFIED BY**: `engagement` `internal/store` `TestLegacyOutboxIsNotWritten`

### Requirement: Paging keeps the cursors and limits clients already hold

List RPCs SHALL clamp page sizes with `pagination.Clamp` to the current defaults and maxima (favourites, follows, followed-listings feed, recently viewed and collection items: default 50, maximum 100; reviews, disputes and reports: default 20, maximum 100). `ListQuestionsByListing` SHALL clamp the same way with default 20 and maximum 100: a page size above 100 now returns 100 items, where it returned 20 before (accepted: the SDK clamp replaces the reset to the default); it SHALL honour `page.cursor` as a decimal row offset (the review cursor pattern) and return `next_cursor` as the decimal offset of the next row while rows remain and an empty string on the last page, and its total is unchanged. The cursor encodings SHALL stay as before: the feed cursor, the dispute cursor `base64url("<unix-micro>|<id>")`, the report cursor, the review offset cursor and the question offset cursor. Malformed cursors SHALL behave as the error table requirement lists them, RPC by RPC.

#### Scenario: Engagement SDK: A cursor from before the migration still works
- **WHEN** `ListDisputes` is called with a cursor produced by `base64url("1760000000000000|D7")`
- **THEN** the page starts after that dispute and the call returns OK
- **VERIFIED BY**: `engagement` `internal/store` `TestDisputeCursorFormatUnchanged`

#### Scenario: Engagement SDK: Page size above the maximum is clamped
- **WHEN** `ListFavorites` is called with page size 101 over 150 favourites, then with page size 100
- **THEN** the first call returns at most 100 items and a next cursor, and the second returns 100 items
- **VERIFIED BY**: `engagement` `internal/store` `TestPageSizeClampBoundary`

#### Scenario: Engagement SDK: Default page sizes per list
- **WHEN** `ListFavorites`, `ListFollowedSellers`, `GetRecentlyViewed`, `ListReviews`, `ListDisputes` and `ListReports` are called with page size 0 over 150 rows, and `ListDisputes` and `ListReports` with page size 101
- **THEN** the first three return 50 items, `ListReviews`, `ListDisputes` and `ListReports` return 20 items, and `ListDisputes` and `ListReports` with page size 101 return 100 items
- **VERIFIED BY**: `engagement` `internal/store` `TestDefaultPageSizesPerList`

#### Scenario: Engagement SDK: Question page size is capped at 100
- **WHEN** `ListQuestionsByListing` is called over 150 questions with page size 0, 100 and 101
- **THEN** it returns 20, 100 and 100 items, and the total is 150 each time
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListQuestionsPageSizeClamped`

#### Scenario: Engagement SDK: Malformed review cursor is rejected
- **WHEN** `ListReviews` is called with cursor `abc`
- **THEN** the call returns `InvalidArgument` with message `invalid page cursor`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListReviewsRejectsMalformedCursor`

#### Scenario: Engagement SDK: Malformed report cursor is rejected
- **WHEN** a moderator calls `ListReports` with cursor `abc`, and then with cursor `-1`
- **THEN** both calls return `InvalidArgument` with message `invalid cursor`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListReportsMalformedCursor`

#### Scenario: Engagement SDK: Malformed dispute cursor stays Internal
- **WHEN** an admin calls `ListDisputes` with cursor `%%%`
- **THEN** the call returns `Internal` with message `internal error` (today's answer, kept)
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListDisputesMalformedCursorStaysInternal`

#### Scenario: Engagement SDK: Questions page forward through every row
- **WHEN** `ListQuestionsByListing` is called over 250 questions with page size 100, then with the returned cursor, then with that call's returned cursor
- **THEN** the three pages hold 100, 100 and 50 questions with no row repeated or missing, the first two carry `next_cursor` `100` and `200`, the third carries an empty `next_cursor`, and the total is 250 each time
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListQuestionsPagesThroughAllRows`

#### Scenario: Engagement SDK: A question cursor at the end returns an empty page
- **WHEN** `ListQuestionsByListing` is called over 20 questions with cursor `20`
- **THEN** it returns OK with no questions, an empty `next_cursor` and total 20
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListQuestionsCursorAtEndIsEmpty`

#### Scenario: Engagement SDK: Malformed question cursor is rejected
- **WHEN** `ListQuestionsByListing` is called with cursor `abc`, and then with cursor `-1`
- **THEN** both calls return `InvalidArgument` with message `invalid page cursor`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListQuestionsRejectsMalformedCursor`
