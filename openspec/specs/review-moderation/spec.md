# review-moderation Specification

## Purpose
Admins hide a review with an audited reason, which removes it from review lists and rating summaries for every caller.

## Requirements

### Requirement: Admins hide a review with an audited reason

`EngagementService.HideReview` SHALL be callable only by a user with the staff permission `review.hide`, which the scope `admin` does not replace. It SHALL validate `review_id`, `reason_code` and `reason`, the note (at most 500 characters after trimming whitespace, required with OTHER), write one `audit` event, and only then mark the review hidden (`hidden_at`, `hidden_by`, `hide_reason`). A hidden review SHALL be excluded from ListReviews and from both rating summaries for every caller. The audit event SHALL have `action=review.hide`, `target_type=review`, `target_id` equal to the review id, `actor_id` equal to the moderator's user id, and `metadata` holding `reason`, `reason_code` and `listing_id`.

#### Scenario: Admin hides a review
- **WHEN** a moderator calls HideReview with a valid review id and reason "spam link"
- **THEN** the call returns OK and the review no longer appears in ListReviews for any caller
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewHidesFromList`

#### Scenario: Hide removes the review from both summaries
- **WHEN** a moderator hides a verified 1-star review among verified 5 and 3 star reviews
- **THEN** GetListingRatingSummary and GetShopRatingSummary both return `average_rating` 4.0 and `review_count` 2
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewUpdatesSummaries`

#### Scenario: Audit event carries the required fields
- **WHEN** a moderator with user id "adm-1" hides review "r-1" of listing "L-1" with reason "spam link"
- **THEN** exactly one WriteAuditEvent call is made with action `review.hide`, target_type `review`, target_id "r-1", actor_id "adm-1" and metadata `reason`="spam link", `listing_id`="L-1"
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewAuditEventFields`

#### Scenario: Audit is called as the service principal
- **WHEN** the audit client sends WriteAuditEvent
- **THEN** the outgoing metadata principal is `service-engagement`, type `service`, scopes `audit.write`, and the moderator's own principal metadata is absent
- **VERIFIED BY**: `engagement` `internal/upstream` `TestAuditClientUsesServicePrincipal`

#### Scenario: Audit is written before the hide
- **WHEN** HideReview runs
- **THEN** the audit call happens-before the repository hide call (recorded call order is audit, then hide)
- **VERIFIED BY**: `engagement` `internal/engagement` `TestHideReviewAuditBeforeHide`

#### Scenario: Audit failure leaves the review visible
- **WHEN** `audit` returns an error or times out during HideReview
- **THEN** the call returns `Unavailable`, the review's `hidden_at` is NULL and it still appears in ListReviews
- **VERIFIED BY**: `engagement` `internal/engagement` `TestHideReviewAuditFailureFailsClosed`

#### Scenario: No audit upstream configured
- **WHEN** `Load` runs with `UPSTREAM_AUDIT_ADDR` unset in any `ENV` (the audit connection has no fallback, so HideReview can never run without one)
- **THEN** it returns an error that names `UPSTREAM_AUDIT_ADDR` and no server is built
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyAuditAddr`

#### Scenario: Hide failure after audit is Internal and retryable
- **WHEN** the audit write succeeds and the repository hide update fails, then the call is retried with the repository healthy
- **THEN** the first call returns `Internal`, the retry returns OK, the review is hidden, and the audit trail holds 2 `review.hide` events for the review (audit is at-least-once: the failed attempt and the retry)
- **VERIFIED BY**: `engagement` `internal/engagement` `TestHideReviewUpdateFailureInternalThenRetry`

#### Scenario: Hiding an already hidden review is idempotent
- **WHEN** a moderator hides a review that is already hidden
- **THEN** the call returns OK, `hidden_by` and `hide_reason` keep their first values and no second audit event is written
- **VERIFIED BY**: `engagement` `internal/engagement` `TestHideReviewIdempotentNoSecondAudit`

