## MODIFIED Requirements

### Requirement: team-search is built from the tagged SDK and ships both binaries

`team-search/go.mod` SHALL require `github.com/buidangphuc/agora/platform-core/packages/go-sdk` exactly once, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), SHALL contain no `replace` directive and SHALL pin golangci-lint with a `tool` directive. The repository SHALL contain no `third_party` directory. The root `Makefile` SHALL run its gate with `UNIT=team-search` and lint with `platform-core/packages/go-sdk/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. The image SHALL contain `/server` and `/indexer`, with entrypoint `/server`.

#### Scenario: go.mod requires the tag without a replace

- **WHEN** `team-search/go.mod` is parsed
- **THEN** it requires the SDK exactly once, at a version matching `^v\d+\.\d+\.\d+$`, has no `replace` directive and has a golangci-lint `tool` directive
- **VERIFIED BY**: `team-search/internal/config` `TestGoModRequiresTaggedSDK`

#### Scenario: A vendored SDK copy is rejected

- **WHEN** the file tree of `team-search` is scanned
- **THEN** no `third_party` directory, no `Makefile` and no local `.golangci.yml` exists
- **VERIFIED BY**: `team-search/internal/config` `TestNoVendoredSDKOrLintCopy`

#### Scenario: The image builds both binaries

- **WHEN** `docker build` runs in `team-search`
- **THEN** the image holds `/server` and `/indexer` and its entrypoint is `/server`
- **VERIFIED BY**: `team-search/internal/config` `TestDockerfileBuildsBothBinaries` (reads the Dockerfile) and the `docker build` command of the last code task
