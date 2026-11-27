## MODIFIED Requirements

### Requirement: Chat attempts are traced when Langfuse is configured

When both `LANGFUSE_PUBLIC_KEY` and `LANGFUSE_SECRET_KEY` are set, each chat model attempt SHALL be exported with:
- the session id;
- a pseudonymous user id, computed as the lowercase hex HMAC-SHA256 of the principal id under `LANGFUSE_USER_ID_HMAC_KEY`;
- the request id;
- the target and the outcome.

The raw principal id SHALL NOT appear anywhere in the exported trace. IF Langfuse is enabled and
`LANGFUSE_USER_ID_HMAC_KEY` is empty, THEN team-ai SHALL refuse to start and name the missing setting. When either Langfuse
key is empty, no trace callback SHALL be attached and replies SHALL be unaffected. A failure to export a trace SHALL NOT
fail or delay a chat reply.

#### Scenario: A chat trace carries the request id
- **WHEN** team-ai runs with Langfuse enabled against the fake provider's ingestion endpoint and a buyer streams a chat
  message with `X-Request-Id` "e2e-trace-<random>"
- **THEN** the fake ingestion endpoint SHALL receive a trace containing "e2e-trace-<random>" and the HMAC of the buyer's id,
  and SHALL NOT receive the buyer's raw id

#### Scenario: Langfuse without a pseudonym key refuses to start
- **WHEN** team-ai settings load with both Langfuse keys set and `LANGFUSE_USER_ID_HMAC_KEY` empty
- **THEN** loading SHALL fail with an error naming `LANGFUSE_USER_ID_HMAC_KEY`
- **VERIFIED BY**: `team-ai/tests/unit/modules/test_llm_langfuse.py::test_enabled_without_hmac_key_fails`
