# Agent Guide

Read this before working in any repo of the platform. Read `ARCHITECTURE.md` for the rules.

## What this repo is

`platform-core` — the contract (`packages/proto`), infra (`infra/`)
and rules (`docs/`). You generate code from the contract; you do not
invent contracts.

## Setup (once)

```bash
brew install bufbuild/buf/buf                                      # + docker
docker compose -f platform-core/infra/docker-compose.yaml up -d   # local infra, from the repository root
```

## Contract workflow

```bash
make contract-proto   # from the repository root: buf lint + breaking check + generate platform-core/gen (gitignored)
make contract-check   # the merge gate: proto lint, breaking check, dashboards. Must pass before push.
```

## How a unit consumes the contract

1. List the packages you use, and the ones they import, under `paths` in your `buf.gen.yaml`; its input is
   `../platform-core/packages/proto`. Never copy a `.proto` file into your unit.
2. Run `buf generate` **in your own unit** — generated code lands in your tree and is gitignored.
3. `platform-core` never writes into your unit. See `ADR/0021`.

## Rules you must not break

- **Do not edit generated code** (anything under a `generated/` or `gen/` dir).
- **Do not read another service's DB.** Cross-service data = gRPC call (Rule 3).
- **Do not change proto to suit one service.** Propose it in a PR to `platform-core`;
  a contract change is versioned and affects everyone.
- **Kafka is the only broker** (`ADR/0002`): state-change **events** →
  Kafka topic `<domain>.events` (key = aggregate id), wrapped in a
  `platform.events.v1.EventEnvelope`. Scheduled work is a
  batch job or a ticker in the owning service, not a queue message.
- **Frontend/BFF calls only the Gateway** (Rule 1); **Gateway holds no business logic** (Rule 2).

## When you finish

- `make contract-check` passes, and `make check UNIT=<unit>` for a Go unit (no hook runs it for you).
- Push a branch, open a PR. PR title: `[service-name] short description`.
- If you needed a contract change you could not make, say so in the PR — do not
  work around it by editing generated code.
