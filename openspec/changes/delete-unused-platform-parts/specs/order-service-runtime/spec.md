## MODIFIED Requirements

### Requirement: team-order is built on the tagged go-sdk with the ADR-0016 layout

team-order SHALL require `github.com/buidangphuc/agora/platform-core/packages/go-sdk` exactly once in `go.mod`, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), with no `replace` directive and no `third_party` directory. The root `Makefile` SHALL run its gate with `UNIT=contexts/ordering/order` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `golangci-lint` SHALL be pinned with a `tool` directive in `go.mod`. The binaries SHALL be `cmd/server/main.go`, which loads settings and calls `internal/app.Run(ctx, settings)`, and `cmd/resync-commits/main.go`. The packages `internal/bootstrap`, `internal/featureflags`, `internal/interceptor`, `internal/grpcserver`, `internal/handler`, `internal/service`, `internal/repository` and `internal/consumer` SHALL NOT exist.

#### Scenario: go.mod requires the tag and nothing local
- **WHEN** the module file of team-order is parsed
- **THEN** it has exactly one `require` of the SDK module, at a version matching `^v\d+\.\d+\.\d+$`, zero `replace` directives and a `tool github.com/golangci/golangci-lint/v2/cmd/golangci-lint` line
- **VERIFIED BY**: team-order `internal/app` `TestGoModRequiresTaggedSDK`

#### Scenario: Shared make and lint files are referenced without a local copy
- **WHEN** the files of `team-order` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk`, `third_party` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: team-order `internal/app` `TestSharedMakeAndLintAreReferenced`

#### Scenario: Hand-rolled infrastructure packages are gone
- **WHEN** the directories under `contexts/ordering/order/internal` are listed
- **THEN** `bootstrap`, `featureflags`, `interceptor`, `grpcserver`, `handler`, `service`, `repository` and `consumer` are absent, and `app`, `config`, `rpc`, `order`, `store`, `events` and `upstream` are present
- **VERIFIED BY**: team-order `internal/app` `TestLayoutHasNoLegacyPackages`
