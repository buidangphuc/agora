## ADDED Requirements

### Requirement: payment is a unit of the root module with the ADR-0016 layout

`contexts/payment/payment` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/payment/payment` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The binary SHALL be `cmd/server/main.go`, which loads settings and calls `internal/app.Run(ctx, settings)`. The packages `internal/bootstrap`, `internal/interceptor` and `internal/grpcserver` SHALL NOT exist.

#### Scenario: Shared make and lint files are referenced, not copied
- **WHEN** the files of `payment` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `payment` `internal/app` `TestMakefileIncludesSharedGoServiceMk`

#### Scenario: Hand-rolled infrastructure packages are gone
- **WHEN** the directories under `contexts/payment/payment/internal` are listed
- **THEN** `bootstrap`, `interceptor` and `grpcserver` are absent, and `internal/app`, `internal/config`, `internal/rpc`, `internal/payment`, `internal/settlement` and `internal/store` are present
- **VERIFIED BY**: `payment` `internal/app` `TestLayoutHasNoLegacyPackages`

## REMOVED Requirements

### Requirement: payment is built on the tagged go-sdk with the ADR-0016 layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "payment is a unit of the root module with the ADR-0016 layout" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
