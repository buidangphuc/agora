## ADDED Requirements

### Requirement: The assistant bounds what it reads

A question of more than 1000 characters SHALL be refused with a reason, and only the last 10 earlier turns SHALL be kept.

#### Scenario: Assistant limits: A long question is refused

- **WHEN** a question of 1001 characters is sent
- **THEN** it is refused with the limit
- **VERIFIED BY**: `contexts/ai/ai/tests/test_assistant_limits.py` `test_a_long_question_is_refused`

#### Scenario: Assistant limits: Only the last turns are kept

- **WHEN** 15 earlier turns are sent
- **THEN** 10 are kept
- **VERIFIED BY**: `contexts/ai/ai/tests/test_assistant_limits.py` `test_only_the_last_turns_are_kept`

