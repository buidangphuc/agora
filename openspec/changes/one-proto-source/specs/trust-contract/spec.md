## ADDED Requirements

### Requirement: Change is backward compatible

All edits SHALL be additive: `buf lint` and `buf breaking` (FILE) against the base pass, and `make -C platform-core proto` generates the new RPCs, messages and enums in Go, Python, JVM and TypeScript.

#### Scenario: Trust contract: Change is backward compatible
- **WHEN** `make -C platform-core lint-proto breaking` runs against the committed base
- **THEN** both pass with no finding
- **VERIFIED BY**: command run recorded in tasks 1.6 (`make -C platform-core lint-proto breaking`)

#### Scenario: Trust contract: Wire-breaking edit is rejected
- **WHEN** a field of a touched message is renumbered in a scratch copy and `buf breaking` runs against the base
- **THEN** it fails and names the field
- **VERIFIED BY**: scratch-copy run of `buf breaking`, recorded in tasks 1.6

#### Scenario: Trust contract: New symbols in every generated language
- **WHEN** `make -C platform-core proto` completes
- **THEN** the Go, Python, JVM and TypeScript outputs each expose `ModerateListing`, `ListModerationQueue`, `ScreenListing`, `AccountAdminService`, `UserStatusChanged`, `CreateReport`, `ListReports`, `ResolveReport`, `ListOrderDisputes`, `ListDisputes` and `DisputeResolved`
- **VERIFIED BY**: grep over `platform-core/gen` outputs, recorded in tasks 2.3

## REMOVED Requirements

### Requirement: Change is backward compatible and copies match

**Reason**: consumers no longer hold copies of the contract, so there is nothing to compare. The other scenarios stay, under the requirement "Change is backward compatible".

**Migration**: `proto-single-source` "The contract has one source" replaces it. `scripts/repo_doctor.py` rejects a second `.proto` file.
