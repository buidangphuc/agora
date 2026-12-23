## ADDED Requirements

### Requirement: analytics is a unit of the root module with its own image

`contexts/analytics/analytics` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template or `third_party` directory of its own (`go-root-module`). It SHALL keep its own `Dockerfile`, built from the repository root, because DuckDB needs CGO; the image SHALL hold every binary under `cmd/`, run as a non-root user and start `/consumer`.

#### Scenario: A vendored SDK copy is refused
- **WHEN** the `analytics` tree is inspected for `third_party/`, a service-local `.golangci.yml` and a copy of `go-service.mk`
- **THEN** none exists
- **VERIFIED BY**: `analytics` `internal/app` `TestNoVendoredSDKOrLocalLintCopy`

#### Scenario: The image builds from the root with its own recipe
- **WHEN** the compose file, `make -n docker UNIT=contexts/analytics/analytics` and the Dockerfile with its ignore file are read
- **THEN** both services of the image and `make` use `contexts/analytics/analytics/Dockerfile` with the repository root as context, the last stage is non-root and the context is an allow-list
- **VERIFIED BY**: `scripts/asdlc/tests/test_root_go_module.py` `test_a_unit_with_cgo_is_built_by_its_own_dockerfile_from_the_root`, `test_a_go_image_runs_as_non_root_on_an_allow_list_context`

## REMOVED Requirements

### Requirement: analytics builds on the tagged go-sdk with shared tooling

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "analytics is a unit of the root module with its own image" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
