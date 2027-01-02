# eval-covert Specification

## Purpose
Labels that come from normal use instead of a labelling queue: moderator review items, buyer thumbs, and behaviour labels with
the A/B aggregates. It covers the consent these labels need and their deletion when consent is withdrawn.

## Requirements

### Requirement: Moderator review items come from guard failures and sampled replies

On each poll (`EVAL_LANGFUSE_POLL_INTERVAL`) the service SHALL select, from the trace snapshot, assistant traces tagged `guard_fail` (excluding traces tagged `synthetic`, which never become review items) and
sample other assistant traces (not tagged `synthetic`) at `EVAL_REVIEW_SAMPLE_RATE` using a seedable random source, storing each trace
once as a review item (its text is copied from Langfuse at that point). The selector is an internal worker. `ListReviewItems(ListReviewItemsRequest { page_size, page_token })` SHALL return
`{ repeated ReviewItem items, next_page_token }` of pending items (page size at most 100), where
`ReviewItem { item_id, question, answer, repeated Card cards, created_at }` carries no guard verdict, feature, arm, tag
or source, to scope `eval.admin` only. `ResolveReviewItem(ResolveReviewItemRequest { item_id, verdict, reason, reason_code }) → {}` with
`VERDICT_PASS` SHALL store a PASS label and with `VERDICT_FAIL` a FAIL label (`reason_code` required; the note `reason` is at most 500 Unicode code points, required for `OTHER`, and
stored as the critique), mode `covert`, source `moderator_review`. In the admin UI "Duyệt" maps to VERDICT_PASS and "Từ chối" to VERDICT_FAIL with a required reason code.
The selector SHALL NOT copy a trace older than `EVAL_REAL_LABEL_RETENTION_DAYS` (it reads Langfuse from that cutoff and skips
older traces) nor a trace whose HMAC user id has an erasure tombstone (see the UserErased requirement of `eval-service-ops`); a
review item keeps the trace's timestamp and HMAC user id so retention and erasure find it without a snapshot.

#### Scenario: ER-01 A guard_fail trace becomes a review item
- **WHEN** a trace tagged assistant and guard_fail appears in Langfuse
- **THEN** within two poll intervals ListReviewItems returns one pending item for it
- **VERIFIED BY**: `contexts/ai/eval/internal/review/poll_test.go` `TestGuardFailBecomesReviewItemCopyingText_ER01`; `contexts/ai/eval/internal/rpc/review_test.go` `TestListReviewItemsPages_ER25`

#### Scenario: ER-02 Polling twice does not duplicate
- **WHEN** the same guard_fail trace is seen by three consecutive polls
- **THEN** exactly one review item exists for it
- **VERIFIED BY**: `contexts/ai/eval/internal/review/poll_test.go` `TestPollIdempotent`

#### Scenario: ER-03 Approve and reject map to pass and fail
- **WHEN** an admin resolves one item with VERDICT_PASS and another with VERDICT_FAIL and reason "wrong price"
- **THEN** the stored labels are PASS and FAIL with source moderator_review and each item leaves the pending list
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestResolveApproveAndRejectMapToPassAndFail_ER03`

#### Scenario: ER-23 A review item exposes no guard information
- **WHEN** an admin lists pending items for a guard_fail trace of feature stock and arm B
- **THEN** the decoded response has per item exactly `item_id`, `question`, `answer`, `cards`, `created_at`, each card has exactly `title`, `price`, `currency`, `image_url`, and the serialized bytes contain none of "guard_fail", "feature:stock", "arm:B" or the trace id
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestListReviewItemsExposesNoGuardInformation_ER23`

#### Scenario: ER-24 A FAIL resolution needs a bounded reason
- **WHEN** an admin resolves with VERDICT_FAIL and no reason code, a note of 501 code points, or VERDICT_UNSPECIFIED
- **THEN** the call fails INVALID_ARGUMENT and the item stays pending; a note of exactly 500 code points succeeds
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestResolveFailNeedsBoundedReason_ER24`

#### Scenario: ER-25 Review listing pages
- **WHEN** 150 items are pending and an admin lists with page_size 100, then follows next_page_token, and also requests page_size 101
- **THEN** the pages hold 100 and 50 items with no repeats, the last next_page_token is empty, and page_size 101 fails INVALID_ARGUMENT
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestListReviewItemsPages_ER25`

