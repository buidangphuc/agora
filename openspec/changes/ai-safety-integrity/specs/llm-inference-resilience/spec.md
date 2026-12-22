## MODIFIED Requirements

### Requirement: LLM calls are bounded by a first-token timeout, the SDK retry budget and deadlines

Each target's call SHALL be cancelled when no text arrives within `CHAT_FIRST_TOKEN_TIMEOUT_SECONDS` and recorded as a
timeout failure. Calls before the first chunk SHALL stop after one call per chain target, each with at most
`LLM_MAX_RETRIES` SDK retries. The whole walk SHALL stay within `LLM_CHAIN_DEADLINE_SECONDS`, and no call SHALL run past
the calling request's gRPC deadline; on expiry the call SHALL fail with `DEADLINE_EXCEEDED`, the upstream request SHALL
be cancelled, and the cut-off SHALL NOT count against the target's breaker. A non-streaming call made with a caller
budget (`ainvoke(timeout=...)`, used by the assistant, copilot, screening and judge) SHALL be cancelled when the budget
expires, SHALL record a timeout failure on the breaker of the target being attempted, SHALL release that target's
probe lease and SHALL raise `TimeoutError`. A call cancelled from outside SHALL release the probe lease it holds,
SHALL NOT be recorded as a failure, and SHALL re-raise the cancellation.

#### Scenario: A hung primary times out and falls back

- **WHEN** a buyer streams a chat message for which the primary never sends a first token and the first fallback is
  healthy
- **THEN** the reply comes from the first fallback within `CHAT_FIRST_TOKEN_TIMEOUT_SECONDS` plus 3 seconds
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_stream.py` `test_falls_back_when_no_text_arrives_within_the_first_token_timeout`

#### Scenario: Attempts are bounded

- **WHEN** a buyer streams a chat message for which every target answers 500
- **THEN** the fake provider received at most one request per target and SDK retry (`1 + LLM_MAX_RETRIES` per target) for
  that message
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_stream.py` `test_stream_calls_each_failing_target_once`

#### Scenario: A slow primary opens its breaker through the caller budget
- **WHEN** `ainvoke(timeout=0.05)` is called `LLM_BREAKER_FAILURE_THRESHOLD` times against a primary that answers after 1 s
- **THEN** each call raises `TimeoutError`, the primary's breaker is open, and the next call is served by the first fallback target without calling the primary
- **VERIFIED BY**: team-ai tests/unit/modules/test_llm_runtime.py test_caller_budget_expiry_opens_primary_breaker

#### Scenario: A budget expiry on a half-open probe re-opens the breaker and frees the lease
- **WHEN** the primary's breaker is half-open and the probe call expires its caller budget
- **THEN** the breaker re-opens for a fresh cooldown and the probe lease is not held past the call
- **VERIFIED BY**: team-ai tests/unit/modules/test_llm_runtime.py test_budget_expiry_on_probe_releases_lease

#### Scenario: An outside cancellation releases the lease without counting
- **WHEN** a task awaiting `ainvoke` is cancelled while the primary is being called
- **THEN** the `CancelledError` propagates, the breaker's failure count is unchanged and the lease is released
- **VERIFIED BY**: team-ai tests/unit/modules/test_llm_runtime.py test_outside_cancellation_releases_lease_without_failure

#### Scenario: A gRPC-deadline cut-off is still not counted
- **WHEN** the calling request's deadline expires during a call that has a caller budget longer than the deadline
- **THEN** the call fails with `DEADLINE_EXCEEDED` and the target's breaker failure count is unchanged
- **VERIFIED BY**: team-ai tests/unit/modules/test_llm_runtime.py test_deadline_cut_attempt_does_not_count_against_its_breaker

## ADDED Requirements

### Requirement: A completed chat reply is checked for unverified claims without delaying the stream

After the last chunk of a streamed reply, THE SYSTEM SHALL check the full text for warranty, authenticity and returns assertions. WHEN the check matches, THE SYSTEM SHALL tag the trace `unverified_claim` and increment `chat_unverified_claim_total`. THE SYSTEM SHALL NOT delay, truncate or replace any chunk, and an error in the check SHALL NOT fail the stream.

#### Scenario: A reply asserting warranty is tagged
- **WHEN** the model streams "Sản phẩm này bảo hành chính hãng 12 tháng" and the stream completes
- **THEN** the trace carries the tag `unverified_claim`, the counter is 1 and the caller received every chunk unchanged
- **VERIFIED BY**: team-ai tests/unit/modules/chat/test_llm_chat_service.py test_unverified_claim_reply_is_tagged_not_blocked

#### Scenario: A reply without such a claim is not tagged
- **WHEN** the model streams a reply that names no warranty, authenticity or returns fact
- **THEN** the trace carries no `unverified_claim` tag and the counter is unchanged
- **VERIFIED BY**: team-ai tests/unit/modules/chat/test_llm_chat_service.py test_plain_reply_is_not_tagged

#### Scenario: A failing check does not fail the stream
- **WHEN** the claim check raises after the last chunk
- **THEN** the call ends with status OK and the reply is finalized against the quota
- **VERIFIED BY**: team-ai tests/unit/modules/chat/test_llm_chat_service.py test_claim_check_error_never_fails_stream

#### Scenario: A failed stream is not checked
- **WHEN** the stream ends with an error after the second chunk
- **THEN** no claim check runs and no `unverified_claim` tag is set
- **VERIFIED BY**: team-ai tests/unit/modules/chat/test_llm_chat_service.py test_failed_stream_is_not_claim_checked
