# ADR-0021 — One proto source, code generated per unit

**Status:** Accepted; amended by ADR-0023 (one generated Go package) · **Date:** 2026-12-23 · **Supersedes:** ADR-0001 · **Relates to:** ADR-0016, ADR-0018, ADR-0020

## Context

ADR-0001 made every consumer vendor the proto module pinned at a tag, so that an agent could clone one repository without
the others. That premise is false: all units live in one repository, and no `proto/v*` tag was ever made. In practice 20 units
committed plain copies. Measured on 2026-12-22: 223 copies, 21 of them older than the source, and copies edited in 35 of
176 merged changes. The copy checks only compared the files that each change had listed.

## Decision

- `platform-core/packages/proto` is the only place for `.proto` files.
- Each consumer's `buf.gen.yaml` names that directory as its input and lists the packages it uses, and the ones they
  import, under `paths`. Generated code stays in the consumer, gitignored, with the consumer's own import prefix.
  The three frontend apps are one consumer, `fe-platform/packages/contract` (`fe-platform/docs/ADR/0010-contract-and-gateway-server-packages.md`).
- `team-ai` generates with `grpc_tools` from the same directory (`contexts/ai/ai/scripts/gen_proto.py`). Its image generates its own
  stubs, so it gets the contract as the named build context `contract`. All other images copy code generated before the build.
- platform-core still never writes into another unit.
- `scripts/repo_doctor.py` (CI job `repo`) fails on a `.proto` file elsewhere in a unit and on a codegen input that is not
  the source. Lint and breaking checks on the source are unchanged.

Rejected: one shared generated Go package. It rewrites the imports of 635 files and widens every Docker context, and drift is
already gone without it.

## Consequences

- A contract change is one edit. Every consumer sees it at its next codegen, so a change that breaks a consumer's build shows
  up at once instead of at the next copy.
- There is no pinned contract version. `buf breaking` protects the wire format; a service that must not compile against a new
  message yet cannot opt out.
- A unit cannot be built from its directory alone: codegen needs `platform-core` next to it.
- A new package in a unit needs one line under `paths`, otherwise its import does not compile.
