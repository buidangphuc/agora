## REMOVED Requirements

### Requirement: Compatibility is checked against the contract of the base

**Reason**: a scenario of it is gone with this change; the rest stays under a new name.

**Migration**: "The contract is compared with that of the base".

## ADDED Requirements

### Requirement: The contract is compared with that of the base

The compatibility check SHALL compare `contracts` with the same folder of the merge-base. A breaking change SHALL make the CI of `contracts` red.

#### Scenario: The CI of the contract compares with the base

- **WHEN** the checks of `contracts` are read
- **THEN** they lint the contract and compare it with the merge-base, so a message without a field that the base has makes the CI fail
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_the_contract_is_compared_with_the_base`