#### Scenario: ER-04 A resolved item cannot be resolved again
- **WHEN** an admin resolves an item that is already resolved
- **THEN** the call fails FAILED_PRECONDITION and the first label is unchanged
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestResolveTwiceIsFailedPrecondition_ER04`

#### Scenario: ER-05 Unknown item is not found
- **WHEN** an admin resolves an unknown item id
- **THEN** the call fails NOT_FOUND
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestResolveUnknownItemIsNotFound_ER05`

#### Scenario: ER-06 Review items need eval.admin
- **WHEN** a principal without scope `eval.admin` (a labeler or a buyer) calls ListReviewItems or ResolveReviewItem
- **THEN** the call fails PERMISSION_DENIED
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/review_test.go` `TestReviewRPCsNeedAdminScope_ER06`

#### Scenario: ER-07 The sample rate is honoured
- **WHEN** 1000 untagged assistant traces are polled at sample rate 0.05 with the random source seeded
- **THEN** between 30 and 70 review items are created, and a second run with the same seed creates the same count
- **VERIFIED BY**: `contexts/ai/eval/internal/review/poll_test.go` `TestSampleRate`

#### Scenario: ER-45 A trace past retention is not copied for review
- **WHEN** retention is 90 days and the review selector sees a guard_fail trace 91 days old and one 89 days old
- **THEN** only the 89-day trace becomes a review item, stored with its trace time, and Langfuse is listed from the retention cutoff
- **VERIFIED BY**: `contexts/ai/eval/internal/review/poll_test.go` `TestTraceOlderThanRetentionNotCopied`, `TestReviewScanAsksLangfuseFromRetentionCutoff`

#### Scenario: ER-08 A Langfuse poll failure is counted and survived
- **WHEN** a poll cycle gets an error from Langfuse
- **THEN** counter `eval_langfuse_poll_errors_total` increases by 1 and the next cycle runs
- **VERIFIED BY**: `contexts/ai/eval/internal/review/poll_test.go` `TestPollErrorSurvived`

### Requirement: Buyer thumbs are stored only with consent

`FeedbackService.RecordAssistantFeedback(RecordAssistantFeedbackRequest { request_id, helpful })` SHALL, for a caller
with scope `ai:use`, run these checks in this order: (1) `request_id` is 1..128 characters, else INVALID_ARGUMENT; (2) ownership: look the
request_id up in the trace snapshot and require that the snapshot HMAC user id equals the HMAC of the caller's user id with `EVAL_USER_HMAC_KEY` (equal to ai's
`LANGFUSE_USER_ID_HMAC_KEY`); a request_id whose snapshot belongs to another user gives NOT_FOUND and no consent lookup is made, while a request_id with no
snapshot yet goes on to the consent check and is kept as a pending vote (below);
(3) consent: `ConsentLookupService.GetUserConsent(user_id, purpose = CONSENT_PURPOSE_ANALYTICS)` (called as principal `service-eval` holding scope
`consent.read`; identity failure gives UNAVAILABLE). With consent it SHALL store one label per (request_id, user) with mode
`covert`, source `buyer_thumb` (helpful true = PASS) and answer `RecordAssistantFeedbackResponse { stored: true }`; without consent it SHALL answer OK with `stored: false` and
store nothing. The label row keeps the identity user id for consent re-verification. It SHALL NOT write to Langfuse.
A consenting caller's vote on a request_id with no snapshot yet SHALL be stored as a pending vote in `eval_pending_feedback`, keyed by
(request_id, caller user id), holding the caller's user id and its HMAC, the verdict and an expiry of now plus `EVAL_PENDING_FEEDBACK_TTL`
(default 24 h), and SHALL be answered `stored: true`; a repeat vote replaces the pending verdict. Every `EVAL_LANGFUSE_POLL_INTERVAL` (and
right after a pending vote is stored) the service SHALL delete expired pending votes, attach each pending vote whose request_id now has a snapshot
with the same HMAC user id as one `covert` `buyer_thumb` label (same upsert as a direct vote), and drop, without any label, a pending vote whose
request_id has a snapshot of another user. Pending votes are deleted by the consent-withdrawal sweep and by UserErased for that user.
Removing a pending vote and attaching it SHALL be one atomic step, so a snapshot committed while votes are resolved never removes
a vote without attaching it. An attached pending vote SHALL carry its submit time as the label time and SHALL NOT replace a
stored thumb of the same buyer on that trace that is newer; a direct vote SHALL delete the caller's pending vote for that
request_id in the same transaction as its upsert.

#### Scenario: ER-09 A consenting buyer's thumb is stored
- **WHEN** a buyer with analytics consent sends helpful=false for its own snapshotted reply
- **THEN** the response has `stored` true and one FAIL label with source buyer_thumb exists for that request_id
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestConsentingBuyerThumbStored_ER09`

