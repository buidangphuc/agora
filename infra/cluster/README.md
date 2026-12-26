# infra/cluster — local GitOps CI/CD plane

Simulates the **deployment plane** (not AWS data services) so CI/CD is realistic and
runnable locally. GitOps: git is the source of truth; **ArgoCD pulls** and converges
the cluster. `tools/devenv/deploy.py` pushes the images and writes the release files that ArgoCD reads.

## Map: local ↔ AWS
| Role | AWS | Local |
|---|---|---|
| Orchestrator | EKS | **kind** (`marketplace`) |
| Registry | ECR | **registry:2** `localhost:5001` |
| Edge / LB | ALB | **ingress-nginx** (host `*.localtest.me`) |
| CD engine | ArgoCD | **ArgoCD** (ns `argocd`) |
| Git host (desired state) | GitHub / CodeCommit | **Gitea** (`http://localhost:3030`, repo `ci/gitops`), a container beside the registry |
| CI | GitHub Actions | **Gitea Actions**, one runner on this machine for `ci/agora` |
| Data infra | RDS / MSK / OpenSearch / S3 | Postgres / Redpanda / OpenSearch / MinIO (in-cluster) |

## Bring it up
```bash
make -C infra/cluster ci-up          # Gitea, its runner and the poller of GitHub main (see CI)
make -C infra/cluster preview-cluster-up   # same plane, but only the e2e preview ApplicationSets (tools/devenv/agora_env.py preview up)
make -C infra/cluster cluster-up         # same plane, with every environment of infra/gitops/envs (see Releases per context)
make -C infra/cluster gitops-push    # publish infra/gitops to LOCAL Gitea via scratch clone (never commits/pushes the agora repo); ArgoCD auto-syncs
make -C infra/cluster status         # argocd apps + pods of the environments and previews
make -C infra/cluster argocd-ui      # ArgoCD UI (admin / printed password)
make -C infra/cluster cluster-down   # stops the cluster and keeps its data; cluster-up or preview-cluster-up starts it again
make -C infra/cluster cluster-delete CONFIRM=marketplace   # deletes the cluster with all its data
make -C infra/cluster ci-down        # stops Gitea, the runner and the poller; the data stays
```

Gitea and the registry keep running after `cluster-down` and `cluster-delete`.

### Stop, start, delete
- `cluster-down` stops the container of the kind node, `marketplace-control-plane`. Databases, topics, Secrets and Applications stay on its Docker volume, and its memory is free. It stops the previews too.
- **While the cluster is stopped, never run `docker system prune` or `docker container prune`.** They remove stopped containers, and this one holds the way to all the data. Its volume is then unused, and the next `docker volume prune` deletes it.
  `cluster-up` would make a new, empty cluster with new passwords and no warning. To free disk space, start the cluster first.
- `cluster-up` starts that container again, waits until the node reports ready, and then does the same as for a new cluster. It changes no password that exists. It can run at any time.
- While the cluster is stopped, `deploy.py` ends with `does not run on this machine`, and an automatic run does nothing. `agora_env.py preview up` does not start it and fails: run `preview-cluster-up` first.
- Run `agora_env.py preview down <id>` before `cluster-down`, or start the cluster for it. With a stopped cluster it reports `removed`, but the namespace `e2e-<id>` stays on the node. Left over? After the start: `kubectl --context kind-marketplace delete namespace e2e-<id>`.
- `cluster-delete` removes the databases, topics and generated Secrets of every environment and preview for good. It refuses without `CONFIRM=marketplace`. After it, `cluster-up` makes a new cluster: ArgoCD runs the releases again from their files in Gitea,
  with empty databases and new passwords.
- Tried on kind on 2026-12-26 with `dev` and `staging` on: `cluster-down` took 60 s, because the node does not end within the limit and Docker kills it; both Postgres had shut down cleanly in the first second. `cluster-up` took 51 s, and within 3 minutes more all Applications were Healthy
  with the same images, Secrets, topics and users. The Go services restart a few times until Postgres answers. The stop freed about 2.7 GiB of the Docker VM.

