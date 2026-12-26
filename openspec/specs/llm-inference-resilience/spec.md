# llm-inference-resilience Specification

## Purpose
Defines how `ai` selects, protects, meters, prompts, redacts and observes calls to the external LLM on the
chat path (`StreamChat` with `CHAT_BACKEND=llm_router`), and the eval gate that proves it.

## Requirements

### Requirement: The chat path routes each request and falls back only before the first chunk

With `CHAT_BACKEND=llm_router`, ai SHALL choose the model target for each `StreamChat` request through the router
(not once at startup), walking the ordered chain `CHAT_MODEL` then every entry of `CHAT_FALLBACK_MODELS` once: a target
is called at most once per request and is never retried before the next one. The only repeats a provider sees are the
SDK's own retries, bounded by `LLM_MAX_RETRIES`. ai SHALL report the outcome of every call to that target's breaker.
On a transient failure before any text has been streamed to the caller it SHALL try the next target. A deterministic
failure (a 4xx caused by the request) SHALL fail the call at once without trying another target. After the first chunk
of text a failure SHALL end the stream with an error and SHALL NOT switch models, so one reply never mixes two models.
When every target fails before the first chunk the call SHALL fail with `UNAVAILABLE`, or `RESOURCE_EXHAUSTED` when the
last failure was a 429, with a fixed message and no partial reply.

#### Scenario: A healthy primary serves the reply

- **WHEN** a buyer streams a chat message through the gateway and every fake target is healthy
- **THEN** the full reply comes from the primary target
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_http_fallback.py` `test_the_chat_service_asks_only_a_healthy_primary`; `edge/gateway/internal/edge/stream_idle_test.go` `TestSteadyStreamLongerThanTheIdleLimitCompletes`

#### Scenario: A primary 429 before the first token falls back

- **WHEN** a buyer streams a chat message for which the primary target answers 429 and the first fallback is healthy
- **THEN** the buyer receives one complete reply from the first fallback and no error
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_http_fallback.py` `test_http_429_from_the_real_client_falls_back_to_the_next_target`; `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_falls_back_on_a_transient_error_before_the_first_text`; `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_stream_tries_the_whole_chain_in_order`

#### Scenario: The whole chain is tried in order

- **WHEN** a buyer streams a chat message for which the primary answers 500 and the first fallback answers 429
- **THEN** the buyer receives one complete reply from the second fallback
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_stream_tries_the_whole_chain_in_order`

#### Scenario: A failure after the first chunk does not switch models

- **WHEN** a buyer streams a chat message for which the primary streams two chunks and then breaks the connection
- **THEN** the buyer receives those two chunks, then an error status, and no chunk from any other target
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_failure_after_text_raises_stream_interrupted_and_never_switches`

#### Scenario: An exhausted chain fails cleanly

- **WHEN** a buyer streams a chat message for which every target answers 500
- **THEN** the call fails with `unavailable`, the error message contains no exception or provider text, and no reply
  chunk was streamed
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_every_target_failing_raises_the_last_error`, `contexts/ai/ai/tests/unit/transport/test_chat_servicer.py` `test_errors_map_to_fixed_status_and_message`

### Requirement: Each target has a breaker that counts transient failures and recovers

Each target in the chain SHALL have its own circuit breaker. A breaker SHALL count HTTP 429, HTTP 5xx, timeouts and
connection errors as failures, and SHALL NOT count other 4xx caused by the request. A call counts once, however many
times the SDK retried inside it. After `LLM_BREAKER_FAILURE_THRESHOLD` consecutive failures it SHALL open, and requests
SHALL skip that target. After `LLM_BREAKER_COOLDOWN_SECONDS` it SHALL let
exactly one probe request through. The probe's success SHALL close the breaker; its failure SHALL re-open it for a fresh
cooldown.

#### Scenario: Repeated 5xx opens the primary's breaker

- **WHEN** the primary target answers 500 for `LLM_BREAKER_FAILURE_THRESHOLD` consecutive chat requests and then becomes healthy
- **THEN** the next chat request made within the cooldown is served by the first fallback without the primary being
  called
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_router.py` `test_transient_errors_trip_failover_including_timeouts`

#### Scenario: A request-caused 400 does not open the breaker