#### Scenario: ER-10 Without consent nothing is stored
- **WHEN** a buyer without analytics consent sends a thumb for its own snapshotted reply
- **THEN** the call succeeds OK with `stored` false and no label row exists
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/consent_lookup_test.go` `TestGetUserConsentRPC_WithdrawnOrNoRecordOrUnknownIsFalse`; `contexts/ai/eval/internal/rpc/feedback_test.go` `TestWithoutConsentNothingStored_ER10`

#### Scenario: ER-11 Identity unavailable fails closed
- **WHEN** `GetUserConsent` is unavailable
- **THEN** the call fails UNAVAILABLE and no label row exists
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestConsentUnavailableFailsClosed_ER11`

#### Scenario: ER-12 A buyer cannot rate another buyer's reply
- **WHEN** a buyer sends a thumb for a request_id whose snapshot belongs to another buyer
- **THEN** the call fails NOT_FOUND and no label row and no pending vote exists
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestForeignRequestIdNotFound_ER12`

#### Scenario: ER-34 An early vote is stored and attached when the reply is snapshotted
- **WHEN** a consenting buyer sends a thumb for its own reply before any poll has snapshotted the trace, and the next poll then snapshots it
- **THEN** the call succeeds with `stored` true and no label exists yet, and after the snapshot exactly one `buyer_thumb` label with the buyer's verdict exists for that trace and no pending vote remains
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestEarlyVoteStoredPendingThenAttached_ER34`

#### Scenario: ER-39 An early vote for another buyer's reply is dropped
- **WHEN** a consenting buyer sends a thumb for a request_id with no snapshot, and the snapshot that arrives for it belongs to another buyer
- **THEN** the call succeeded with `stored` true, and after the snapshot no label exists for that trace and the pending vote is gone
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestEarlyVoteWithMismatchedOwnerDropped`

#### Scenario: ER-40 An expired pending vote is swept
- **WHEN** a pending vote is older than `EVAL_PENDING_FEEDBACK_TTL` when the pending votes are resolved, and its snapshot arrives afterwards
- **THEN** the pending vote is deleted and no label is created for that trace
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestExpiredPendingVoteSwept`

#### Scenario: ER-41 An early vote needs consent
- **WHEN** a buyer without analytics consent sends a thumb for a request_id with no snapshot, or identity is unavailable
- **THEN** the call answers OK with `stored` false, or fails UNAVAILABLE, respectively, and no pending vote exists
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestEarlyVoteWithoutConsentNotKept`, `TestEarlyVoteConsentUnavailableFailsClosed`

#### Scenario: ER-42 Erasure and consent withdrawal remove pending votes
- **WHEN** UserErased arrives for a buyer with a pending vote, or the consent sweep finds a buyer with a pending vote whose consent is withdrawn
- **THEN** that buyer's pending votes are deleted and other buyers' pending votes are kept
- **VERIFIED BY**: `contexts/ai/eval/internal/erasure/consumer_test.go` `TestBuyerErasureDeletesPendingVotes`; `contexts/ai/eval/internal/consent/sweep_test.go` `TestWithdrawnConsentDeletesPendingVotes`

#### Scenario: ER-43 A snapshot arriving during resolution does not lose the vote
- **WHEN** a pending vote is being resolved and the reply's snapshot commits after the resolver read the snapshots but before it finished
- **THEN** the vote is still pending (or attached) afterwards, and the next resolution leaves exactly one `buyer_thumb` label with that verdict and no pending vote; owner-mismatched and expired pending votes are still dropped without a label
- **VERIFIED BY**: `contexts/ai/eval/internal/store/pending_test.go` `TestResolveKeepsVoteWhenSnapshotLandsMidResolve`, `TestResolveStillDropsMismatchedAndExpired`

#### Scenario: ER-44 An older pending vote never overwrites a newer vote
- **WHEN** a buyer's thumbs-up is stored pending, the snapshot arrives, the buyer then sends thumbs-down for the same request_id, and pending votes are resolved
- **THEN** the label is FAIL and no pending vote remains; a pending vote attached later never replaces a newer stored thumb, and an attached label carries the pending vote's submit time
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestDirectVoteSupersedesOlderPendingVote`; `contexts/ai/eval/internal/store/pending_test.go` `TestResolveNeverOverwritesNewerVote`, `TestResolvedLabelCarriesVoteTime`

