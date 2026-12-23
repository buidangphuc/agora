## ADDED Requirements

### Requirement: identity is a unit of the root module with the ADR-0016 layout

`contexts/identity/identity` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The code SHALL be laid out as `cmd/server/main.go`, `internal/app`, `internal/config`, `internal/rpc`, `internal/identity`, `internal/store`, `internal/events`, `internal/upstream`, `internal/token` and `internal/authz`; the packages `internal/handler`, `internal/service`, `internal/repository`, `internal/interceptor`, `internal/grpcserver`, `internal/bootstrap` and `internal/observability` SHALL NOT exist. `internal/identity` SHALL NOT import `google.golang.org/grpc`. The root `Makefile` SHALL run its gate with `UNIT=contexts/identity/identity` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`.

#### Scenario: A legacy package or a transport import in the domain is refused
- **WHEN** the layout test lists `internal/` and the imports of `internal/identity`
- **THEN** none of the seven legacy package directories exists and `internal/identity` does not import `google.golang.org/grpc`, otherwise the test fails
- **VERIFIED BY**: `identity` `internal/app` `TestLayoutFollowsADR0016`

#### Scenario: The Makefile uses the shared files without copies
- **WHEN** the files of `identity` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `identity` `internal/app` `TestMakefileUsesSharedFiles`

## REMOVED Requirements

### Requirement: identity builds on a tagged go-sdk release with the ADR-0016 layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "identity is a unit of the root module with the ADR-0016 layout" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
