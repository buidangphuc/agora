initiative: context-deploy

## Why

A release in `staging` counts as healthy when its pods run. Nothing shows that the shop works, and most of it does not run in the cluster: six of eighteen services. The owner wants every service there, and e2e before a promoted release is healthy, for the scenarios that the context touches
(`plans/context-deploy/full-cluster-e2e.md`, packages A11 to A16).

## What Changes

- `dev` and `staging` run all chart services, with OpenSearch, MinIO, Valkey and Flipt. Twelve services get settings, a `ci.yaml` and a place in the forms.
- The CI builds Python services and Go services with a Dockerfile of their own.
- The chart can render a worker (the search indexer) and a volume (the warehouse of analytics).
- A promotion runs e2e over the public hosts between "ArgoCD is ready" and `healthy`. Red scenarios run once more; still red brings the last healthy releases back.
- `FEATURES.yaml` decides which scenarios belong to a release. Its gaps are closed, and the check keeps them closed.

- Rules of the lifecycle that only discipline kept become hooks: no push without a green gate, and a guard on the shell commands of agents (owner, 2026-12-26).

## Capabilities

### New Capabilities
- `release-e2e`
- `flow-guards`

### Modified Capabilities
- `context-builds`
- `context-releases`
- `deploy-runtime`

## Impact

`tools/devenv`, `infra/gitops`, `infra/cluster`, `.gitea/workflows`, `ci.yaml` files, `FEATURES.yaml` files, `e2e/scripts/features.py`. After the merge: `cluster-up`, `ci`, then `platform` and every context in `dev` and `staging`.

## Decisions

- **E2e in `staging`, not in `dev`** (owner): data in `dev` gets dirty from local work.
- **The selection reads `services` of the manifests**, no second map. Units that only prepare a scenario do not count; the smoke journeys cover them. Otherwise `identity` would run 166 of 169 scenarios.
- **The selection is a pytest plugin of the deploy checkout**, so it also works on the scenarios of an older commit.
- **`payment` runs with `ENV: test` in `staging`** (owner): the strict mode refuses the mock provider, and no real one exists.
- **An unchanged release that turns red stays `pending`**: writing the same content back as healthy would hide the result.
- **`listing` signs upload addresses with the public storage host.** It never connects to it; the browser does.

## Non-goals

- Machine learning, evaluation, monitoring and mail in the cluster.
- The cookie defect that keeps `tracking/consent`, `tracking/loop_events` and `chat/chat_live_push` out of `staging`: a product change.
- E2e after a deploy to `dev`, a rollback or a release of the stores.

## Non-functional requirements

- The e2e of a promotion ends within 20 minutes.
- Both environments fit in the Docker VM of 11.7 GiB while an e2e runs.

## Data classification

Generated passwords and test accounts. No personal data of real people.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Admin of `staging` | Its password shows up in a log | It reaches pytest through the environment, never as an argument, and no step prints it |
| KYC files in MinIO | Read without a login | Private, encrypted bucket; the public host serves only signed addresses and `listing-images` |
| Mock payment provider | Used outside a test environment | The SDK refuses it with `ENV` staging or prod; only the two payment files name it, and a test checks that |
