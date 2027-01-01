## ADDED Requirements

### Requirement: Each call to order and audit carries its own service scope

The order client and the audit connection SHALL be built with `upstream.NewClient` and `upstream.AsService` (the audit one through `auditx.Dial`), both with the principal id `service-engagement`, which the SDK sends verbatim and which the unmodified specs `review-moderation`, `dispute-audit` and `report-resolution` require. `GetOrder`, for reviews and for the list of the disputes of an order, SHALL carry `x-principal-id=service-engagement`, `x-principal-type=service` and the scope `order.read` alone; `OpenDisputeHold` SHALL carry the same id and type and the scope `order.dispute_hold` alone, so that no other call can hold money; calls to `audit` SHALL carry `x-principal-id=service-engagement`, `x-principal-type=service` and scope `audit.write`; in every case the inbound caller's principal SHALL NOT be forwarded. A call to `order` and a call to `audit` SHALL each be bounded by the SDK's fixed 2 s or the inbound deadline, whichever is earlier; `OpenDisputeHold` alone SHALL NOT end with the inbound call and is bounded by the 2 s only. No environment variable changes that bound.

#### Scenario: Engagement SDK: Order call carries the order.read service principal
- **WHEN** `CreateReview` is called by a user principal and verifies the order against a recording `order`
- **THEN** the recorded metadata has id `service-engagement`, type `service` and scope `order.read`, and the user id appears in no `x-principal-*` value
- **VERIFIED BY**: `engagement` `internal/upstream` `TestOrderCallCarriesServicePrincipal`

#### Scenario: Engagement SDK: Audit call carries the audit.write service principal
- **WHEN** a moderator calls `HideReview` against a recording `audit`
- **THEN** the recorded metadata has id `service-engagement`, type `service` and scope `audit.write`, and the moderator id appears only as the event's `actor_id`
- **VERIFIED BY**: `engagement` `internal/upstream` `TestAuditCallCarriesServicePrincipal`

#### Scenario: Engagement SDK: The hold carries a scope of its own
- **WHEN** a buyer calls `CreateDispute` and then `ListOrderDisputes` against a recording `order`
- **THEN** the recorded `OpenDisputeHold` carries id `service-engagement`, type `service` and the scope `order.dispute_hold` alone, `GetOrder` carries `order.read` alone, `GetReturnRequest` is not called, and the buyer id appears in no `x-principal-*` value
- **VERIFIED BY**: `contexts/community/engagement/internal/upstream/principal_test.go` `TestTheHoldCallCarriesItsOwnScope`, `TestOrderCallCarriesServicePrincipal`

#### Scenario: Engagement SDK: Slow order times out
- **WHEN** `order` does not answer within 2 s
- **THEN** the verifier returns an error within 2 s plus 500 ms and `CreateReview` returns `Unavailable` with 0 rows written
- **VERIFIED BY**: `engagement` `internal/upstream` `TestVerifyPurchaseTimeoutIsError`

### Requirement: Every engagement fact is one envelope in the SDK outbox

Each fact (`FavoriteAdded`, `FavoriteRemoved`, `SellerFollowed`, `SellerUnfollowed`, `ReviewCreated`, `ReviewHidden`, `DisputeChanged`) SHALL be enqueued with `outbox.Store.EnqueueTx` inside the transaction of the change it announces, into table `engagement_outbox_events`. The row payload SHALL be the marshalled `platform.events.v1.EventEnvelope` with a fresh event id (`DisputeChanged`: `dispute-changed:<dispute_id>:<version>`), `type` equal to the payload's full proto name, the caller as principal (absent when none, and always absent in `DisputeChanged`, whose first caller is the buyer), the request id, and `occurred_at`; the row's aggregate id SHALL be the record key (listing id, seller id, or for a dispute its order id) and its aggregate type `Listing`, `Seller` or `Dispute`. The service SHALL NOT write to the legacy `outbox` table. A failed business write SHALL leave no row. A call that changes no state SHALL write no row.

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

#### Scenario: Engagement SDK: Resolving a dispute writes one DisputeChanged row
- **WHEN** an admin resolves an investigating dispute `D1` of order `O1` with a ruling and a second admin resolves it at the same moment
- **THEN** one call succeeds, the other returns `FailedPrecondition`, and exactly one `DisputeChanged` row with status RESOLVED exists with aggregate type `Dispute`, aggregate id `O1`, event id `dispute-changed:D1:<version>`, the ruling, the award, the resolver id of the winner and no principal in the envelope
- **VERIFIED BY**: `contexts/community/engagement/internal/store/facts_pg_test.go` `TestARulingEnqueuesOneDisputeChanged`

