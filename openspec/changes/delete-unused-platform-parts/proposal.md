## Why

Track D moves every unit into a directory of its bounded context. Files that nobody uses would be moved, renamed and
checked with the rest. Some of them also describe a system that does not exist: a RabbitMQ broker without a client, a
service template that drifts from the services, and an npm registry without a consumer. The local gate also passed
without checking anything when its base ref was missing.

## What Changes

- The service templates, unused tools and pre-push hook of `platform-core`, `deploy/docs`, two stale architecture
  documents and the Sonar config are deleted. `new-go-service` copies `team-audit`.
- One root `Makefile` replaces `platform-core/Makefile`, `platform-core/make/go-service.mk` and the 16 Makefiles of the Go
  services. A unit target takes `UNIT=<directory>`; the contract targets are `contract-lint`, `contract-breaking`,
  `contract-proto` and `contract-check`. The targets that only wrapped `docker compose` are dropped.
- npm publishing of the `@fe-platform/*` packages is dropped with its registry, example consumer, Changesets, scripts and
  versioning policy. Every package is private.
- Nine compose files beside the root stack are deleted. Every unit runs from the root `docker-compose.yaml`.
- RabbitMQ is removed. ADR-0002 is amended: Kafka is the only broker.
- The `platform-e2e` runner service leaves the default stack. Grafana moves from host port 3001, which the seller app
  also publishes, to 3003.
- `scripts/asdlc/ci_local.sh` compares with `origin/main` by default and refuses an unknown base.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `go-platform-sdk`: three template requirements and the template scenarios of two others are removed; the make rules have one copy at the root.
- `analytics-service-runtime`, `frontend-cookie-secure`: no standalone or e2e compose file.
- `audit-service-runtime`, `chat-service`, `domain-go-sdk`, `engagement-sdk-runtime`, `gateway-service-runtime`,
  `identity-service-runtime`, `notification-service-runtime`, `order-service-runtime`, `payment-service-runtime`,
  `referral-service`, `search-service-runtime`, `sharing-service`: the service holds no Makefile.
- `audit-query-contract`, `platform-finetune`: the compose command that works.
- `repo-coherence`: one added requirement for the base of the local gate.

## Impact

`platform-core`, `platform-e2e`, `platform-finetune`, `platform-modelserve`, `platform-recsys`, `platform-gitops`, `fe-platform`, `team-domain`,
`team-analytics`, `team-frontend-admin`, the build file, layout test and README of every Go service, `scripts/asdlc/ci_local.sh` and agent docs. No RPC, event, topic or schema changes.

## Non-goals

Moving or renaming a unit, the GitHub workflows, the Makefiles of the Python units and `deploy`, GitOps manifests, and the
behaviour of `team-sharing` and `team-referral`, which another part of track D changes.

## Non-functional requirements

`docker compose up -d --build` starts every service with no two services on one host port. The npm lockfile only loses
packages.

## Data classification

No data is collected, stored, logged or sent.

## Threat model

none - no new trust boundary. Removing the broker and the registry removes two listening services with default
credentials from the local stack.
