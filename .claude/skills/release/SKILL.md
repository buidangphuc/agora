---
name: release
description: Release a built and reviewed change through the local GitOps plane (ASDLC v2 phase 8): gates green, the CI builds the merge, deploy.py releases the context to dev, ArgoCD sync, health check, rollback path. Use after the Feature gate when the user says "release", "deploy to dev", "ship it", or after initiative-build converges. Needs the kind stack up; never runs against a stack that is not approved for this session.
---

Read `docs/asdlc/release.md` first (commands, tagging rules, order rules). The deploy plane is the local kind cluster + Gitea + ArgoCD. Never `kubectl apply` or `helm upgrade` by hand; change `gitops` and let ArgoCD pull. The environments are `dev` and `staging` (off at first, by hand only, gets only what is healthy in `dev`); there is no prod.

## Steps (stop at the first red; each line is `step -> check`)
1. Gates green -> every entry of the `feature-reviewer` table passes; `tools/asdlc/ci_local.sh` (`docs/asdlc/ci.md`) and the full-stack e2e (`agora_env.py e2e`) are green; working tree committed (a release names a commit). Say which checks were run.
   Then answer the production readiness questions from the diff, with file:line. A wrong answer to a stops the release; report b-e to the human in step 7:
   a. After every migration in the release the previous image can still run: the migration only adds, or its down migration loses no data. Otherwise the rollback of step 6 starts old code on a schema that it cannot use.
   b. An alert fires on a symptom that users see (error rate, latency, lag) when the new behaviour fails.
   c. Added load (service, consumer, query, job, storage) has an estimate, and requests and limits that match it.
   d. The release note lists every breaking change of the diff (API field, event schema, config key), or says that there is none.
   e. A runbook or the release note says what the on-call does for each new failure mode.
2. Confirm the stack with the human -> `make -C infra/cluster status`; do not start/stop the cluster or compose stacks unless the user approves.
3. Order rules -> `docs/asdlc/release.md` ("Before a release"): a new required secret is in the Secret of the service before the release.
4. Build -> after a merge the workflow `ci` tests, builds and keeps the green build; by hand `e2e/.venv/bin/python tools/devenv/pipeline.py ci`. Then release by hand -> `e2e/.venv/bin/python tools/devenv/deploy.py dev <context>...` or the form `deploy`. It takes the green build, writes the release file and waits; without a green build it is refused. It fails and writes the last healthy release back when the new one does not get healthy: stop, report the reason it prints, run `incident-triager`.
5. Check -> `make -C infra/cluster status`: the applications `dev-*` are Synced and Healthy; `curl -k https://api.dev.localtest.me/healthz` prints `ok` (an empty 200 is ingress-nginx, not the gateway).
6. Rollback path (always stated up front) -> `e2e/.venv/bin/python tools/devenv/deploy.py dev <context> --rollback`. Details: `docs/runbooks/rollback.md`.
7. Report -> readiness answers b-e, contexts and commit released, tags (new/previous), checks run with results, open issues.

Release gate exit criterion (plan phase 8): the rollback has been drilled live at least once (`docs/runbooks/rollback.md` Drill log). If the log is empty, say the gate is not met.
