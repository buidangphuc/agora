## ADDED Requirements

### Requirement: A fixed set travels as an enum

A value with a fixed set SHALL travel in the contract as an enum, and the reader SHALL look up its words. A service SHALL NOT
need to send a sentence to name such a value. A live `string` or `repeated string` field whose name is or ends in `status`,
`state`, `type`, `kind`, `reason`, `reasons`, `reason_code`, `role`, `roles`, `decision`, `source`, `placement`, `step`,
`surface`, `action` or `carrier` SHALL be listed in the contract test with a reason. A text field that got a typed field SHALL
be deprecated.

#### Scenario: Typed codes: A new text field of a fixed set fails
- **WHEN** a message of the contract gets a live text field with one of these names that the list does not hold
- **THEN** the contract test fails and names the field
- **VERIFIED BY**: `contracts/fixed_sets_contract_test.go` `TestAFixedSetDoesNotTravelAsText`

#### Scenario: Typed codes: A stale entry of the list fails
- **WHEN** the list names a field that is gone, deprecated or no longer text
- **THEN** the contract test fails and names the entry
- **VERIFIED BY**: `contracts/fixed_sets_contract_test.go` `TestAFixedSetDoesNotTravelAsText`

#### Scenario: Typed codes: A replaced text field has a typed field beside it
- **WHEN** the contract test reads a message whose text field was replaced
- **THEN** the text field is deprecated and the typed field has the enum of the set
- **VERIFIED BY**: `contracts/typed_sets_contract_test.go` `TestAFixedSetIsAnEnumAndItsTextFieldIsDeprecated`
