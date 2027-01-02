## MODIFIED Requirements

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
