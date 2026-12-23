## ADDED Requirements

### Requirement: The service uses the shared build files

`contexts/growth/referral` SHALL be a package tree of the root module and SHALL hold no `go.mod`, codegen template, `Dockerfile` or `third_party` directory of its own (`go-root-module`). The root `Makefile` SHALL run its gate with `UNIT=contexts/growth/referral` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only create the signal context, call `config.Load` and `app.Run`, and exit non-zero on error.

#### Scenario: No vendored or copied build files
- **WHEN** the paths `third_party`, `Makefile`, `make` and `.golangci.yml` of `referral` are looked up
- **THEN** none exists, otherwise the test fails and names the path
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestMakefileUsesSharedFiles`

## REMOVED Requirements

### Requirement: The service consumes the tagged SDK and the shared build files

**Reason**: The service has no `go.mod` of its own and uses the shared packages from source (ADR-0023).
**Migration**: "The service uses the shared build files" keeps the other rules and scenarios; `go-root-module` holds the module rules of every unit.
