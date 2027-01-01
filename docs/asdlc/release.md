# Release (phase 8) and Operate (phase 9) on the local plane

```
merge                      -> CI: build the images, keep the green build in ci/builds
                           -> deploy to dev by itself -> healthy -> e2e on dev    (red: the release stays; fix forward)
form or deploy.py staging  -> healthy in dev -> ArgoCD -> e2e -> healthy          (red: the last healthy releases come back)
```

`staging` stays off. It is used only to prepare a deploy to production. The forms `deploy`, `rollback` and `switch` of the local Gitea, or the commands below, do the rest. The rules of this phase and what enforces them: [README.md, phase 8](README.md#phase-8-release).
Details of the plane: `infra/cluster/README.md` "Releases per context".

## Commands
| Step | Command |
|---|---|
| Cluster | `make -C infra/cluster cluster-up` |
| Build what a merge changed | the workflow `ci` after the merge, or `e2e/.venv/bin/python tools/devenv/pipeline.py ci [<context>]`; neither runs a test |
| Release a context | `e2e/.venv/bin/python tools/devenv/deploy.py dev <context>...` takes the green build, builds nothing and runs the e2e of these contexts after they are healthy (`platform` is the release of the stores); after a merge the workflow does this itself |
| Promote to `staging` | `e2e/.venv/bin/python tools/devenv/deploy.py staging <context>...` writes what is healthy in `dev`, with the images built for `staging`, and runs the e2e of these services before it says `healthy`. After a time with `staging` off, switch it on and run the workflow `ci` first: the web apps have no image for it |
| Switch an environment on or off | `e2e/.venv/bin/python tools/devenv/deploy.py <env> --running on\|off`, or the form `switch` |
| Status | `make -C infra/cluster status` |
| Smoke | `curl --cacert ~/.config/agora/tls/ca.crt https://api.dev.localtest.me/healthz` prints `ok`; the `@smoke` scenarios run with every release to `dev` and every promotion |
| Rollback | `e2e/.venv/bin/python tools/devenv/deploy.py <env> <context> --rollback`; it runs no e2e |

`dev` runs with `ENV=local`, `staging` with `ENV=staging`, except `payment`, which runs there with `ENV=test` and the mock provider. Both run all services of the chart. `staging` is off at first; a deploy switches it on.
It gets only releases that are healthy in `dev`; its stores (`platform`) come from `main`. There is no prod.

## E2e of a release
`tools/devenv/release_e2e.py` runs it after ArgoCD runs the released version: in `dev` after the release is `healthy`, in `staging` while it is `pending`. The limit is 20 minutes for all of it. An automatic run has one e2e for all contexts that it released, and for those that an older run released without an e2e that ended.

- **A newer `main`:** the jobs `build` and `automatic` of a run that is no longer the newest stop before the next context. `automatic` also cuts the parallel stage of its e2e, never the serial one. A release that has begun ends as usual.
- **Nothing stays untested:** the released contexts are listed in `~/.local/share/agora-ci/untested-<env>.json` until an e2e of them ends, green or red. The list stays after a newer `main`, a signal, a crash or "it could not run".

- **Which scenarios:** those whose `automated` entry in `FEATURES.yaml` sits in a released unit or names one under `services`; all for `gateway`; the `@smoke` ones always; `@ops` never. The rule: `e2e/docs/FEATURE_MANIFEST.md`.
- **Left out, with the reason in the log:** the lines of `e2e/not-on-the-cluster.yaml`, and scenarios that name a service that does not run there.
- **From which commit:** the newest released one. So a fix of a test or of a `FEATURES.yaml` needs a merge and a new release, also when no code changed.
- **Not for** a rollback, the version that comes back, and `platform`.
- **Red in `dev`:** the run is red and names the scenarios, the release stays and stays `healthy`. Fix it with a new PR. A pod that does not get healthy still brings the last healthy release back.
- **Settings:** `dev` and `staging` have raised rate limits and short time windows. So in `dev` an unpaid order ends after 45 s and a delivered one completes after 12 s, also when you try the app by hand.
- The scenarios need the backend and the app of a change together. In `staging`, promote both in one call.
- The accounts, orders and audit rows of the tests stay in the environment. A scenario that is red because of old data is a fault of the scenario.
### Reading the end of a run
| Message | Meaning | Next step |
|---|---|---|
| `main is at <sha>; its run builds the rest` or `...releases and tests the rest`, then success | This run was dropped for a newer one | Nothing; read the run of that commit. When the checks of that run are red, nothing more is built or released until a fix is merged |
| `once more: <scenarios>`, then success | They were red and then green. The release is green | Find the cause: load, a timer, or a race in the product |
| `the e2e in dev is red: <scenarios>; the release of <contexts> stays in dev` | Red twice in `dev` | Read the pytest output above, repeat the scenario on compose (`agora_env.py e2e`), fix it through a PR |
| `the e2e in staging is red: <scenarios>; <contexts> restored` | Red twice. The last healthy releases of all contexts of the call run again; new migrations stay | Read the pytest output above. Repeat the scenario on compose (`agora_env.py e2e`), fix it through a PR, deploy `dev`, promote again |
| `...; <contexts> removed, because it was never healthy in staging` | First release: pods are deleted, the database stays | The same |
| `...; did not change, ... stays pending` | The same version was healthy before, so `staging` itself or a test is the cause | Look at the environment, then promote the same contexts again. Until then every other promotion is refused |
| `does not answer quickly` | Within 3 minutes the gateway did not answer three logins in a row in under a second | Look at the load of the machine and at `identity`, then promote again |
| `not done after 20 minutes` | The limit is over; pytest and its browsers were stopped | Look at the load; a CI build may run beside it |
| `no scenario ran`, `pytest ended with code <n>` | The selection or the setup failed | Read the first lines of the pytest output |
| `NOT restored: ...` | The older version does not get healthy either; it stays `pending` | `incident-triager`, then `docs/runbooks/service.md` |

The run keeps no screenshots: its folder is deleted at the end. A feature env keeps them.

## Tagging rules
The tag is a content tag, `sha-<12 hex of the image id>`, and the name starts with the environment: `dev/agora-order`, `staging/agora-order`. A Go service has the same tag under both names, a web app has not. The release file in `ci/gitops` holds the tag of each service, the commit of the code and the commit of the settings.

## Before a release: order rules
- An automatic release goes in the order `platform`, `audit`, `identity`, `payment`, `shop`, the other contexts, `edge`, the apps. `platform` is released only when its stores changed, for example with a new database, role or topic; when it fails, nothing after it is released.
- A new required secret: it must be in the Secret `<service>-env` before the release. Name it in `secrets.keys`. `deploy.py` stops when a Go service requires a key that the environment does not give, and runs `infra/cluster/env-secrets.sh <env>`: it adds a missing Secret or key, stops at a key it cannot generate,
  and never changes a value that exists. A new kind of key needs a line in the script. A service with a database also needs `<service>-migrate`, the login of its migration Job; the same script creates it.
- A setting that only `staging` uses: deploy the context to `dev` again, then promote it. The release in `dev` pins the settings of all environments.
- A changed contract: the promotion names the contexts that must move in one call.
- A migration: the version before it must still run, because a rollback and a red promotion keep the new schema.
- The first outbox rollout of a service: `docs/runbooks/outbox-first-rollout.md`.

## Runbooks
`docs/runbooks/service.md` (every service of the chart), `rollback.md` (drill + Drill log), `failed-migration.md`, `alerts.md`. Agent: `.claude/agents/incident-triager.md` (read-only). Skill: `.claude/skills/release/SKILL.md`.
