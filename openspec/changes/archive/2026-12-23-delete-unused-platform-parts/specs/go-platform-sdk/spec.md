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

The root `Makefile` and `platform-core/packages/go-sdk/.golangci.yml` SHALL be the only copies of the make rules and the lint configuration of the Go units. A target that works on one unit SHALL take it as `UNIT=<directory>` and SHALL fail when `UNIT` is missing or is not a Go module. A Go unit SHALL NOT hold a `Makefile`, a `go-service.mk` or a `.golangci.yml`. The root `Makefile` SHALL also hold the gate of the proto contract and of the provisioned dashboards. The shared `.golangci.yml` SHALL NOT contain a `service-local` block; a service-specific exclusion SHALL be a rule scoped by `path: team-<service>/...`. The goimports `local-prefixes` SHALL be `github.com/buidangphuc`.

#### Scenario: Shared lint file has no service-local block and one prefix
- **WHEN** `.golangci.yml` is parsed
- **THEN** it has no `BEGIN service-local` marker, and `local-prefixes` equals `github.com/buidangphuc`
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestSharedLintConfigIsServiceNeutral`

#### Scenario: Service exclusions are path-scoped
- **WHEN** every exclusion rule of `.golangci.yml` that names a service is read
- **THEN** each carries a `path` that starts with `team-`, and a rule without a `path` does not name a service
- **VERIFIED BY**: `platform-core/packages/go-sdk` `TestServiceExclusionsArePathScoped`

#### Scenario: A unit target without a Go unit is refused
- **WHEN** a unit target such as `check` runs without `UNIT`, and then with `UNIT=no-such-unit`
- **THEN** each run exits non-zero, the first names `UNIT=` and the second names the unknown directory
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_a_unit_target_refuses_a_missing_or_unknown_unit`

#### Scenario: Every Go unit has the full gate and no build file of its own
- **WHEN** `make -n check UNIT=<unit>` runs for every tracked `team-*/go.mod`, and the files of these units are listed
- **THEN** each plan has vet, lint with the shared configuration, race tests with Docker required and the environment example check, and no unit holds a `Makefile`, `make/`, `go-service.mk` or `.golangci.yml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_every_go_unit_runs_the_full_gate_from_the_root`, `test_no_go_unit_holds_its_own_make_or_lint_file`

#### Scenario: The contract gate runs from the root
- **WHEN** `make -n contract-check` runs at the repository root
- **THEN** the plan has `buf lint`, `buf breaking` and the dashboard checker
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_makefile.py` `test_the_contract_gate_lints_compares_and_checks_dashboards`

## REMOVED Requirements

### Requirement: The Go service template follows ADR-0016

**Reason**: The template duplicated a live service and drifted from it.
**Migration**: The `new-go-service` skill copies `team-audit`, whose own layout tests hold it to ADR-0016.

### Requirement: The SDK is a tagged Go module that services require

**Reason**: Its template scenario has no subject any more.
**Migration**: "Services require the SDK at a git tag" keeps every other rule and scenario.

### Requirement: Services share the make and lint files by reference

**Reason**: Its template scenario has no subject any more.
**Migration**: "The make rules and the lint configuration have one copy" keeps the lint rules and scenarios; the make rules move to the root `Makefile`.

### Requirement: The service template leaves time for closers

**Reason**: The template is deleted, with the test that read its `internal/app/app.go`.
**Migration**: A new service copies `team-audit`, whose `internal/app` gives the gRPC drain half of the shutdown grace and leaves the rest to the closers.
