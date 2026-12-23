## ADDED Requirements

### Requirement: order is a unit of the root module with the ADR-0016 layout

`contexts/ordering/order` SHALL be a package tree of the root module and SHALL hold no `go.mod`, `go.sum`, `buf.gen.yaml`, `Dockerfile` or `third_party` directory. The root `go.mod` SHALL contain no `replace` directive. The root `Makefile` SHALL run its gate with `UNIT=contexts/ordering/order` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `golangci-lint` SHALL be pinned with a `tool` directive in the root `go.mod`. The only binary SHALL be `cmd/server/main.go`, which loads settings and calls `internal/app.Run(ctx, settings)`. The packages `internal/bootstrap`, `internal/featureflags`, `internal/interceptor`, `internal/grpcserver`, `internal/handler`, `internal/service`, `internal/repository` and `internal/consumer` SHALL NOT exist.

#### Scenario: The service is a package tree of the root module
- **WHEN** the layout test reads the root `go.mod` and lists the files of the unit
- **THEN** the module is `github.com/buidangphuc/agora` with the golangci-lint `tool` line, no `replace` line and no released copy of its own packages, and the unit holds no `go.mod`, `go.sum`, `buf.gen.yaml`, `Dockerfile` or `third_party`
- **VERIFIED BY**: `order` `internal/app` `TestServiceBelongsToTheRootModule`

#### Scenario: Shared make and lint files are referenced without a local copy
- **WHEN** the files of `order` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk`, `third_party` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `order` `internal/app` `TestSharedMakeAndLintAreReferenced`

#### Scenario: Hand-rolled infrastructure packages are gone
- **WHEN** the directories under `contexts/ordering/order/internal` are listed
- **THEN** `bootstrap`, `featureflags`, `interceptor`, `grpcserver`, `handler`, `service`, `repository` and `consumer` are absent, and `app`, `config`, `rpc`, `order`, `store`, `events` and `upstream` are present
- **VERIFIED BY**: `order` `internal/app` `TestLayoutHasNoLegacyPackages`

## REMOVED Requirements

### Requirement: order is built on the tagged go-sdk with the ADR-0016 layout

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "order is a unit of the root module with the ADR-0016 layout" keeps the layout rules and scenarios.

### Requirement: The resync-commits command uses the SDK pool and upstream client

**Reason**: The command was a one-off backfill for orders placed before `order` called `CommitReservation`. No such order exists, and the shared Dockerfile would ship the command in the service image.
**Migration**: None. Checkout commits its reservations itself.
