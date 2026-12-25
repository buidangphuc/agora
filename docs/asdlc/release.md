# Release (phase 8) and Operate (phase 9) on the local plane

Flow: `merge -> deploy.py (test, build, push, release file) -> ArgoCD -> healthy, or the last healthy release comes back`. After a merge this runs by itself for `dev`; the forms
`deploy` and `rollback` in the local Gitea start it by hand. Details: `infra/cluster/README.md` "Releases per context".

## Commands
| Step | Command |
|---|---|
| Cluster | `make -C infra/cluster dev-cluster-up` |
| Release a context | `e2e/.venv/bin/python tools/devenv/deploy.py dev <context>...` (`platform` is the release of the stores) |
| Release what a merge changed | `e2e/.venv/bin/python tools/devenv/pipeline.py auto dev`, or the workflow `release` |
| Status | `make -C infra/cluster status` |
| Smoke | `curl http://api.dev.localtest.me/healthz`; the `@smoke` scenarios run on a preview: `agora_env.py preview e2e <id>` |
| Rollback | `e2e/.venv/bin/python tools/devenv/deploy.py dev <context> --rollback` |

There is no staging and no prod. `dev` runs with `ENV=local`.

## Tagging rules
The tag is a content tag, `sha-<12 hex of the image id>`. The release file in `ci/gitops` holds the tag of each service, the commit of the code and the commit of the settings.

## Before a release: order rules
- A new required secret: it must be in the Secret `<service>-env` before the release. `infra/cluster/dev-secrets.sh` creates missing Secrets, but does not add a key to one that exists:
  delete the old Secret and run the script again. For `identity` that also changes the signing key, so old sessions become invalid.
- The first outbox rollout of a service: `docs/runbooks/outbox-first-rollout.md`.

## Runbooks
`docs/runbooks/service.md` (every service of the chart), `rollback.md` (drill + Drill log), `alerts.md`. Agent: `.claude/agents/incident-triager.md` (read-only). Skill: `.claude/skills/release/SKILL.md`.
