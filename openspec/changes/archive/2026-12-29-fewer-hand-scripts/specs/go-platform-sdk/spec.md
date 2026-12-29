## REMOVED Requirements

### Requirement: The make rules and the lint configuration have one copy

**Reason**: a scenario of it is gone with this change; the rest stays under a new name.

**Migration**: "The make rules and the lint configuration are in one place".

## MODIFIED Requirements

### Requirement: The shared Go packages are source of the root module

The shared Go packages SHALL be source of the root module under `packages/go`, and no release tag SHALL be made after `v1.2.0`. Every service SHALL import them from source and SHALL NOT use a released copy, a `replace` directive or a `third_party/go-sdk` directory. `packages/go/README.md` and `packages/go/CHANGELOG.md` SHALL name the same last release. The repository SHALL NOT contain `platform-core/tools/sync-go-sdk.sh`, `platform-core/tools/check-go-sdk-vendor.sh` or their tests.

#### Scenario: The packages belong to the root module
- **WHEN** the root `go.mod` and every `.go` file under `packages/go` are read
- **THEN** the module line is `github.com/buidangphuc/agora`, `packages/go` has no `go.mod`, and no file imports the released SDK path or `github.com/buidangphuc/platform-core/`
- **VERIFIED BY**: `packages/go` `TestPackagesBelongToTheRootModule`

#### Scenario: The last release is documented
- **WHEN** the first release heading of `CHANGELOG.md` and the release line of `README.md` are read
- **THEN** both name `v1.2.0`
- **VERIFIED BY**: `packages/go` `TestLastReleaseIsDocumented`

#### Scenario: Vendoring tooling is gone
- **WHEN** the files `platform-core/tools/sync-go-sdk.sh`, `sync-go-sdk_test.sh`, `check-go-sdk-vendor.sh` and `check-go-sdk-vendor_test.sh` are looked up
- **THEN** none exists and no workflow references them, otherwise the test fails
- **VERIFIED BY**: `packages/go` `TestVendoringToolingIsRemoved`

## ADDED Requirements

### Requirement: The make rules and the lint configuration are in one place

The root `Makefile` and `packages/go/.golangci.yml` SHALL be the only copies of the make rules and the lint configuration of the Go units. `make proto` SHALL generate the code of the whole contract for every Go unit and app. A target that works on one unit SHALL take it as `UNIT=<directory>` and SHALL fail when `UNIT` is missing or names no Go unit. A Go unit SHALL NOT hold a `Makefile`, a `go-service.mk` or a `.golangci.yml`. `make check` SHALL run the checks of one unit with its real stores, which the CI does not start. The shared `.golangci.yml` SHALL NOT contain a `service-local` block; a service-specific exclusion SHALL be a rule scoped by the directory of the service. The goimports `local-prefixes` SHALL be `github.com/buidangphuc`.

#### Scenario: Shared lint file has no service-local block and one prefix
- **WHEN** `.golangci.yml` is parsed
- **THEN** it has no `BEGIN service-local` marker, and `local-prefixes` equals `github.com/buidangphuc`
- **VERIFIED BY**: `packages/go` `TestSharedLintConfigIsServiceNeutral`

#### Scenario: Service exclusions are path-scoped
- **WHEN** every exclusion rule of `.golangci.yml` that names a service is read
- **THEN** each carries a `path` that starts with the directory of a service, and a rule without a `path` does not name a service
- **VERIFIED BY**: `packages/go` `TestServiceExclusionsArePathScoped`

#### Scenario: A unit target without a Go unit is refused
- **WHEN** a unit target such as `check` runs without `UNIT`, and then with `UNIT=no-such-unit`
- **THEN** each run exits non-zero, the first names `UNIT=` and the second names the unknown directory
- **VERIFIED BY**: `tools/asdlc/tests/test_root_makefile.py` `test_a_unit_target_refuses_a_missing_or_unknown_unit`

#### Scenario: Every Go unit has its checks with real stores and no build file of its own
- **WHEN** `make -n check UNIT=<unit>` runs for every Go unit of `units.yaml`, and the files of these units are listed
- **THEN** each plan has vet, lint with the shared configuration, race tests with Docker required and the environment example check, and no unit holds a `Makefile`, `make/`, `go-service.mk` or `.golangci.yml`
- **VERIFIED BY**: `tools/asdlc/tests/test_root_makefile.py` `test_every_go_unit_has_its_checks_with_real_stores`, `test_no_go_unit_holds_its_own_make_or_lint_file`

#### Scenario: The Go code of every unit comes from one template
- **WHEN** `make -n proto` runs at the repository root
- **THEN** the plan is one `buf generate` in `contracts` for Go and one for the apps
- **VERIFIED BY**: `tools/asdlc/tests/test_root_makefile.py` `test_the_go_code_of_every_unit_comes_from_the_one_template`
