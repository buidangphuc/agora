# infra/cluster — local GitOps CI/CD plane

Simulates the **deployment plane** (not AWS data services) so CI/CD is realistic and
runnable locally. GitOps: git is the source of truth; **ArgoCD pulls** and converges
the cluster. The CI pushes the images, and `tools/devenv/deploy.py` writes the release files that ArgoCD reads.

## Map: local ↔ AWS
| Role | AWS | Local |
|---|---|---|
| Orchestrator | EKS | **kind** (`marketplace`) |
| Registry | ECR | **registry:2** `localhost:5001` |
| Edge / LB | ALB | **ingress-nginx** (host `*.localtest.me`) |
| CD engine | ArgoCD | **ArgoCD** (ns `argocd`) |
| Git host (desired state) | GitHub / CodeCommit | **Gitea** (`http://localhost:3030`, repo `ci/gitops`), a container beside the registry |
| CI | GitHub Actions | **Gitea Actions**, three runners on this machine for `ci/agora`: one checks in containers, one builds, one deploys |
| Data infra | RDS / MSK / OpenSearch / S3 / ElastiCache | Postgres / Redpanda / OpenSearch / MinIO / Valkey, and Flipt for flags (in-cluster) |

## Bring it up
```bash
make -C infra/cluster ci-up          # Gitea, its runners and the poller of GitHub main (see CI)
make -C infra/cluster cluster-up         # same plane, with every environment of infra/gitops/envs (see Releases per context)
make -C infra/cluster gitops-push    # publish infra/gitops to LOCAL Gitea via scratch clone (never commits/pushes the agora repo); ArgoCD auto-syncs
make -C infra/cluster status         # argocd apps + pods of the environments
make -C infra/cluster argocd-ui      # ArgoCD UI (admin / printed password)
make -C infra/cluster cluster-down   # stops the cluster and keeps its data; cluster-up starts it again
make -C infra/cluster cluster-delete CONFIRM=marketplace   # deletes the cluster with all its data
make -C infra/cluster ci-down        # stops Gitea, the runners and the poller; the data stays
```

Gitea and the registry keep running after `cluster-down` and `cluster-delete`.

### Stop, start, delete
- `cluster-down` stops the container of the kind node, `marketplace-control-plane`. Databases, topics, Secrets and Applications stay on its Docker volume, and its memory is free.
- **While the cluster is stopped, never run `docker system prune` or `docker container prune`.** They remove stopped containers, and this one holds the way to all the data. Its volume is then unused, and the next `docker volume prune` deletes it.
  `cluster-up` would make a new, empty cluster with new passwords and no warning. To free disk space, start the cluster first.
- `cluster-up` starts that container again, waits until the node reports ready, and then does the same as for a new cluster. It changes no password that exists. It can run at any time.
- While the cluster is stopped, `deploy.py` ends with `does not run on this machine`, and an automatic run does nothing.
- `cluster-delete` removes the databases, topics and generated Secrets of every environment for good. It refuses without `CONFIRM=marketplace`. After it, `cluster-up` makes a new cluster: ArgoCD runs the releases again from their files in Gitea,
  with empty databases and new passwords.
- Tried on kind on 2026-12-26 with `dev` and `staging` on: `cluster-down` took 60 s, because the node does not end within the limit and Docker kills it; both Postgres had shut down cleanly in the first second. `cluster-up` took 51 s, and within 3 minutes more all Applications were Healthy
  with the same images, Secrets, topics and users. The Go services restart a few times until Postgres answers.

## Layout
```
kind/          kind cluster + registry + ingress + argocd bootstrap
gitea/         the Service that leads the cluster to Gitea, and the script that applies a root Application
argocd/        root Application of the environments
db-secrets.sh  the generated database passwords and addresses of one namespace
env-secrets.sh the generated Secrets of one environment, also the login of MinIO; calls db-secrets.sh
ingress-cert.sh the certificate authority of this machine and the certificate of the ingress
secrets.sh     functions of the three scripts
../gitops/     desired state (chart/, services/, environments/, envs/, platform/)
```