## Layout
```
kind/          kind cluster + registry + ingress + argocd bootstrap
gitea/         the Service that leads the cluster to Gitea, and the script that applies a root Application
argocd/        root Applications: the environments and the e2e previews
db-secrets.sh  the generated database passwords and addresses of one namespace
env-secrets.sh the generated Secrets of one environment; calls db-secrets.sh
secrets.sh     functions of the two scripts
../gitops/     desired state (chart/, services/, environments/, envs/, platform/, preview/)
```

One kind cluster, still named `marketplace`, holds the environments and the previews. `cluster-up` and `preview-cluster-up` can both run on it. There is no Vault: Secrets are
generated in the namespace that uses them. To add a service, see `infra/gitops/README.md`.

## CI
Gitea runs outside the cluster, so its history survives `cluster-down` and `cluster-delete`, and it works while the cluster is off. `tools/devenv/gitea.py`
starts it and is the only program that writes to it (`write` retries when another write was faster).

- `ci/gitops` is the desired state that ArgoCD reads. `gitops-push` replaces it with `infra/gitops`, except the preview files
  (`envs/e2e/initiatives/<id>/`) and the release files (`envs/<env>/releases/`), which exist only in Gitea, and the state of an environment (`envs/<env>/state.yaml`).
- `ci/agora` is a copy of `main` of GitHub. A poller copies it every minute, only forward. Workflows are in `.gitea/workflows`.
- `ci-up` needs `gitea-runner` (`brew install gitea-runner`) and the toolchains of the gate on `PATH`. It installs two launchd agents,
  `local.agora.gitea-runner` and `local.agora.gitea-mirror`; run it again after a toolchain moved to another directory. State and logs: `~/.local/share/agora-ci`.
- Jobs run on this machine without isolation, one at a time. So Gitea listens on 127.0.0.1 only, and its password is generated
  (user `ci`, `~/.config/agora/gitea-password`) and never enters the cluster.

## Releases per context
An environment is a folder `infra/gitops/envs/<env>/` and runs in the namespace `agora-<env>` with its own Postgres and Redpanda. There are two: `dev`, and `staging`, which is off at first. Each context has one release file, `envs/<env>/releases/<context>.yaml`,
which exists only in Gitea: the commit of the code, the image tags of each service, the commit of the chart and settings (`configRevision`), and the status.

```bash
make -C infra/cluster cluster-up
e2e/.venv/bin/python tools/devenv/deploy.py dev platform audit growth identity edge admin
curl -k https://api.dev.localtest.me/healthz
```

`deploy.py` works from a commit: it adds the generated Secrets that are missing and stops when a key cannot be generated, tests and builds the services of the context whose code changed since their last healthy release, publishes
`infra/gitops`, writes the release files as one commit and waits until ArgoCD runs exactly that version. If a service does not get healthy it writes the
last healthy release back and fails. A migration Job that still runs is waited for, up to its own limit of 600 seconds. A published setting changes nothing in `dev` until its context is released. `platform` is the release of the stores.

```bash
e2e/.venv/bin/python tools/devenv/deploy.py dev growth --rollback
```

`--rollback` returns to the healthy release before the current one, images and settings; the migration image stays the newest, because the schema never goes back. When only the SQL
differs from the release before, the command stops and changes nothing: release a fix.

### An environment
| File in `infra/gitops/envs/<env>/` | What it holds |
|---|---|
| `stores.yaml` | The manifests of `infra/gitops/platform` that run as its stores |
| `state.yaml` | `running: true` or `false`. Off means no pods; claims, Secrets and release files stay |
| `values.yaml` | `ENV`. What all environments share is in `envs/common.yaml` |
| `services/<svc>.yaml` | One file per service that runs there: host, Secret, addresses of a web app (`build`) |

To add one: copy the folder of `staging`, change `ENV`, the hosts and the addresses, leave out the `SEED_ADMIN_*` keys, add the environment to the `ci.yaml` of its contexts (`manual`) and to the three forms, then `make -C infra/cluster cluster-up`
or a deploy. No ApplicationSet and no script changes.

