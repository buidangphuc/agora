## MODIFIED Requirements

### Requirement: Review item contract

`ListReviewItemsRequest` SHALL have exactly `page_size, page_token` and `ListReviewItemsResponse` exactly repeated `ReviewItem items`
and `next_page_token`. `ReviewItem` SHALL have exactly `item_id, question, answer, repeated Card cards, created_at` and no guard verdict,
feature, arm or source. `ResolveReviewItemRequest` SHALL have exactly `item_id, Verdict verdict, string reason, ReviewRejectReason reason_code` and the response SHALL be
empty. Comments SHALL state the note required on VERDICT_FAIL with OTHER, at most 500 Unicode code points, and FAILED_PRECONDITION when resolved twice.

#### Scenario: Review item shapes

- **WHEN** the descriptors of `ListReviewItemsRequest`, `ListReviewItemsResponse`, `ReviewItem`, `ResolveReviewItemRequest` and `ResolveReviewItemResponse` are read
- **THEN** the fields are exactly as named above, `cards` is repeated `platform.eval.v1.Card`, and the resolve response has no fields
- **VERIFIED BY**: `contracts/platform/eval/v1/eval_contract_test.go` `TestReviewItemShapes`

#### Scenario: ReviewItem hides guard information

- **WHEN** the descriptor of `ReviewItem` is scanned
- **THEN** no field name, split on `_` into whole tokens, has a token equal to `guard`, `feature`, `arm`, `source`, `verdict` or `model`
- **VERIFIED BY**: `contracts/platform/eval/v1/eval_contract_test.go` `TestReviewItemIsBlind`

#### Scenario: Resolve rules are documented

- **WHEN** the comments of `ResolveReviewItemRequest.reason` and `ResolveReviewItem` are read
- **THEN** they state the note required on FAIL with OTHER, at most 500 code points, and FAILED_PRECONDITION on a second resolve
- **VERIFIED BY**: `contracts/platform/eval/v1/eval_contract_test.go` `TestResolveRulesDocumented`