One kind cluster, still named `marketplace`, holds the environments. There is no Vault: Secrets are
generated in the namespace that uses them. To add a service, see `infra/gitops/README.md`.

## CI
Gitea runs outside the cluster, so its history survives `cluster-down` and `cluster-delete`, and it works while the cluster is off. `tools/devenv/gitea.py`
starts it and is the only program that writes to it (`write` retries when another write was faster).

- `ci/gitops` is the desired state that ArgoCD reads. `gitops-push` replaces it with `infra/gitops`, except the release files (`envs/<env>/releases/`), which exist only in Gitea, and the state of an environment (`envs/<env>/state.yaml`).
- `ci/builds` holds the green builds: one file per context with the commit and the image tags of every environment. Only the CI writes it, and a release reads it.
- `ci/agora` holds a copy of `main` of GitHub, which a poller copies every minute, only forward, and the branches that the hook `pre-push` pushes. Workflows are in `.gitea/workflows`.
- `ci-up` needs `gitea-runner` (`brew install gitea-runner`) and the toolchains on `PATH`. It starts Gitea, builds the three job images and installs four launchd agents: the runners `clean`, `mac` and `mac-deploy` and the poller. By hand:

  ```bash
  e2e/.venv/bin/python tools/devenv/gitea.py up               # also creates the network agora-ci
  docker build -t agora-ci-go:local - < infra/docker/ci/go.Dockerfile
  docker build -t agora-ci-apps:local - < infra/docker/ci/apps.Dockerfile
  docker build -t agora-ci-tools:local - < infra/docker/ci/tools.Dockerfile
  e2e/.venv/bin/python tools/devenv/gitea.py runner-install
  ```

  Build an image again after its Dockerfile changed. Run `runner-install` again after a toolchain moved to another directory. State and logs: `~/.local/share/agora-ci`.
- The checks of a branch run on `clean`: each job in a container of its own, removed at the end, without the Docker socket or a folder of the Mac, one at a time, with 6 CPUs and 5 GB. Jobs reach Gitea as `http://agora-gitea:3000` and keep downloads in the volume `agora-ci-cache`. What they run: [`docs/asdlc/ci.md`](../../docs/asdlc/ci.md). There are no checks for `contexts/ai/finetune` yet.
- `mac` and `mac-deploy` run on this machine without isolation, one job each. So Gitea listens on 127.0.0.1 only, and its password is generated
  (user `ci`, `~/.config/agora/gitea-password`) and never enters the cluster.

### Builds
A merge starts the workflow `ci`. It checks the changed parts, unless the merged tree was green on its branch, and then builds the services whose code changed since the last green build of their context, pushes the images and writes the build to `ci/builds`. The build runs no test and works while the cluster is off.
By hand: the form `ci`, or

```bash
e2e/.venv/bin/python tools/devenv/pipeline.py ci            # every context without a green build of this commit
e2e/.venv/bin/python tools/devenv/pipeline.py ci growth     # all services of growth again, also without a change
```

- Every environment has image names of its own: `localhost:5001/dev/agora-order`, `localhost:5001/staging/agora-order`. A Go service, a Python service and a migration image are built once and have the same tag under each name: equal tags mean the same code as
  in the environment before it. A web app is built once per environment, because its `NEXT_PUBLIC_*` addresses are part of the build. The CI takes them from `build` in the settings, stops when one has no value, and builds the app again when one of these files changed.