#### Scenario: ER-35 Ownership is checked before consent
- **WHEN** a buyer without analytics consent sends a thumb for another buyer's request_id
- **THEN** the call fails NOT_FOUND (not `stored` false) and zero `GetUserConsent` calls are recorded
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestOwnershipBeforeConsent`

#### Scenario: ER-38 A caller with an empty user id is not found
- **WHEN** a caller holding `ai:use` with an empty user id calls RecordAssistantFeedback for any request_id
- **THEN** the call fails NOT_FOUND with the same message as a foreign request_id, no pending vote is stored, no HMAC match is attempted against synthetic traces (whose HMAC user id is empty) and zero `GetUserConsent` calls are recorded
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestEmptyUserIDNotFound`

#### Scenario: ER-13 A repeat thumb replaces the earlier one
- **WHEN** a buyer sends helpful=true and then helpful=false for the same request_id
- **THEN** exactly one label exists and its verdict is FAIL
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestRepeatThumbReplaces_ER13`

#### Scenario: ER-14 Unauthenticated or unscoped calls are denied
- **WHEN** a call has no principal or lacks scope `ai:use`
- **THEN** the call fails UNAUTHENTICATED or PERMISSION_DENIED respectively and nothing is stored
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestThumbNeedsAiUse_ER14`

