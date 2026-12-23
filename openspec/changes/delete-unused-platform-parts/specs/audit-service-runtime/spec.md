## MODIFIED Requirements

### Requirement: team-audit builds on a tagged go-sdk release with the ADR-0016 layout

`contexts/audit/audit/go.mod` SHALL require `github.com/buidangphuc/agora/platform-core/packages/go-sdk` exactly once, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), SHALL contain no `replace` directive and SHALL pin golangci-lint as a `tool` directive. The repo SHALL contain no `third_party` directory. The code SHALL be laid out as `cmd/server/main.go`, `internal/app`, `internal/config`, `internal/rpc`, `internal/audit` and `internal/store`; the packages `internal/handler`, `internal/service`, `internal/repository`, `internal/interceptor` and `internal/grpcserver` SHALL NOT exist. `internal/audit` SHALL NOT import `google.golang.org/grpc` or generated code. The root `Makefile` SHALL run its gate with `UNIT=contexts/audit/audit` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`.

#### Scenario: The module requires a tagged SDK release
- **WHEN** the layout test reads `go.mod`
- **THEN** it finds exactly one require line for the SDK module, at a version matching `^v\d+\.\d+\.\d+$`, the golangci-lint `tool` line, no `replace` line and no `third_party` directory
- **VERIFIED BY**: team-audit `internal/app` `TestModuleRequiresSDKTag`

#### Scenario: A legacy package or a transport import in the domain is refused
- **WHEN** the layout test lists `internal/` and the imports of `internal/audit`
- **THEN** none of the five legacy package directories exists and `internal/audit` imports neither `google.golang.org/grpc` nor `generated/`, otherwise the test fails
- **VERIFIED BY**: team-audit `internal/app` `TestLayoutFollowsADR0016`

#### Scenario: The Makefile uses the shared files without copies
- **WHEN** the files of `team-audit` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: team-audit `internal/app` `TestMakefileUsesSharedFiles`
