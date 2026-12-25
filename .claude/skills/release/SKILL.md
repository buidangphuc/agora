---
name: release
description: Release a built and reviewed change through the local GitOps plane (ASDLC v2 phase 8): gates green, tag images with the commit sha, bump the staging overlay, ArgoCD sync, smoke-staging, canary watch, human approval for prod, rollback path. Use after the Feature gate when the user says "release", "deploy to staging", "ship it", or after initiative-build converges. Needs the kind stack up; never runs against a stack that is not approved for this session.
---

Read `docs/asdlc/release.md` first (commands, tagging rules, order rules). The deploy plane is the local kind cluster + Gitea + ArgoCD. Never `kubectl apply` or `helm upgrade` by hand; change `gitops` and let ArgoCD pull.

## Steps (stop at the first red; each line is `step -> check`)
1. Gates green -> every entry of the `feature-reviewer` table passes; `tools/asdlc/ci_local.sh` (`docs/asdlc/ci.md`) and the full-stack e2e (`agora_env.py e2e`) are green; working tree committed (tags are commit shas). Say which checks were run.
   Then answer the production readiness questions from the diff, with file:line. A wrong answer to a stops the release; report b-e to the human in step 8:
   a. After every migration in the release the previous image can still run: the migration only adds, or its down migration loses no data. Otherwise the rollback of step 9 starts old code on a schema that it cannot use.
   b. An alert fires on a symptom that users see (error rate, latency, lag) when the new behaviour fails.
   c. Added load (service, consumer, query, job, storage) has an estimate, and requests and limits that match it.
   d. The release note lists every breaking change of the diff (API field, event schema, config key), or says that there is none.
   e. A runbook or the release note says what the on-call does for each new failure mode.
2. Confirm the stack with the human -> `make -C infra/cluster status`; do not start/stop the cluster or compose stacks unless the user approves.
3. Build + tag -> images built from the commit; `make -C infra/cluster release-tag DRY_RUN=1` first, then `make -C infra/cluster release-tag` (TAG defaults to `git rev-parse --short=12 HEAD`, RELEASE_ENV=staging). Record the previous tag from `git diff infra/gitops/envs/staging/values.yaml`: that is the rollback target.
4. Publish -> first check the order rules in `docs/asdlc/release.md` ("Before publishing"): a new required secret is in Vault and in the service Secret before the image goes out. Then `make -C infra/cluster gitops-push` (local Gitea only; never commits to the agora repo).
5. Sync -> `make -C infra/cluster status-staging`: apps `gateway-staging`, `buyer-staging` Synced/Healthy; if not, hand to `incident-triager`.
6. Smoke -> `make -C infra/cluster smoke-staging` must be green.
7. Canary watch -> `kubectl argo rollouts get rollout gateway -n marketplace-staging -w` with traffic flowing (`docs/runbooks/rollback.md` step 4); expect AnalysisRun Successful and Healthy. A failed AnalysisRun auto-rolls back: stop, report the failing metric, run `incident-triager`.
8. Human approval for prod -> present: tag, previous tag, smoke result, canary result, Feature-gate table, readiness answers. WAIT for an explicit yes. There is no prod cluster locally: the repo has no prod values either, so an approval is recorded in the report (tag, who, when) and nothing is written.
9. Rollback path (always stated up front) -> `infra/cluster/rollback.sh <svc> --env staging --abort` (in-flight canary) or `--to <previous-tag>` then `make -C infra/cluster gitops-push` (durable). Details: `docs/runbooks/rollback.md`.
10. Report -> files changed, checks run with results, tags (new/previous), open issues. Operate (phase 9) alerts: `docs/runbooks/alerts.md`.

Release gate exit criterion (plan phase 8): the rollback has been drilled live at least once (`docs/runbooks/rollback.md` Drill log). If the log is empty, say the gate is not met.
