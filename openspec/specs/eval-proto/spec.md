# eval-proto Specification

## Purpose
TBD - created by archiving change eval-contract. Update Purpose after archive.

## Requirements

### Requirement: Eval services contract

The proto package `platform.eval.v1` SHALL define `LabelingService` (`NextTask`, `SubmitLabel`), `EvalAdminService`
(`CreateBatch`, `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems`, `ResolveReviewItem`,
`RecordEvalRun`) and `FeedbackService` (`RecordAssistantFeedback`), ten RPCs in total, and SHALL pass `buf lint` and
`buf breaking` against main.

#### Scenario: The package builds and is backward compatible

- **WHEN** `buf lint` and `buf breaking --against main` run on `platform-core/packages/proto`
- **THEN** both exit 0 and the descriptor lists the three services with exactly the ten RPCs named above (2 + 7 + 1)
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestEvalContractShape`

#### Scenario: A breaking edit is rejected

- **WHEN** the test copies the proto tree to a temporary directory, renumbers or removes a field of an existing message in the copy and runs `buf breaking <copy> --against <unmodified tree>`
- **THEN** `buf breaking` fails with a non-zero exit, and the working tree is left untouched
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestBreakingGateRejectsRenumber`

### Requirement: The blind task view carries no hidden information

`BlindTask` SHALL contain exactly the fields `task_id`, `question`, `answer`, `repeated Card cards` and `context`. `NextTaskResponse`
SHALL contain exactly an `optional BlindTask task` and `int32 remaining`, so an empty queue is expressible as OK without a task;
the comment on `remaining` SHALL state it counts the tasks still queued for the caller after the returned one (0 when the queue is empty).
`SubmitLabelResponse` SHALL be an empty message. `platform.eval.v1.Card` SHALL have exactly `title` (string), `price` (int64),
`currency` (string) and `image_url` (string), and no listing id, link, discount, rating or provenance field.

#### Scenario: BlindTask has only the allowed fields

- **WHEN** the descriptor of `platform.eval.v1.BlindTask` is read
- **THEN** its field names are exactly `task_id, question, answer, cards, context`, and `cards` is repeated message `platform.eval.v1.Card`
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestBlindTaskFields`

#### Scenario: Card has only the display fields

- **WHEN** the descriptor of `platform.eval.v1.Card` is read
- **THEN** its fields are exactly `title` (string), `price` (int64), `currency` (string), `image_url` (string), and none has a name token among `id`, `listing`, `link`, `url` other than `image_url`, `discount`, `rating`, `source` or `provenance`
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestCardShape`

#### Scenario: BlindTask and ReviewItem use the same Card

- **WHEN** the descriptors of `BlindTask.cards` and `ReviewItem.cards` are read
- **THEN** both are repeated message fields whose type is `platform.eval.v1.Card`, so no other card type can expose a listing id or link
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestCardUsedByBlindTaskAndReviewItem`

#### Scenario: NextTaskResponse shape

- **WHEN** the descriptor of `NextTaskResponse` is read
- **THEN** it has exactly the fields `task` (message `BlindTask`, proto3 optional) and `remaining` (int32), and the comment on `remaining` says it counts tasks still queued after the returned one and is 0 on an empty queue
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestNextTaskResponseShape`

#### Scenario: No forbidden field name reaches a labeller-facing message

- **WHEN** the descriptors of `NextTaskResponse`, `BlindTask`, `Card` and `SubmitLabelResponse` are scanned, splitting each field name on `_` and matching whole tokens (so `alarm` is not `arm`)
- **THEN** no field has a token equal to `verdict`, `judge`, `source`, `arm`, `model`, `trace`, `batch`, `gold`, `control` or `labeler`, and `SubmitLabelResponse` has zero fields
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestLabelerFacingMessagesAreBlind`

### Requirement: Label and verdict shapes

`Verdict` SHALL be the enum `VERDICT_UNSPECIFIED = 0, VERDICT_PASS, VERDICT_FAIL`. `SubmitLabelRequest` SHALL have exactly the
fields `task_id, verdict, critique, edited_answer` and its comments SHALL state critique required on FAIL and at most 2000
Unicode code points, `edited_answer` at most 8000.

#### Scenario: Verdict enum values

- **WHEN** the descriptor of enum `Verdict` is read
- **THEN** its values are exactly `VERDICT_UNSPECIFIED` (0), `VERDICT_PASS`, `VERDICT_FAIL`
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestVerdictEnum`

#### Scenario: SubmitLabelRequest shape and limits

