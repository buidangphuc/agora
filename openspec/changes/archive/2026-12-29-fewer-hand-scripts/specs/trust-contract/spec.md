## MODIFIED Requirements

### Requirement: Change is backward compatible

All edits SHALL be additive: `buf lint` and `buf breaking` (FILE) against the base pass, and `make contract-proto` generates the new RPCs, messages and enums in Go, Python, JVM and TypeScript.

#### Scenario: Trust contract: Change is backward compatible
- **WHEN** `buf lint` and `buf breaking` runs against the committed base
- **THEN** both pass with no finding
- **VERIFIED BY**: command run recorded in tasks 1.6 (`buf lint` and `buf breaking`)

#### Scenario: Trust contract: Wire-breaking edit is rejected
- **WHEN** a field of a touched message is renumbered in a scratch copy and `buf breaking` runs against the base
- **THEN** it fails and names the field
- **VERIFIED BY**: scratch-copy run of `buf breaking`, recorded in tasks 1.6

#### Scenario: Trust contract: New symbols in every generated language
- **WHEN** `make contract-proto` completes
- **THEN** the Go, Python, JVM and TypeScript outputs each expose `ModerateListing`, `ListModerationQueue`, `ScreenListing`, `AccountAdminService`, `UserStatusChanged`, `CreateReport`, `ListReports`, `ResolveReport`, `ListOrderDisputes`, `ListDisputes` and `DisputeResolved`
- **VERIFIED BY**: grep over `contracts/gen` outputs, recorded in tasks 2.3
