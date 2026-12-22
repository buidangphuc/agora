## REMOVED Requirements

### Requirement: Proto copies are identical across consumers

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare.

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
