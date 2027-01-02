## MODIFIED Requirements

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