#### Scenario: Engagement SDK: Hiding a review writes ReviewHidden without moderator data
- **WHEN** a moderator hides review `R1` of listing `L1`
- **THEN** one `ReviewHidden` row keyed by `L1` exists whose payload holds `review_id`, `listing_id` and `hidden_at` and no reviewer id or review text, and hiding it again writes none
- **VERIFIED BY**: `engagement` `internal/store` `TestHideReviewEnqueuesReviewHiddenOnce`

#### Scenario: Engagement SDK: The legacy outbox is not written
- **WHEN** any fact is written
- **THEN** the row count of the legacy `outbox` table is unchanged
- **VERIFIED BY**: `engagement` `internal/store` `TestLegacyOutboxIsNotWritten`

## MODIFIED Requirements

### Requirement: gRPC errors go through one error table

Every error that a handler gets back from the service layer or the store SHALL be converted by `grpcx.Status` with one `ErrorTable` whose rules carry the code and the client-visible message of today's handlers (the SDK would otherwise send the sentinel's own text). The table SHALL contain exactly these rules, in this order (every sentinel declared in `internal/engagement` and `internal/store` appears in a row, and `TestErrorTableKeepsDomainCodes` iterates the same list):

| Sentinel | Code | Message |
|---|---|---|
| `ErrOrderNotEligible` | `FailedPrecondition` | `order is not eligible for review` |
| `ErrOrderUnavailable` | `Unavailable` | `order verification unavailable` |
| `ErrDuplicateReview` | `AlreadyExists` | `review already exists for this order and listing` |
| `ErrOpenDisputeExists`, `upstream.ErrDisputeOpen` | `AlreadyExists`, reason DISPUTE_OPEN | `an open dispute already exists for this return` |
| `ErrInvalidCursor` (the malformed feed cursor of `ListFollowedListings`, the only RPC that returns it) | `InvalidArgument` | `invalid cursor` |
| `ErrReviewNotFound` | `NotFound` | `review not found` |
| `ErrQuestionNotFound` | `NotFound` | `question not found` |
| `ErrCollectionNotFound` | `NotFound` | `collection not found` |
| `ErrReportNotFound` | `NotFound` | `report not found` |
| `ErrDisputeNotFound` | `NotFound` | `dispute not found` |
| `upstream.ErrOrderNotFound` | `NotFound` | `order not found` |
| `upstream.ErrReturnNotFound` | `NotFound` | `return not found` |
| `upstream.ErrDisputeNotAllowed` | `FailedPrecondition`, reason DISPUTE_NOT_ALLOWED | `return cannot be escalated` |
| `upstream.ErrHoldUnavailable` | `Unavailable` | `return verification unavailable` |
| `ErrDisputeClosed` | `FailedPrecondition` | `dispute is already closed` |
| `ErrInvalidTransition` | `FailedPrecondition` | `invalid dispute status transition` |
| `ErrDisputeNotInState` | `FailedPrecondition` | `dispute is not in the expected status` |
| `ErrReportClosed` | `FailedPrecondition` | `report is already closed` |
| `ErrOwnListing` | `FailedPrecondition` | the sentinel text |
| `ErrInvalidDisputeStatus` | `InvalidArgument` | `invalid dispute status` |
| `ErrRulingRequired`, `ErrRulingNotAllowed` | `InvalidArgument` | the sentinel text |
| `ErrAwardInvalid` | `InvalidArgument`, reason AWARD_INVALID with `award_limit` and `award_fixed` | the sentinel text |
| `ErrInvalidRating`, `ErrEmptyListing`, `ErrEmptyReviewID`, `ErrEmptySeller`, `ErrReasonTooLong` (review) | `InvalidArgument` | the sentinel text |
| `ErrEmptyQuestionText`, `ErrEmptyAnswerText`, `ErrEmptyQuestionID`, `ErrEmptyUserID` (Q&A) | `InvalidArgument` | the sentinel text |
| `ErrEmptyDisputeID`, `ErrEmptyOrderID`, `ErrEmptyReturnID`, `ErrEmptyClaimantID`, `ErrEmptyReason`, `ErrDisputeIDTooLong`, `ErrDisputeReasonTooLong`, `ErrDisputeTextInvalid`, `ErrTooManyEvidenceLinks`, `ErrEvidenceLinkInvalid` (dispute) | `InvalidArgument` | the sentinel text |
| `ErrEmptyCollectionName`, `ErrEmptyCollectionID` (wishlist) | `InvalidArgument` | the sentinel text |
| `ErrInvalidReportTarget`, `ErrInvalidReportReason`, `ErrReportNoteTooLong`, `ErrEmptyReportID`, `ErrInvalidReportStatus`, `ErrResolutionNoteRequired`, `ErrResolutionNoteTooLong` (report) | `InvalidArgument` | the sentinel text |
| `ErrReportCapReached` | `ResourceExhausted` | the sentinel text |

