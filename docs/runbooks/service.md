# Runbook: one service

For every service of the chart (`infra/gitops/services/*.yaml`). Set the service first; the names of all of them are the ids in `units.yaml`:

```bash
SVC=identity; NS=agora-dev      # NS=agora-staging
```

| | |
|---|---|
| Ports, health, upstreams, policy callers | `infra/gitops/services/$SVC.yaml`: `containerPort`, `grpcPort`, `healthPath`, `env`, `networkPolicy.allowFrom` |
| Image tag and status of the release | `envs/<env>/releases/<context>.yaml` in the repository `ci/gitops` of the local Gitea. `pending` in `staging` can mean that its e2e still runs or was red |
| Calls and database | `calls` and `db` of the unit in `units.yaml` |
| Logs | `kubectl -n $NS logs deploy/$SVC --tail=200` |

## Triage

No pod at all in `agora-<env>`: the environment is off. `envs/<env>/state.yaml` in `ci/gitops` says so; `deploy.py <env> --running on` starts it.

1. `kubectl -n $NS get pods -l app=$SVC`, then `kubectl -n $NS describe pod -l app=$SVC | tail -30`: probe failures, OOMKilled, image pull.
   `CreateContainerConfigError` means a missing Secret `$SVC-env`: run `infra/cluster/env-secrets.sh <env>`, which creates the missing ones.
   New pods do not appear at all: look at the migration Job, which runs first with the Secret `$SVC-migrate`: `kubectl -n $NS get job $SVC-migrate` and
   `kubectl -n $NS logs job/$SVC-migrate`. The same script creates a missing `$SVC-migrate`. The old pods keep running while the Job fails.
   After a failed release was restored the Job is usually gone; the SQL error is then in the log of Postgres: [failed-migration.md](failed-migration.md).
   `Dirty database version N` in its log: [failed-migration.md](failed-migration.md).
2. `kubectl -n $NS logs deploy/$SVC --tail=200`: look for errors of a dependency.
3. Check the dependencies before the service: its `*_ADDR` upstreams in the settings file, `redpanda`, `postgres` when the unit has a `db`,
   `opensearch` for `search`, `minio` for `engagement`, `listing`, `shop` and `verification`, `valkey` for `ai`, `flipt` for `order` and `promotion`. `kubectl -n $NS get pods`.
   `search` has a second Deployment, `search-indexer`: when new listings are not found, look at that one.
4. Recent change? `kubectl -n argocd get application dev-$SVC -o wide`, and the history of the release file in `ci/gitops`.

## Pictures of a hidden review

A hidden review keeps its pictures in the private bucket `hidden-pictures`. A move that fails leaves the hide or show in place: `engagement` logs
`move review pictures failed, the job repeats it` with the `review_id`, and a job repeats it every minute until the object store answers. Until then
`reviews.picture_location` is `MOVING`: a hidden review can still be read at its public address, and a shown one carries no picture. `CLEARING`
means the pictures are public again and only the private copies are left to delete. Repair `minio` and its buckets; do not move objects or change the column by hand.

## Find one request or one order in the logs

Local stack only, with the profile `observability`: open Grafana (`http://localhost:3003`), Explore, data source `Loki`. The lines of the last 24 hours
are there, of every service of the compose project.

1. Get the request id. The access log of the web app that served the page ends with `request_id=<id>`; an API caller finds it in the response header
   `X-Request-Id`. For an order, start with the order id.
2. Search all services at once: `{service=~".+"} |= "<request id or order id>"`. Narrow it with one service: `{service="order"} |= "<id>"`.
3. The lines of an event consumer hold the request id of the request that caused the event, so the same search shows them.
4. The field `trace_id` of a `gateway` line opens the trace in Jaeger: `http://localhost:16686/trace/<trace_id>`.

In a cluster there is no log store: use `kubectl -n $NS logs deploy/$SVC --since=1h | grep <id>` per service.

## Alerts

Nothing deploys Prometheus and Alertmanager at the moment (`infra/gitops/platform/README.md`), so no alert fires. What the rules mean:

| Alert | Look at |
|---|---|
| `HighErrorRate`, `HighLatencyP95` | measured at `gateway`: find the failing upstream by the `rpc_service` and status labels in Prometheus, then run this page for that service |
| `ServiceDown` | only the scraped jobs (`ai`, `otel-collector`): pod not ready, or `/metrics` not reachable |

Delivery is Alertmanager to `webhook-logger`: see [alerts.md](alerts.md).

## Rollback

`e2e/.venv/bin/python tools/devenv/deploy.py dev <context> --rollback`: see [rollback.md](rollback.md). A bare `kubectl rollout undo` is reverted by ArgoCD selfHeal.
