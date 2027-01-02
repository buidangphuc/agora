## ADDED Requirements

### Requirement: Every state or limit refusal of a Go service has a reason

The contract test SHALL cover every Go service and SHALL fail for a state or limit refusal without a reason, unless the case stands in a list with the cause why no user can reach it. It covers only refusals written in `contexts/`: the shared mapper of `packages/go/pkg/grpcx` can still answer an unmapped unique violation, or pass on the code of an upstream refusal, without a reason. `status.Error` and `status.Errorf` SHALL never be exempt, `status.New` only with an ErrorInfo in its own block, and a code that is not a literal SHALL count as a state or limit code.

#### Scenario: Refusal contract: A refusal without a reason is found

- **WHEN** a service returns a state or limit status without ErrorInfo that is not listed
- **THEN** the contract test fails
- **VERIFIED BY**: `contracts/refusal_without_reason_contract_test.go` `TestEveryStateOrLimitRefusalHasAReason`

#### Scenario: Refusal contract: Every shape of a bare refusal is found

- **WHEN** a bare refusal stands beside an explained one, takes its code from a variable, stands in a table rule or is the fallback of a helper
- **THEN** the scan reports each, and not the explained ones
- **VERIFIED BY**: `contracts/refusal_without_reason_contract_test.go` `TestTheScanFindsEveryShapeOfABareRefusal`
