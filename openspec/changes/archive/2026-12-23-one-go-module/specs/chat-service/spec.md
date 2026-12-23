## ADDED Requirements

### Requirement: chat is a unit of the root module and shares its make and lint files

`contexts/messaging/chat` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/messaging/chat` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only load settings and call `internal/app.Run`, or `internal/app.Migrate` for the arguments `migrate up`.

#### Scenario: Make and lint files are referenced, not copied
- **WHEN** the files of `chat` are listed
- **THEN** no `Makefile`, `make/`, `go-service.mk`, `third_party` or `.golangci.yml` exists there, otherwise the test fails and names the file
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestSharedMakeAndLintAreReferenced`

#### Scenario: main stays a thin entry point
- **WHEN** `cmd/server/main.go` is read
- **THEN** it imports `internal/app` and `internal/config`, calls `app.Migrate` for the arguments `migrate up` and `app.Run` otherwise, and defines no other function than `main` and `run`
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestMainOnlyCallsAppRun`

## REMOVED Requirements

### Requirement: chat requires a tagged SDK and shares make and lint files by reference

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "chat is a unit of the root module and shares its make and lint files" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
