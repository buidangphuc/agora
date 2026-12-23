## MODIFIED Requirements

### Requirement: The service consumes the tagged SDK and the shared build files

`team-sharing/go.mod` SHALL contain exactly one `require` for `github.com/buidangphuc/agora/platform-core/packages/go-sdk`, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), SHALL pin golangci-lint as a `tool` directive, SHALL NOT contain a `replace` directive, and the repository SHALL NOT contain `team-sharing/third_party`, `team-sharing/make` or `team-sharing/.golangci.yml`. The root `Makefile` SHALL run its gate with `UNIT=team-sharing` and lint with `platform-core/packages/go-sdk/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only create the signal context, call `config.Load` and `app.Run`, and exit non-zero on error.

#### Scenario: go.mod requires the tag without replace
- **WHEN** `team-sharing/go.mod` is parsed
- **THEN** it requires the go-sdk module exactly once, at a version matching `^v\d+\.\d+\.\d+$`, has a golangci-lint `tool` line and has no `replace` directive
- **VERIFIED BY**: `team-sharing/internal/app` `TestGoModRequiresTaggedSDKWithoutReplace`

#### Scenario: No vendored or copied build files
- **WHEN** the paths `third_party`, `Makefile`, `make` and `.golangci.yml` of `team-sharing` are looked up
- **THEN** none exists
- **VERIFIED BY**: `team-sharing/internal/app` `TestNoVendoredSDKOrCopiedBuildFiles`

#### Scenario: The image builds from the module cache
- **WHEN** `docker build -t team-sharing:local team-sharing` runs with the repository `Dockerfile`
- **THEN** the build exits 0
- **VERIFIED BY**: `docker build -t team-sharing:local team-sharing` (tasks.md 1.8, run by `make docker UNIT=team-sharing`)
