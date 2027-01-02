## ADDED Requirements

### Requirement: Every state or limit refusal of a Go service has a reason

The contract test SHALL cover every Go service and SHALL fail for a state or limit refusal without a reason, unless the case stands in a list with the cause why no user can reach it.

#### Scenario: Refusal contract: A refusal without a reason is found

- **WHEN** a service returns a state or limit status without ErrorInfo that is not listed
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_without_reason_contract_test.go` `TestEveryStateOrLimitRefusalHasAReason`