- A Go service is built with `infra/docker/go.Dockerfile`, or with the Dockerfile in its own folder (`analytics`). A Python service is built with the context, Dockerfile and build args that compose names for it.
- A context whose build fails keeps its last green build and does not stop another one. The run is red, and the next run builds it again.
- A build counts only when its commit is in the history of the checkout. So a build from a branch changes nothing for `main` until the branch is merged.
- `ci/builds` and the registry belong together. Is an image gone from the registry? Build its context again with the form `ci`.
- **One older image stays.** After every automatic release `tools/devenv/old_images.py clean` keeps, per service and environment, the running image, one older one to go back to and the newest build, and deletes the others from the registry and the cluster. `old_images.py show` lists what would go. It skips its turn while a build or a release runs. Images of other names are left alone.

## Releases per context
An environment is a folder `infra/gitops/envs/<env>/` and runs in the namespace `agora-<env>` with its own stores. There are two: `dev`, and `staging`, which is off at first. Both run every service that has a file in `infra/gitops/services`; a test compares the lists. Each context has one release file, `envs/<env>/releases/<context>.yaml`,
which exists only in Gitea: the commit of the code, the image tags of each service, the commit of the chart and settings (`configRevision`), and the status.

```bash
make -C infra/cluster cluster-up
e2e/.venv/bin/python tools/devenv/pipeline.py ci
e2e/.venv/bin/python tools/devenv/deploy.py dev platform
e2e/.venv/bin/python tools/devenv/deploy.py dev audit identity shop logistics growth catalog ordering payment community messaging ai analytics edge buyer seller admin shipping
curl --cacert ~/.config/agora/tls/ca.crt https://api.dev.localtest.me/healthz
```

`deploy.py` works from a commit: it adds the generated Secrets that are missing and stops when a key cannot be generated, takes the images of the green build, publishes
`infra/gitops`, writes the release files as one commit and waits until ArgoCD runs exactly that version. If a service does not get healthy it writes the
last healthy release back and fails. In `dev` the e2e of the released services follows; a red one fails the run and keeps the release. It builds nothing: when code of the context has no green build, for example because the CI still runs or is red, the call is refused and names the context. While `main` is red for a context, only a rollback is possible there. A migration Job that still runs is waited for, up to its own limit of 600 seconds. A published setting changes nothing in `dev` until its context is released. `platform` is the release of the stores.

```bash
e2e/.venv/bin/python tools/devenv/deploy.py dev growth --rollback
```

`--rollback` returns to the healthy release before the current one, images and settings; the migration image stays the newest, because the schema never goes back. When only the SQL
differs from the release before, the command stops and changes nothing: release a fix. Only one older release has its images; for an older version revert the change on `main`.

### An environment
| File in `infra/gitops/envs/<env>/` | What it holds |
|---|---|
| `stores.yaml` | The manifests of `infra/gitops/platform` that run as its stores: Postgres, Redpanda, OpenSearch, MinIO, Valkey, Flipt. Each keeps its data on a claim |
| `state.yaml` | `running: true` or `false`. Off means no pods; claims, Secrets and release files stay |
| `values.yaml` | `ENV`, and `registry` with the name of the environment at its end. What all environments share is in `envs/common.yaml` |
| `services/<svc>.yaml` | One file per service that runs there: host, Secret, addresses of a web app (`build`) |

To add one: copy the folder of `staging`, change `ENV`, `registry`, the hosts and the addresses, keep the raised `*RATE_LIMIT*` keys of `gateway` and the short windows of `identity`, `listing`, `order`, `payment`, `referral` and `search` only when e2e runs there, add the environment to the `ci.yaml` of its contexts (`manual`) and to the forms `deploy`, `rollback` and `switch`, then `make -C infra/cluster cluster-up`
or a deploy. The CI has to build every context once more first, because the new environment has no images yet. No ApplicationSet and no script changes.

Every host is https only. `cluster-up` calls `ingress-cert.sh`, which makes a certificate authority of this machine once and a certificate for `<env>.localtest.me` and `*.<env>.localtest.me` of every environment, in `~/.config/agora/tls`. ingress-nginx serves it.