Every host is https only, with the self-signed certificate of ingress-nginx: a browser asks once for each host. The first admin of `dev` is `admin@agora.test`, for `https://admin.dev.localtest.me`; its password is generated:
`kubectl -n agora-dev get secret identity-env -o jsonpath='{.data.SEED_ADMIN_PASSWORD}' | base64 -d`.

A web app is built for one environment, because its `NEXT_PUBLIC_*` addresses are part of the build. `deploy.py` takes them from `build` in the settings, stops when one has no value, and builds the app again when that file changed.

### On and off
`envs/<env>/state.yaml` in `ci/gitops` is the only switch. The file in this repository is only the first value: publishing keeps the one in Gitea, so change it with the form `switch` or with

```bash
e2e/.venv/bin/python tools/devenv/deploy.py staging --running on
e2e/.venv/bin/python tools/devenv/deploy.py staging --running off
```

ArgoCD reads the file at the head of `ci/gitops`, and chart and settings at the commit of the release, so a switch needs no release. The command commits the file and waits: `on` until the stores and all released
services are Healthy, `off` until no pod runs. Claims, Secrets and release files stay. Never scale by hand: ArgoCD reverts it.

- `off` is refused while a release there is `pending`. A first release that failed, a rollback or a restore that did not get healthy, and one that was cut off all stay `pending`: release the context again, or fix it, before you switch off.
- `off` is allowed while a database there is dirty, also when the context was `restored`, and prints a warning with database and version. After `on` that service gets no pod until the mark is gone: the command ends with an error as soon as Postgres answers and names
  database, version, service and the runbook (`docs/runbooks/failed-migration.md`). A database that gets dirty later is named when the time is over. ArgoCD starts the other services; one that needs the missing service, as the gateway needs `identity`, is not ready either.
- The form can be refused right after a merge: its first job stops a running automatic run, and the release this run was writing stays `pending`. The last job of the form finishes it; then start the form again.
- A deploy or a rollback to an environment that is off switches it on, after its tests and builds, and waits for the stores. The environment stays on; switch it off yourself.
- An automatic run does nothing while `dev` is off, and it stops without an error when `dev` is switched off between its releases or during its tests. It never switches `dev` on. The form `switch` starts one at its end, which makes up for what was missed.

### Staging
`staging` runs the stores and services of `dev` without the admin app, with `ENV=staging`: the services refuse development fallbacks. Its host is `https://api.staging.localtest.me`. It has its own generated Secrets and
signing key, no first admin and no mock data. It gets only what is healthy in `dev`. The first release, in this order:

```bash
e2e/.venv/bin/python tools/devenv/deploy.py staging platform
e2e/.venv/bin/python tools/devenv/deploy.py staging audit growth identity edge
```

- **A deploy of contexts to `staging` is a promotion.** It writes the newest healthy release of `dev`, with the same commit, image tags, migration tags and `configRevision`. It tests and builds nothing. `PROMOTED_FROM` in `deploy.py` says which environment gets
  its releases from which one. When a service does not get healthy, the last healthy releases of all contexts of the call come back.
  A context that was never healthy there is removed in the same commit: ArgoCD deletes its pods, its database stays. `dev` does the same for contexts that are released together.
- The settings of `staging` are those of the promoted commit, because the release in `dev` pinned the settings of all environments. A setting that you change on `main` reaches `staging` after a new release of the context in `dev`, also when only `staging` uses it. A refusal for a missing setting names both steps.
- `platform` is released from `main`, in a call of its own. A web app cannot be promoted: its addresses are compiled in.
- The commit of the release in `dev` must be in your checkout (`git fetch`).
- After a rollback in `dev` that did not get healthy, a promotion of that context is refused, because the newest healthy release is the one you left. Release a good version in `dev` first.
- Only the forms and this command release there. `pipeline.py` refuses `deploy: auto` for `staging` in a `ci.yaml`, and an automatic run for it.
- The form offers `admin` for `staging` too, because one list serves all environments; that run stops with `admin has no settings in envs/staging/services`.
- The environments are separate by address, not by network: there is no NetworkPolicy. A pod of `dev` can reach the Postgres of `staging`, which asks for a password, and also its gRPC ports and its Redpanda, which has no authentication.
- Memory of the kind node, idle (2026-12-25): 2.0 GiB with `dev`, 2.5 GiB with both, 2.1 GiB with `staging` off. Both can stay on. A full e2e on compose does not fit beside the cluster: run `make -C infra/cluster cluster-down` first.
  That keeps the data (see Stop, start, delete).

