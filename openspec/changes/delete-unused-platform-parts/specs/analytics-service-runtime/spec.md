## ADDED Requirements

### Requirement: team-analytics uses the shared make and lint files and runs from the root stack

The root `Makefile` SHALL run the gate of the service with `UNIT=team-analytics`, use `consumer` as its default binary and lint with `platform-core/packages/go-sdk/.golangci.yml`. The service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The service SHALL NOT have a compose file of its own; it runs from the root stack.

#### Scenario: The Makefile references the shared files
- **WHEN** the files of `team-analytics` are listed and the root `Makefile` is read
- **THEN** the service holds no `Makefile`, the root one sets `BIN_team-analytics := consumer`, and `cmd/` has `consumer`, `ga4-relay`, `ga4import` and `listing-replay`, otherwise the test fails and names what is missing
- **VERIFIED BY**: team-analytics `internal/app` `TestMakefileReferencesSharedFiles`

## REMOVED Requirements

### Requirement: The Makefile uses the shared service makefile and lint config

**Reason**: The standalone compose file is deleted.
**Migration**: "team-analytics uses the shared make and lint files and runs from the root stack" keeps the rule that no build file is copied; start the service with `docker compose up -d --build team-analytics` from the repository root.
