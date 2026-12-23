# ADR-0023 — One Go module, one Go image recipe, units placed by context

**Status:** Accepted · **Date:** 2026-12-23 · **Supersedes:** ADR-0018 · **Amends:** ADR-0016, ADR-0020, ADR-0021

## Context

The Go services live in one repository but behaved as separate ones. Counts are from `main` before track D, with 16 services;
the merge of sharing into referral left 15, so 13 keep their own module after the pilot:

- 16 `go.mod` and `go.sum` files, 23,534 lines, plus those of the SDK. An SDK change needed a tag and 16 version bumps, and
  services sat on two different SDK versions.
- 223 generated contract files, of which 54 differ, from 21 codegen templates.
- 16 Dockerfiles that differed only in the port and the binary name. None used a build cache, so a one-line change compiled
  every dependency again.
- Every service had four names: directory, compose service, container and image, with a `team-` prefix that names no team.

`audit` and `order` are the pilot: the smallest service and one of the largest.

## Decision

1. **One module.** The root `go.mod` is `github.com/buidangphuc/agora`. It holds the shared packages and every moved unit, and
   the only list of Go dependency versions. There is no `go.work` and no `replace`.
2. **Shared packages are source.** The former SDK is `packages/go`, imported as
   `github.com/buidangphuc/agora/packages/go/pkg/<package>`. No tag is made after `v1.2.0`.
3. **One generated package.** `packages/go/buf.gen.yaml` generates the whole contract into `packages/go/gen` (gitignored).
   The `.proto` source stays where ADR-0021 puts it.
4. **One image recipe.** `infra/docker/go.Dockerfile` builds the unit named by `UNIT` from the repository root, with cache
   mounts for modules and compiled packages, and runs as a non-root user. `infra/docker/go.Dockerfile.dockerignore` is an
   allow-list, so the build context is Go source only.
5. **A unit is placed by its context and has one name.** The path is `contexts/<context>/<unit>`; the pilot units are
   `contexts/audit/audit` and `contexts/ordering/order`. The id of the unit is its compose service, DNS name, Kubernetes name and
   error domain; the rest derives from it: database `<id>_db`, address `UPSTREAM_<ID>_ADDR`, consumer group `<id>.<purpose>`,
   dead-letter topic `identity.events.<id>.dlq`, principal `service-<id>`, image `agora-<id>`. No `container_name` is set.
6. **Units move one group at a time.** A unit that has not moved keeps its own `go.mod`, templates and Dockerfile, and requires
   the released SDK `v1.2.0`. Go leaves a directory with its own `go.mod` out of the root module.

What changes in earlier decisions:

- **ADR-0018** is superseded: no SDK tags and no `go get` of the SDK. Its rules on enable flags, mock data and the shared lint
  file stay.
- **ADR-0016** keeps its layout and wiring rules. Its distribution section no longer applies, and a service has no `go.mod` next
  to `.env.example`.
- **ADR-0020** rejected grouping the directories by context. That is reversed: the context is read from the path.
- **ADR-0021** rejected one shared generated Go package because it widened every Docker context and rewrote imports. The
  allow-list and the cache mounts remove the first reason, and the move rewrites the imports anyway. Other languages still
  generate per consumer.

## Measured

One laptop (12 CPUs), 2026-12-23, `docker build` of the pilot units before and after. "SDK change" is a tag bump in `go.mod` before and
an edit in `packages/go` after. Seconds. The "after" edits add an exported function, so the packages that import it compile again.

| Build | `audit` before | `audit` after | `order` before | `order` after |
|---|---|---|---|---|
| Cold, no cache | 80, 75 | 34, 35, 28 | 132, 123 | 38, 29 |
| One-line edit in a store file | 11.4, 10.7, 13.2 | 2.0, 2.0, 2.0 | 14.2, 13.8, 12.2 | 3.1, 3.2, 3.2 |
| SDK change | 77, 83 | 2.3, 2.3, 2.3 | 165, 133 | 27.9, 3.1, 3.1 |
| Image size | 34.0 MB | 34.0 MB | 47.1 MB | 70.6 MB |

The build context is 2.9 MB. The `order` image is larger because it now also holds `/resync-commits`. The 27.9 s run found its cache
mounts empty, and so did one other edit of `audit` (30.2 s, not in the table): BuildKit deletes them when the whole build cache passes its limit (11.6 GiB there), and the next build then costs as much as a cold one.

## Alternatives considered

- **`go.work` over the existing modules.** Rejected: it keeps 16 version lists.
- **`replace` lines to the SDK directory.** Rejected: it keeps 16 modules, and each image would still need the SDK in its context.
- **Moving all 16 services at once.** Rejected: the build time of the shared recipe was not known before the pilot, and one failure would have hidden others.

## Consequences

- An SDK change, a dependency bump and a contract change reach every unit of the root module in one commit, and rebuild every
  image of it. The compile cache keeps each rebuild to a few seconds while BuildKit keeps the cache mounts.
- All units of the module share one version of each dependency. A unit cannot hold one back.
- An image build needs `packages/go/gen`, so codegen runs before it.
- Until the last unit has moved there are two layouts, and a fix in `packages/go` does not reach a unit that has not.