- **WHEN** the primary answers 400 for `LLM_BREAKER_FAILURE_THRESHOLD` consecutive chat requests and then becomes healthy
- **THEN** the next chat request is served by the primary
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_router.py` `test_deterministic_4xx_never_trips_failover`

#### Scenario: A successful probe closes the breaker

- **WHEN** the primary's breaker is open, the cooldown elapses and the primary is healthy again
- **THEN** the next chat request is served by the primary, and so is the one after it
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_router.py` `test_primary_is_probed_after_cooldown_and_recovers_on_success`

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
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_falls_back_when_no_text_arrives_within_the_first_token_timeout`

#### Scenario: Attempts are bounded

- **WHEN** a buyer streams a chat message for which every target answers 500
- **THEN** the fake provider received at most one request per target and SDK retry (`1 + LLM_MAX_RETRIES` per target) for
  that message
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_stream.py` `test_stream_calls_each_failing_target_once`

#### Scenario: A slow primary opens its breaker through the caller budget
- **WHEN** `ainvoke(timeout=0.05)` is called `LLM_BREAKER_FAILURE_THRESHOLD` times against a primary that answers after 1 s
- **THEN** each call raises `TimeoutError`, the primary's breaker is open, and the next call is served by the first fallback target without calling the primary
- **VERIFIED BY**: ai tests/unit/modules/test_llm_runtime.py test_caller_budget_expiry_opens_primary_breaker

#### Scenario: A budget expiry on a half-open probe re-opens the breaker and frees the lease
- **WHEN** the primary's breaker is half-open and the probe call expires its caller budget
- **THEN** the breaker re-opens for a fresh cooldown and the probe lease is not held past the call
- **VERIFIED BY**: ai tests/unit/modules/test_llm_runtime.py test_budget_expiry_on_probe_releases_lease

#### Scenario: An outside cancellation releases the lease without counting
- **WHEN** a task awaiting `ainvoke` is cancelled while the primary is being called
- **THEN** the `CancelledError` propagates, the breaker's failure count is unchanged and the lease is released
- **VERIFIED BY**: ai tests/unit/modules/test_llm_runtime.py test_outside_cancellation_releases_lease_without_failure

#### Scenario: A gRPC-deadline cut-off is still not counted
- **WHEN** the calling request's deadline expires during a call that has a caller budget longer than the deadline
- **THEN** the call fails with `DEADLINE_EXCEEDED` and the target's breaker failure count is unchanged
- **VERIFIED BY**: ai tests/unit/modules/test_llm_runtime.py test_deadline_cut_attempt_does_not_count_against_its_breaker

### Requirement: Token usage is captured and metered against quota

ai SHALL record the provider-reported input and output token counts of each completed reply, with the target, in
its structured log. It SHALL always meter quota, counted in Redis under `QUOTA_REDIS_PREFIX`, and reserve the principal's quota under a server-minted
reservation id before calling the model (one reply unit per call), finalize it on success, and refund it when no chunk
was delivered. A principal whose quota is exhausted SHALL get `RESOURCE_EXHAUSTED` and no model request SHALL be made.

#### Scenario: Usage is recorded for a completed reply

- **WHEN** a buyer's chat reply completes and the fake provider reported 11 input and 7 output tokens
- **THEN** ai's log has one usage line for that request id with 11 input tokens, 7 output tokens and the target
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_usage_is_logged_without_user_text`

#### Scenario: An exhausted quota refuses the call

- **WHEN** a buyer has used up the per-principal quota configured on the e2e stack and streams another chat message
- **THEN** the call fails with `resource_exhausted` and the fake provider received no request for that message
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_quota_exhausted_makes_no_model_call`; `contexts/ai/ai/tests/unit/transport/test_chat_servicer.py` `test_errors_map_to_fixed_status_and_message`; `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_quota_subject_is_caller_key`; `contexts/ai/ai/tests/unit/modules/test_quota.py` `test_redis_store_is_atomic_across_concurrent_reserves`

#### Scenario: A failed call does not consume quota

- **WHEN** a buyer with quota for exactly one more reply streams a message for which every target answers 500, then
  streams a message with healthy targets
- **THEN** the first call fails with `unavailable` and the second reply completes
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_failure_before_text_is_refunded_and_classified`

### Requirement: Chat and assistant RPCs are rate limited per principal

`StreamChat` and `ShoppingAssistant` SHALL always be limited per forwarded principal, in Redis, and
SHALL answer `RESOURCE_EXHAUSTED` when the limit is exceeded, without calling the model. Anonymous callers SHALL be keyed
by the client IP the gateway forwards (`x-client-ip`), so one visitor cannot exhaust the bucket of every other anonymous
visitor; a forwarded principal with an empty id SHALL be treated as anonymous. The limit and the quota can no longer be
switched off or moved to process memory, so ai has no boot guard for them (flag-trim).

#### Scenario: One buyer over the limit does not affect another

- **WHEN** one buyer streams more chat messages within a minute than the per-principal limit on the e2e stack
- **THEN** the calls past the limit fail with `resource_exhausted`, and a different buyer's chat message right after
  succeeds
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_chat_rate_limit_isolation.py` `test_one_principal_over_the_limit_does_not_affect_another`; `contexts/ai/ai/tests/unit/modules/test_rate_limit.py` `test_redis_rate_limiter_lua_script_against_fakeredis`