#### Scenario: ER-15 Request id length is bounded
- **WHEN** request_id is empty, 129 characters long, or exactly 128 characters long and owned by the caller
- **THEN** the first two calls fail INVALID_ARGUMENT and the third is accepted
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/feedback_test.go` `TestRequestIDLengthBounded_ER15`

### Requirement: Consent withdrawal deletes covert labels

Every `EVAL_CONSENT_SWEEP_INTERVAL` (default 24 h) the service SHALL, for each user with a stored buyer thumb, behaviour label or pending vote, re-read
`GetUserConsent(user_id, CONSENT_PURPOSE_ANALYTICS)` as `service-eval` and delete that user's buyer thumbs, behaviour labels and pending votes when consent is not granted.
Moderator review labels and batch labels are not consent-based and are untouched. When identity is unavailable the sweep deletes nothing for the
affected users, increases `eval_consent_sweep_errors_total` and retries on the next cycle. The sweep is an internal worker: it has no RPC.

#### Scenario: ER-27 A withdrawn consent deletes the user's covert labels
- **WHEN** a buyer with one thumb and two behaviour labels withdraws analytics consent and the sweep runs
- **THEN** those three rows are gone, and the labels of a buyer who still consents remain
- **VERIFIED BY**: `contexts/ai/eval/internal/identity/consent_test.go` `TestTheLookupAsksForAnalyticsAsTheEvalServiceWhoeverCalls`; `contexts/ai/eval/internal/consent/sweep_test.go` `TestWithdrawnConsentDeletesCovertLabels_ER27`

#### Scenario: ER-28 Moderator labels survive the sweep
- **WHEN** consent is withdrawn by a buyer whose trace has a moderator_review label and the sweep runs
- **THEN** the moderator_review label remains
- **VERIFIED BY**: `contexts/ai/eval/internal/consent/sweep_test.go` `TestModeratorLabelsKept`

#### Scenario: ER-29 An identity outage deletes nothing and is counted
- **WHEN** `GetUserConsent` is unavailable during a sweep
- **THEN** no row is deleted, `eval_consent_sweep_errors_total` increases by 1 and the next cycle runs
- **VERIFIED BY**: `contexts/ai/eval/internal/consent/sweep_test.go` `TestSweepIdentityOutage`

### Requirement: Behaviour labels and A/B aggregates come from the Parquet export

Every `EVAL_ANALYTICS_PULL_INTERVAL` the service SHALL read the `analytics` Parquet export, join AI beacon events
to the trace snapshot on `impressionId` = `request_id` (an impression whose trace is not yet snapshotted is skipped and picked up by a later pull), and use only events of users whose analytics
consent is confirmed by `GetUserConsent`. From them it SHALL store (a) weak labels with mode `covert`, source `behaviour`, one per request_id: click on a
suggested card or add-to-cart = PASS; the same question asked again = FAIL, where "asked again" means that the same HMAC user (snapshot HMAC user id) has another snapshotted trace with the same `question_hash` (the Parquet export has session_id, principal_id and impression_id but no question text, so the snapshot's `question_hash` is used, never text) whose trace timestamp is at most 30 minutes after the
earlier one (the FAIL goes to the earlier reply); a click or add-to-cart on a reply always wins over a repeat FAIL; and (b) per-day, per-arm aggregates in `eval_ab_daily`,
where the day is the UTC date of the trace timestamp and the arm comes from the snapshot: `replies` (non-synthetic snapshotted traces of that arm and day), impressions, card click rate and add-to-cart rate from consented events only, and
guardrail figures from the non-synthetic snapshotted traces of that arm and day: error rate (traces tagged `guard_error` over all traces), p95 latency (nearest rank) and mean token cost, each over the traces that carry the figure and NULL when none does.
Label rows keep the identity user id for consent re-verification. Pulls SHALL be idempotent. The pull is an internal job: it has no RPC.

#### Scenario: ER-16 Behaviour yields weak labels
- **WHEN** the export holds a card click, an add-to-cart and a repeated question for three consenting impressions
- **THEN** the store holds two PASS and one FAIL behaviour labels keyed by request_id
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestBehaviourYieldsWeakLabels_ER16`; `contexts/ai/eval/internal/analytics/pull_test.go` `TestPullReadsParquetExportDir`

#### Scenario: ER-31 The repeat window is 30 minutes
- **WHEN** a user's snapshotted trace has the same `question_hash` as their earlier trace exactly 30 minutes later, and another such trace 31 minutes after the earlier one
- **THEN** the first yields a FAIL label on the earlier reply and the second yields no label
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestRepeatWindowBoundary`

#### Scenario: ER-32 A different question or another user is not a repeat
- **WHEN** a user's trace is followed by a trace with a different `question_hash` from the same user, and by a trace with the same `question_hash` from another HMAC user, within 30 minutes
- **THEN** no label is created for either
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestRepeatNeedsSameHashAndUser`

#### Scenario: ER-33 A click wins over a repeat
- **WHEN** a reply is clicked and its question is asked again within 30 minutes
- **THEN** exactly one behaviour label exists for that request_id and it is PASS
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestClickBeatsRepeat`

#### Scenario: ER-17 Rows without consent are dropped
- **WHEN** the export holds a click for a user without analytics consent
- **THEN** no label exists for that impression and `eval_behaviour_rows_dropped_total{reason="no_consent"}` increases by 1
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/behaviour_test.go` `TestUnconsentedRowsDropped_ER17`; `contexts/ai/eval/internal/app/wiring_test.go` `TestRunningAppServesEveryRPCAndRunsWorkers`

#### Scenario: ER-18 A pull run twice stores the same rows
- **WHEN** the same export is pulled twice
- **THEN** label and aggregate row counts are identical after both pulls
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestPullIdempotent`

#### Scenario: ER-19 Arm aggregates are computed
- **WHEN** arm A has 100 consented impressions with 20 card clicks and 10 add-to-carts and arm B has 100 with 30 and 15
- **THEN** the aggregates show card click rate 0.2 and add-to-cart rate 0.1 for A and 0.3 and 0.15 for B
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestArmAggregates_ER19`

