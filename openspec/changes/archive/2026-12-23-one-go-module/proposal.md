## Why

Before track D merged sharing into referral, the 16 Go services shared one repository but not one module: 16 `go.mod` and `go.sum` files (23,534 lines), 21 codegen templates
that wrote 223 generated files of which 54 differed, and 16 Dockerfiles that differed only in the port and the binary. A change of the
shared packages needed a tag and 16 version bumps. Each service also had four names, with a `team-` prefix that names no team.

## What Changes

- The root `go.mod` is the module `github.com/buidangphuc/agora` and the only Go module. It holds `packages/go` (the former SDK, as
  source), the 15 Go units and the tests of `contracts`.
- `platform-core/packages/proto` moves to `contracts/`. `contracts/buf.gen.yaml` is the only Go template and writes one generated
  package, `packages/go/gen`. The checks of a base commit find the contract by its `buf.yaml`.
- `infra/docker/go.Dockerfile` builds every Go unit from an allow-list build context. `analytics` keeps its own Dockerfile because
  DuckDB needs CGO; it builds from the repository root too.
- Each Go unit moves to `contexts/<context>/<id>`, the gateway to `edge/gateway` with its binary at `cmd/server`. The id is used for the
  compose service, DNS name, chart, image, database, principal and consumer groups; the service of the listing write-model is now `listing`. **BREAKING** for a
  running stack: old containers, consumer groups and Vault paths are not reused.
- `outbox.UpgradeSQL` is deleted: no service has an outbox table of an older SDK.
- ADR-0023 supersedes ADR-0018 and amends ADR-0016, ADR-0020 and ADR-0021.

## Capabilities

### New Capabilities
- `go-root-module`: one Go module, one generated package, one image recipe and one name per unit.

### Modified Capabilities
- `go-platform-sdk`: the shared packages are source of the root module; no older outbox table is upgraded.
- `proto-single-source`: the contract is `contracts/`, with one Go template and one generated Go package.
- `deploy-runtime`: the Go units to deploy are read from `units.yaml`.
- The runtime capability of each service: the unit has no module, codegen template or image recipe of its own.

## Impact

- `packages/go`, `contracts`, `contexts`, `edge/gateway`, `infra/docker`, root `go.mod` and `Makefile`, `units.yaml`,
  `docker-compose.services.yaml`, `platform-gitops`, `platform-e2e`, `scripts/`, the callers' addresses and defaults, the error domains
  read by the web apps (`fe-platform/packages/contract`), READMEs and runbooks.
- No proto message, RPC, topic of business events, port, table or HTTP route changes.
- Three indirect dependencies of `eval`, one direct one of `gateway` and two used only by tests take the higher version another unit already had.

## Non-goals

Moving the Python units, the web apps, `infra/`, `e2e/`, `docs/` and `tools/`, and any behaviour change of a service.

## Non-functional requirements

A rebuild after a one-line edit in a service is not clearly slower than with the old Dockerfile (measured, numbers in ADR-0023).
The build context holds Go source only. Images keep a distroless base and a non-root user. Test counts of the moved units stay equal,
except the tests of deleted files.

## Data classification

No data is collected, stored, logged or sent. The names of principals in audit rows and logs change; they identify services, not people.

## Threat model

No new trust boundary. The service principals `service-<id>` replace the old names; every receiver checks type and scopes, and the two
places that check a name (`identity` for consent and user lookup) change with it. A wider build context could leak files into an image
layer: the allow-list excludes dot files, so no environment file, and the final image holds only the binaries. A dependency bump now
reaches all units of the module at once, which also means one place to patch.