### Requirement: The model input carries a system prompt and bounded session history

Every model request SHALL start with a system prompt: the Langfuse prompt when Langfuse is enabled and the fetch
succeeds, otherwise `CHAT_SYSTEM_PROMPT` or the built-in static prompt. The Langfuse fetch SHALL NOT retry and SHALL pass
that fallback, so a missing prompt or an unhealthy Langfuse SHALL NOT add a retry delay to the reply. It SHALL include the
earlier completed turns of the same `session_id`:
- in order;
- at most `CHAT_HISTORY_MAX_TURNS` turns and `CHAT_HISTORY_MAX_TOKENS` tokens, dropping the oldest first;
- expiring after `CHAT_HISTORY_TTL_SECONDS`.

A request without a `session_id` SHALL be stateless. A reply that failed SHALL leave neither its partial text nor its
user turn in the history.

#### Scenario: The system prompt is always first

- **WHEN** a buyer streams a chat message on the e2e stack, where Langfuse is off
- **THEN** the request the fake provider received starts with a system message equal to the configured system prompt
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_message_is_redacted_and_history_is_replayed`

#### Scenario: A follow-up carries the session history

- **WHEN** a buyer streams "first question" and then "second question" with the same `session_id`
- **THEN** the second request the fake provider received contains, after the system message, the first user turn, the
  first assistant reply and the second user turn, in that order
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_message_is_redacted_and_history_is_replayed`, `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_complete_reply_is_remembered_redacted`

#### Scenario: History is bounded

- **WHEN** a buyer streams more messages in one session than `CHAT_HISTORY_MAX_TURNS`
- **THEN** the last request the fake provider received contains only the most recent `CHAT_HISTORY_MAX_TURNS` earlier
  turns
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_session.py` `test_oldest_turns_drop_over_the_turn_bound`

#### Scenario: A failed reply is not kept as history

- **WHEN** a buyer streams a message for which every target answers 500, then streams a follow-up with the same
  `session_id`
- **THEN** the follow-up request the fake provider received contains no turn from the failed message
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_partial_reply_is_charged_and_not_remembered`

#### Scenario: The Langfuse prompt fetch does not retry

- **WHEN** the system prompt is fetched from Langfuse
- **THEN** the fetch SHALL be made with `max_retries=0` and the configured fallback prompt
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_prompt.py::test_prompt_fetch_does_not_retry_and_carries_the_fallback`

### Requirement: Personal data is redacted before the model and in logs

Text sent to the model SHALL always be redacted:
- email addresses, `sk-` keys and bearer tokens;
- Vietnamese mobile numbers (`0` or `+84` followed by 9 digits, spaces or dots allowed);
- 9-digit CMND or 12-digit CCCD numbers that follow an ID keyword (`CMND`, `CCCD`, `căn cước`).

Bare digit strings without an ID keyword (prices, order numbers) SHALL NOT be masked. User text in ai's own log lines
(`ShoppingAssistant`, `ChatCopilot`) SHALL carry the same masks. There is no setting that logs raw user text.

Every trace that ai sends to Langfuse SHALL carry the same masks, whatever wrote it: the input, output and metadata of an
observation, the propagated trace metadata, tags and session id, and the error text of a model call. Decimal numbers, UUIDs and
32- or 64-digit hex ids SHALL NOT be changed, unless they are part of a key, a bearer token or an email address. If the mask fails, the content SHALL be dropped.

#### Scenario: Phone and citizen ID are masked before the model

- **WHEN** a buyer streams "gọi 0912 345 678, CCCD 079123456789"
- **THEN** the request the fake provider received contains redaction markers and neither "0912 345 678" nor
  "079123456789"
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/chat/test_llm_input_privacy.py` `test_spaced_phone_and_cccd_never_reach_the_model`

#### Scenario: Prices and order numbers are not masked

