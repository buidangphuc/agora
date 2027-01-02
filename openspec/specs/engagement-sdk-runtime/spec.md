# engagement-sdk-runtime Specification

## Purpose
Defines how `engagement` runs on the Go SDK: migrations, required database, health, error mapping and the access gate of each RPC.

## Requirements

### Requirement: The database is required at boot and readiness follows it

`app.Run` SHALL open Postgres with `postgres.Open` in every `ENV` and SHALL return an error before the gRPC port opens when the database is unreachable. The health server SHALL register one readiness check, `postgres`; Kafka SHALL NOT be a readiness check (readiness is Postgres only, because engagement has no required upstream health check: `order` and `audit` are called per request and fail the request, not the pod). The overall status (service name empty) SHALL be NOT_SERVING while the check fails. The `liveness` service SHALL stay SERVING while the check fails. A Kafka outage SHALL NOT change either status.

#### Scenario: Engagement SDK: Unreachable database fails boot
- **WHEN** `app.Run` starts with a `DATABASE_URL` that points at a closed port
- **THEN** it returns an error within 6 s and the gRPC port is never opened
- **VERIFIED BY**: `engagement` `internal/app` `TestRunFailsFastWhenDatabaseUnreachable`

#### Scenario: Engagement SDK: Database outage flips readiness but not liveness
- **WHEN** the running service loses its Postgres connection
- **THEN** within two health intervals `Check("")` returns NOT_SERVING while `Check("liveness")` still returns SERVING
- **VERIFIED BY**: `engagement` `internal/app` `TestHealthLivenessSurvivesDatabaseOutage`

#### Scenario: Engagement SDK: Kafka outage keeps the service ready
- **WHEN** the broker stops while the service runs and a buyer calls `AddFavorite`
- **THEN** `Check("")` stays SERVING, the call returns OK and one pending `FavoriteAdded` row exists in `engagement_outbox_events`
- **VERIFIED BY**: `engagement` `internal/app` `TestKafkaOutageKeepsReadinessAndQueuesFact`

#### Scenario: Engagement SDK: Shutdown drains before workers stop
- **WHEN** the process receives SIGTERM while an RPC that writes an outbox row is in flight
- **THEN** both health names report NOT_SERVING, the in-flight RPC completes with OK, and only after the gRPC server returned do the relayer, the retention job, the sweep and the listing consumer stop
- **VERIFIED BY**: `engagement` `internal/app` `TestShutdownOrder`

#### Scenario: Engagement SDK: Liveness answers fast
- **WHEN** `Check("liveness")` is called 1000 times while Postgres is down
- **THEN** every answer is SERVING and the 99th percentile latency is under 5 ms
- **VERIFIED BY**: `engagement` `internal/app` `TestLivenessCheckLatency`

#### Scenario: Engagement SDK: A committed fact reaches the topic within 2 s
- **WHEN** a buyer calls `AddFavorite` with `OUTBOX_POLL_INTERVAL` at its default of 1 s and a healthy broker
- **THEN** the `FavoriteAdded` envelope is read from `engagement.events` within 2 s of the call returning
- **VERIFIED BY**: `engagement` `internal/events` `TestFactReachesTopicWithinTwoSeconds`

### Requirement: gRPC errors go through one error table

Every error that a handler gets back from the service layer or the store SHALL be converted by `grpcx.Status` with one `ErrorTable` whose rules carry the code and the client-visible message of today's handlers (the SDK would otherwise send the sentinel's own text). The table SHALL contain exactly these rules, in this order (every sentinel declared in `internal/engagement` and `internal/store` appears in a row, and `TestErrorTableKeepsDomainCodes` iterates the same list):

