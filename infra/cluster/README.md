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
make -C infra/cluster cluster-down   # deletes the cluster; Gitea and the registry stay
make -C infra/cluster ci-down        # stops Gitea, the runner and the poller; the data stays
```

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
Gitea runs outside the cluster, so its history survives `cluster-down` and it works while the cluster is off. `tools/devenv/gitea.py`
starts it and is the only program that writes to it (`write` retries when another write was faster).

- `ci/gitops` is the desired state that ArgoCD reads. `gitops-push` replaces it with `infra/gitops`, except the preview files
  (`envs/e2e/initiatives/<id>/`) and the release files (`envs/<env>/releases/`), which exist only in Gitea.
- `ci/agora` is a copy of `main` of GitHub. A poller copies it every minute, only forward. Workflows are in `.gitea/workflows`.
- `ci-up` needs `gitea-runner` (`brew install gitea-runner`) and the toolchains of the gate on `PATH`. It installs two launchd agents,
  `local.agora.gitea-runner` and `local.agora.gitea-mirror`; run it again after a toolchain moved to another directory. State and logs: `~/.local/share/agora-ci`.
- Jobs run on this machine without isolation, one at a time. So Gitea listens on 127.0.0.1 only, and its password is generated
  (user `ci`, `~/.config/agora/gitea-password`) and never enters the cluster.

## Releases per context
An environment is a folder `infra/gitops/envs/<env>/` and runs in the namespace `agora-<env>` with its own Postgres and Redpanda. `dev` is the only one so far. Each context has one release file, `envs/<env>/releases/<context>.yaml`,
which exists only in Gitea: the commit of the code, the image tags of each service, the commit of the chart and settings (`configRevision`), and the status.

```bash
make -C infra/cluster cluster-up
e2e/.venv/bin/python tools/devenv/deploy.py dev platform audit growth identity edge admin
curl -k https://api.dev.localtest.me/healthz
```

`deploy.py` works from a commit: it adds the generated Secrets that are missing and stops when a key cannot be generated, tests and builds the services of the context whose code changed since their last healthy release, publishes
`infra/gitops`, writes the release files as one commit and waits until ArgoCD runs exactly that version. If a service does not get healthy it writes the
last healthy release back and fails. A published setting changes nothing in `dev` until its context is released. `platform` is the release of the stores.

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

To add one: copy the folder, change `ENV`, the hosts and the addresses, leave out the `SEED_ADMIN_*` keys, add the environment to the `ci.yaml` of its contexts and to both forms, then `make -C infra/cluster cluster-up`
or a deploy. No ApplicationSet and no script changes.

ArgoCD reads `state.yaml` at the head of `ci/gitops`, and chart and settings at the commit of the release, so a changed state needs no release. Publishing still writes the state of the repository, so change it
there; a switch that lives only in Gitea comes with A7. `deploy.py` does not look at the state yet: a release to an environment that is off is called healthy without a pod.

Every host is https only, with the self-signed certificate of ingress-nginx: a browser asks once for each host. The first admin of `dev` is `admin`, for `https://admin.dev.localtest.me`; its password is generated:
`kubectl -n agora-dev get secret identity-env -o jsonpath='{.data.SEED_ADMIN_PASSWORD}' | base64 -d`.

A web app is built for one environment, because its `NEXT_PUBLIC_*` addresses are part of the build. `deploy.py` takes them from `build` in the settings, stops when one has no value, and builds the app again when that file changed.

### After a merge
The workflow `release` of `ci/agora` starts after each merge, or by hand. `tools/devenv/pipeline.py auto dev` releases, one after another, every context whose code or settings changed
since the newest commit that was tried. If the cluster is off it does nothing; start `release` by hand when it runs again.

- `ci.yaml` beside the code of a context (`contexts/<context>/ci.yaml`, `edge/gateway/ci.yaml`, `apps/admin/ci.yaml`) says `auto` or `manual`. A `manual` context moves only by a form.
- Forms, in `http://localhost:3030/ci/agora/actions` as user `ci`: `deploy` and `rollback`, each with a context and an environment. A form stops a running automatic run, works on `main`, and starts an
  automatic run at the end. Forms run in the order they were started. A form that had to wait can be shown as cancelled although it released: only its first job, which stops the automatic run, was replaced. Look at the job `release`.
- A context that failed to get healthy stays as it is until a commit changes it; after a rollback, until a commit that is merged later changes it. The form `deploy` releases it at once. A failed test or build is tried again by every run.
- A cancelled run stops its tests and builds. The release it was writing stays `pending`, and the next automatic run does it again.
- Docker needs more than 5 GB of free disk. Below that the Redpanda of the tests refuses writes, and the run fails with `produce to ...: context deadline exceeded`.
- `pipeline.py check`, part of the `repo` job of the gate, refuses a wrong `ci.yaml` and a context that uses code of another one.

### Limits
- Go services and web apps only so far. A Python service is refused. `seller` and `buyer` follow when their contexts run in an environment.
- To add a service: a file in `infra/gitops/envs/<env>/services/`, and for a new context its `ci.yaml` and an entry in both forms; with a database, it sets `secrets.enabled: true`. The next deploy creates its Secrets. A store: its manifest in `infra/gitops/envs/<env>/stores.yaml`.
- The gateway gets ready only when `identity` runs, because it fetches the public keys there.
- `env-secrets.sh <env>` generates every key that `secrets.keys` of a service and `secrets.extraKeys` of the environment name, and every database password. `cluster-up` and each deploy run it. A new cluster gets new values, so old sessions become invalid. It never changes a value that exists; it adds a key that is missing. A key that it cannot generate stops it with the name: add that key to the Secret by hand. A running pod reads an added key only after a restart.
- `postgres-passwords` and the `DATABASE_URL` of the services belong together: never delete only one of them. The simplest way to new passwords is a new cluster.
- A cluster from before 2026-12-25 has Secrets named `<service>-dev`, or fixed database passwords and the login `<service>_svc`. Create it again.

### Release files from before the template
Release files in `ci/gitops` outlive the cluster. One that was written before the environments became folders names a `configRevision` without `platform/Chart.yaml`, `envs/common.yaml` and the migration
images, so ArgoCD cannot render it and a rollback to it cannot work. Remove them once, before `cluster-up` or the first new release. A rollback or a restore then finds nothing older:

```bash
(cd tools/devenv && ../../e2e/.venv/bin/python -c 'import gitea; gitea.write("dev: remove the releases from before the environment template", lambda tree: [f.unlink() for f in (tree / "envs/dev/releases").glob("*.yaml")])')
```

Then release `platform` first, and every context after it. If a cluster still runs with the old ApplicationSets `dev-platform` and `dev-services`, delete that cluster before `cluster-up`: two sets of
ApplicationSets would own the same Applications.

## Smoke
`agora_env.py preview e2e <id>` runs the `@smoke` scenarios of `e2e` against a preview on the cluster (`infra/gitops/README.md` "E2E preview"). No smoke run
covers `dev`; check it with `curl -k https://api.dev.localtest.me/healthz`.

## GitOps flow
`deploy.py` (test, build, push to the local registry, publish `infra/gitops`, write the release file) → local Gitea → ArgoCD → cluster.
Never `kubectl apply`/`helm upgrade` by hand — change `infra/gitops` instead.
