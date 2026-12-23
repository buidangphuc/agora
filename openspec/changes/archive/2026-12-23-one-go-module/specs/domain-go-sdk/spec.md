## ADDED Requirements

### Requirement: listing is a unit of the root module with the ADR-0016 layout

`contexts/catalog/listing` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/catalog/listing` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run(ctx, settings)` (or `app.Migrate` for `migrate up`). The packages `internal/bootstrap`, `internal/grpcserver`, `internal/interceptor`, `internal/observability`, `internal/handler`, `internal/service`, `internal/repository`, `internal/consumer`, `internal/upstream` and `internal/storage` SHALL NOT exist; their code SHALL live in `internal/app`, `internal/rpc`, `internal/listing`, `internal/store`, `internal/events`, `internal/screen`, `internal/audit` and `internal/objects`.

#### Scenario: Domain SDK: Makefile references the shared files
- **WHEN** the files of `listing` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `listing` `internal/app` `TestMakefileUsesSharedBuildFiles`

#### Scenario: Domain SDK: Superseded packages are gone
- **WHEN** the directories under `contexts/catalog/listing/internal` are listed
- **THEN** none of `bootstrap`, `grpcserver`, `interceptor`, `observability`, `handler`, `service`, `repository`, `consumer`, `upstream`, `storage` exists and each of `app`, `config`, `rpc`, `listing`, `store`, `events`, `objects`, `screen`, `audit` does
- **VERIFIED BY**: `listing` `internal/app` `TestLegacyPackagesRemoved`

## REMOVED Requirements

### Requirement: listing depends on the tagged go-sdk and follows the ADR-0016 layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "listing is a unit of the root module with the ADR-0016 layout" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