`upstream.ErrOrderIDRequired` has no rule: it is a guard of the verifier, and the review service rejects an empty order id with `ErrEmptyOrderID` before it calls the verifier, so it never reaches the table (if it did it would become `Internal` `internal error`). `ErrAuditUnavailable` and `ErrOrderClientNotConfigured` are deleted. Cursor errors keep exactly today's behaviour, RPC by RPC: `ListFollowedListings` answers `InvalidArgument` `invalid cursor` through `ErrInvalidCursor` (the table row); `ListReports` answers `InvalidArgument` `invalid cursor` and `ListReviews` `InvalidArgument` `invalid page cursor` for an offset cursor that is not a non-negative integer, both as explicit status errors written by the handler (not table rows, not `ErrInvalidCursor`); `ListDisputes` with a cursor that is not base64url of `<unix-micro>|<id>` returns `Internal` `internal error` today, because the store's parse error is not a sentinel, and it SHALL keep doing so (accepted: no behaviour change, no new sentinel); `ListFavorites`, `ListFollowedSellers`, `GetRecentlyViewed` and `ListCollectionItems` use an id keyset cursor that is never validated (`ListCollections` has no paging), and answer OK with an empty page for a cursor that matches nothing.

Unmatched SQLSTATE 23505 SHALL map to `AlreadyExists` with the SDK message `already exists`, `context.Canceled` to `Canceled` and `context.DeadlineExceeded` to `DeadlineExceeded`. A status error passes through unchanged (the audit gate's `Unavailable` `audit trail unavailable` and the auth helpers' errors). An error that matches no rule SHALL become `Internal` with the fixed message `internal error`; the text of a wrapped driver or upstream error SHALL NOT reach the caller. The answers of `order` to the hold of `CreateDispute` SHALL become sentinels of `internal/upstream` by their code alone: `NotFound` is `ErrReturnNotFound` for an unknown return, a return of another order and an order of somebody else, `AlreadyExists` is `ErrDisputeOpen`, `FailedPrecondition` is `ErrDisputeNotAllowed`, and everything else, also a missing seller and a limit below 1, is `ErrHoldUnavailable`; the text of `order` SHALL NOT be passed on. Request-validation errors that name a field (`listing_id is required`) SHALL stay explicit `InvalidArgument` calls. The party checks SHALL stay explicit `status.Error` calls with today's code and text: a caller who is neither buyer nor seller nor admin gets `NotFound` `dispute not found` from `GetDispute` (identical to a missing id, so dispute ids cannot be probed), and `PermissionDenied` `not a party to this order` from `ListOrderDisputes` (an unknown order id gets the same answer); a failing order lookup in `ListOrderDisputes` is `Unavailable` `order verification unavailable`.

#### Scenario: Engagement SDK: Unique violation is AlreadyExists
- **WHEN** a store call returns a `pgconn.PgError` with SQLSTATE 23505 that no sentinel wraps
- **THEN** the RPC returns `AlreadyExists` with message `already exists` that contains neither the constraint name nor the table name
- **VERIFIED BY**: `engagement` `internal/rpc` `TestErrorTableUniqueViolationAlreadyExists`

#### Scenario: Engagement SDK: Duplicate review keeps its message
- **WHEN** a buyer reviews the same order and listing twice, the second insert failing with SQLSTATE 23505 wrapped by `ErrDuplicateReview`
- **THEN** the second call returns `AlreadyExists` with message `review already exists for this order and listing`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateReviewDuplicateKeepsMessage`

#### Scenario: Engagement SDK: Ineligible order keeps its message
- **WHEN** `CreateReview` is called for an order that is not delivered or not the caller's
- **THEN** the call returns `FailedPrecondition` with message `order is not eligible for review`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateReviewIneligibleKeepsMessage`

#### Scenario: Engagement SDK: Open dispute for a return keeps its message
- **WHEN** a buyer opens a second dispute for a `return_id` that already has an OPEN dispute, the store failing with SQLSTATE 23505 wrapped by `ErrOpenDisputeExists`
- **THEN** the call returns `AlreadyExists` with reason DISPUTE_OPEN and message `an open dispute already exists for this return`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeOpenExistsKeepsMessage`

#### Scenario: Engagement SDK: Unknown or foreign order is not found
- **WHEN** a buyer calls `CreateDispute` with a return and an order id unknown to `order`, and then with a return of an order whose buyer is someone else
- **THEN** both calls return `NotFound` with message `return not found` and no dispute row exists
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeOrderNotFoundKeepsMessage`

