# Runbook: one service

For every service of the chart (`infra/gitops/services/*.yaml`). Set the service first; the names of all of them are the ids in `units.yaml`:

```bash
SVC=identity; NS=agora-dev      # NS=agora-staging, or NS=e2e-<id> for a preview
```

| | |
|---|---|
| Ports, health, upstreams, policy callers | `infra/gitops/services/$SVC.yaml`: `containerPort`, `grpcPort`, `healthPath`, `env`, `networkPolicy.allowFrom` |
| Image tag | `envs/<env>/releases/<context>.yaml` in the repository `ci/gitops` of the local Gitea |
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
   and for `ai` also `valkey` and `qdrant`. `kubectl -n $NS get pods`.
4. Recent change? `kubectl -n argocd get application dev-$SVC -o wide`, and the history of the release file in `ci/gitops`.

## Alerts

Nothing deploys Prometheus and Alertmanager at the moment (`infra/gitops/platform/README.md`), so no alert fires. What the rules mean:

| Alert | Look at |
|---|---|
| `HighErrorRate`, `HighLatencyP95` | measured at `gateway`: find the failing upstream by the `rpc_service` and status labels in Prometheus, then run this page for that service |
| `ServiceDown` | only the scraped jobs (`ai`, `otel-collector`): pod not ready, or `/metrics` not reachable |

Delivery is Alertmanager to `webhook-logger`: see [alerts.md](alerts.md).

## Rollback

`e2e/.venv/bin/python tools/devenv/deploy.py dev <context> --rollback`: see [rollback.md](rollback.md). A bare `kubectl rollout undo` is reverted by ArgoCD selfHeal.
