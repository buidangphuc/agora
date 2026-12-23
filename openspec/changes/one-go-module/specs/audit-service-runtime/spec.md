## ADDED Requirements

### Requirement: audit is a unit of the root module with the ADR-0016 layout

`contexts/audit/audit` SHALL be a package tree of the root module and SHALL hold no `go.mod`, `go.sum`, `buf.gen.yaml`, `Dockerfile` or `third_party` directory. The root `go.mod` SHALL contain no `replace` directive and SHALL pin golangci-lint as a `tool` directive. The code SHALL be laid out as `cmd/server/main.go`, `internal/app`, `internal/config`, `internal/rpc`, `internal/audit` and `internal/store`; the packages `internal/handler`, `internal/service`, `internal/repository`, `internal/interceptor` and `internal/grpcserver` SHALL NOT exist. `internal/audit` SHALL NOT import `google.golang.org/grpc` or generated code. The root `Makefile` SHALL run its gate with `UNIT=contexts/audit/audit` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`.

#### Scenario: The service is a package tree of the root module
- **WHEN** the layout test reads the root `go.mod` and lists the files of the unit
- **THEN** the module is `github.com/buidangphuc/agora` with the golangci-lint `tool` line, no `replace` line and no released copy of its own packages, and the unit holds no `go.mod`, `go.sum`, `buf.gen.yaml`, `Dockerfile` or `third_party`
- **VERIFIED BY**: `audit` `internal/app` `TestServiceBelongsToTheRootModule`

#### Scenario: A legacy package or a transport import in the domain is refused
- **WHEN** the layout test lists `internal/` and the imports of `internal/audit`
- **THEN** none of the five legacy package directories exists and `internal/audit` imports neither `google.golang.org/grpc` nor `packages/go/gen`, otherwise the test fails
- **VERIFIED BY**: `audit` `internal/app` `TestLayoutFollowsADR0016`

#### Scenario: The Makefile uses the shared files without copies
- **WHEN** the files of `audit` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `audit` `internal/app` `TestMakefileUsesSharedFiles`

### Requirement: audit migrate up needs no server settings

`server migrate up` SHALL load only the runtime and Postgres settings, because the shared image sets no `GRPC_PORT`. It SHALL start with `ENV` and `DATABASE_URL` alone, and SHALL exit non-zero and name `DATABASE_URL` when that is missing.

#### Scenario: The migrate job sets only its environment and database
- **WHEN** the built binary runs `migrate up` with `ENV=local` and `DATABASE_URL` of an unreachable database, and again without `DATABASE_URL`
- **THEN** the first run fails on the connection and not on a missing setting, and the second exits non-zero and names `DATABASE_URL`
- **VERIFIED BY**: `audit` `internal/app` `TestMigrateUpNeedsOnlyEnvAndDatabaseURL`

## REMOVED Requirements

### Requirement: audit builds on a tagged go-sdk release with the ADR-0016 layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "audit is a unit of the root module with the ADR-0016 layout" keeps the layout rules and scenarios.