| Sentinel | Code | Message |
|---|---|---|
| `ErrOrderNotEligible` | `FailedPrecondition`, reason REVIEW_NOT_ELIGIBLE | `order is not eligible for review` |
| `ErrOrderUnavailable` | `Unavailable` | `order verification unavailable` |
| `ErrDuplicateReview` | `AlreadyExists`, reason REVIEW_EXISTS | the sentinel text |
| `ErrTextRefused` | `InvalidArgument`, reason REVIEW_TEXT_REFUSED | the sentinel text |
| `ErrEmptyReply` | `InvalidArgument` | the sentinel text |
| `ErrReplyTooLong` | `InvalidArgument`, reason REPLY_TOO_LONG with `limit` | the sentinel text |
| `ErrReplyExists` | `AlreadyExists`, reason REVIEW_REPLY_EXISTS | the sentinel text |
| `ErrNotReviewSeller` | `PermissionDenied` | the sentinel text |
| `ErrOpenDisputeExists` | `AlreadyExists`, reason DISPUTE_OPEN | the sentinel text |
| `upstream.ErrDisputeOpen` | `AlreadyExists`, reason DISPUTE_OPEN | the sentinel text |
| `ErrInvalidCursor` | `InvalidArgument` | `invalid cursor` |
| `ErrReviewNotFound` | `NotFound` | the sentinel text |
| `ErrQuestionNotFound` | `NotFound` | the sentinel text |
| `ErrCollectionNotFound` | `NotFound` | the sentinel text |
| `ErrReportNotFound` | `NotFound` | the sentinel text |
| `ErrDisputeNotFound` | `NotFound` | the sentinel text |
| `upstream.ErrOrderNotFound` | `NotFound` | the sentinel text |
| `upstream.ErrReturnNotFound` | `NotFound` | the sentinel text |
| `upstream.ErrDisputeNotAllowed` | `FailedPrecondition`, reason DISPUTE_NOT_ALLOWED | the sentinel text |
| `upstream.ErrHoldUnavailable` | `Unavailable` | the sentinel text |
| `ErrDisputeClosed` | `FailedPrecondition`, reason DISPUTE_CLOSED | the sentinel text |
| `ErrInvalidTransition` | `FailedPrecondition`, reason DISPUTE_TRANSITION_NOT_ALLOWED | the sentinel text |
| `ErrDisputeNotInState` | `FailedPrecondition`, reason DISPUTE_STATE_CHANGED | the sentinel text |
| `ErrReportClosed` | `FailedPrecondition`, reason REPORT_CLOSED | the sentinel text |
| `ErrOwnListing` | `FailedPrecondition`, reason REPORT_OWN_LISTING | the sentinel text |
| `ErrInvalidDisputeStatus` | `InvalidArgument` | the sentinel text |
| `ErrRulingRequired` | `InvalidArgument` | the sentinel text |
| `ErrRulingNotAllowed` | `InvalidArgument` | the sentinel text |
| `ErrAwardInvalid` | `InvalidArgument`, reason AWARD_INVALID with `award_limit` and `award_fixed` | the sentinel text |
| `ErrInvalidRating` | `InvalidArgument` | the sentinel text |
| `ErrEmptyListing` | `InvalidArgument` | the sentinel text |
| `ErrEmptyReviewID` | `InvalidArgument` | the sentinel text |
| `ErrEmptySeller` | `InvalidArgument` | the sentinel text |
| `ErrReasonTooLong` | `InvalidArgument`, reason MODERATION_NOTE_TOO_LONG with `limit` | the sentinel text |
| `ErrEmptyQuestionText` | `InvalidArgument` | the sentinel text |
| `ErrEmptyAnswerText` | `InvalidArgument` | the sentinel text |
| `ErrQuestionTooLong` | `InvalidArgument`, reason QUESTION_TOO_LONG with `limit` | the sentinel text |
| `ErrAnswerTooLong` | `InvalidArgument`, reason ANSWER_TOO_LONG with `limit` | the sentinel text |
| `ErrQATextRefused` | `InvalidArgument`, reason QA_TEXT_REFUSED | the sentinel text |
| `ErrEmptyQuestionID` | `InvalidArgument` | the sentinel text |
| `ErrEmptyUserID` | `InvalidArgument` | the sentinel text |
| `ErrEmptyDisputeID` | `InvalidArgument` | the sentinel text |
| `ErrEmptyOrderID` | `InvalidArgument` | the sentinel text |
| `ErrEmptyClaimantID` | `InvalidArgument` | the sentinel text |
| `ErrModerationNoteRequired` | `InvalidArgument`, reason MODERATION_NOTE_REQUIRED | the sentinel text |
| `ErrModerationReasonRequired` | `InvalidArgument` | the sentinel text |
| `ErrCommentTooLong` | `InvalidArgument`, reason REVIEW_COMMENT_TOO_LONG with `limit` | the sentinel text |
| `ErrTooManyPictures` | `InvalidArgument`, reason REVIEW_PICTURES_TOO_MANY with `limit` | the sentinel text |
| `ErrPictureKeyInvalid` | `InvalidArgument` | the sentinel text |
| `ErrEmptyReturnID` | `InvalidArgument` | the sentinel text |
| `ErrDisputeIDTooLong` | `InvalidArgument` | the sentinel text |
| `ErrDisputeReasonTooLong` | `InvalidArgument`, reason DISPUTE_NOTE_TOO_LONG with `limit` | the sentinel text |
| `ErrDisputeNoteRequired` | `InvalidArgument`, reason DISPUTE_NOTE_REQUIRED | the sentinel text |
| `ErrDisputeCodeRequired` | `InvalidArgument` | the sentinel text |
| `ErrResolutionTooLong` | `InvalidArgument`, reason RESOLUTION_TOO_LONG with `limit` | the sentinel text |
| `ErrDisputeTextInvalid` | `InvalidArgument` | the sentinel text |
| `ErrTooManyEvidence` | `InvalidArgument`, reason EVIDENCE_TOO_MANY with `limit` | the sentinel text |
| `ErrEmptyCollectionName` | `InvalidArgument` | the sentinel text |
| `ErrCollectionNameLong` | `InvalidArgument`, reason COLLECTION_NAME_TOO_LONG with `limit` | the sentinel text |
| `ErrEmptyCollectionID` | `InvalidArgument` | the sentinel text |
| `ErrInvalidReportTarget` | `InvalidArgument` | the sentinel text |
| `ErrInvalidReportReason` | `InvalidArgument` | the sentinel text |
| `ErrReportNoteTooLong` | `InvalidArgument`, reason REPORT_NOTE_TOO_LONG with `limit` | the sentinel text |
| `ErrReportNoteRequired` | `InvalidArgument`, reason REPORT_NOTE_REQUIRED | the sentinel text |
| `ErrEmptyReportID` | `InvalidArgument` | the sentinel text |
| `ErrInvalidReportStatus` | `InvalidArgument` | the sentinel text |
| `ErrResolutionNoteRequired` | `InvalidArgument` | the sentinel text |
| `ErrResolutionNoteTooLong` | `InvalidArgument`, reason REPORT_RESOLUTION_TOO_LONG with `limit` | the sentinel text |
| `ErrReportCapReached` | `ResourceExhausted`, reason REPORT_CAP_REACHED with `limit` | the sentinel text |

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