### When contracts do not fit
Before a promotion, and before a rollback in `staging`, `tools/devenv/compat.py` compares the `.proto` files of each direct call between a context that moves and one that stays. Example:

```
deploy: nothing was released to staging, the contracts do not fit: gateway calls referral, but platform/referral differs between 1a2b3c4d5 and 6f7a8b9c0: add growth;
name them in one call: deploy.py staging edge growth
```

- Any difference except comments and spaces counts, so it refuses more often than needed. It never adds a context by itself: run the call it names, or put `growth` into the field `further` of the form. The group is one commit and comes back as one.
- `release them in dev in one call first` means that the contexts of the call run in `dev` at different commits: run the call it names, then promote again.
- A rollback names the contexts that must go back too. Each one goes to its own release before the current one, so the group can still not fit: then release a fix through `dev`.
- `the release of edge is pending in staging` means that an earlier call was cut off or did not get healthy. Run the call it names, so that the group is finished or restored together.
- The calls come from `units.yaml` at the commit of each context, not from your checkout.
- `dev` is not compared, because its automatic run releases contexts one after another. Events between contexts are not compared.

### What stops a deploy before its tests
- A dirty database: `migration of audit failed: database audit_db is dirty at version 2`. An earlier migration failed, and nothing repairs it. Look at it and decide: `docs/runbooks/failed-migration.md`. A promotion and a rollback stop too.
  In an environment that is off this is found only after the tests, when the stores run.
- A setting that the code of a Go service requires and the environment does not give: `gateway needs LOG_KEY_FP_SECRET`. `tools/devenv/required_settings.py` reads the settings code; keys that only the strict mode requires count only with a strict `ENV`.
- The stores are not healthy in the environment: release `platform` first. When its release is `pending`, for example after a cancelled run, a deploy or a rollback waits for the stores and goes on when they are Healthy.
- A key of a Secret that cannot be generated, a missing address of a web app, or uncommitted changes.

### After a merge
The workflow `release` of `ci/agora` starts after each merge, or by hand. `tools/devenv/pipeline.py auto dev` releases, one after another, every context whose code or settings changed
since the newest commit that was tried. If the cluster is off it does nothing; start `release` by hand when it runs again.

- `ci.yaml` beside the code of a context (`contexts/<context>/ci.yaml`, `edge/gateway/ci.yaml`, `apps/admin/ci.yaml`) says `auto` or `manual`. A `manual` context moves only by a form.
- Forms, in `http://localhost:3030/ci/agora/actions` as user `ci`: `deploy` and `rollback`, each with a context, an environment and a text `further` for more contexts of the same call, and `switch` with an environment and `on` or `off`. A form stops a running automatic run, works on `main`, and starts an
  automatic run at the end. Forms run in the order they were started. A form that had to wait can be shown as cancelled although it released: only its first job, which stops the automatic run, was replaced. Look at the job `release` (`switch` in the form `switch`).
- A context that failed to get healthy stays as it is until a commit changes it; after a rollback, until a commit that is merged later changes it. The form `deploy` releases it at once. A failed test or build is tried again by every run.
- A cancelled run stops its tests and builds. The release it was writing stays `pending`, and the next automatic run does it again. A rollback or a restore that was cut off is not repeated: use a form.
- Docker needs more than 5 GB of free disk. Below that the Redpanda of the tests refuses writes, and the run fails with `produce to ...: context deadline exceeded`.
- `pipeline.py check`, part of the `repo` job of the gate, refuses a wrong `ci.yaml` and a context that uses code of another one.

