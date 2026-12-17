## Why

The LLM eval platform (initiative `llm-eval-platform`) adds a new service `team-eval`, a `labeler` role and a
buyer thumbs feature. Every later slice (team-identity, team-eval, team-gateway, team-ai, both frontends) builds
against one contract, so it lands first in `platform-core/packages/proto`, additive and `buf breaking` clean.

initiative: llm-eval-platform

## What changes

Descriptor-level contract only. Behaviour (authz outcomes, account creation, consent lookup) belongs to
`eval-labeler-role` and the service slices; names follow `plans/llm-eval-platform/interfaces.md`.

- New package `platform/eval/v1` (`platform/eval/v1/eval.proto`) with three services and ten RPCs in total:
  - `LabelingService` (scope `eval.label`): `NextTask`, `SubmitLabel`.
  - `EvalAdminService` (scope `eval.admin`, except `RecordEvalRun` which needs `eval.run`): `CreateBatch`,
    `GetBatchReport`, `ListLabelerStats`, `GetJudgeAgreement`, `ListReviewItems`, `ResolveReviewItem`, `RecordEvalRun`.
  - `FeedbackService` (scope `ai:use`): `RecordAssistantFeedback`.
  - Enum `Verdict { VERDICT_UNSPECIFIED, VERDICT_PASS, VERDICT_FAIL }`; enum `Audience { AUDIENCE_UNSPECIFIED, AUDIENCE_SYNTHETIC, AUDIENCE_REAL, AUDIENCE_BOTH }`.
  - `NextTaskResponse { optional BlindTask task; int32 remaining; }`; `remaining` is the number of tasks still queued for the caller after the returned one (0 when the queue is empty, in which case `task` is absent).
  - `Card { title, price (int64), currency, image_url }`: no listing id, link, discount, rating or provenance. `BlindTask.cards` and `ReviewItem.cards` are `repeated Card`.
  - `BlindTask { task_id, question, answer, repeated Card cards, context }`: no verdict, source, arm, model or control marker.
  - `SubmitLabelRequest { task_id, verdict, critique, edited_answer }` returns `SubmitLabelResponse {}` (empty).
  - `CreateBatchRequest { size, criterion, audience, repeated string features, gold_ratio, repeat_ratio, double_ratio }` returns `CreateBatchResponse { batch_id }`.
  - `GetBatchReportRequest { batch_id }` returns `{ batch_id, size, ordinary_done, controls_done, shortfall_double, shortfall_gold }`.
  - `ListLabelerStatsRequest { page_size, page_token }` returns `{ repeated LabelerStat stats, next_page_token }`; `LabelerStat { labeler_pseudonym, gold_accuracy, self_consistency, kappa, control_samples, weight }` (pseudonym only, no username, email or user id).
  - `GetJudgeAgreementRequest { from_day, to_day, judge }` returns `{ repeated JudgeAgreement rows }`; `JudgeAgreement { judge, day, precision_fail, recall_fail, compared }`.
  - Paging everywhere is `{ page_size (max 100), page_token }` request and `next_page_token` response; there is no `PageRequest` message.
  - `RecordEvalRunRequest { run_id, commit_sha, suite, repeated FeatureResult { feature, passed, total, tolerated_failure_rate } }`.
  - `RecordAssistantFeedbackRequest { request_id, helpful }`, `RecordAssistantFeedbackResponse { stored }`.
- `platform/identity/v1/identity.proto`:
  - `AccountAdminService.CreateLabeler(CreateLabelerRequest { username }) returns (CreateLabelerResponse { user_id, one_time_password })`.
  - New service `ConsentLookupService.GetUserConsent(GetUserConsentRequest { user_id, ConsentPurpose purpose }) returns ({ granted })`; `purpose` is the existing enum `ConsentPurpose` (team-eval uses `CONSENT_PURPOSE_ANALYTICS`), `CONSENT_PURPOSE_UNSPECIFIED` returns INVALID_ARGUMENT, the latest record wins and ties break by the highest record id.
