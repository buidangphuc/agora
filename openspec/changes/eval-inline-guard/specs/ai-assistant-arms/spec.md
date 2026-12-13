## ADDED Requirements

### Requirement: The assistant arm comes from a Flipt variant flag and is sticky per buyer

WHEN `RECS_FLIPT_URL` (the existing recommendation Flipt URL, reused) and `ASSISTANT_ARM_FLAG` are set and the forwarded principal has an id, THE SYSTEM SHALL evaluate the
Flipt variant flag with the entity id equal to the lowercase hex HMAC-SHA256 of the principal id under
`LANGFUSE_USER_ID_HMAC_KEY`, so that the same buyer gets the same variant on every call. THE SYSTEM SHALL record
`arm_flag`, `arm` (the variant key, or `control`; also tag `arm:<id>`) and `arm_status` (`assigned`, `none`, `unassigned`) in the trace
metadata. The raw principal id SHALL NOT be sent to Flipt or written to a trace. IF the flag does not exist, the Flipt
call fails, times out after `ASSISTANT_ARM_TIMEOUT_MS` (default 50), or the principal has no id, THEN THE SYSTEM SHALL run
the control arm and set `arm_status` to `none` or `unassigned`. A direct call that forwards no principal at all SHALL be
refused with `UNAUTHENTICATED` before any arm is evaluated, and SHALL export no trace (clarified 2026-12-13).

#### Scenario: The same buyer keeps the same arm
- **WHEN** one buyer calls `ShoppingAssistant` 20 times against a 50/50 flag
- **THEN** all 20 traces SHALL record the same `arm`

#### Scenario: Traces never hold the raw principal id
- **WHEN** one buyer calls `ShoppingAssistant` 20 times against a 50/50 flag
- **THEN** none of the 20 traces SHALL contain the raw principal id

#### Scenario: Arms split across buyers
- **WHEN** 400 distinct buyers call `ShoppingAssistant` against a 50/50 flag
- **THEN** each arm SHALL receive between 35% and 65% of the traces

#### Scenario: Flipt down runs control
- **WHEN** the Flipt endpoint is unavailable
- **THEN** the RPC SHALL answer with status OK

#### Scenario: Flipt down records control
- **WHEN** the Flipt endpoint is unavailable
- **THEN** `arm` SHALL be `control`

#### Scenario: Flipt down marks the arm unassigned
- **WHEN** the Flipt endpoint is unavailable
- **THEN** `arm_status` SHALL be `unassigned`

#### Scenario: A direct call without a principal is refused
- **WHEN** `ShoppingAssistant` is called directly over gRPC with no forwarded principal
- **THEN** the RPC SHALL fail with status `UNAUTHENTICATED`

#### Scenario: A direct call without a principal leaves no trace
- **WHEN** `ShoppingAssistant` is called directly over gRPC with no forwarded principal
- **THEN** no trace SHALL be exported for that call

#### Scenario: A client cannot choose the arm
- **WHEN** a buyer sends a request header `x-arm: treatment`
- **THEN** the recorded `arm` SHALL equal the Flipt result for that buyer

### Requirement: An arm can vary the prompt version, model target, guard config or retrieval parameters

THE SYSTEM SHALL read the variant attachment as JSON with optional keys `prompt_version` (integer, Langfuse prompt
version), `model_target` (a router target string), `guard_config` (same shape as `ASSISTANT_GUARD_CONFIG`, merged over
it per feature) and `retrieval` (`page_size` 1..10, `max_cards` 1..5). A key that is absent SHALL leave the control value.
THE SYSTEM SHALL record the applied keys in the trace metadata as `arm_overrides`. IF the attachment is not valid JSON, a
key is out of range, or a `hold` feature override has an empty `safe_answer`, THEN THE SYSTEM SHALL ignore the whole
attachment, run control values and set `arm_status` to `unassigned`.

#### Scenario: A model target override reaches the model
- **WHEN** the buyer's variant attachment is `{"model_target":"openai:fake-b"}`
- **THEN** the model call SHALL be made with target `openai:fake-b`

#### Scenario: A model target override is recorded
- **WHEN** the buyer's variant attachment is `{"model_target":"openai:fake-b"}`
- **THEN** `arm_overrides` SHALL list `model_target`

#### Scenario: A prompt version override selects that prompt
- **WHEN** the variant attachment is `{"prompt_version":3}` and Langfuse is enabled
- **THEN** the system prompt SHALL be fetched with version 3

#### Scenario: A prompt version override is recorded
- **WHEN** the variant attachment is `{"prompt_version":3}` and Langfuse is enabled
- **THEN** `arm_overrides` SHALL list `prompt_version`

#### Scenario: A guard override changes the mode
- **WHEN** the attachment is `{"guard_config":{"price":{"mode":"flag","safe_answer":"x"}}}` and the question is about price
- **THEN** the reply SHALL be returned without waiting for the judge

#### Scenario: A retrieval override bounds the cards
- **WHEN** the attachment is `{"retrieval":{"max_cards":2}}` and the search finds 5 listings
- **THEN** the response SHALL hold exactly 2 `product_cards`

#### Scenario: An out-of-range attachment is ignored
- **WHEN** the attachment is `{"retrieval":{"max_cards":50}}`
- **THEN** the response SHALL follow control values

#### Scenario: An out-of-range attachment does not fail the RPC
- **WHEN** the attachment is `{"retrieval":{"max_cards":50}}`
- **THEN** the RPC status SHALL be OK

#### Scenario: An out-of-range attachment is marked unassigned
- **WHEN** the attachment is `{"retrieval":{"max_cards":50}}`
- **THEN** `arm_status` SHALL be `unassigned`

#### Scenario: A control arm sends no overrides
- **WHEN** the variant has no attachment
- **THEN** `arm_overrides` SHALL be empty

#### Scenario: A control arm uses control values
- **WHEN** the variant has no attachment
- **THEN** the control prompt, model, guard config and retrieval SHALL apply
