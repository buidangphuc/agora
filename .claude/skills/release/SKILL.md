---
name: release
description: Release a merged change through the local GitOps plane (ASDLC v2 phase 8): CI green, a merge is built and released to dev with its e2e, a promotion to staging runs its e2e before it is healthy, rollback path. Use after the merge when the user says "release", "deploy to dev", "promote to staging", "ship it", or when a promotion is red. Needs the kind stack up; never runs against a stack that is not approved for this session.
---

Read `docs/asdlc/release.md` first (commands, tagging rules, order rules, how to read a red e2e) and the table of phase 8 in `docs/asdlc/README.md`, section 2a. The deploy plane is the local kind cluster + Gitea + ArgoCD. Never `kubectl apply` or `helm upgrade` by hand; change `gitops` and let ArgoCD pull. The environments are `dev` and `staging` (off at first, gets only what is healthy in `dev`), each with all services; there is no prod. A merge releases `dev` by itself and runs its e2e; `staging` stays off except to prepare a production deploy.

## Steps (stop at the first red; each line is `step -> check`)
1. Gates green -> every entry of the `feature-reviewer` table passes; the CI of the commit (`python3 tools/ci/push.py`, `docs/asdlc/ci.md`), the store tests of what changed SQL, locks, migrations or money, and the full-stack e2e (`agora_env.py e2e`) are green; working tree committed (a release names a commit). Say which checks were run.
   Then answer the production readiness questions from the diff, with file:line. A wrong answer to a stops the release; report b-e to the human in step 7:
   a. After every migration in the release the previous image can still run: the migration only adds, or its down migration loses no data. Otherwise the rollback of step 6 starts old code on a schema that it cannot use.
   b. An alert fires on a symptom that users see (error rate, latency, lag) when the new behaviour fails.
   c. Added load (service, consumer, query, job, storage) has an estimate, and requests and limits that match it.
   d. The release note lists every breaking change of the diff (API field, event schema, config key), or says that there is none.
   e. A runbook or the release note says what the on-call does for each new failure mode.
2. Confirm the stack with the human -> `make -C infra/cluster status`; do not start/stop the cluster or compose stacks unless the user approves.
3. Order rules -> `docs/asdlc/release.md` ("Before a release"): a new required secret is in the Secret of the service before the release.
4. Build -> after a merge the workflow `ci` builds, keeps the green build and releases `dev` with its e2e; by hand `e2e/.venv/bin/python tools/devenv/pipeline.py ci`. Release `dev` -> `e2e/.venv/bin/python tools/devenv/deploy.py dev <context>...` or the form `deploy`. It takes the green build, writes the release file and waits; without a green build it is refused. It fails and writes the last healthy release back when the new one does not get healthy: stop, report the reason it prints, run `incident-triager`.
5. Check -> `make -C infra/cluster status`: the applications `dev-*` are Synced and Healthy; `curl --cacert ~/.config/agora/tls/ca.crt https://api.dev.localtest.me/healthz` prints `ok` (an empty 200 is ingress-nginx, not the gateway). A release to `dev` runs the e2e of its contexts. Red: the release stays; report the scenarios and fix forward.
   Promote, only when the human asks for `staging` -> `e2e/.venv/bin/python tools/devenv/deploy.py staging <context>...` or the form. Backend and app of one change go in one call. It stays `pending` until the e2e of the released services is green, 20 minutes at most.
   - Green -> report the number of scenarios, every scenario that was left out with its reason, and every one that needed the second run. Find the cause of that one.
   - Red -> the last healthy releases are back already: do not roll back, do not repeat the promotion to see if it passes. Find the message in `docs/asdlc/release.md` "Reading the end of a run", run `incident-triager`, and report the scenarios and the cause. The fix is a PR, then `dev`, then a new promotion.
   - Never add a line to `e2e/not-on-the-cluster.yaml` or remove a unit from `services` to get a release through.
6. Rollback path (always stated up front) -> `e2e/.venv/bin/python tools/devenv/deploy.py <env> <context> --rollback`, per environment: a rollback in `dev` does not change `staging`. It keeps the newest migrations and runs no e2e. Details: `docs/runbooks/rollback.md`.
7. Report -> readiness answers b-e, contexts, environments and commit released, tags (new/previous), e2e of the promotion, checks run with results, open issues.

Release gate exit criterion (plan phase 8): `staging` is `healthy` after its e2e, or the human stops at `dev`; and the rollback has been drilled live at least once (`docs/runbooks/rollback.md` Drill log). If the log is empty, say the gate is not met.
