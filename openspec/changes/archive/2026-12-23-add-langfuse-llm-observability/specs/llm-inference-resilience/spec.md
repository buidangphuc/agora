## MODIFIED Requirements

### Requirement: Chat attempts are traced when Langfuse is configured

When both `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` are set, each chat model attempt SHALL be exported with:
- the session id;
- a pseudonymous user id, computed as the lowercase hex HMAC-SHA256 of the principal id under `LANGFUSE_USER_ID_HMAC_KEY`;
- the request id;
- the target and the outcome;
- the trace tags, including `chat` for buyer chat, as tags of the Langfuse trace.

The raw principal id SHALL NOT appear anywhere in the exported trace. IF Langfuse is enabled and
`LANGFUSE_USER_ID_HMAC_KEY` is empty, THEN team-ai SHALL refuse to start and name the missing setting. When either Langfuse
key is empty, no trace callback SHALL be attached and replies SHALL be unaffected. A failure to export a trace SHALL NOT
fail or delay a chat reply.

#### Scenario: A chat trace carries the request id
- **WHEN** team-ai runs with Langfuse enabled against the fake provider's ingestion endpoint and a buyer streams a chat
  message with `X-Request-Id` "e2e-trace-<random>"
- **THEN** the fake ingestion endpoint SHALL receive a trace containing "e2e-trace-<random>" and the HMAC of the buyer's id,
  and SHALL NOT receive the buyer's raw id

#### Scenario: Chat tags reach the Langfuse trace
- **WHEN** team-ai builds the trace config for a buyer chat attempt
- **THEN** the tags SHALL also be passed as the `langfuse_tags` metadata, the key the Langfuse SDK promotes to trace tags
  for a model called outside a chain
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_langfuse.py::test_trace_tags_also_travel_as_langfuse_tags_metadata`

#### Scenario: Langfuse without a pseudonym key refuses to start
- **WHEN** team-ai settings load with both Langfuse keys set and `LANGFUSE_USER_ID_HMAC_KEY` empty
- **THEN** loading SHALL fail with an error naming `LANGFUSE_USER_ID_HMAC_KEY`
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_langfuse.py::test_enabled_without_hmac_key_fails`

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
- **VERIFIED BY**: `team-ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_message_is_redacted_and_history_is_replayed`

#### Scenario: A follow-up carries the session history

- **WHEN** a buyer streams "first question" and then "second question" with the same `session_id`
- **THEN** the second request the fake provider received contains, after the system message, the first user turn, the
  first assistant reply and the second user turn, in that order
- **VERIFIED BY**: `team-ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_message_is_redacted_and_history_is_replayed`, `team-ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_complete_reply_is_remembered_redacted`

#### Scenario: History is bounded

- **WHEN** a buyer streams more messages in one session than `CHAT_HISTORY_MAX_TURNS`
- **THEN** the last request the fake provider received contains only the most recent `CHAT_HISTORY_MAX_TURNS` earlier
  turns
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_session.py` `test_oldest_turns_drop_over_the_turn_bound`

#### Scenario: A failed reply is not kept as history

- **WHEN** a buyer streams a message for which every target answers 500, then streams a follow-up with the same
  `session_id`
- **THEN** the follow-up request the fake provider received contains no turn from the failed message
- **VERIFIED BY**: `team-ai/tests/unit/modules/chat/test_llm_chat_service.py` `test_partial_reply_is_charged_and_not_remembered`

#### Scenario: The Langfuse prompt fetch does not retry

- **WHEN** the system prompt is fetched from Langfuse
- **THEN** the fetch SHALL be made with `max_retries=0` and the configured fallback prompt
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_prompt.py::test_prompt_fetch_does_not_retry_and_carries_the_fallback`