### Requirement: The relayer publishes facts per record key and never parks on a transient error

`outbox.Relayer` SHALL publish rows to `ENGAGEMENT_EVENTS_TOPIC` with the record key equal to the aggregate id, in `seq` order for each key, claiming `OUTBOX_BATCH_SIZE` rows every `OUTBOX_POLL_INTERVAL`. A transient publish error (broker down, timeout) SHALL leave the row pending and retried with capped backoff and SHALL NOT park it. Published rows older than 7 days SHALL be deleted by a job that runs at start and every hour; pending rows SHALL never be deleted. With two replicas running, each event id SHALL appear exactly once on the topic. Order is the relayer's `seq` order, which is insert order; two transactions that write the same key concurrently can commit in the opposite order, and the topic then follows `seq`, not commit.

#### Scenario: Engagement SDK: Facts of one key arrive in order
- **WHEN** a buyer favourites and then unfavourites listing `L1`
- **THEN** `FavoriteAdded` then `FavoriteRemoved` for `L1` are read from `engagement.events` in that order with key `L1`
- **VERIFIED BY**: `engagement` `internal/events` `TestRelayPublishesPerKeyInOrder`

#### Scenario: Engagement SDK: Broker outage delays but does not lose a fact
- **WHEN** the broker is stopped, a buyer follows a seller, and the broker is started again
- **THEN** one `SellerFollowed` envelope for that buyer and seller appears on `engagement.events` and the row is not parked
- **VERIFIED BY**: `engagement` `internal/events` `TestRelayTransientErrorsNeverPark`

#### Scenario: Engagement SDK: Retention keeps pending rows
- **WHEN** the retention job runs over a published row aged 8 days, a published row aged 6 days and a pending row aged 30 days
- **THEN** only the 8-day published row is deleted
- **VERIFIED BY**: `engagement` `internal/events` `TestOutboxRetentionPurgesPublishedOnly`

#### Scenario: Engagement SDK: Two relayers publish a row once
- **WHEN** two relayers run over 50 pending rows
- **THEN** each of the 50 event ids appears exactly once on the topic
- **VERIFIED BY**: `engagement` `internal/events` `TestTwoRelayersPublishOnce`

