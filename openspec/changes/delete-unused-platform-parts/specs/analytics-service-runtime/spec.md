## ADDED Requirements

### Requirement: team-analytics uses the shared make and lint files and runs from the root stack

The `Makefile` SHALL include `../platform-core/make/go-service.mk` and set `LINT_CONFIG` to `../platform-core/packages/go-sdk/.golangci.yml` without a service-local copy of either file. The service SHALL NOT have a compose file of its own; it runs from the root stack.

#### Scenario: The Makefile references the shared files
- **WHEN** the `Makefile` is read
- **THEN** it contains `include ../platform-core/make/go-service.mk` and `LINT_CONFIG := ../platform-core/packages/go-sdk/.golangci.yml`, and sets `SERVICE`, `GRPC_PORT` and `BINARIES` to `consumer ga4-relay ga4import listing-replay`, otherwise the test fails and names the missing line
- **VERIFIED BY**: team-analytics `internal/app` `TestMakefileReferencesSharedFiles`

## REMOVED Requirements

### Requirement: The Makefile uses the shared service makefile and lint config

**Reason**: The standalone compose file is deleted.
**Migration**: "team-analytics uses the shared make and lint files and runs from the root stack" keeps the Makefile rule; start the service with `docker compose up -d --build team-analytics` from the repository root.