| Host | Serves |
|---|---|
| `<env>.localtest.me`, `seller.<env>.localtest.me`, `admin.<env>.localtest.me`, `shipping.<env>.localtest.me` | the four apps |
| `api.<env>.localtest.me` | the gateway |
| `storage.<env>.localtest.me` | MinIO: images of listings, shop banners and review pictures, and signed addresses for uploads (up to 12 MB). KYC documents and dispute evidence are private and encrypted |

`cluster-up` also gives ingress-nginx the settings of `infra/gitops/platform/ingress-nginx/configmap.yaml`: the log format that hides hand-off codes, and the permission for the snippets that `buyer` and `seller` need.

- A client trusts it with `curl --cacert ~/.config/agora/tls/ca.crt …`, or `SSL_CERT_FILE=~/.config/agora/tls/ca.crt` for Python. A browser asks once for each host, or never after you trust the authority:
  `security add-trusted-cert -r trustRoot -p ssl -k ~/Library/Keychains/login.keychain-db ~/.config/agora/tls/ca.crt`. It can sign names under `localtest.me` only, and no IP address.
- The certificate lasts 820 days. `cluster-up` makes a new one when an environment is added or 30 days before the end; the authority stays.
- **Keep the folder.** Browsers remember for a year that these hosts need https. With a new authority they refuse the hosts until you trust it or clear that memory. `ca.key` never enters the cluster. When one file of the authority is missing, the script stops instead of making a new one.
- The script needs OpenSSL 3 first on `PATH` (`brew install openssl`), not the LibreSSL of macOS.
- A new cluster publishes the ports 80 and 443 on 127.0.0.1 only. A cluster created before 2026-12-26 publishes them on every interface of the machine (`docker port marketplace-control-plane`); only `cluster-delete` and `cluster-up` change that, and they remove its data.

The first admin of an environment is `admin@agora.test`, for `https://admin.<env>.localtest.me`; its password is generated, a different one in each environment:
`kubectl -n agora-dev get secret identity-env -o jsonpath='{.data.SEED_ADMIN_PASSWORD}' | base64 -d`.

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
- A deploy or a rollback to an environment that is off switches it on and waits for the stores. The environment stays on; switch it off yourself.
- An automatic run does nothing while `dev` is off, and it stops without an error when `dev` is switched off between its releases. It never switches `dev` on.

### Staging
`staging` stays off. Switch it on only to prepare a deploy to production. It runs the stores and services of `dev`, with `ENV=staging`: the services refuse development fallbacks. It has its own hosts, generated Secrets, signing key and first admin, and no mock data. Only `payment` runs with `ENV=test` and the
mock provider, because the strict mode refuses it and no real provider exists. For e2e, `dev` and `staging` have the raised limits and the short time windows of compose, for example an account is erased about a minute after its deletion is asked for. `staging` gets only what is healthy in `dev`. The first release, in this order:

```bash
e2e/.venv/bin/python tools/devenv/deploy.py staging platform
e2e/.venv/bin/python tools/devenv/deploy.py staging audit identity shop logistics growth catalog ordering payment community messaging ai analytics edge buyer seller admin shipping
```

- **A deploy of contexts to `staging` is a promotion.** It writes the newest healthy release of `dev`, with the same commit and `configRevision`, and the images that the CI built for `staging` in the same build. It builds nothing. While `staging` is off the CI makes no images of the web apps for it: switch it on, run the workflow `ci` (`changed`), then promote. The image is there before the context ran in `dev`, but it cannot be released before that. `PROMOTED_FROM` in `deploy.py` says which environment gets
  its releases from which one. When a service does not get healthy, or the e2e is red, the last healthy releases of all contexts of the call come back.
  A context that was never healthy there is removed in the same commit: ArgoCD deletes its pods, its database stays. `dev` does the same for contexts that are released together.