- **WHEN** a buyer streams "giá 850000000, order id 123456789"
- **THEN** the request the fake provider received contains "850000000" and "123456789"
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_redaction_llm_input.py` `test_a_number_without_a_keyword_is_untouched`

#### Scenario: Assistant logs carry redacted text

- **WHEN** a buyer asks the Shopping Assistant through the gateway a question containing "a.b@example.com"
- **THEN** no ai log line contains "a.b@example.com"
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/transport/test_rpc_log_privacy.py` `test_shopping_assistant_rpc_logs_no_contact_data`; `contexts/ai/ai/tests/unit/test_assistant_grounding.py` `test_user_id_never_logged`

#### Scenario: A model trace is masked
- **WHEN** a model call whose prompt and answer hold a phone number, an e-mail address and a CCCD number is traced
- **THEN** the exported observation SHALL hold `[phone]`, `[email]` and `[id]` and none of the three values
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_model_callback_trace_is_masked`

#### Scenario: The error text of a provider is masked
- **WHEN** a traced model call fails with an error text that holds a phone number
- **THEN** the status message of the exported observation SHALL hold `[phone]` instead
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_provider_error_text_is_masked`

#### Scenario: Figures and ids survive the mask
- **WHEN** a trace carries a cost of 0.123456789, a latency, a 32-hex request id, an arm, a listing id and a price
- **THEN** all of them SHALL arrive unchanged, while a string that is only a phone number is masked
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_exported_trace_is_masked_and_keeps_its_figures`; `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_figures_and_ids_are_left_alone`; `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_a_bare_phone_or_card_number_is_not_a_figure`

#### Scenario: A secret that holds an id is masked
- **WHEN** a traced text holds an `sk-` key, a bearer token or an email address that contains a UUID or a 32- or 64-digit hex id
- **THEN** the whole key, token or address SHALL be masked, while an id that stands alone in the same text arrives unchanged
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_a_secret_or_address_that_holds_an_id_is_masked`

#### Scenario: A mask error drops the content
- **WHEN** the mask raises an error for a value
- **THEN** the trace SHALL hold `[redacted]` in place of that value
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_a_mask_error_drops_the_content`

### Requirement: Chat attempts are traced when Langfuse is configured

When both `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` are set, each chat model attempt SHALL be exported with:
- the session id;
- a pseudonymous user id, computed as the lowercase hex HMAC-SHA256 of the principal id under `LANGFUSE_USER_ID_HMAC_KEY`;
- the request id;
- the target and the outcome;
- the trace tags, including `chat` for buyer chat, as tags of the Langfuse trace.

The raw principal id SHALL NOT appear anywhere in the exported trace. IF Langfuse is enabled and
`LANGFUSE_USER_ID_HMAC_KEY` is empty, THEN ai SHALL refuse to start and name the missing setting. When either Langfuse
key is empty, no trace callback SHALL be attached and replies SHALL be unaffected. A failure to export a trace SHALL NOT
fail or delay a chat reply.

#### Scenario: A chat trace carries the request id
- **WHEN** ai runs with Langfuse enabled against the fake provider's ingestion endpoint and a buyer streams a chat
  message with `X-Request-Id` "e2e-trace-<random>"
- **THEN** the fake ingestion endpoint SHALL receive a trace containing "e2e-trace-<random>" and the HMAC of the buyer's id,
  and SHALL NOT receive the buyer's raw id
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_langfuse_mask.py` `test_chat_spans_carry_request_id_and_pseudonym_never_the_raw_id`; `contexts/ai/ai/tests/unit/modules/test_llm_langfuse.py` `test_trace_config_sends_hmac_pseudonym_and_no_raw_principal_id`; `contexts/ai/ai/tests/unit/transport/test_chat_servicer.py` `test_forwards_principal_request_id_and_deadline`; `contexts/ai/ai/tests/unit/transport/test_grpc_interceptors.py` `test_incoming_request_id_is_kept`; `edge/gateway/internal/edge/headers_test.go` `TestRequestIDIsValidatedBeforeForwarding`

#### Scenario: Chat tags reach the Langfuse trace
- **WHEN** ai builds the trace config for a buyer chat attempt
- **THEN** the tags SHALL also be passed as the `langfuse_tags` metadata, the key the Langfuse SDK promotes to trace tags
  for a model called outside a chain
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_langfuse.py::test_trace_tags_also_travel_as_langfuse_tags_metadata`

#### Scenario: Langfuse without a pseudonym key refuses to start
- **WHEN** ai settings load with both Langfuse keys set and `LANGFUSE_USER_ID_HMAC_KEY` empty
- **THEN** loading SHALL fail with an error naming `LANGFUSE_USER_ID_HMAC_KEY`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/test_llm_langfuse.py::test_enabled_without_hmac_key_fails`