### Limits
- Go services and web apps only so far. A Python service is refused. `seller` and `buyer` follow when their contexts run in an environment.
- To add a service: a file in `infra/gitops/envs/<env>/services/`, and for a new context its `ci.yaml` and an entry in both forms; with a database, it sets `secrets.enabled: true`. The next deploy creates its Secrets. A store: its manifest in `infra/gitops/envs/<env>/stores.yaml`.
- The gateway gets ready only when `identity` runs, because it fetches the public keys there.
- `env-secrets.sh <env>` generates every key that `secrets.keys` of a service and `secrets.extraKeys` of the environment name, and every database password. `cluster-up` and each deploy run it. A new cluster gets new values, so old sessions become invalid. It never changes a value that exists; it adds a key that is missing. A key that it cannot generate stops it with the name: add that key to the Secret by hand. A running pod reads an added key only after a restart.
- `postgres-passwords` and the `DATABASE_URL` of the services belong together: never delete only one of them. The simplest way to new passwords is a new cluster (`cluster-delete`, then `cluster-up`), which loses all data.
- A cluster from before 2026-12-25 has Secrets named `<service>-dev`, or fixed database passwords and the login `<service>_svc`. Delete it with `cluster-delete` and create it again.

### Release files from before the template
Release files in `ci/gitops` outlive the cluster. One that was written before the environments became folders names a `configRevision` without `platform/Chart.yaml`, `envs/common.yaml` and the migration
images, so ArgoCD cannot render it and a rollback to it cannot work. Remove them once, before `cluster-up` or the first new release. A rollback or a restore then finds nothing older:

```bash
(cd tools/devenv && ../../e2e/.venv/bin/python -c 'import gitea; gitea.write("dev: remove the releases from before the environment template", lambda tree: [f.unlink() for f in (tree / "envs/dev/releases").glob("*.yaml")])')
```

Then release `platform` first, and every context after it. If a cluster still runs with the old ApplicationSets `dev-platform` and `dev-services`, delete that cluster with `cluster-delete` before `cluster-up`: two sets of
ApplicationSets would own the same Applications.

### Databases from before the single initial migrations
The migrations of each database were joined into one initial file. The Job of a new release fails on a database that ran the older files (`no migration found for version`), and a database that stopped at version 1 of a
longer chain stays without the missing tables and columns. No database holds real data, so create the cluster again. The release files in Gitea outlive it and name the old migration images, so remove them before `cluster-up`;
otherwise ArgoCD builds the old databases again. First end every preview with `agora_env.py preview down <id>`. Then, from the repository root, with Gitea running:

```bash
make -C infra/cluster cluster-delete CONFIRM=marketplace
(cd tools/devenv && ../../e2e/.venv/bin/python -c 'import gitea; gitea.write("remove the releases from before the single initial migrations", lambda tree: [f.unlink() for f in tree.glob("envs/*/releases/*.yaml")])')
make -C infra/cluster cluster-up
e2e/.venv/bin/python tools/devenv/deploy.py dev platform
e2e/.venv/bin/python tools/devenv/deploy.py dev audit growth identity edge admin
```

`cluster-delete` removes the databases, topics and generated Secrets of every environment and preview for good. For `staging`, continue with the first release under "Staging". Tried on 2026-12-26, without a preview.

## Smoke
`agora_env.py preview e2e <id>` runs the `@smoke` scenarios of `e2e` against a preview on the cluster (`infra/gitops/README.md` "E2E preview"). No smoke run
covers `dev`; check it with `curl -k https://api.dev.localtest.me/healthz`. The gateway answers `ok`. An empty answer with status 200 comes from ingress-nginx, which answers `/healthz` for every host, also without a gateway.

## GitOps flow
`deploy.py` (test, build, push to the local registry, publish `infra/gitops`, write the release file) → local Gitea → ArgoCD → cluster.
Never `kubectl apply`/`helm upgrade` by hand — change `infra/gitops` instead.
