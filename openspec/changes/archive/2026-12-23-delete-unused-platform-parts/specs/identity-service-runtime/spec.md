## MODIFIED Requirements

### Requirement: team-identity builds on a tagged go-sdk release with the ADR-0016 layout

`team-identity/go.mod` SHALL require `github.com/buidangphuc/agora/platform-core/packages/go-sdk` exactly once, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), SHALL contain no `replace` directive and SHALL pin golangci-lint with a `tool` directive. The repo SHALL contain no `third_party` directory. The code SHALL be laid out as `cmd/server/main.go`, `internal/app`, `internal/config`, `internal/rpc`, `internal/identity`, `internal/store`, `internal/events`, `internal/upstream`, `internal/token` and `internal/authz`; the packages `internal/handler`, `internal/service`, `internal/repository`, `internal/interceptor`, `internal/grpcserver`, `internal/bootstrap` and `internal/observability` SHALL NOT exist. `internal/identity` SHALL NOT import `google.golang.org/grpc`. The root `Makefile` SHALL run its gate with `UNIT=team-identity` and lint with `platform-core/packages/go-sdk/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`.

#### Scenario: The module requires a tagged SDK release
- **WHEN** the layout test reads `go.mod`
- **THEN** it finds exactly one require line for the SDK module, at a version matching `^v\d+\.\d+\.\d+$`, the golangci-lint `tool` line, no `replace` line and no `third_party` directory
- **VERIFIED BY**: team-identity `internal/app` `TestModuleRequiresSDKTag`

#### Scenario: A legacy package or a transport import in the domain is refused
- **WHEN** the layout test lists `internal/` and the imports of `internal/identity`
- **THEN** none of the seven legacy package directories exists and `internal/identity` does not import `google.golang.org/grpc`, otherwise the test fails
- **VERIFIED BY**: team-identity `internal/app` `TestLayoutFollowsADR0016`

#### Scenario: The Makefile uses the shared files without copies
- **WHEN** the files of `team-identity` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: team-identity `internal/app` `TestMakefileUsesSharedFiles`