### Requirement: The initial migration creates the SDK outbox

The initial migration `0001_init` SHALL create `engagement_outbox_events` with the SDK schema (`outbox.SchemaSQL`) next to the unused legacy `outbox` table. Its down migration SHALL remove the whole schema of the service.

#### Scenario: Engagement SDK: Down migration removes the schema
- **WHEN** `0001_init` is applied and then reverted
- **THEN** no table, index or sequence of the service remains
- **VERIFIED BY**: `engagement` `internal/store` `TestInitialMigrationFilesAndDown`

#### Scenario: Engagement SDK: Service role keeps its grants
- **WHEN** `0001_init` is applied by the migration owner role
- **THEN** the service role can insert into and select from `engagement_outbox_events` and the legacy `outbox` table
- **VERIFIED BY**: `engagement` `internal/store` `TestMigrationFolder`

### Requirement: The follow feed lists published listings of followed sellers

`seller_listings` SHALL be kept in step with `KAFKA_LISTING_TOPIC` by the `ListingEventHandler`, and `ListFollowedListings` SHALL return from it, for the caller only, the listings of the sellers the caller follows. A `ListingChanged` event whose listing is `PUBLISHED` (created or updated) SHALL upsert the row `(seller_id, listing_id)` with the event's `occurred_at` as `created_at`; the first `created_at` and a single owner per listing SHALL be kept on redelivery and on later updates. A `ListingChanged` with change type `DELETED`, or with any status other than `PUBLISHED`, SHALL remove the row; removing an unknown listing SHALL be a no-op. Events older than the last applied event of the listing are left out ("An old listing event does not change the follow feed"). Any other event type SHALL be ignored with a nil result. An event with no listing id, or a published listing with no seller id, SHALL make the handler return an error (the consumer retries it and then parks it). The feed SHALL be ordered newest first (`created_at` descending, listing id descending on ties) with keyset paging that a new head row does not shift, the caller never sees a seller the caller does not follow, and a caller who follows nobody gets an empty feed with total 0.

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

### Requirement: Closed reports are swept on a schedule by the lifecycle

The report retention sweep SHALL be a `lifecycle.Every` worker with interval `REPORT_SWEEP_INTERVAL` that runs once at start and then on every tick, with cutoff now minus `REPORT_RETENTION_DAYS`, in batches of 500, and stops when the service shuts down. A failing run SHALL be logged and SHALL NOT stop the worker. Batches committed before a failure SHALL stay committed.

#### Scenario: Engagement SDK: Sweep runs at start and on each tick
- **WHEN** the worker starts with a fake clock and two ticks arrive
- **THEN** the sweep is called 3 times, each with cutoff now minus 730 days, and the worker returns nil when its context ends
- **VERIFIED BY**: `engagement` `internal/app` `TestSweepRunsAtStartAndEveryInterval`

#### Scenario: Engagement SDK: A failing sweep does not stop the worker
- **WHEN** the first sweep run returns an error and a tick follows
- **THEN** the sweep is called again on the tick
- **VERIFIED BY**: `engagement` `internal/app` `TestSweepFailureDoesNotStopWorker`

#### Scenario: Engagement SDK: Batch boundary
- **WHEN** 1200 closed reports older than the cutoff exist and a failure happens in batch 2
- **THEN** 500 reports stay redacted, and the next run redacts the remaining 700
- **VERIFIED BY**: `engagement` `internal/engagement` `TestSweepReportsFailureKeepsEarlierBatchAndResumes`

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

### Requirement: Settings come from the SDK groups, name every variable and refuse an unrecognised ENV

