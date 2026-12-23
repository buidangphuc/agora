## ADDED Requirements

### Requirement: Services require the SDK at a git tag

The SDK module path SHALL be `github.com/buidangphuc/agora/platform-core/packages/go-sdk`, and every import inside the SDK and its examples SHALL use it. A release SHALL be a git tag `platform-core/packages/go-sdk/vX.Y.Z`. A service SHALL obtain the SDK with a `require` on a tag and SHALL NOT use a `replace` directive or a `third_party/go-sdk` directory for it. The SDK `README.md` and `CHANGELOG.md` SHALL name the same latest release. The repository SHALL NOT contain `platform-core/tools/sync-go-sdk.sh`, `platform-core/tools/check-go-sdk-vendor.sh` or their tests.

#### Scenario: Module path and imports use the fetchable path
- **WHEN** the SDK `go.mod` and every `.go` file under `platform-core/packages/go-sdk` are read
- **THEN** the module line is `github.com/buidangphuc/agora/platform-core/packages/go-sdk` and no file imports `github.com/buidangphuc/platform-core/`
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestModulePathIsFetchable`

#### Scenario: Changelog names the release
- **WHEN** the first release heading of `CHANGELOG.md` and the version line of `README.md` are read
- **THEN** both name the latest release
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestReleaseVersionIsDocumented`

#### Scenario: Vendoring tooling is gone
- **WHEN** the files `platform-core/tools/sync-go-sdk.sh`, `sync-go-sdk_test.sh`, `check-go-sdk-vendor.sh` and `check-go-sdk-vendor_test.sh` are looked up
- **THEN** none exists and no workflow or `ci_local.sh` references them, otherwise the test fails
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestVendoringToolingIsRemoved`

### Requirement: The make rules and the lint configuration have one copy

`platform-core/make/go-service.mk` and `platform-core/packages/go-sdk/.golangci.yml` SHALL be the only copies of the shared make rules and lint configuration. A service SHALL reference them by relative path (`include ../platform-core/make/go-service.mk`; `golangci-lint run --config ../platform-core/packages/go-sdk/.golangci.yml`) and SHALL NOT hold copies. The shared `.golangci.yml` SHALL NOT contain a `service-local` block; a service-specific exclusion SHALL be a rule scoped by `path: team-<service>/...`. The goimports `local-prefixes` SHALL be `github.com/buidangphuc`.

#### Scenario: Shared lint file has no service-local block and one prefix
- **WHEN** `.golangci.yml` is parsed
- **THEN** it has no `BEGIN service-local` marker, and `local-prefixes` equals `github.com/buidangphuc`
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestSharedLintConfigIsServiceNeutral`

#### Scenario: Service exclusions are path-scoped
- **WHEN** every exclusion rule of `.golangci.yml` that names a service is read
- **THEN** each carries a `path` that starts with `team-`, and a rule without a `path` does not name a service
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestServiceExclusionsArePathScoped`

## REMOVED Requirements

### Requirement: The Go service template follows ADR-0016

**Reason**: The template duplicated a live service and drifted from it.
**Migration**: The `new-go-service` skill copies `team-audit`, whose own layout tests hold it to ADR-0016.

### Requirement: The SDK is a tagged Go module that services require

**Reason**: Its template scenario has no subject any more.
**Migration**: "Services require the SDK at a git tag" keeps every other rule and scenario.

### Requirement: Services share the make and lint files by reference

**Reason**: Its template scenario has no subject any more.
**Migration**: "The make rules and the lint configuration have one copy" keeps every other rule and scenario.