- **A promotion is healthy only after its e2e.** When ArgoCD runs the new version, `release_e2e.py` runs the scenarios of the released services over the public hosts, for at most 20 minutes. Red ones run once more. The selection, the messages and what to do: `docs/asdlc/release.md` "E2e of a release".
  The run needs `uv` and the Chromium of Playwright (`make -C e2e install`). Its Python environment is `~/.local/share/agora-ci/e2e-venv`; it reads the password of the first admin from the Secret and never prints it.
- The settings of `staging` are those of the promoted commit, because the release in `dev` pinned the settings of all environments. A setting that you change on `main` reaches `staging` after a new release of the context in `dev`, also when only `staging` uses it. A refusal for a missing setting names both steps.
- `platform` is released from `main`, in a call of its own.
- The commit of the release in `dev` must be in your checkout (`git fetch`).
- After a rollback in `dev` that did not get healthy, a promotion of that context is refused, because the newest healthy release is the one you left. Release a good version in `dev` first.
- Only the forms and this command release there. `pipeline.py` refuses `deploy: auto` for `staging` in a `ci.yaml`, and an automatic run for it.
- The environments are separate by address, not by network: there is no NetworkPolicy. A pod of `dev` can reach the Postgres of `staging`, which asks for a password, and also its gRPC ports and its Redpanda, which has no authentication.
- Memory of the kind node with all services, measured on 2026-12-26: 6.0 GiB idle with `dev` and `staging` on, at most 6.4 GiB while the whole suite runs in `staging`, of the 11.7 GiB of the Docker VM. Both can stay on. A full e2e on compose does not fit beside the cluster: run `make -C infra/cluster cluster-down` first.
  That keeps the data (see Stop, start, delete). A promotion runs its e2e against the cluster and needs no compose stack.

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
- `dev` is not compared, because contexts are released there one after another. Events between contexts are not compared.

### What stops a deploy before it writes anything
- Code of the context without a green build: `the CI has no green build of growth (promotion)`. Wait for the workflow `ci`, or look at why its last run is red.
- A dirty database: `migration of audit failed: database audit_db is dirty at version 2`. An earlier migration failed, and nothing repairs it. Look at it and decide: `docs/runbooks/failed-migration.md`. A promotion and a rollback stop too.
  In an environment that is off this is found only when the stores run.
- A setting that the code of a Go service requires and the environment does not give: `gateway needs LOG_KEY_FP_SECRET`. `tools/devenv/required_settings.py` reads the settings code; keys that only the strict mode requires count only with a strict `ENV`.
- The stores are not healthy in the environment: release `platform` first. When its release is `pending`, for example after a cancelled run, a deploy or a rollback waits for the stores and goes on when they are Healthy.
- A key of a Secret that cannot be generated, or uncommitted changes.

### The forms
In `http://localhost:3030/ci/agora/actions` as user `ci`: `ci` with a context to build again, `deploy` and `rollback`, each with a context, an environment and a text `further` for more contexts of the same call, and `switch` with an environment and `on` or `off`.
`deploy`, `rollback` and `switch` work on `main`, run in the order they were started, and do not wait for a build, because they have a runner of their own.

- `ci.yaml` beside the code of a context (`contexts/<context>/ci.yaml`, `edge/gateway/ci.yaml`, `apps/admin/ci.yaml`, `apps/shipping/ci.yaml`) says `auto` or `manual`. Each says `auto` for `dev` and `manual` for `staging`; `platform` is `manual`, in `pipeline.py`.
- After the build, the job `automatic` of the workflow `ci` (`pipeline.py auto dev`) releases each `auto` context whose code or settings changed since the newest commit that was tried, unless its new build has the images that already run, and then runs one e2e for all of them and for those that an older run left untested. A run that is no longer the newest of `main` stops early (`docs/asdlc/release.md`). If the cluster or `dev` is off it does nothing. For `manual` contexts it only prints which ones wait.
- An `auto` context that failed to get healthy stays as it is until a commit changes it; after a rollback, until a commit that is merged later changes it. The form `deploy` releases it at once.
- A form that is cancelled leaves the release it was writing `pending`: start it again. An automatic run does that by itself for an `auto` context, but it does not repeat a rollback or a restore.
- `pipeline.py check`, part of the job `repo` of the CI, refuses a wrong `ci.yaml` and a context that uses code of another one.