`engagement` SHALL load its settings with `config.Load` of go-sdk from the groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox`, `Audit`, `LogKeyFP` and the service groups `Events` (`KAFKA_CONSUMER_GROUP`, `KAFKA_LISTING_TOPIC`, `ENGAGEMENT_EVENTS_TOPIC`), `Upstream` (`UPSTREAM_ORDER_ADDR`, `UPSTREAM_AUDIT_ADDR`, `UPSTREAM_IDENTITY_ADDR`) and `Reports` (`REPORT_RETENTION_DAYS`, `REPORT_SWEEP_INTERVAL`). `ENV`, `GRPC_PORT` (positive, no SDK default), `DATABASE_URL`, `UPSTREAM_ORDER_ADDR`, `UPSTREAM_AUDIT_ADDR` and `UPSTREAM_IDENTITY_ADDR` SHALL be required in every `ENV`: every upstream the service calls has a required address and there is no mode without it; the SDK `Audit` group alone would accept an empty address in `local` and `test`, so the service SHALL add its own check after the SDK groups. The service image and `.env.example` SHALL keep supplying `GRPC_PORT=50054`. The service SHALL NOT declare `DATABASE_ENABLED`, `KAFKA_ENABLED`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL`, `SHUTDOWN_GRACE_SECONDS` or `UPSTREAM_CALL_TIMEOUT_SECONDS`: every call to `order` and `audit` is bounded by the SDK's fixed 2 s. `Load` SHALL refuse `GRPC_REFLECTION_ENABLED=true` whenever `ENV` is anything other than `local` or `test`. An `ENV` outside `local`, `test`, `staging`, `stage`, `prod` and `production` (the four strict names matched case-insensitively), for example `dev`, SHALL fail `Load` with an error that names `ENV`, whatever the other settings are. When `ENV` is staging, stage, prod or production (case-insensitive), `Load` SHALL also refuse an empty `KAFKA_BROKERS` or `LOG_KEY_FP_SECRET`. `.env.example` SHALL list exactly the declared variables.

#### Scenario: Engagement SDK: Missing ENV is refused
- **WHEN** `Load` runs with `ENV` unset and `GRPC_PORT=50054`, `DATABASE_URL`, the three upstream addresses set
- **THEN** it returns an error that names `ENV`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesMissingEnv`

#### Scenario: Engagement SDK: Empty database url is refused in every ENV
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, the three upstream addresses set and an empty `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyDatabaseURL`

#### Scenario: Engagement SDK: Empty order address is refused in every ENV
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, `DATABASE_URL` and `UPSTREAM_AUDIT_ADDR` set and an empty `UPSTREAM_ORDER_ADDR`
- **THEN** it returns an error that names `UPSTREAM_ORDER_ADDR`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyOrderAddr`

#### Scenario: Engagement SDK: Empty audit address is refused in every ENV
- **WHEN** `Load` runs with otherwise valid settings and an empty `UPSTREAM_AUDIT_ADDR`, once with `ENV=local` and once with `ENV=test`
- **THEN** each call returns an error that names `UPSTREAM_AUDIT_ADDR`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyAuditAddr`

#### Scenario: Engagement SDK: Missing port is refused
- **WHEN** `Load` runs with `ENV=local`, `DATABASE_URL`, the three upstream addresses set and `GRPC_PORT` unset, and then with `GRPC_PORT=` empty
- **THEN** both calls return an error that names `GRPC_PORT`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesMissingGRPCPort`

#### Scenario: Engagement SDK: Removed switches are not declared and have no effect
- **WHEN** `Load` runs with valid settings including `GRPC_PORT=50054` and also `DATABASE_ENABLED=false`, `KAFKA_ENABLED=false`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL=1h` and `UPSTREAM_CALL_TIMEOUT_SECONDS=30`
- **THEN** it succeeds with the database still required, `DeclaredEnvKeys` contains none of the five removed names, and the outbox poll interval is the `OUTBOX_POLL_INTERVAL` default of 1 s
- **VERIFIED BY**: `engagement` `internal/config` `TestRemovedSwitchesAreNotDeclared`

#### Scenario: Engagement SDK: Strict ENV refuses reflection
- **WHEN** `Load` runs with otherwise valid settings and `GRPC_REFLECTION_ENABLED=true`, once with `ENV=staging` and once with `ENV=prod`
- **THEN** each call returns an error that names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `engagement` `internal/config` `TestStrictEnvRefusesReflection`

#### Scenario: Engagement SDK: Unrecognised ENV fails at load
- **WHEN** `Load` runs with otherwise valid settings and `ENV=dev`, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** each call returns an error that names `ENV`
- **VERIFIED BY**: `engagement` `internal/config` `TestUnrecognisedEnvFailsAtLoad`

#### Scenario: Engagement SDK: Local and test ENV allow reflection
- **WHEN** `Load` runs with `GRPC_REFLECTION_ENABLED=true` and `ENV=local`, and then with `ENV=test`
- **THEN** both calls succeed with reflection true
- **VERIFIED BY**: `engagement` `internal/config` `TestLocalAndTestAllowReflection`

#### Scenario: Engagement SDK: Strict ENV requires brokers, audit address and fingerprint secret
- **WHEN** `Load` runs with `ENV=prod`, `GRPC_PORT=50054`, `DATABASE_URL` and `UPSTREAM_ORDER_ADDR` set and `KAFKA_BROKERS`, `UPSTREAM_AUDIT_ADDR` and `LOG_KEY_FP_SECRET` all empty
- **THEN** it returns one error that names all three variables (the audit address is refused in every `ENV`, brokers and secret only in a strict one)
- **VERIFIED BY**: `engagement` `internal/config` `TestStrictEnvRequiresBrokersAuditAndSecret`

#### Scenario: Engagement SDK: Local defaults
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, a `DATABASE_URL`, and the three upstream addresses only
- **THEN** it succeeds, `GRPC_PORT` is 50054, reflection is false, the listing topic is `listing.events`, the consumer group is `engagement.feed`, the events topic is `engagement.events` and `REPORT_RETENTION_DAYS` is 730
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadLocalDefaults`

