# Runbook: one service

For every service of the chart (`infra/gitops/services/*.yaml`). Set the service first; the names of all of them are the ids in `units.yaml`:

```bash
SVC=order; NS=marketplace      # NS=marketplace-staging for the kind canary (gateway, buyer)
```

| | |
|---|---|
| Ports, health, upstreams, policy callers | `infra/gitops/services/$SVC.yaml`: `containerPort`, `grpcPort`, `healthPath`, `env`, `networkPolicy.allowFrom` |
| Image tag | `images.agora-$SVC` in `infra/gitops/envs/local.yaml`; staging in `infra/gitops/envs/staging/values.yaml` |
| Calls and database | `calls` and `db` of the unit in `units.yaml` |
| Logs | `kubectl -n $NS logs deploy/$SVC --tail=200` |

## Triage

1. `kubectl -n $NS get pods -l app=$SVC`, then `kubectl -n $NS describe pod -l app=$SVC | tail -30`: probe failures, OOMKilled, image pull.
   `CreateContainerConfigError` means a missing secret: Vault `svc/$SVC/config` feeds the Secret `$SVC-env` through an ExternalSecret.
2. `kubectl -n $NS logs deploy/$SVC --tail=200`: look for errors of a dependency.
3. Check the dependencies before the service: its `*_ADDR` upstreams in the settings file, `redpanda`, `postgres` when the unit has a `db`,
   and for `ai` also `valkey` and `qdrant`. `kubectl -n $NS get pods`.
4. Recent change? `kubectl -n argocd get application $SVC -o wide`, and `git log -p` of the env file for the previous tag.

## Alerts

| Alert | Look at |
|---|---|
| `HighErrorRate`, `HighLatencyP95` | measured at `gateway`: find the failing upstream by the `rpc_service` and status labels in Prometheus, then run this page for that service |
| `ServiceDown` | only the scraped jobs (`ai`, `otel-collector`): pod not ready, or `/metrics` not reachable |

Delivery is Alertmanager to `webhook-logger`: see [alerts.md](alerts.md).

## Rollback

- Every service but the canary: revert the tag in git, then publish. A bare `kubectl rollout undo` is reverted by ArgoCD selfHeal.
  `infra/cluster/rollback.sh $SVC --env local --to <good-tag> && make -C infra/cluster gitops-push`
- `gateway` in staging is an Argo Rollout: `infra/cluster/rollback.sh gateway --env staging --abort` stops a bad canary. See [rollback.md](rollback.md).
