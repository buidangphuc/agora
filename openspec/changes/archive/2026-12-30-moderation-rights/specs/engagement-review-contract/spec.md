## MODIFIED Requirements

### Requirement: EngagementService exposes HideReview

`EngagementService` in `platform/engagement/v1/engagement.proto` SHALL declare `rpc HideReview(HideReviewRequest) returns (HideReviewResponse)`. `HideReviewRequest` SHALL have `string review_id = 1` and `string reason = 2`; `HideReviewResponse` SHALL be an empty message. The RPC comment SHALL state: a user with the staff permission `review.hide` (`Unauthenticated` for anonymous callers, `PermissionDenied` for every other caller, the admin scope alone included), `NotFound` for an unknown review, `InvalidArgument` for an empty review_id or a reason empty or longer than 500 chars after trim, idempotent (already hidden returns OK), `Unavailable` when the audit sink is unavailable with the review left visible, and `Internal` when the hide fails after the audit write. The 1-500 char reason limit is enforced by the server in engagement-review-integrity, not by the wire.

#### Scenario: Service and messages exist in every generated language
- **WHEN** `buf generate` runs on the proto
- **THEN** the Go, Python, JVM and TS outputs each expose `HideReview`, `HideReviewRequest.review_id`, `HideReviewRequest.reason` and an empty `HideReviewResponse`
- **VERIFIED BY**: `make contract-proto` followed by a grep of each generated tree (tasks 2.2)

#### Scenario: Request field numbers are fixed
- **WHEN** the compiled `HideReviewRequest` descriptor is inspected
- **THEN** `review_id` is field 1 and `reason` is field 2, both of type string, and `HideReviewResponse` has zero fields
- **VERIFIED BY**: Go descriptor/round-trip test `contracts/platform/engagement/v1/hidereview_roundtrip_test.go` (tasks 2.1)

#### Scenario: Round-trip of a boundary reason
- **WHEN** a `HideReviewRequest` with a 500-char reason and a `HideReviewRequest` with an empty reason are each serialised and parsed
- **THEN** both parse back unchanged (the wire carries validation-free strings; limits are enforced by the server)
- **VERIFIED BY**: Go round-trip test `hidereview_roundtrip_test.go` (tasks 2.1)

#### Scenario: Error and authz contract is documented
- **WHEN** a reader opens the `HideReview` RPC comment in the proto
- **THEN** it names `review.hide` with `Unauthenticated` for anonymous and `PermissionDenied` for every other caller, the admin scope alone included, `NotFound`, `InvalidArgument` (empty review_id, reason empty or over 500 chars after trim), idempotent OK for an already hidden review, `Unavailable` with the review staying visible, and `Internal` for a failed hide after the audit write
- **VERIFIED BY**: error-code text assertion in `hidereview_roundtrip_test.go` (tasks 2.1) plus comment review (tasks 1.2); behaviour is verified in engagement-review-integrity

#### Scenario: Anonymous and non-admin callers are documented with distinct codes
- **WHEN** a reader checks the contract for an anonymous caller and for an authenticated caller without `review.hide` of `HideReview`
- **THEN** the RPC comment states `Unauthenticated` for anonymous and `PermissionDenied` for the authenticated caller without `review.hide`, and `HideReviewRequest` has no actor field, so the caller cannot supply or spoof the actor id
- **VERIFIED BY**: descriptor assertion in `hidereview_roundtrip_test.go` that `HideReviewRequest` has exactly the fields `review_id` and `reason`, error-code text assertion in `hidereview_roundtrip_test.go` (tasks 2.1) plus comment review (tasks 1.2); enforcement is verified in engagement-review-integrity

#### Scenario: Lint passes
- **WHEN** `buf lint` runs on the proto
- **THEN** it exits 0 (`HideReviewRequest`/`HideReviewResponse` follow the `<Rpc>Request`/`<Rpc>Response` convention)
- **VERIFIED BY**: `make contract-lint`