#### Scenario: Engagement SDK: Unknown return or return of another order is not found
- **WHEN** a buyer calls `CreateDispute` with a `return_id` unknown to `order`, and then with a return that belongs to another order
- **THEN** both calls return `NotFound` with message `return not found`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnNotFoundKeepsMessage`

#### Scenario: Engagement SDK: A return that cannot be escalated is refused
- **WHEN** a buyer calls `CreateDispute` with a `return_id` for which `order` refuses the hold with `FailedPrecondition`
- **THEN** the call returns `FailedPrecondition` with reason DISPUTE_NOT_ALLOWED and message `return cannot be escalated` and no dispute row exists
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeReturnCannotEscalateKeepsMessage`

#### Scenario: Engagement SDK: Failing order or return lookup is Unavailable
- **WHEN** `order` answers the hold with `Internal`, `Unavailable`, `PermissionDenied`, `Unimplemented` or not at all
- **THEN** each call returns `Unavailable` with message `return verification unavailable`, the text of `order` appears in none, and no dispute row exists
- **VERIFIED BY**: `engagement` `internal/rpc` `TestCreateDisputeLookupFailureKeepsMessage`

#### Scenario: Engagement SDK: Order listing with a failing lookup is Unavailable
- **WHEN** a buyer calls `ListOrderDisputes` and `order` returns an error that is not `NotFound`
- **THEN** the call returns `Unavailable` with message `order verification unavailable`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestListOrderDisputesLookupFailureKeepsMessage`

#### Scenario: Engagement SDK: Unknown question is not found
- **WHEN** `AnswerQuestion` is called with an unknown question id, with and without `is_shop_reply`
- **THEN** both calls return `NotFound` with message `question not found`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAnswerQuestionNotFoundKeepsMessage`

#### Scenario: Engagement SDK: Context errors keep their codes
- **WHEN** a store call returns `context.Canceled` and another returns `context.DeadlineExceeded`
- **THEN** the RPCs return `Canceled` and `DeadlineExceeded` respectively
- **VERIFIED BY**: `engagement` `internal/rpc` `TestErrorTableContextErrors`

#### Scenario: Engagement SDK: Unmapped error is a fixed Internal
- **WHEN** a store call returns `errors.New("connection refused to 10.0.0.7:5432")`
- **THEN** the RPC returns `Internal` with message `internal error` and the text "10.0.0.7" appears in the server log only
- **VERIFIED BY**: `engagement` `internal/rpc` `TestErrorTableHidesInternalDetail`

#### Scenario: Engagement SDK: Domain sentinels keep their codes and messages
- **WHEN** each sentinel of the table is returned by the service layer, bare and wrapped with `fmt.Errorf("...: %w", err)`
- **THEN** the RPC code and message equal the row of the table for every sentinel, and the wrapping text appears in neither
- **VERIFIED BY**: `engagement` `internal/rpc` `TestErrorTableKeepsDomainCodes`