#### Scenario: Unknown review
- **WHEN** a moderator calls HideReview with an id that does not exist
- **THEN** the call returns `NotFound` and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewNotFound`

#### Scenario: Empty or whitespace reason is rejected
- **WHEN** a moderator calls HideReview with the code OTHER and reason "", and then "   "
- **THEN** both calls return `InvalidArgument`, no audit event is written and the review stays visible
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewEmptyReasonInvalidArgument`

#### Scenario: Reason length boundary
- **WHEN** a moderator calls HideReview with a 500-character reason, and another review with a 501-character reason
- **THEN** the 500-character call returns OK and the 501-character call returns `InvalidArgument`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewReasonLengthBoundary`

#### Scenario: Reason is trimmed before storing
- **WHEN** a moderator calls HideReview with reason "  spam  "
- **THEN** `hide_reason` and the audit metadata reason are both "spam"
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewReasonTrimmed`

#### Scenario: Empty review id is rejected
- **WHEN** a moderator calls HideReview with an empty `review_id`
- **THEN** the call returns `InvalidArgument`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewEmptyIDInvalidArgument`

#### Scenario: Non-admin is denied at the service
- **WHEN** an authenticated buyer, a seller, and a service principal each call HideReview directly on engagement
- **THEN** each call returns `PermissionDenied`, no audit event is written and the review stays visible
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewNonAdminPermissionDenied`

#### Scenario: Authorization is checked before validation
- **WHEN** a buyer calls HideReview with an empty reason and an unknown review id
- **THEN** the call returns `PermissionDenied` (not `InvalidArgument` or `NotFound`) and no audit event is written
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewNonAdminInvalidReasonPermissionDenied`

#### Scenario: Anonymous caller is unauthenticated at the service
- **WHEN** a call with no forwarded principal reaches HideReview
- **THEN** the call returns `Unauthenticated`
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewAnonymousUnauthenticated`

#### Scenario: Hidden review is invisible to the admin too
- **WHEN** a moderator lists reviews of the listing after hiding one
- **THEN** the hidden review is absent from the moderator's ListReviews response
- **VERIFIED BY**: `engagement` `internal/rpc` `TestHideReviewInvisibleToAdminList`

#### Scenario: Other review RPCs treat a hidden review as missing
- **WHEN** a buyer calls MarkReviewHelpful on a hidden review
- **THEN** the call returns `NotFound` and the review's `helpful_count` is unchanged
- **VERIFIED BY**: `engagement` `internal/rpc` `TestMarkHelpfulHiddenReviewNotFound`

#### Scenario: Hide a review end to end
- **WHEN** a moderator hides a review through the gateway with reason "spam link"
- **THEN** ListReviews through the gateway no longer returns it, the listing summary excludes it, and QueryAuditLog (admin) returns one event with action `review.hide`, target_id the review id, actor_id the moderator's id and the reason in metadata
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_hide_test.go` `TestHideReviewUpdatesSummaries`, `TestHideReviewAuditEventFields`; `edge/gateway/internal/edge/policy_edge_hidereview_test.go` `TestHideReviewNonAdminPermissionDenied`; `contexts/community/engagement/internal/upstream/audit_test.go` `TestAuditClientUsesServicePrincipal`; `contexts/audit/audit/internal/rpc/audit_test.go` `TestWriteAuditEventServicePrincipalMayActOnBehalf`; `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPGListReviewsExcludesHidden`

#### Scenario: Re-hide writes no second audit event, end to end
- **WHEN** the moderator hides the same review a second time through the gateway
- **THEN** the call succeeds and QueryAuditLog still returns exactly one `review.hide` event for that review
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/review_test.go` `TestHideReviewIdempotentNoSecondAudit`

