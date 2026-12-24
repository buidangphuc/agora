# Release (phase 8) and Operate (phase 9) on the local plane

Flow: `commit sha -> make -C infra/cluster release-tag -> gitops-push -> ArgoCD sync (marketplace-staging) -> smoke-staging -> canary -> human approval -> (rollback path)`.

## Commands
| Step | Command |
|---|---|
| Plan the tag bump | `make -C infra/cluster release-tag DRY_RUN=1` |
| Tag + push images + bump `envs/staging/values.yaml` | `make -C infra/cluster release-tag [TAG=<sha>] [RELEASE_ENV=staging\|local]` (needs the images built locally; dirty tree refused unless `ALLOW_DIRTY=1`) |
| Publish desired state to local Gitea | `make -C infra/cluster gitops-push` |
| Status | `make -C infra/cluster status-staging` |
| Smoke | `make -C infra/cluster smoke-staging` (frontend `https://marketplace-staging.localtest.me`, gateway `http://api.staging.localtest.me`); needs `localhost:8080` free, see `infra/cluster/README.md` "Smoke" |
| Rollback | `infra/cluster/rollback.sh <svc> [--env staging] [--abort] [--to <revision\|tag>]` |
| Alerts | `kubectl -n marketplace logs deploy/webhook-logger` |

## What staging-on-kind is
Edge only: `gateway` (canary Rollout) and `buyer` in namespace `marketplace-staging`, from `infra/gitops/apps/appset-staging-kind.yaml` + `envs/staging/`. Backends are the shared local services in `marketplace`. Vault roles are bound to `marketplace`, so the staging gateway runs with `secrets.enabled=false`. Not a prod-like isolated environment; the point is to exercise tag bump, ArgoCD sync, canary analysis and rollback.

## Tagging rules
Image tag = short commit sha (12 hex) for every service, identical in one release. `local` keeps its content-hash tags from `make -C infra/cluster images`.

## Before publishing: order rules
Sync waves do not order separate Applications on an existing cluster. Check these runbooks before `gitops-push`:
- a new required secret (`identity` `REFRESH_TOKEN_HMAC_SECRET`): `vault-config` first, then the service image, `docs/runbooks/refresh-token-key-rollout.md`
- the first outbox rollout of a service: `docs/runbooks/outbox-first-rollout.md`

## Runbooks
`docs/runbooks/service.md` (every service of the chart), `rollback.md` (drill + Drill log), `alerts.md`. Agent: `.claude/agents/incident-triager.md` (read-only). Skill: `.claude/skills/release/SKILL.md`.