- **WHEN** the descriptors of `SubmitLabelRequest` and `SubmitLabelResponse` are read
- **THEN** the request fields are exactly `task_id, verdict, critique, edited_answer`, the response has no fields, and the field comments state critique required on FAIL, 2000 and 8000 limits counted in Unicode code points
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestSubmitLabelRequestShape`

#### Scenario: Verdict has no value beyond pass and fail

- **WHEN** the descriptor of enum `Verdict` is read
- **THEN** it does not contain any value other than the three named, so an unspecified verdict is representable and can be rejected by the service
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestVerdictEnumHasNoExtraValues`

### Requirement: Batch request shape

`CreateBatchRequest` SHALL have exactly the fields `size`, `criterion`, `audience`, `features` (repeated string), `gold_ratio`,
`repeat_ratio`, `double_ratio`. Enum `Audience` SHALL be `AUDIENCE_UNSPECIFIED = 0, AUDIENCE_SYNTHETIC, AUDIENCE_REAL,
AUDIENCE_BOTH`. Field comments SHALL state size 1 to 500, each ratio 0 to 0.5, and that a batch for labelers is always served synthetic-only.

#### Scenario: CreateBatchRequest shape

- **WHEN** the descriptor of `CreateBatchRequest` is read
- **THEN** its field names are exactly the seven above, `features` is repeated string, and `audience` is enum `Audience` with the four named values
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestCreateBatchRequestShape`

#### Scenario: Batch limits are documented

- **WHEN** the leading comments of `size`, `gold_ratio`, `repeat_ratio` and `double_ratio` are read
- **THEN** they state the ranges 1..500 and 0..0.5 respectively
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestCreateBatchLimitsDocumented`

### Requirement: Batch and report shapes

`CreateBatchResponse` SHALL have exactly `batch_id`. `GetBatchReportRequest` SHALL have exactly `batch_id` and
`GetBatchReportResponse` exactly `batch_id, size, ordinary_done, controls_done, shortfall_double, shortfall_gold`.
`ListLabelerStatsRequest` SHALL have exactly `page_size, page_token`; `ListLabelerStatsResponse` exactly repeated
`LabelerStat stats` and `next_page_token`; `LabelerStat` exactly `labeler_pseudonym, gold_accuracy, self_consistency, kappa,
control_samples, weight`, with no username, email or user id field. `GetJudgeAgreementRequest` SHALL have exactly
`from_day, to_day, judge`; `GetJudgeAgreementResponse` exactly repeated `JudgeAgreement rows`; `JudgeAgreement` exactly
`judge, day, precision_fail, recall_fail, compared`.

#### Scenario: CreateBatchResponse and GetBatchReport shapes

- **WHEN** the descriptors of `CreateBatchResponse`, `GetBatchReportRequest` and `GetBatchReportResponse` are read
- **THEN** the fields are exactly as named above, `batch_id` is a string, and `size, ordinary_done, controls_done, shortfall_double, shortfall_gold` are int32
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestBatchReportShapes`

#### Scenario: ListLabelerStats shape exposes a pseudonym only

- **WHEN** the descriptors of `ListLabelerStatsRequest`, `ListLabelerStatsResponse` and `LabelerStat` are read
- **THEN** the fields are exactly as named above, `labeler_pseudonym` is a string, `gold_accuracy, self_consistency, kappa, weight` are double, `control_samples` is int32, and no field name has a whole token equal to `username`, `email`, `user`, `phone` or `labeler_id`
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestLabelerStatsShapeIsPseudonymous`

#### Scenario: GetJudgeAgreement shape

- **WHEN** the descriptors of `GetJudgeAgreementRequest`, `GetJudgeAgreementResponse` and `JudgeAgreement` are read
- **THEN** the fields are exactly as named above, `from_day`, `to_day`, `judge` and `day` are strings (days as `YYYY-MM-DD`), `precision_fail` and `recall_fail` are double, `compared` is int32
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestJudgeAgreementShape`

#### Scenario: A list or report request with a page size over 100 is documented as invalid

- **WHEN** the comments of `ListLabelerStatsRequest.page_size` and `ListReviewItemsRequest.page_size` are read
- **THEN** each states the maximum of 100 and that a larger value is rejected with INVALID_ARGUMENT
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestPageSizeBoundDocumented`

#### Scenario: Report RPCs document the admin scope