### Requirement: The eval gate runs the deterministic cases

`make eval` in ai SHALL grade the replies of the shopping assistant over fixed cards, with the mock replier and the deterministic
evaluators, on two case files: `evals/assistant_grounding.jsonl` and `evals/assistant_l1.jsonl`. It SHALL print one JSON report per file and
exit zero only at a pass rate of 100% on both, so one broken case fails the gate. A case that needs a judge SHALL be skipped, and
reported as skipped, when `JUDGE_CHAT_MODEL` is empty.

Known gap: the gate has no chat resilience cases (primary 429 fallback, all targets failing, a failure after the first chunk; these are
covered by ai's unit tests only) and does not fail on an unscored judge case.

#### Scenario: The eval gate scores the deterministic cases

- **WHEN** `make eval` runs in ai with no judge configured
- **THEN** it exits zero, every case of both files is scored and both pass rates are 100%
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_entry.py` `test_make_eval_grades_the_assistant_cases`

#### Scenario: One broken case fails the eval gate

- **WHEN** the assistant names a product and a price outside the cards in the reply to one case of either file
- **THEN** `make eval` exits non-zero and the report names that case
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_entry.py` `test_make_eval_fails_when_one_case_breaks`

#### Scenario: A judge case is skipped without a judge model

- **WHEN** a case file with one deterministic case and one judge case runs while `JUDGE_CHAT_MODEL` is empty
- **THEN** the report counts one scored and one skipped case
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_entry.py` `test_a_judge_case_is_skipped_without_a_judge_model`

### Requirement: A completed chat reply is checked for unverified claims without delaying the stream

After the last chunk of a streamed reply, THE SYSTEM SHALL check the full text for warranty, authenticity and returns assertions. WHEN the check matches, THE SYSTEM SHALL tag the trace `unverified_claim` and increment `chat_unverified_claim_total`. THE SYSTEM SHALL NOT delay, truncate or replace any chunk, and an error in the check SHALL NOT fail the stream.

#### Scenario: A reply asserting warranty is tagged
- **WHEN** the model streams "Sản phẩm này bảo hành chính hãng 12 tháng" and the stream completes
- **THEN** the trace carries the tag `unverified_claim`, the counter is 1 and the caller received every chunk unchanged
- **VERIFIED BY**: ai tests/unit/modules/chat/test_llm_chat_service.py test_unverified_claim_reply_is_tagged_not_blocked

#### Scenario: A reply without such a claim is not tagged
- **WHEN** the model streams a reply that names no warranty, authenticity or returns fact
- **THEN** the trace carries no `unverified_claim` tag and the counter is unchanged
- **VERIFIED BY**: ai tests/unit/modules/chat/test_llm_chat_service.py test_plain_reply_is_not_tagged

#### Scenario: A failing check does not fail the stream
- **WHEN** the claim check raises after the last chunk
- **THEN** the call ends with status OK and the reply is finalized against the quota
- **VERIFIED BY**: ai tests/unit/modules/chat/test_llm_chat_service.py test_claim_check_error_never_fails_stream

#### Scenario: A failed stream is not checked
- **WHEN** the stream ends with an error after the second chunk
- **THEN** no claim check runs and no `unverified_claim` tag is set
- **VERIFIED BY**: ai tests/unit/modules/chat/test_llm_chat_service.py test_failed_stream_is_not_claim_checked

### Requirement: Shutdown sends the traces that are still buffered

WHEN ai stops with Langfuse configured, THE SYSTEM SHALL wait for the deferred trace exports, at most
`GRACEFUL_SHUTDOWN_TIMEOUT_SECONDS`, and then flush the Langfuse tracker, after the gRPC server has stopped. A failure SHALL NOT
stop the shutdown.

#### Scenario: Shutdown sends deferred and buffered traces
- **WHEN** ai stops while a reply waits for its `flag` check
- **THEN** the trace of that reply SHALL be exported and the buffer sent after the gRPC server has stopped
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_application_lifespan.py` `test_shutdown_sends_deferred_and_buffered_traces`

#### Scenario: A failing or stuck export does not block the shutdown
- **WHEN** the flush fails, or a deferred export does not finish within `GRACEFUL_SHUTDOWN_TIMEOUT_SECONDS`
- **THEN** ai SHALL finish its shutdown
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_application_lifespan.py` `test_shutdown_survives_a_failing_flush`; `contexts/ai/ai/tests/unit/core/test_application_lifespan.py` `test_a_stuck_deferred_export_does_not_block_the_flush`