### Limits
- `eval`, machine learning, monitoring, Langfuse and Qdrant do not run in an environment. Search is lexical only, and the assistant runs without a model server.
- To add a service: skill `new-go-service`, steps 8 and 9. In short: a file in `infra/gitops/services/` and in `envs/<env>/services/` of every environment, and for a new context its `ci.yaml` and an entry in the forms `ci`, `deploy` and `rollback`; with a database, it sets `secrets.enabled: true`. The next deploy creates its Secrets. A store: its manifest in `stores.yaml` of every environment.
- The gateway gets ready only when `identity` runs, because it fetches the public keys there.
- `env-secrets.sh <env>` generates every key that `secrets.keys` of a service and `secrets.extraKeys` of the environment name, and every database password. `cluster-up` and each deploy run it. A new cluster gets new values, so old sessions become invalid. It never changes a value that exists; it adds a key that is missing. A key that it cannot generate stops it with the name: add a line for it to the script, or add the key to the Secret by hand. A running pod reads an added key only after a restart.
- With MinIO among the stores it generates `minio-credentials`: the login, and the key that encrypts the KYC documents. `engagement`, `listing`, `shop` and `verification` get the same login. Without that key the stored KYC documents and dispute evidence cannot be read, so keep the Secret as long as the claim `minio-data`.
- `postgres-passwords` and the `DATABASE_URL` of the services belong together: never delete only one of them. The simplest way to new passwords is a new cluster (`cluster-delete`, then `cluster-up`), which loses all data.
- A cluster from before 2026-12-25 has Secrets named `<service>-dev`, or fixed database passwords and the login `<service>_svc`. Delete it with `cluster-delete` and create it again.

### Releases from before the builds
Until 2026-12-26 a deploy built its images itself, under names without an environment (`localhost:5001/agora-order`). Their images were deleted on 2026-12-31. Such a release cannot be promoted: run the CI and release the context in `dev` again. A rollback to one reads the old
names, so it works only while its migration image has the same tag as the newest one. The same holds for the restore after a first new release that fails: do not put new SQL into that one. Once, after this change reached `main`: `make -C infra/cluster ci-up` for the second runner and `ci/builds`, then the form `ci`, then a deploy of each context.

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
otherwise ArgoCD builds the old databases again. From the repository root, with Gitea running:

```bash
make -C infra/cluster cluster-delete CONFIRM=marketplace
(cd tools/devenv && ../../e2e/.venv/bin/python -c 'import gitea; gitea.write("remove the releases from before the single initial migrations", lambda tree: [f.unlink() for f in tree.glob("envs/*/releases/*.yaml")])')
make -C infra/cluster cluster-up
e2e/.venv/bin/python tools/devenv/pipeline.py ci
```

Then release `platform` and the contexts in `dev` as shown under "Releases per context".

`cluster-delete` removes the databases, topics and generated Secrets of every environment for good. For `staging`, continue with the first release under "Staging". Tried on 2026-12-26.

## Smoke
Every release to `dev` and promotion to `staging` runs the `@smoke` scenarios of `e2e` with its e2e. To look only:
`curl --cacert ~/.config/agora/tls/ca.crt https://api.dev.localtest.me/healthz`. The gateway answers `ok`. An empty answer with status 200 comes from ingress-nginx, which answers `/healthz` for every host, also without a gateway.

## GitOps flow
merge -> `ci` (checks when needed, build, push to the local registry, keep the green build) -> `deploy.py` for `dev` (publish `infra/gitops`, write the release file) -> local Gitea -> ArgoCD -> cluster -> e2e; for `staging` by hand, `healthy` after its e2e.
Never `kubectl apply`/`helm upgrade` by hand: change `infra/gitops` instead.