#### Scenario: ER-30 Aggregates ignore unconsented events
- **WHEN** arm A has 100 impressions with 20 clicks from consenting users and 50 further impressions with 50 clicks from users without consent
- **THEN** the aggregate for A counts 100 impressions and card click rate 0.2
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestAggregatesConsentedOnly`

#### Scenario: ER-26 Arm guardrails are computed
- **WHEN** arm A has 100 real traces for a day, 5 tagged guard_error, latencies 1..100 ms and a token cost of 0.002 each, and 20 synthetic traces with latency 5000 ms
- **THEN** the aggregates show replies 100, error rate 0.05, p95 latency 95 ms and mean token cost 0.002 for A
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestArmGuardrails`

#### Scenario: ER-37 The aggregate day is the trace timestamp in UTC
- **WHEN** arm A has one trace at 2026-11-29T23:59:59Z and one at 2026-11-30T00:00:00Z
- **THEN** `eval_ab_daily` holds one row for each of the days 2026-11-29 and 2026-11-30 with replies 1
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestDayBucketUTC`

#### Scenario: ER-20 An absent or malformed export is survived
- **WHEN** the export directory is missing or a file is corrupt
- **THEN** the pull logs an error, `eval_analytics_pull_errors_total` increases by 1 and the service keeps serving RPCs
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestPullErrorSurvived`

#### Scenario: ER-21 An impression without a trace is skipped
- **WHEN** an export row has an impressionId that matches no snapshotted trace
- **THEN** the row creates no label and no aggregate contribution
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestUnknownImpressionSkipped`

#### Scenario: ER-36 A late snapshot is labelled by a later pull
- **WHEN** an export click matches a trace snapshotted only after the first pull, and a second pull runs
- **THEN** the first pull creates no label and the second creates one PASS label
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/pull_test.go` `TestLateSnapshotLabelledLater`

#### Scenario: ER-46 An arm without figures has no latency and no cost
- **WHEN** no trace of an arm and day carries a latency or a token cost
- **THEN** the aggregate SHALL hold NULL for the p95 latency and for the mean token cost, not 0
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/guardrails_test.go` `TestArmWithoutFiguresHasNoLatencyAndNoCost`

### Requirement: Card clicks are read from the tracking export of analytics

The behaviour pull SHALL read only `tracking_events.parquet` in `EVAL_ANALYTICS_EXPORT_DIR`, and only its columns `event_type`, `principal_id`, `placement_id` and `impression_id`; a file without one of them SHALL fail the pull with the name of the column. A row with `event_type` `impression` and `placement_id` `assistant.suggestions` is an impression of a reply, and one with `event_type` `click` and that placement is a card click. An `add_to_cart` row counts when it carries the `impression_id` of a reply. Every other row SHALL be ignored. A reply SHALL count at most one click, whatever the number of its click rows. A folder without the file SHALL yield no event and no error.

#### Scenario: The file that analytics exports yields the card clicks
- **WHEN** the pull runs on the file written by the export of `analytics`, with two clicks on the cards of one reply, one reply without a click and one reply whose listing was clicked in another list
- **THEN** only the first reply has a PASS label, and the day counts 3 impressions and 1 card click
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/export_contract_test.go` `TestTheFileThatAnalyticsExportsYieldsTheCardClicks`

#### Scenario: A click outside an assistant answer does not count
- **WHEN** the export holds a click with the placement of another list, or with none, and the id of a reply
- **THEN** no card click is read
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/parquet_test.go` `TestOnlyCardsOfAnAnswerCount`

#### Scenario: An export without clicks still reads
- **WHEN** the export holds impressions and views but no click
- **THEN** the impressions are read and the pull has no error
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/parquet_test.go` `TestAnExportWithoutClicksStillReads`

#### Scenario: The other files of the export are not read
- **WHEN** the folder also holds `tracking_events_resolved.parquet`, `order_facts.parquet` and a half-written `.tmp` file
- **THEN** each event is read once, from `tracking_events.parquet`
- **VERIFIED BY**: `contexts/ai/eval/internal/analytics/parquet_test.go` `TestOnlyTheTrackingFileOfTheFolderIsRead`
