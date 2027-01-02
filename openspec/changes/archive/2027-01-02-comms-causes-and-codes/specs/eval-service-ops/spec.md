## ADDED Requirements

### Requirement: A refused eval call names its reason and field

Every rule of an eval form that a user can hit SHALL carry an ErrorInfo reason of the domain `eval`, with the name of the wrong field as metadata, so that no client reads the message text.

#### Scenario: Eval refusals: A wrong field is named

- **WHEN** staff send a form with an invalid field
- **THEN** the call fails and the reason carries `field`
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/refusal_test.go` `TestARefusedEvalFieldNamesItsReason`

### Requirement: A rejection of an AI answer has a code

`ResolveReviewItem` with a failed verdict SHALL need a code (`wrong_fact`, `ungrounded`, `unsafe`, `off_topic`, `tone`, `other`); the note is optional, required for `other`, at most 500 characters. The eval tables SHALL hold CHECKs for verdict, criterion, audience, kind and status, and a review item SHALL have a code exactly when its verdict is `fail`, with a note for `other`.

#### Scenario: Eval refusals: A rejection needs a code

- **WHEN** an item is failed without a code, or with `other` and no note
- **THEN** it is refused with its reason
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/refusal_test.go` `TestARejectionNeedsACode`

#### Scenario: Eval refusals: The database holds the eval codes

- **WHEN** a row with an unknown code, a fail without a code, `other` without a note or a code on a pass is written
- **THEN** the database refuses it
- **VERIFIED BY**: `contexts/ai/eval/internal/store/checks_pg_test.go` `TestTheChecksOfEvalMatchTheGoRules`

