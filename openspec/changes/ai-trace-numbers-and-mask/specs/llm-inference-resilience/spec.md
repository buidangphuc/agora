## ADDED Requirements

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

## MODIFIED Requirements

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

#### Scenario: Prices and order numbers are not masked

- **WHEN** a buyer streams "giá 850000000, order id 123456789"
- **THEN** the request the fake provider received contains "850000000" and "123456789"
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/core/test_redaction_llm_input.py` `test_a_number_without_a_keyword_is_untouched`

#### Scenario: Assistant logs carry redacted text

- **WHEN** a buyer asks the Shopping Assistant through the gateway a question containing "a.b@example.com"
- **THEN** no ai log line contains "a.b@example.com"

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
