## MODIFIED Requirements

### Requirement: team-domain depends on the tagged go-sdk and follows the ADR-0016 layout

`team-domain/go.mod` SHALL require `github.com/buidangphuc/agora/platform-core/packages/go-sdk` exactly once, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), SHALL contain no `replace` directive, and the repository SHALL contain no `team-domain/third_party` directory. golangci-lint SHALL be pinned as a `tool` directive in `go.mod`. The root `Makefile` SHALL run its gate with `UNIT=team-domain` and lint with `platform-core/packages/go-sdk/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run(ctx, settings)` (or `app.Migrate` for `migrate up`). The packages `internal/bootstrap`, `internal/grpcserver`, `internal/interceptor`, `internal/observability`, `internal/handler`, `internal/service`, `internal/repository`, `internal/consumer`, `internal/upstream` and `internal/storage` SHALL NOT exist; their code SHALL live in `internal/app`, `internal/rpc`, `internal/listing`, `internal/store`, `internal/events`, `internal/screen`, `internal/audit` and `internal/objects`.

#### Scenario: Domain SDK: go.mod pins the tag without replace
- **WHEN** `team-domain/go.mod` is parsed
- **THEN** it requires go-sdk exactly once, at a version matching `^v\d+\.\d+\.\d+$`, has 0 `replace` directives, declares golangci-lint as a `tool`, and `team-domain/third_party` does not exist
- **VERIFIED BY**: team-domain `internal/app` `TestGoModRequiresTaggedSDK`

#### Scenario: Domain SDK: Makefile references the shared files
- **WHEN** the files of `team-domain` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: team-domain `internal/app` `TestMakefileUsesSharedBuildFiles`

#### Scenario: Domain SDK: Superseded packages are gone
- **WHEN** the directories under `team-domain/internal` are listed
- **THEN** none of `bootstrap`, `grpcserver`, `interceptor`, `observability`, `handler`, `service`, `repository`, `consumer`, `upstream`, `storage` exists and each of `app`, `config`, `rpc`, `listing`, `store`, `events`, `objects`, `screen`, `audit` does
- **VERIFIED BY**: team-domain `internal/app` `TestLegacyPackagesRemoved`
