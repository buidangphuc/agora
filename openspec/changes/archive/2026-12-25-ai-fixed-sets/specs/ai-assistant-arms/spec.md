## ADDED Requirements

### Requirement: A guard override names known features only

A `guard_config` in a variant attachment SHALL hold only the features `price`, `stock`, `returns`, `cod` and `general`. Any other
key SHALL reject the whole attachment, like a value out of range.

#### Scenario: An unknown guard feature is marked unassigned

- **WHEN** the attachment is `{"guard_config":{"return":{"mode":"flag","safe_answer":"x"}}}`
- **THEN** the attachment is rejected, the response follows control values and `arm_status` is `unassigned`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/ai_assistant/test_arm_assigner.py` `test_out_of_range_or_invalid_attachment_is_ignored_whole_unassigned`
