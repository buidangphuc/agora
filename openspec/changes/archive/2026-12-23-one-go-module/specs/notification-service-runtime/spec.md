## ADDED Requirements

### Requirement: notification is a unit of the root module and follows the Go service layout

`contexts/messaging/notification` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/messaging/notification` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only create the signal context, call `config.Load` and `app.Run`, and exit non-zero on error. The packages `internal/bootstrap`, `internal/grpcserver`, `internal/interceptor`, `internal/handler`, `internal/repository`, `internal/service`, `internal/consumer` and `internal/upstream` SHALL NOT exist.

#### Scenario: The Makefile reuses the shared targets
- **WHEN** the files of `notification` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `notification` `internal/app` `TestMakefileIncludesSharedGoServiceMk`

## REMOVED Requirements

### Requirement: notification depends on the tagged SDK and follows the Go service layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "notification is a unit of the root module and follows the Go service layout" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