#### Scenario: Engagement SDK: Example file matches the declared variables
- **WHEN** `.env.example` and the declared variables of the settings are compared in both directions
- **THEN** no variable is missing on either side
- **VERIFIED BY**: `engagement` `internal/config` `TestEnvExampleInSync`

### Requirement: The listing.events consumer runs on the SDK consumer with a retry budget

The service SHALL consume `KAFKA_LISTING_TOPIC` with group `KAFKA_CONSUMER_GROUP`, a fresh group starting at the earliest offset, through `consume.NewConsumer` with DLQ topic `<topic>.dlq`, handing each record to the `ListingEventHandler` of the requirement above. The consumer SHALL retry a failing record by a budget of 25 s per record (`RetryBudget`, no `MaxAttempts`) and SHALL poll one record at a time (`MaxPollRecords` 1), so one poll takes at most the budget plus one handler call and stays under the 60 s group rebalance timeout. A record whose bytes cannot be decoded SHALL go to the DLQ after one attempt; any other handler failure SHALL be retried, with at least 2 attempts, until the budget is spent and then go to the DLQ, after which the offset advances. When a record cannot be handled and its DLQ produce fails with an error that is not a transient broker error, the consumer SHALL return an error, the offset SHALL NOT advance and the process SHALL exit non-zero.

#### Scenario: Engagement SDK: Undecodable record is dead-lettered after one attempt
- **WHEN** a record with bytes that are not an `EventEnvelope` is consumed
- **THEN** it is produced to `listing.events.dlq` with its original key and value after exactly 1 handler attempt and the offset advances (a record that decodes but fails the handler, for example one with an empty listing id, takes the retry-budget path of the next scenario)
- **VERIFIED BY**: `engagement` `internal/events` `TestUndecodableRecordGoesStraightToDLQ`

#### Scenario: Engagement SDK: Failing record is parked within the retry budget
- **WHEN** the store fails every call for a valid record and the consumer runs with a retry budget of at most 500 ms
- **THEN** the handler is called at least 2 times for that record, the record is produced to `listing.events.dlq` once the budget is spent, and the offset advances
- **VERIFIED BY**: `engagement` `internal/events` `TestFailingRecordParkedWithinTheRetryBudget`

#### Scenario: Engagement SDK: Unparkable record stops the service
- **WHEN** the handler keeps failing until the retry budget is spent and the DLQ produce also fails with an error that is not a transient broker error
- **THEN** the consumer returns an error, the offset does not advance, and `app.Run` returns that error
- **VERIFIED BY**: `engagement` `internal/app` `TestConsumerFailureStopsService`

#### Scenario: Engagement SDK: A new group backfills from the start
- **WHEN** the topic holds 3 published-listing events and a service with a new consumer group starts
- **THEN** `seller_listings` holds the 3 rows
- **VERIFIED BY**: `engagement` `internal/events` `TestNewGroupBackfillsFromEarliest`

### Requirement: engagement follows the ADR-0016 layout and keeps no runtime fallback

`contexts/community/engagement` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/community/engagement` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run`. The packages `bootstrap`, `grpcserver`, `observability`, `interceptor`, `handler`, `service`, `repository` and `consumer` SHALL NOT exist. Non-test Go files SHALL NOT contain `InMemory`, `Noop` or `RequireDurableStorage`, no non-test file SHALL import the fake-store package `internal/store/storetest`, and the service SHALL NOT read an environment variable that switches Postgres, Kafka, the outbox, a consumer or the sweep on or off.

