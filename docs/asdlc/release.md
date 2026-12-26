# Release (phase 8) and Operate (phase 9) on the local plane

Flow: `merge -> deploy.py (test, build, push, release file) -> ArgoCD -> healthy, or the last healthy release comes back`. After a merge this runs by itself for `dev`; the forms
`deploy` and `rollback` in the local Gitea start it by hand, for `dev` and `staging`. Details: `infra/cluster/README.md` "Releases per context".

## Commands
| Step | Command |
|---|---|
| Cluster | `make -C infra/cluster cluster-up` |
| Release a context | `e2e/.venv/bin/python tools/devenv/deploy.py dev <context>...` (`platform` is the release of the stores) |
| Promote to `staging` | `e2e/.venv/bin/python tools/devenv/deploy.py staging <context>...` writes what is healthy in `dev`; it tests and builds nothing |
| Release what a merge changed | `e2e/.venv/bin/python tools/devenv/pipeline.py auto dev`, or the workflow `release` |
| Switch an environment on or off | `e2e/.venv/bin/python tools/devenv/deploy.py <env> --running on\|off`, or the form `switch` |
| Status | `make -C infra/cluster status` |
| Smoke | `curl -k https://api.dev.localtest.me/healthz` prints `ok`; the `@smoke` scenarios run on a preview: `agora_env.py preview e2e <id>` |
| Rollback | `e2e/.venv/bin/python tools/devenv/deploy.py dev <context> --rollback` |

`dev` runs with `ENV=local`, `staging` with `ENV=staging`. `staging` is off at first; a deploy switches it on. It gets only releases that are healthy in `dev`; its stores (`platform`) come from `main`. There is no prod.

## Tagging rules
The tag is a content tag, `sha-<12 hex of the image id>`. The release file in `ci/gitops` holds the tag of each service, the commit of the code and the commit of the settings.

## Before a release: order rules
- A new required secret: it must be in the Secret `<service>-env` before the release. Name it in `secrets.keys`. `deploy.py` stops before the tests when a Go service requires a key that the environment does not give, and runs `infra/cluster/env-secrets.sh <env>`: it adds a missing Secret or key, stops at a key it cannot generate,
  and never changes a value that exists. A service with a database also needs `<service>-migrate`, the login of its migration Job; the same script creates it.
- The first outbox rollout of a service: `docs/runbooks/outbox-first-rollout.md`.

## Runbooks
`docs/runbooks/service.md` (every service of the chart), `rollback.md` (drill + Drill log), `failed-migration.md`, `alerts.md`. Agent: `.claude/agents/incident-triager.md` (read-only). Skill: `.claude/skills/release/SKILL.md`.