- **WHEN** the leading comments of `GetBatchReport`, `ListLabelerStats` and `GetJudgeAgreement` are read
- **THEN** each names scope `eval.admin`, so a labeler or buyer principal without it is denied with PERMISSION_DENIED
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestReportRpcsDocumentAdminScope`

### Requirement: Run, feedback and paging shapes

`RecordEvalRunRequest` SHALL have exactly `run_id, commit_sha, suite` and repeated `FeatureResult { feature, passed, total,
tolerated_failure_rate }`. `RecordAssistantFeedbackRequest` SHALL have exactly `request_id, helpful`, and
`RecordAssistantFeedbackResponse` exactly `stored`. Every list RPC (`ListReviewItems`, `ListLabelerStats`) SHALL page with request fields exactly `page_size` (max 100) and
`page_token` and a response field `next_page_token`; no shared `PageRequest` message exists. `context` SHALL document a maximum of 16 KiB.

#### Scenario: RecordEvalRunRequest shape

- **WHEN** the descriptors of `RecordEvalRunRequest` and `FeatureResult` are read
- **THEN** the fields are exactly as named above, with `feature` string, `passed` and `total` integers, `tolerated_failure_rate` double
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestRecordEvalRunShape`

#### Scenario: Feedback message shapes

- **WHEN** the descriptors of `RecordAssistantFeedbackRequest` and `RecordAssistantFeedbackResponse` are read
- **THEN** the request has exactly `request_id` (string) and `helpful` (bool) and the response exactly `stored` (bool)
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestFeedbackShapes`

#### Scenario: Limits documented

- **WHEN** the descriptors of the two list requests and responses and the comment of `BlindTask.context` are read
- **THEN** each request has exactly `page_size` (int32) and `page_token` (string), each response has `next_page_token` (string), the file defines no message named `PageRequest`, page size is documented at most 100 and context at most 16 KiB
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestPagingAndSizeLimitsDocumented`

#### Scenario: A feedback request carries no user identity

- **WHEN** the descriptor of `RecordAssistantFeedbackRequest` is read
- **THEN** it does not contain a user id field, so a caller cannot submit feedback for another user
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestFeedbackRequestHasNoUserId`

### Requirement: Review item contract

`ListReviewItemsRequest` SHALL have exactly `page_size, page_token` and `ListReviewItemsResponse` exactly repeated `ReviewItem items`
and `next_page_token`. `ReviewItem` SHALL have exactly `item_id, question, answer, repeated Card cards, created_at` and no guard verdict,
feature, arm or source. `ResolveReviewItemRequest` SHALL have exactly `item_id, Verdict verdict, string reason` and the response SHALL be
empty. Comments SHALL state reason required on VERDICT_FAIL, at most 2000 Unicode code points, and FAILED_PRECONDITION when resolved twice.

#### Scenario: Review item shapes

- **WHEN** the descriptors of `ListReviewItemsRequest`, `ListReviewItemsResponse`, `ReviewItem`, `ResolveReviewItemRequest` and `ResolveReviewItemResponse` are read
- **THEN** the fields are exactly as named above, `cards` is repeated `platform.eval.v1.Card`, and the resolve response has no fields
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestReviewItemShapes`

#### Scenario: ReviewItem hides guard information

- **WHEN** the descriptor of `ReviewItem` is scanned
- **THEN** no field name, split on `_` into whole tokens, has a token equal to `guard`, `feature`, `arm`, `source`, `verdict` or `model`
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestReviewItemIsBlind`

#### Scenario: Resolve rules are documented

- **WHEN** the comments of `ResolveReviewItemRequest.reason` and `ResolveReviewItem` are read
- **THEN** they state reason required on FAIL, at most 2000 code points, and FAILED_PRECONDITION on a second resolve
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestResolveRulesDocumented`

### Requirement: Scope grants are documented

Each service and RPC SHALL document its required scope in its leading comment: `LabelingService` `eval.label`;
`EvalAdminService` `eval.admin` except `RecordEvalRun` `eval.run` (service principal `service-team-ai` only, granted to no role);
`FeedbackService` `ai:use`.

#### Scenario: Scopes appear in the descriptors

- **WHEN** the leading comments of the three services and of `RecordEvalRun` are read
- **THEN** they name `eval.label`, `eval.admin`, `ai:use` and `eval.run` respectively
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestScopesDocumented`

#### Scenario: A scope is not granted to a role where documented otherwise

- **WHEN** the leading comments of `RecordEvalRun` are read
- **THEN** they state `eval.run` is granted to no role, so a user principal without it is denied (PERMISSION_DENIED)
- **VERIFIED BY**: `platform-core/packages/proto/platform/eval/v1/eval_contract_test.go` `TestEvalRunScopeNotRoleGranted`