#### Scenario: Engagement SDK: Old packages are gone
- **WHEN** the packages under `internal/` are listed
- **THEN** none of `bootstrap`, `grpcserver`, `observability`, `interceptor`, `handler`, `service`, `repository`, `consumer` is present and `app`, `config`, `rpc`, `engagement`, `store`, `events`, `upstream` are
- **VERIFIED BY**: `engagement` `internal/docs` `TestLayoutFollowsADR0016`

#### Scenario: Engagement SDK: No fallback code in the binary
- **WHEN** every non-test `.go` file under `cmd` and `internal` is scanned
- **THEN** none contains `InMemory`, `Noop`, `RequireDurableStorage`, `DATABASE_ENABLED`, `KAFKA_ENABLED` or `_ENABLED` other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, and none outside `internal/store/storetest` imports `internal/store/storetest`
- **VERIFIED BY**: `engagement` `internal/docs` `TestNoRuntimeFallbacks`

#### Scenario: Engagement SDK: A reintroduced enable flag fails the scan
- **WHEN** the scan runs over a fixture tree whose non-test file declares `KAFKA_ENABLED` or constructs `NewInMemoryRepository`
- **THEN** the scan reports a violation for that file and the layout gate fails
- **VERIFIED BY**: `engagement` `internal/docs` `TestNoRuntimeFallbacksDetectsViolation`

#### Scenario: Engagement SDK: Makefile uses the shared files
- **WHEN** the files of `engagement` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `engagement` `internal/docs` `TestMakefileUsesSharedFiles`

### Requirement: engagement never migrates at boot

`app.Run` SHALL NOT apply any migration. The SQL is in `contexts/community/migrations/engagement`.

#### Scenario: Engagement SDK: The service never migrates at boot
- **WHEN** `app.Run` starts against a database on which no migration was applied
- **THEN** no table of the service and no `schema_migrations` row exists after `app.Run` returned
- **VERIFIED BY**: `engagement` `internal/app` `TestRunDoesNotMigrate`

### Requirement: An old listing event does not change the follow feed
`seller_listing_events` SHALL hold the `occurred_at` of the last applied event of every listing, also of a removed one. An upsert or a removal SHALL store its time and change `seller_listings` in one transaction, and SHALL change nothing when a later time is stored. An event of the same time SHALL be applied, so a redelivery ends in the same state. An event without `occurred_at` SHALL be applied only while no time is stored for the listing. The rows are never purged.

#### Scenario: Follow feed order: A replayed publish does not bring a deleted listing back
- **WHEN** a listing is published at T1 and deleted at T2, and the event of T1 is delivered again
- **THEN** the feed stays empty, and a publish at T3 shows the listing with the time T3
- **VERIFIED BY**: `contexts/community/engagement/internal/store/feed_order_test.go` `TestAReplayedPublishDoesNotBringAListingBack`, `contexts/community/engagement/internal/events/listing_order_test.go` `TestReplayAfterDeleteKeepsTheFeedEmpty`

#### Scenario: Follow feed order: An old removal does not hide a live listing
- **WHEN** a listing is published at T2, and a change to draft or a deletion of T1 arrives
- **THEN** the listing stays in the feed
- **VERIFIED BY**: `contexts/community/engagement/internal/events/listing_order_test.go` `TestOldRemovalKeepsTheListing`

#### Scenario: Follow feed order: Parallel events end with the later one
- **WHEN** a publish of T1 and a removal of T2 of one listing are applied at the same time, many times
- **THEN** the feed never holds the listing at the end
- **VERIFIED BY**: `contexts/community/engagement/internal/store/feed_order_test.go` `TestParallelEventsEndWithTheLaterOne`

#### Scenario: Follow feed order: An event without a time yields to a stored time
- **WHEN** an event without `occurred_at` arrives for a listing with a stored time, and for a new listing
- **THEN** the first changes nothing, and the second is applied and stores no time
- **VERIFIED BY**: `contexts/community/engagement/internal/store/feed_order_test.go` `TestAnEventWithoutATimeYields`, `contexts/community/engagement/internal/events/listing_order_test.go` `TestEventWithoutATime`

#### Scenario: Follow feed order: A failed change stores no time
- **WHEN** the change of `seller_listings` fails
- **THEN** the call returns an error and the time is not stored, so the retry is applied
- **VERIFIED BY**: `contexts/community/engagement/internal/store/feed_order_test.go` `TestAFailedChangeStoresNoTime`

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