- `platform/audit/v1/audit.proto`: action catalogue gains `labeler.create` (target_type `user`; comment only, no wire change); the heading `Action catalogue (26)` becomes `Action catalogue (27)`.
- `CreateLabeler` errors: INVALID_ARGUMENT (username 3..64 characters of `[a-z0-9._-]`), ALREADY_EXISTS, UNAVAILABLE when the audit store is down (audit-first). The one-time password is 22 base64url characters (>= 128 bits).
- `UserErased` handling for behaviour labels and thumbs is done by team-eval consuming the existing event; this slice makes no proto change for it.
- Scope grants documented in proto comments (enforced and tested by other slices): `eval.label` (roles `labeler`, `admin`),
  `eval.admin` (role `admin`), `eval.run` (service principal `service-team-ai` only, no role), `consent.read`
  (service principal `service-team-eval` only, no role), `ai:use` (buyer, seller, admin, `service-eval-synth`).
- `AuthResult` gains `bool must_change_password`; while true the restricted token carries an empty scope list, `ChangePassword` accepts it only for the caller's own user_id, and `Refresh` re-reads the flag (documented in comments; behaviour tested in `eval-labeler-role`); `ListReviewItems`/`ResolveReviewItem`/`ReviewItem` shapes pinned (`ReviewItem { item_id, question, answer, cards, created_at }`, resolve `{ item_id, verdict, reason }` returns `{}`).
- Backward compatible: only new messages, services and RPCs; no field is renumbered or removed.

## Impact

`platform-core/packages/proto/platform/eval/v1/eval.proto` (new), `platform/identity/v1/identity.proto`,
`platform/audit/v1/audit.proto`, a contract test in `packages/proto`. Consumers re-vendor `proto/` per ADR-0001
in their own slices.

## Non-functional requirements

- `buf lint` and `buf breaking --against main` pass; the change adds no wire-incompatible edit.
- `NextTask` p95 <= 200 ms (initiative NFR; enforced by `eval-labeling-service`); the contract returns one task per
  call and never a list, so the payload stays under 64 KiB (`context` capped at 16 KiB, `answer` at 8 KiB).
- `ListReviewItems` and `ListLabelerStats` are paged with `{ page_size, page_token }` / `next_page_token` (max page size 100); `GetJudgeAgreement` is bounded by the day range and judge and is not paged.
- Page size <= 100; `BlindTask.context` <= 16 KiB. The proto documents that `CreateLabeler` is audit-first (UNAVAILABLE when the audit store is down); `eval-labeler-role` implements it.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| `BlindTask.question/answer/cards/context` | synthetic: none; real (moderator only): redacted buyer text | labelling | legitimate interest, redacted, admin only | real: expires with the trace (`EVAL_REAL_LABEL_RETENTION_DAYS`, default 90 days locally, DPO sets prod); synthetic: kept |
| `SubmitLabelRequest.critique/edited_answer` | free text by labeller | judge alignment | contract/legitimate interest | follows the trace |
| `CreateLabelerRequest.username` / `CreateLabelerResponse.one_time_password` | login name; one-time secret shown once | contractor login | contract signed outside the system (no consent rows) | account life; password never stored in clear text or logged; labeler must change it at first login |
| `RecordAssistantFeedbackRequest.request_id/helpful` | behavioural, linked to a buyer via the trace | measure reply quality | analytics consent (CONSENT_PURPOSE_ANALYTICS), checked server-side | follows the trace; deleted on `UserErased` (team-eval consumes the existing event) |
| `GetUserConsentRequest.user_id` / `granted` | consent state | gate buyer feedback | consent record already held | not stored by the caller beyond the call |
| `ReviewItem` (real trace) | redacted text, HMAC user id | moderation | legitimate interest, admin only | as above |
| `LabelerStat.labeler_pseudonym` | pseudonym (no username, email or user id) | reliability | contract | account life; the message never carries an identifier |

Raw buyer ids, emails and phone numbers never appear in any `eval.v1` message.

## Threat model

- Assets: blinding (a labeller who sees verdict, source, arm or model biases results), real-trace text, labeller
  accounts, buyer consent, the admin audit trail.
- Abuse cases: a labeler learns hidden item information from the message shape; a client forges a service principal
  (the gateway overwrites principal metadata, so only internal gRPC callers hold `eval.run` / `consent.read`); the
  one-time password leaks through logs or audit.
- Authz rule (documented in proto comments, enforced elsewhere): `eval.label` gates `LabelingService`, `eval.admin`
  gates `EvalAdminService` except `RecordEvalRun` (`eval.run`), `ai:use` gates `FeedbackService`, `consent.read`
  gates `GetUserConsent`. Blinding is enforced by the message shape: hidden fields do not exist on `BlindTask`.