#### Scenario: Engagement SDK: A status error from the audit gate passes through
- **WHEN** the audit gate returns `Unavailable` `audit trail unavailable` to a handler
- **THEN** the RPC returns that code and message unchanged and not `Internal`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAuditGateStatusPassesThroughTable`

### Requirement: Principals come from the SDK and every RPC keeps its present gate

The server SHALL resolve the caller from the gateway-forwarded `x-principal-*` metadata with `sdk/auth`. Each of the 37 `EngagementService` RPCs SHALL have exactly the gate listed here:

| Gate | RPCs |
|---|---|
| a staff permission (a principal of type user holding it, refused in the same way; the scope `admin` alone and a service open none) | `ResolveDispute` (`dispute.decide`), `ListDisputes` (`dispute.view`), `HideReview` and `UnhideReview` (`review.hide`), `ListHiddenReviews` (`review.view`), `ListReports` (`report.view`), `ResolveReport` (`report.decide`) |
| `engagement:write` (no principal gets `Unauthenticated`, a principal without the scope `PermissionDenied`, both before any store call) | `AddFavorite`, `RemoveFavorite`, `FollowSeller`, `UnfollowSeller`, `CreateReview`, `ReplyToReview`, `MarkReviewHelpful`, `AskQuestion`, `AnswerQuestion`, `CreateDispute`, `CreateReport`, `CreateCollection`, `AddToCollection`, `RemoveFromCollection` |
| `engagement:read` (same answers as above) | `IsFavorite`, `ListFavorites`, `IsFollowing`, `ListFollowedSellers`, `ListFollowedListings`, `GetDispute`, `ListOrderDisputes`, `ListCollections`, `ListCollectionItems` |
| none (public: no principal and no scope required, an anonymous caller is served) | `RecordView`, `GetRecentlyViewed`, `GetListingStats`, `ListReviews`, `GetListingRatingSummary`, `GetShopRatingSummary`, `ListQuestionsByListing` |

The 7 + 14 + 9 + 7 rows cover all 37 RPCs. Behaviour of the public RPCs for an anonymous caller stays as today: `RecordView` counts the view with an empty user id, `GetRecentlyViewed` returns an empty list with no error, the others do not look at the caller. The gates are enforced with `auth.RequireScopes` and `auth.RequireAdmin`-equivalent helpers over `sdk/auth`; the client-visible text of an auth refusal MAY differ from today's text (`no principal on context`, `insufficient_scope: missing ...`), the codes SHALL NOT. Dispute reads and creation SHALL stay limited to the parties of the order, reads also to `dispute.view`, and the seller SHALL get the typed fields of a dispute empty; a stranger SHALL get the `NotFound` or `PermissionDenied` answers listed in the error table requirement, never a dispute row. `is_shop_reply` SHALL be honoured only for the listing owner; any other caller gets an ordinary answer (no denial), and an unknown question stays `NotFound`.

#### Scenario: Engagement SDK: Anonymous caller is unauthenticated on admin RPCs
- **WHEN** a call without principal metadata reaches each of the seven staff RPCs
- **THEN** each returns `Unauthenticated` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestAdminRpcsRejectAnonymous`

#### Scenario: Engagement SDK: Non-admin is denied on admin RPCs
- **WHEN** a user principal with scope `user` calls each of the seven staff RPCs with an invalid request body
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
- **THEN** the descriptor has 37 methods, each appears in exactly one row (7 staff, 14 write, 9 read, 7 public), and an unclassified method fails the test
- **VERIFIED BY**: `engagement` `internal/rpc` `TestEveryRpcHasItsGate`

#### Scenario: Engagement SDK: A stranger cannot open or read a dispute
- **WHEN** a user who is neither buyer nor seller nor admin calls `CreateDispute` for a return of the order, then `GetDispute` for an existing dispute of it, then `ListOrderDisputes` for the order
- **THEN** `CreateDispute` returns `NotFound` `return not found` and no dispute row exists, `GetDispute` returns `NotFound` `dispute not found` with the same code and text as for a missing id, and `ListOrderDisputes` returns `PermissionDenied` `not a party to this order`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestDisputePartiesOnly`

#### Scenario: Engagement SDK: A non-owner's shop reply is downgraded to an ordinary answer
- **WHEN** a seller who does not own the listing answers a question on it with `is_shop_reply` set
- **THEN** the call returns OK, the stored answer is not marked as a shop reply and the question has that one ordinary answer
- **VERIFIED BY**: `engagement` `internal/rpc` `TestShopReplyOwnerOnly`

### Requirement: Privileged actions run behind the audit gate

`HideReview`, `ResolveDispute` and `ResolveReport` SHALL call `auditx.Gate.Do` after authorization, validation, loading and transition checks, with the event they write today (`review.hide`, `dispute.resolve`, `report.resolve`, same actor, target and metadata keys; `dispute.resolve` also has `awarded_value`), and SHALL run the state change only as the gate's action. When the audit write fails or times out, the RPC SHALL return `Unavailable` with the message `audit trail unavailable` and the state SHALL be unchanged. The write is bounded by the gate's fixed 2 s. `UPSTREAM_AUDIT_ADDR` is required in every `ENV`, so the gate always has a writer: no nil writer and no mode without an audit connection exists in the binary. The action's own error SHALL reach the caller unchanged, and a retry SHALL write a new audit event.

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
- **THEN** the call returns `Unavailable` with message `audit trail unavailable`, the dispute keeps its status and no `DisputeChanged` row is enqueued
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

## REMOVED Requirements

### Requirement: Calls to order and audit carry a service principal

**Reason**: It gives every call to `order` the scope `order.read` and names the lookup of a return, which is gone.

**Migration**: "Each call to order and audit carries its own service scope" keeps the other scenarios and gives the hold a scope of its own.

### Requirement: Engagement facts are written to the SDK outbox as full envelopes

**Reason**: It names `DisputeResolved`, its key and an event id that is always random.

**Migration**: "Every engagement fact is one envelope in the SDK outbox" keeps the other scenarios, with `DisputeChanged`.
