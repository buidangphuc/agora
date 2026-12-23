## ADDED Requirements

### Requirement: gateway is a unit of the root module with the ADR-0016 layout

`edge/gateway` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). `cmd/server/main.go` SHALL only load `internal/config` settings and call `internal/app.Run(ctx, settings)`. The root `Makefile` SHALL run its gate with `UNIT=edge/gateway` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The binary SHALL NOT import a test fake, a no-op publisher or an in-memory stand-in for a dependency. `infra/docker/go.Dockerfile` SHALL build the image.

#### Scenario: The runtime binary does not import a fake
- **WHEN** the dependency graph of `./cmd/server` is listed
- **THEN** it contains no package whose path ends in `test`, `fake` or `noop`
- **VERIFIED BY**: `gateway` `internal/app` `TestRuntimeDoesNotImportFakes`

#### Scenario: The Makefile uses the shared targets
- **WHEN** the files of `gateway` are listed and `make help` is run at the repository root
- **THEN** `gateway` has no `Makefile`, `make/` or `.golangci.yml`, and the output lists `check`, `lint`, `test`, `check-env` and `docker`
- **VERIFIED BY**: `gateway` `internal/app` `TestMakefileIncludesSharedTargets`

## REMOVED Requirements

### Requirement: gateway builds on a tagged go-sdk release with the ADR-0016 layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "gateway is a unit of the root module with the ADR-0016 layout" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