#### Scenario: Buyer cannot hide a review, end to end
- **WHEN** a buyer calls HideReview through the gateway
- **THEN** the gateway returns `permission_denied` and the review stays listed
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_hide_test.go` `TestHideReviewNonAdminPermissionDenied`

#### Scenario: Anonymous caller cannot hide a review, end to end
- **WHEN** an anonymous client calls HideReview through the gateway
- **THEN** the gateway returns `unauthenticated`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_hide_test.go` `TestHideReviewAnonymousUnauthenticated`

### Requirement: Admins show a hidden review again with an audited reason
`EngagementService.UnhideReview` SHALL be callable only by a user with the staff permission `review.hide`, which the scope `admin` does not replace. It SHALL validate `review_id`, `reason_code` and `reason`, the note (at most 500 characters after trimming, required with OTHER), write one `audit` event with `action=review.unhide`, `target_type=review`, the review id, the moderator's user id and `metadata` holding `reason`, `reason_code` and `listing_id`, and only then clear `hidden_at`, `hidden_by` and `hide_reason`. The review SHALL return to ListReviews and to both rating summaries. A visible review SHALL be left as it is, without an audit event.

#### Scenario: Showing a review restores the list and the ratings
- **WHEN** a moderator hides the 1-star review among verified reviews of 5, 3 and 1 stars and shows it again
- **THEN** ListReviews returns the three reviews, and the listing and shop summaries return to average 3.0 of 3
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewRestoresTheListAndTheRatings`

#### Scenario: The audit event of a shown review
- **WHEN** a moderator shows a hidden review with the reason "  wrong hide  "
- **THEN** one audit event is written with action `review.unhide`, the review, the moderator, the listing and the reason "wrong hide", and the reason is in no log line
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewIsAudited`

#### Scenario: Audit failure leaves the review hidden
- **WHEN** `audit` returns an error during UnhideReview
- **THEN** the call returns `Unavailable` and the review stays hidden
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewAuditDownKeepsTheReviewHidden`

#### Scenario: Showing a visible review changes nothing
- **WHEN** a moderator shows a review that is visible
- **THEN** the call returns OK and no audit event is written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideVisibleReviewIsANoOp`

#### Scenario: Invalid requests to show a review are refused
- **WHEN** the review id is empty or unknown, or the code is unspecified, or the note of OTHER is empty, only spaces or has 501 characters
- **THEN** the call returns `InvalidArgument`, or `NotFound` for an unknown id, and no audit event is written
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestUnhideReviewRefusesInvalidRequests`

#### Scenario: Only an admin shows or lists hidden reviews
- **WHEN** a buyer, a seller or an anonymous caller calls UnhideReview or ListHiddenReviews
- **THEN** the call returns `PermissionDenied`, or `Unauthenticated` for the anonymous caller, before validation, and the review stays hidden
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/gates_test.go` `TestAdminRpcsDenyNonAdminBeforeValidation`

### Requirement: Admins list the hidden reviews of a listing
`EngagementService.ListHiddenReviews` SHALL return the hidden reviews of one listing to a user with the staff permission `review.view`, the latest hide first, in pages like ListReviews, each with `hidden_at` and the hide reason. It SHALL NOT return who hid a review. ListReviews SHALL keep leaving hidden reviews out for every caller.

#### Scenario: Hidden reviews are listed with the time and the reason
- **WHEN** a listing has two hidden reviews and one visible review, and another listing has a hidden one
- **THEN** a moderator gets the two hidden reviews, the latest hide first, with time and reason and without a moderator, one per page when the page size is 1
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestListHiddenReviews`; `contexts/community/engagement/internal/store/review_unhide_test.go` `TestListHiddenReviewsNewestHideFirst`

#### Scenario: An invalid request for hidden reviews is refused
- **WHEN** the listing id is empty, or the page cursor is not a number
- **THEN** the call returns `InvalidArgument`
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/reviews_unhide_test.go` `TestListHiddenReviewsRefusesInvalidRequests`
