# infra/cluster — local GitOps CI/CD plane

Simulates the **deployment plane** (not AWS data services) so CI/CD is realistic and
runnable locally. GitOps: git is the source of truth; **ArgoCD pulls** and converges
the cluster. `images.sh` pushes the images and bumps the tags in `infra/gitops`.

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
make -C infra/cluster cluster-up     # kind + registry + ingress + argocd + gitea + app-of-apps
make -C infra/cluster preview-cluster-up   # same plane, but only the e2e preview ApplicationSets (tools/devenv/agora_env.py preview up)
make -C infra/cluster dev-cluster-up     # same plane, but only the environment `dev` (see Releases per context)
make -C infra/cluster images         # retag local images (agora-<name>:local) -> registry with a sha-<12> tag, bump gitops tags
make -C infra/cluster gitops-push    # publish infra/gitops to LOCAL Gitea via scratch clone (never commits/pushes the agora repo); ArgoCD auto-syncs
make -C infra/cluster status         # argocd apps + pods
make -C infra/cluster argocd-ui      # ArgoCD UI (admin / printed password)
make -C infra/cluster smoke          # e2e smoke against the cluster ingress (see Smoke)
make -C infra/cluster release-tag    # retag with the commit sha + bump the tags of envs/staging/values.yaml or envs/local.yaml (TAG=<sha> RELEASE_ENV=staging|local DRY_RUN=1)
make -C infra/cluster status-staging # staging overlay on kind (ns marketplace-staging)
make -C infra/cluster smoke-staging  # wait for the staging overlay to be Healthy, then e2e smoke
make -C infra/cluster cluster-down   # deletes the cluster; Gitea and the registry stay
make -C infra/cluster ci-down        # stops Gitea, the runner and the poller; the data stays
```

## Layout
```
kind/          kind cluster + registry + ingress + argocd bootstrap
gitea/         the Service that leads the cluster to Gitea + app-of-apps bootstrap
argocd/        root app-of-apps Applications (cluster, e2e previews)
images/        images.sh: retag, push and tag bump; reads the image list from ../gitops/envs/local.yaml
smoke.sh       the e2e smoke run of `smoke` and `smoke-staging`
rollback.sh    one-line rollback of a service (docs/runbooks/rollback.md)
../gitops/     desired state (chart/, services/, apps/, envs/, platform/, preview/)
```

Vault is configured declaratively by the `vault-config` ArgoCD app
(`infra/gitops/platform/vault-config`, a PostSync Job); there is no manual
bootstrap script. To add a service, see `infra/gitops/README.md`.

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
`dev` runs in the namespace `agora-dev` with its own Postgres and Redpanda. Each context has one release file, `envs/dev/releases/<context>.yaml`,
which exists only in Gitea: the commit of the code, the image tags of each service, the commit of the chart and settings (`configRevision`), and the status.

```bash
make -C infra/cluster dev-cluster-up
e2e/.venv/bin/python tools/devenv/deploy.py dev platform audit growth identity edge
curl http://api.dev.localtest.me/healthz
```

`deploy.py` works from a commit: it tests and builds the services of the context whose code changed since their last healthy release, publishes
`infra/gitops`, writes the release files as one commit and waits until ArgoCD runs exactly that version. If a service does not get healthy it writes the
last healthy release back and fails. A published setting changes nothing in `dev` until its context is released. `platform` is the release of the stores.

```bash
e2e/.venv/bin/python tools/devenv/deploy.py dev growth --rollback
```

`--rollback` returns to the healthy release before the current one, images and settings; the migration image stays the newest, because the schema never goes back.

### After a merge
The workflow `release` of `ci/agora` starts after each merge, or by hand. `tools/devenv/pipeline.py auto dev` releases, one after another, every context whose code or settings changed
since the newest commit that was tried. If the cluster is off it does nothing; start `release` by hand when it runs again.

- `ci.yaml` beside the code of a context (`contexts/<context>/ci.yaml`, `edge/gateway/ci.yaml`) says `auto` or `manual`. A `manual` context moves only by a form.
- Forms, in `http://localhost:3030/ci/agora/actions` as user `ci`: `deploy` and `rollback`, each with a context and an environment. A form stops a running automatic run, works on `main`, and starts an
  automatic run at the end. Forms run in the order they were started. A form that had to wait can be shown as cancelled although it released: only its first job, which stops the automatic run, was replaced. Look at the job `release`.
- A context that failed to get healthy stays as it is until a commit changes it; after a rollback, until a commit that is merged later changes it. The form `deploy` releases it at once. A failed test or build is tried again by every run.
- A cancelled run stops its tests and builds. The release it was writing stays `pending`, and the next automatic run does it again.
- Docker needs more than 5 GB of free disk. Below that the Redpanda of the tests refuses writes, and the run fails with `produce to ...: context deadline exceeded`.
- `pipeline.py check`, part of the `repo` job of the gate, refuses a wrong `ci.yaml` and a context that uses code of another one.

### Limits
- Go services only so far. A Python service or a web app is refused.
- To add a service: a file in `infra/gitops/envs/dev/services/`, and for a new context its `ci.yaml` and an entry in both forms; with a database, it names the Secret `<service>-dev`, then run `infra/cluster/dev-secrets.sh`. A store: its manifest in `infra/gitops/envs/dev/stores.yaml`.
- The gateway gets ready only when `identity` runs, because it fetches the public keys there.
- `dev-secrets.sh` creates the Secrets when the cluster is created and generates the key of `identity`, so a new cluster makes old sessions invalid.

## Smoke
`smoke` and `smoke-staging` run the `@smoke` scenarios of `e2e` through `smoke.sh`. They need:

- the kube context `kind-marketplace` with its API server on this machine; any other cluster is refused;
- the applications Healthy (`status`);
- for `smoke-staging`, also `gateway` and `buyer` Healthy in `marketplace-staging`, with images from `release-tag`; it uses the stores and backends of `marketplace`. The staging gateway does not start without `LOG_KEY_FP_SECRET`, which its manifests do not set (Vault secrets are off in staging), so `smoke-staging` stops at its wait until an operator provides it;
- `localhost:8080` free: stop the compose gateway first. The script forwards the gateway there, because the buyer image sends its tracking to that address;
- `e2e/.venv` with Chromium (`make -C e2e install`).

The browser opens the buyer app over `https`, with the default certificate of ingress-nginx: over plain `http` the checkout
has no `crypto.randomUUID` and the browser drops the `Secure` cookies of staging. It pauses 500 ms
between actions, because the cluster keeps the default rate limit of the gateway (20 calls/s per user, burst 40), which compose raises.

The script also forwards `qdrant` (is a recommendation model served) and `valkey` (the seller journey stores a forecast, because
the cluster has no payment provider and so no paid order the nightly job could read) to free loopback ports, and closes every
forward at the end. No admin account is needed: the first admin of a cluster is still created out of band.

## GitOps flow
`make -C infra/cluster images` (push to the local registry) → `release-tag` (bump the tag in
`infra/gitops/envs/staging/values.yaml`) → `gitops-push` (local Gitea) → ArgoCD auto-sync →
cluster. The smoke run is a manual step (`smoke-staging`).
Never `kubectl apply`/`helm upgrade` by hand — change `infra/gitops` instead.
