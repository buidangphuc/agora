## ADDED Requirements

### Requirement: referral follows the ADR-0016 layout and the shared build files

`contexts/growth/referral` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). `cmd/server/main.go` SHALL only load settings and call `app.Run(ctx, settings)`. `internal/app.Run` SHALL build, in order, the logger (`logx`), telemetry (`otelx`), health (`healthx`), the Postgres pool with its health check, the gRPC server (`grpcx.NewServer` with the SDK interceptor chain) and the lifecycle (`lifecycle.Run`), and SHALL close what it opened in reverse order on shutdown and on an early failure. The root `Makefile` SHALL run its gate with `UNIT=contexts/growth/referral` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`.

#### Scenario: The Makefile uses the shared files
- **WHEN** the files of `referral` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestMakefileUsesSharedFiles`

#### Scenario: A failed start releases what was opened
- **WHEN** `app.Run` fails after the pool opened (for example the gRPC port is already bound)
- **THEN** it returns the error and the pool is closed, so a following `app.Run` on the same database starts
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestEarlyFailureClosesPool`

#### Scenario: Context cancellation stops the server within the grace period
- **WHEN** the context passed to `app.Run` is cancelled while a call is in flight and `SHUTDOWN_GRACE=2s`
- **THEN** `app.Run` returns within 3 seconds and the listener no longer accepts connections
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownWithinGrace`

#### Scenario: The service answers on its port after the migration
- **WHEN** the stack runs with the migrated image and a buyer creates a referral code through the gateway
- **THEN** the call succeeds; the service has no Docker healthcheck, its gRPC health is verified by `TestHealthReportsDatabaseDown` and the other health scenarios, and removed flags are refused by "Compose and gitops carry no removed flag"
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/services/new_services.feature` scenario "A buyer reaches the service through the gateway"

## REMOVED Requirements

### Requirement: The service follows the ADR-0016 layout and the shared build files

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "referral follows the ADR-0016 layout and the shared build files" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
