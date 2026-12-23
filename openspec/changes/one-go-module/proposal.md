## Why

Before track D merged sharing into referral, the 16 Go services shared one repository but not one module: 16 `go.mod` and
`go.sum` files (23,534 lines), 21 codegen templates that write 223 generated files of which 54 differ, and 16 Dockerfiles that
differ only in the port and the binary. A change of the shared packages needs a tag and 16 version bumps. Each service also has
four names, with a `team-` prefix that names no team.

## What Changes

- The root `go.mod` is the module `github.com/buidangphuc/agora`. It holds `packages/go` (the former SDK, as source), one
  generated package `packages/go/gen`, and the pilot units `audit` and `order`.
- `infra/docker/go.Dockerfile` builds any unit of the root module, from an allow-list build context.
- The audit service moves to `contexts/audit/audit` and the order service to `contexts/ordering/order`. Both lose their `team-`
  prefix: they are named `audit` and `order`. The id is used for the compose service, DNS name, chart, image, database, principal and consumer groups. **BREAKING** for
  a running stack: old containers, consumer groups and Vault paths are not reused.
- The other 13 services keep their own `go.mod` with the released SDK `v1.2.0` until their own move.
- ADR-0023 supersedes ADR-0018 and amends ADR-0016, ADR-0020 and ADR-0021.

## Capabilities

### New Capabilities
- `go-root-module`: one Go module, one generated package, one image recipe and one name per unit.

### Modified Capabilities
- `go-platform-sdk`: the shared packages are source of the root module; the released SDK stays only for units outside it.
- `proto-single-source`: units of the root module share one generated package.
- `audit-service-runtime`, `order-service-runtime`: the unit has no module, codegen template or image recipe of its own.

## Impact

- `packages/go`, `contexts/audit/audit`, `contexts/ordering/order`, `infra/docker`, root `go.mod` and `Makefile`, `units.yaml`,
  `docker-compose.services.yaml`, `platform-gitops`, `platform-e2e`, `scripts/`, the callers' addresses and defaults, the error domain
  read by the web apps (`fe-platform/packages/contract`), READMEs and runbooks.
- No proto message, RPC, topic, port, table or HTTP route changes.

## Non-goals

Moving the other 13 services or the proto source, and any behaviour change of `audit` or `order`.

## Non-functional requirements

A rebuild after a one-line edit in a service is not clearly slower than with the old Dockerfile (measured, numbers in ADR-0023).
The build context holds Go source only. Images keep a distroless base and a non-root user. Test counts of the moved units stay equal.

## Data classification

No data is collected, stored, logged or sent. The names of principals in audit rows and logs change; they identify services, not people.

## Threat model

No new trust boundary. The service principal `service-order` replaces the old name; every receiver checks its type and scopes, not its
name. A wider build context could leak files into an image layer: the allow-list excludes dot files, so no environment file, and the final
image holds only the binaries. A dependency bump now reaches all units of the module at once, which also means one place to patch.
