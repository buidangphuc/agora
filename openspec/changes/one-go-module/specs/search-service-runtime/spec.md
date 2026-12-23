## ADDED Requirements

### Requirement: search is a unit of the root module and ships both binaries

`contexts/catalog/search` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/catalog/search` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The image SHALL contain `/server` and `/indexer`, with entrypoint `/server`.

#### Scenario: A vendored SDK copy is rejected

- **WHEN** the file tree of `search` is scanned
- **THEN** no `third_party` directory, no `Makefile` and no local `.golangci.yml` exists
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestNoVendoredSDKOrLintCopy`

#### Scenario: The image builds both binaries
- **WHEN** the compose services that use the search image are read
- **THEN** each one starts a command that exists under `cmd/` of the unit: `/server` by default and `/indexer` for `search-indexer`
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_every_service_of_a_go_image_starts_a_command_of_its_unit`

## REMOVED Requirements

### Requirement: search is built from the tagged SDK and ships both binaries

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "search is a unit of the root module and ships both binaries" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
