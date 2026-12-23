## MODIFIED Requirements

### Requirement: The service follows the SDK layout and keeps no runtime fallback

The module SHALL require `github.com/buidangphuc/agora/platform-core/packages/go-sdk` exactly once, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), with no `replace` directive and no `third_party` directory. The root `Makefile` SHALL run its gate with `UNIT=team-engagement` and lint with `platform-core/packages/go-sdk/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `golangci-lint` SHALL be pinned as a `tool` in `go.mod`. `cmd/server/main.go` SHALL only dispatch the `migrate up` subcommand to `internal/app.Migrate` or load settings and call `internal/app.Run`. The packages `bootstrap`, `grpcserver`, `observability`, `interceptor`, `handler`, `service`, `repository` and `consumer` SHALL NOT exist. Non-test Go files SHALL NOT contain `InMemory`, `Noop` or `RequireDurableStorage`, no non-test file SHALL import the fake-store package `internal/store/storetest`, and the service SHALL NOT read an environment variable that switches Postgres, Kafka, the outbox, a consumer or the sweep on or off.

#### Scenario: Engagement SDK: Module requires the tag and nothing else
- **WHEN** `go.mod` is parsed and the directory tree is listed
- **THEN** there is exactly one SDK requirement, at a version matching `^v\d+\.\d+\.\d+$`, a golangci-lint `tool` line, no `replace` line and no `third_party` directory
- **VERIFIED BY**: team-engagement `internal/docs` `TestModuleUsesTaggedSDK`

#### Scenario: Engagement SDK: Old packages are gone
- **WHEN** the packages under `internal/` are listed
- **THEN** none of `bootstrap`, `grpcserver`, `observability`, `interceptor`, `handler`, `service`, `repository`, `consumer` is present and `app`, `config`, `rpc`, `engagement`, `store`, `events`, `upstream` are
- **VERIFIED BY**: team-engagement `internal/docs` `TestLayoutFollowsADR0016`

#### Scenario: Engagement SDK: No fallback code in the binary
- **WHEN** every non-test `.go` file under `cmd` and `internal` is scanned
- **THEN** none contains `InMemory`, `Noop`, `RequireDurableStorage`, `DATABASE_ENABLED`, `KAFKA_ENABLED` or `_ENABLED` other than `OTEL_ENABLED` and `GRPC_REFLECTION_ENABLED`, and none outside `internal/store/storetest` imports `internal/store/storetest`
- **VERIFIED BY**: team-engagement `internal/docs` `TestNoRuntimeFallbacks`

#### Scenario: Engagement SDK: A reintroduced enable flag fails the scan
- **WHEN** the scan runs over a fixture tree whose non-test file declares `KAFKA_ENABLED` or constructs `NewInMemoryRepository`
- **THEN** the scan reports a violation for that file and the layout gate fails
- **VERIFIED BY**: team-engagement `internal/docs` `TestNoRuntimeFallbacksDetectsViolation`

#### Scenario: Engagement SDK: Makefile uses the shared files
- **WHEN** the files of `team-engagement` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: team-engagement `internal/docs` `TestMakefileUsesSharedFiles`
