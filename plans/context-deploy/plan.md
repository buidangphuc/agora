# Context platform: CI/CD, environments, tests and UI per context

Status: part A and B1 approved by the owner on 2026-12-24. Base: `origin/main` e4892c187, checked again on 823873e6a (waves 2 and 3). A1 is merged (PR 163).
**Purpose** (owner, 2026-12-24): try out GitOps on the laptop. A real cloud will be set up differently, so each package takes the simplest form that shows the flow.
**The approval covers part A and B1** (the platform), with Gitea Actions in place of GitHub Actions and kind as the cluster. The rest of B, C and D is the direction; each gets its own plan after A5.
**Owner decisions of 2026-12-25:** the old `marketplace` stack goes before A3, with Vault and External Secrets, so each environment has its own generated Kubernetes
Secrets; compose keeps fixed local passwords but gets the three database roles; A4b in its small form (section 3); the ML, data and monitoring manifests stay, marked as deployed by nothing.
B1 is postponed: after the test rework 215 scenarios are left, every cluster needs the same containers, and e2e runs once for all open work. A6 to A8 do not need it; B2 would.
Counts come from a static survey of that commit. A3, A4b, A6, A7 and A8 ran on kind on 2026-12-25; section 10 has the numbers and what is still unproven.

## 1. Goal

A CI/CD platform on the owner's laptop, no paid cloud, in which the bounded context is the unit of work:

1. **Deploy.** Merged code reaches `dev` by itself. For any environment the owner picks a context and an environment, presses Run, and
   nothing else is manual.
2. **Environments.** `dev` and `staging` share no database, broker or secret.
3. **Tests.** A change runs the tests of its context, not of the whole repository.
4. **E2e.** Scenarios are grouped in clusters that do not disturb each other.
5. **UI.** Screens are owned by a context too.

**Done when** a merged change in `contexts/ordering/order` tests, builds and restarts only `order` in `dev`, and one press of Run moves
that version to `staging` while every other context keeps its version.

**Failure even if it works:** the owner must think about which services to rebuild; a deploy of one context restarts others; a green
result comes from tests that were silently skipped.

**Not in scope:** a paid cloud, `prod`, real payments, splitting the git repository, deploying the ML and data platform (recsys,
featurestore, forecast, mlflow, finetune, analytics).

## 2. The platform

```
GitHub main --(poller pushes)--> Gitea ci/agora --(workflow)--> runner on the Mac
                                                                   | tools/devenv/deploy.py
                                                                   |   test context -> build -> push image
                                                                   v
                                      Gitea ci/gitops: envs/<env>/releases/<context>.yaml
                                                                   | ArgoCD
                                                                   v
                                          agora-dev  |  agora-staging   (namespaces on kind)
```

| Part | Choice | Why |
|---|---|---|
| Logic | One script, `tools/devenv/deploy.py`; workflows only call it | Works without Gitea, can be tested |
| Button and automation | **Gitea Actions**, Gitea 1.26 or later | The deployed 1.22 has no form with inputs (1.23) and no concurrency groups (1.26) |
| Where Gitea runs | A container beside the registry, on a Docker volume, outside kind | Today it is in kind on `emptyDir`: a pod restart loses all history. It joins the `kind` network; a Service without a pod keeps the address ArgoCD uses, and the host uses `127.0.0.1:3030`, which works while the cluster is off. No ingress and a generated password: kind publishes port 80 to the whole network, and whoever can push to Gitea can run code on the Mac |
| Runner | One, **host mode** on macOS, one job at a time | It needs Docker, the kube context, `localhost:5001` and all toolchains; some tests publish containers on 127.0.0.1, which a job container cannot reach. No isolation, so it serves only this repository |
| Trigger | A small poller pushes `origin/main` to Gitea | GitHub cannot call the laptop, and GitHub Actions stays off |
| Cluster | Keep kind | k3s brings nothing without a VM; the manifests stay valid there |

### GitOps rules

The standard split is GitHub Actions for CI and ArgoCD for CD. GitHub Actions is off, so Gitea Actions takes its place; nothing else changes.

- **Git is the only desired state.** CI tests, builds, pushes an image and commits a release file. It never runs `kubectl apply` or `helm upgrade`.
- **ArgoCD is the only one that changes an environment.** It pulls from `ci/gitops`, prunes and self-heals.
- **Every deploy, promotion and rollback is a commit**, so the history of `ci/gitops` answers who deployed what and when.
- CI may read the cluster (health, image, smoke) and ask ArgoCD to refresh or to stop a sync. Repairs, such as a failed migration, are settings in the
  release that a Job of the chart carries out.
- **Moving back to GitHub Actions** replaces the workflow files and the runner. The workflows hold only trigger, inputs and one call to `deploy.py`.
  The repository is public, so a self-hosted GitHub runner must not run code from forks.

### One CI file per context

Each release has a `ci.yaml` beside its code: `contexts/<context>/ci.yaml`, `edge/gateway/ci.yaml`, `apps/<app>/ci.yaml`. It says how that context moves:

```yaml
environments:
  dev: { deploy: auto }
  staging: { deploy: manual, e2e: [ordering] }
smoke: order-checkout
```

- `auto` for `dev`: after a merge that changes the context. `auto` for `staging`: after `dev` is healthy and the listed e2e clusters are green. `manual`: only by the form.
  Default without an entry: `dev` auto, `staging` manual.
- **One main CI, one CI per context** (decided by the owner on 2026-12-24: stay one repository, but keep each context ready to leave it). Workflows
  are found only in `.gitea/workflows`; the main one there finds the changed contexts and starts `deploy.py` for them. It holds no rule about a single context.
- **The CI of a context does not depend on another context.** It may use its own folder, its own e2e clusters, and the shared inputs listed in `units.yaml`
  (`contracts`, `packages/go`, the pipeline tools), nothing in another `contexts/<name>`. A check in the `repo` job enforces it; today's exceptions are listed and may only shrink (B3 removes them).
- To move a context to its own repository later: take the folder with its `ci.yaml`, add a short workflow that calls the same `deploy.py`, and publish the shared inputs with
  versions. Release files, ArgoCD and the environments do not change, because they know only images and settings. That move is not part of this plan.
- A context cannot switch off its tests, the compatibility check, the migration check or the smoke scenario. An unknown key, environment or cluster is an error.
- An automatic run never pulls in a context that is `manual` in that environment. It stops and names it.
- Image versions and environment settings do not belong here: they stay in the release file and in `infra/gitops`. Editing only `ci.yaml` deploys nothing.

### The deploy form

Workflow `deploy`, started by hand in Gitea: **context** (list), **environment** (`dev`, `staging`), and **include required contexts**
(yes or no). A second workflow, `rollback`, has the first two fields.

A push to `ci/agora` main starts one automatic run for `dev`. It compares every release file with the new commit and deploys the `auto` contexts
that differ, one after another, so one that fails does not hold back the others (sets come with the compatibility check, A4b). A run that was missed, failed or cancelled is therefore picked up by the
next one. A context that failed or was rolled back is skipped until a newer commit changes it.

### Releases: one config per context and environment

`envs/<env>/releases/<context>.yaml`, written only by `deploy.py`, stored only in Gitea `ci/gitops`:

```yaml
context: ordering
commit: 3f2a9c1d7b60
configRevision: 8be1f0c4a2d9
status: healthy
services: [{ name: order }]
images:
  agora-order: sha-4719ab19ffd0
  agora-ordering-migrations: sha-90c2e7b1d4aa
```

As built in A2 and A4 the services carry their tags: `services: [{ name, tag, migrateTag }]`, beside `context`, `commit`, `configRevision` and `status`.

`configRevision` is the `ci/gitops` commit of the chart and settings this release was deployed with. ArgoCD reads both at that commit, so
a changed setting or chart template on `main` changes nothing in an environment until the context is deployed there. Without it, one chart
edit would restart every context in both environments, and a rollback would restore the image but not its settings. Stores and
shared manifests of an environment are pinned the same way by one more release, `platform`.

A release file cannot name its own commit, so the two are read at different places. An ApplicationSet with the Git file generator reads the
**release files at the head** of `ci/gitops` and creates one Application per service. That Application reads **chart and settings at `configRevision`**, the
last commit that changed them, and gets the image tags as parameters from the release file. `deploy.py` asks ArgoCD to read a new commit at once.
Removing a release file must not delete the databases of that context. This structure is proven first in A2.

There are 13 releases besides `platform`: 9 contexts (all but analytics; `ai` only as its service, with the mock model), `edge`, `buyer`,
`seller`, `admin`. **A web app is its own release**: one page mixes many contexts, so a UI change in ordering redeploys the apps that show it.

### What one deploy does

1. Find the units of the context whose code **or settings** changed since the release deployed there. Never compare with `origin/main`:
   after a merge that diff is empty and every test would be skipped. A context without a release counts as changed.
2. Run their tests through `UNITS="..." ci_local.sh`. Code changed but no test selected is an error, and so is a missing tool or a skipped store test.
3. Build and push. A unit is deployed when its image or its rendered manifest changed.
4. Check compatibility (section 3) and that every setting the version requires in that environment exists. A missing generated secret is created; any other missing key stops the run with its name.
5. Write the release as `pending`, refresh ArgoCD, and wait until every Application is synced at the new revision, its last operation succeeded, and the running pods have the new image. "Healthy" alone is not enough: the old pods stay healthy when a migration fails.
6. Run the smoke scenario, then mark the release `healthy`. On failure stop the running sync, restore the previous release and mark the run red.

A set of contexts is one commit and is restored as one commit. A run killed half way leaves `pending`; the next run finishes or restores it first.

**Order on the single runner.** A change in shared code can keep the runner busy for long. A rollback or a deploy from the form therefore cancels the
automatic run, and starts a new one when it is done; nothing is lost, because an automatic run compares release files. An automatic run never cancels
anything, and a rollback is never cancelled. The script stops its own child processes and test containers when it is cancelled. Checkouts have the full
history, because the checks compare older commits.

For `staging`, steps 1 to 3 are replaced by: take the commit that is healthy in `dev` with its settings. Services reuse the same image. A
web app would have to be built again from that commit with the addresses of `staging`; that is not built, so it is refused.

## 3. Rules that make independent deploys safe

**Compatibility.** Identity, catalog, ordering, payment and growth call each other in cycles, so no fixed deploy order exists. The tool
decides per change:

- For each caller and provider, compare only the provider's own proto packages with `buf breaking` (provider as input, caller as
  baseline, `--exclude-imports`). A comparison of the whole contract would refuse nearly every deploy.
- Check both directions: the context against its providers, and against everyone who calls it in that environment. The gateway counts
  as a caller of every service, and each web app as a caller of every service behind the gateway.
- **Only what the caller uses counts.** All contracts live in one repository, so a caller built later also sees RPCs and fields that somebody else added to the
  provider. Buf reports them as missing in the older provider, although the caller never touches them. A finding "missing" is dropped when the code of the caller at
  its commit, without generated code, does not contain the name. In doubt it counts. A changed type or number always counts.
- When another context must go too, the run stops and names it. With "include required contexts" it deploys the set together. The set
  is also the answer when two contexts each need the other's addition. The automatic run always includes them, unless one is `manual`.
- A rollback runs the same check and names the contexts that must go back too.
- `units.yaml` gains the proto packages of each unit and the topics it produces and consumes, so events are checked by the same rule.

**The small form (owner, 2026-12-25).** A promotion is refused when a called context has different contracts there, and the context is named; the owner may pass
the group together. A failed migration stops and names the database and the version, and the owner decides: `repairTo` below is not built. The finer rules of this
section stay as the direction.

**Database.** Decided by the owner on 2026-12-24: migrations leave the service. The fear is SQL reaching the schema through the service, and
before A3 it could: the service logged in as the owner of its database, so injected SQL could run `DROP TABLE` wherever the migration files are kept.

| | Service | Migration |
|---|---|---|
| Files | `contexts/<context>/<unit>`: no SQL files, no migrate command | `contexts/<context>/migrations/<unit>/*.sql` |
| Image | `agora-<unit>` | `agora-<context>-migrations`: a small runner and the SQL, not root |
| Database role | `<unit>_app`: reads and writes rows, uses sequences, owns nothing | `<unit>_migrator`: acts as `<unit>_owner`, which cannot log in and owns the database and its objects |
| Credential | Secret `<unit>-env` | Secret `<unit>-migrate`, with its own ServiceAccount; only the Job mounts it |

- ArgoCD still runs the Job before it replaces pods. Each database has its own Job and credential, also when one context has two.
- The service role cannot write the version table, so it cannot make a migration skip or run twice.
- On a cluster all database passwords are generated, the superuser included. With `postgres/postgres` and `<unit>_pass`, as before A3, the split would be nominal.
- Roles and extensions that need more rights are created by the bootstrap of Postgres. The roles of `eval` moved there too.

What this does not stop: a hostile migration that was merged, and damage to rows the service may write. For the first, a check before a merge
runs an own list of rules, without Squawk (owner, 2026-12-25) (`GRANT`, roles, `SECURITY DEFINER`, `COPY ... PROGRAM`, changes without `WHERE`), and refuses edited (except for a repair, below) or
out-of-order files, which golang-migrate does not notice.

**Schema and rollback.** The schema never goes back; only the service does.

- A rollback restores the service image and settings and **keeps the newest migration image**. An older one would fail, because it does not know the version of the database.
- A migration that fails marks the database as dirty and blocks every later one. The next release carries `migrate.repairTo` with the last
  clean version, and the Job resets to it before it runs. This is safe only when the whole file was undone. The pgx5 driver sends a file as one request, which
  Postgres runs as one transaction; the check refuses `BEGIN`, `COMMIT`, `CONCURRENTLY` and the like (none today), and the multi-statement option stays off.
- The dirty mark is written before and removed after the SQL, in separate transactions. A Job killed in between leaves a database that is dirty although
  the SQL was applied. So `deploy.py` writes `repairTo` only when **all** of these hold (rule for A4):
  1. the database is dirty at version N, and the Job reported that Postgres refused the SQL of N;
  2. file N passed the one-transaction check;
  3. the new release carries a changed file N, and N was not applied in any other environment. This is the one case in which an edited file is accepted;
     an edit after N succeeded somewhere would leave two environments with different schemas.

  `repairTo` is then the version before N. The Job resets only if the database is still dirty at N, so an old `repairTo` does nothing later.
  In every other case, such as a Job that was killed, timed out or lost its connection, the run stops and names the database and the version, and the owner decides.
- `staging` skips versions, so it can receive an addition and the later removal at once. A migration that removes something is marked with the
  first commit that no longer uses it, and a deploy is refused while an older version runs there.
- The rule behind this: add first, remove in a later release.

A release names two tags per service: one of its image and one of the migration image of its context. When only the second one differs from the release before,
a rollback is refused, because it would undo nothing.

**Shared code.** A change in `packages/go` selects 15 units, one in `contracts` 21. They are all tested and built, one after another;
only units whose image changed are deployed. If image ids are not stable for equal code, compare the hash of the binary.

**Web addresses.** `NEXT_PUBLIC_*` values are compiled into the image, and an empty one silently falls back to localhost. First version:
one web image per environment, and the build fails when an address is missing. Moving them to runtime is a later improvement.

**One writer.** All writes to `ci/gitops` go through one function with fetch, rebase and retry. Chart and platform files are published
only from `main`.

## 4. Environments

| | `dev` | `staging` |
|---|---|---|
| Deploy, set per context in `ci.yaml` | Default automatic after a merge; also by form | Default by form |
| `ENV` | `local` | `staging`, strict configuration |
| Payment | Mock, allowed only in the settings of `dev` | Cash on delivery only: the code refuses the mock in staging until package K2 |
| Secrets | Own Kubernetes Secrets with generated values, one seeded admin | Own Kubernetes Secrets, generated values, own JWT key, one seeded admin of its own |
| Data | Can be reset | Volumes for Postgres, MinIO, OpenSearch, Redpanda |
| Hosts, https only | `dev.localtest.me` with `api.`, `seller.` and `admin.` before it | the same under `staging.localtest.me` |

- https is required: over http the browser has no `crypto.randomUUID` and an order cannot be placed.
- **`dev` is its own small environment from A2 on** (namespace `agora-dev`). The old `marketplace` stack was removed on 2026-12-25. A6 turns the files of `dev` into a template, and
  `staging` is then a second copy.
- No Vault on the laptop. A script creates the Secrets of an environment once and never prints or commits a value.
- **`staging` can be switched on and off through Git.** `envs/staging/state.yaml` says `running: true` or `false`; ArgoCD scales the environment, volumes stay. The
  script commits it and never scales by itself, because ArgoCD would undo that. A deploy to `staging` switches it on; the form `switch` and
  `deploy.py <env> --running on|off` do the same by hand, for `dev` too. An e2e run does not switch it off, and a full one needs the whole cluster gone: run `make -C infra/cluster cluster-down` by hand. It stops the cluster and keeps the data; `cluster-up` starts it again, and only `cluster-delete` deletes (owner, 2026-12-25). Rules for A7: the file is the only switch; off means no running pods, while volumes, secrets and
  release files stay; a deploy waits until the stores are ready before the migration Jobs start; it is never switched off while a release there is `pending`. Sharing OpenSearch or Redpanda between environments is not an option: it breaks goal 2.
- `ai` ignores `ENV` and has no staging mode, so in staging it would silently run with development rules. It gets one.

## 5. Tests per context

Go tests already sit in their unit, and no Go unit imports another. The work is in selection and in tests that look outside:

| Runs | When | What |
|---|---|---|
| Context suite | Every deploy to `dev` | Tests of the changed units |
| Web app suite | Every deploy of that app | The full `npm run check` |
| Repository suite | Before a merge, as today (`ci_local.sh`) | Specs, features, contract, tooling, security, wiring between units |

- `units.py` gets `--context`, and takes over the docs-only filter, so the gate and `deploy.py` select the same units (part of A4).
- Tests in 13 of 21 context units read files outside their unit, mostly compose and GitOps wiring. They move to the repository suite, or the
  file is declared as a test input, separate from build inputs. A check finds undeclared reads.
- A missing sibling must fail, not skip.

## 6. E2e in clusters

Today: about 607 scenarios in 315 files (the table shows the 595 of the survey; B1 counts again after the test rework), one serial run on one stack. Folders are not contexts: `frontend/` alone has 164 scenarios of all of them.

| Cluster | Scenarios | Must run alone | Need an overlay |
|---|---|---|---|
| ordering | 104 | 9 | 0 |
| identity | 98 | 10 | 0 |
| catalog | 71 | 5 | 0 |
| growth | 52 | 2 | 0 |
| analytics | 46 | 0 | 2 |
| community and messaging | 42 | 2 | 0 |
| eval | 37 | 18 | 25 |
| ml-jobs | 32 | 11 | 0 |
| payment | 27 | 6 | 0 |
| ai-online | 23 | 8 | 0 |
| edge-web | 17 | 6 | 0 |
| **central**: journeys across contexts | 46 | 3 | 6 |

**How they stop disturbing each other**

- A cluster runs in its own compose environment with only the services it needs (22 to 27 containers instead of 51).
- Inside a cluster: normal scenarios in parallel, then those that stop shared services one by one, then overlays.
- On this laptop one cluster runs at a time. Isolation comes from separate environments; running clusters side by side waits for a memory measurement.
- Known hidden conflicts are fixed first: scenarios that empty all `eval_*` tables or restart verification without being marked.

**When they run**

| Moment | E2e |
|---|---|
| Deploy to `dev` or `staging` | One small smoke scenario of the release, over its public hosts |
| Before `staging` | The clusters of the release, plus the central scenarios that touch it, on the commit to be promoted; a green result is stored and reused |
| On request or at night | All clusters, one after another |

The defaults below are written into each `ci.yaml`:

| Release | Clusters required for `staging` |
|---|---|
| A context | Its own; community and messaging share one; `ai` needs only ai-online; `audit` gets a named set from the others |
| `edge` | edge-web |
| `buyer`, `seller`, `admin` | Those of the contexts whose screens changed since the version in `staging`; all UI scenarios after a shared change |
| Not required for any release | analytics, eval, ml-jobs: their services are not deployed |

About half of the scenarios use Docker, SQL or Kafka directly, so clusters keep running on compose, not on `dev` or `staging`.

**Order:** first a map file (scenario file, cluster, services, smoke scenario per release) and a check that every scenario is in exactly one
cluster, with the files where they are. Files move to `contexts/<context>/e2e` only later: at least eight tools and settings assume a
single e2e folder. After that, moving a test changes the map, not the tools. Central journeys stay in `e2e/`.

## 7. UI per context

**Target:** screens live in `contexts/<context>/web` as packages; `buyer`, `seller` and `admin` stay as three thin apps that compose them.
This gives ownership and tests per context, not a separate deploy. The alternatives are worse here: Next multi-zones reload the page
between zones and cannot mix contexts on the product page; module federation does not support the App Router.

It is the largest part and the platform does not need it, so it comes last, in small steps:

1. A rule against imports between contexts, with a list of today's exceptions that may only shrink (buyer has 36 across contexts).
2. Remove the import cycles inside the apps.
3. Split `features/seller` (73 files) and `features/admin` (37 files) by context, still inside the apps.
4. Pilot: move `payment` or `messaging`. Needs an ADR, because FE-0006 keeps features in the apps.
5. Move the others, one context per PR.

Until step 3, a web deploy runs all tests of its app. Selecting by feature folder would skip 204 of 440 test files, which sit outside `src/features`.

## 8. Work packages

Each is one OpenSpec change and one draft PR.

| # | Package | Size | Verify |
|---|---|---|---|
| **A. Platform** | | | |
| A1 | Base: Gitea 1.26+ outside kind, repositories `ci/agora` and `ci/gitops`, runner, poller, one writer; `cluster-down` keeps Gitea and the registry | M | A push starts a workflow; after cluster down and up the same releases become healthy without a build; publishing keeps release files; `preview up` still works |
| A2 | `dev` as a small environment of its own (`agora-dev`, own stores, no Vault, no ML): release files with `configRevision`, `deploy.py` that pushes images and writes them; first contexts `audit`, `growth`, `identity`, `edge`. **Built 2026-12-24.** Web apps, https, mock payment and search follow with their contexts | M | A release restarts only its context; a changed setting on `main` changes nothing until a deploy; a broken image leaves the old pod serving and does not block the next release; a new cluster returns to the same versions |
| A4 | `deploy.py` from a commit: test and build what changed, `pending` and `healthy`, restore after a failure, `--rollback`, own tag for the migration Job. **Built 2026-12-24.** Go services | L | A change in one service tests, builds and restarts only that one; a failing test stops the run; a version that never gets ready is replaced by the healthy one; a rollback across a migration keeps the newest schema, and the next release works |
| A4b | Small form: a promotion is refused when a called context has different contracts, or both go as one group; a failed migration stops and names database and version. **Built 2026-12-25** with A8 and proven on kind: the check runs for a promotion and a rollback in `staging`, not for `dev`; the runbook is `docs/runbooks/failed-migration.md` | S | A caller before its provider is refused with the provider named; the group goes together; a failed migration names its database and version |
| A5 | Main CI, `ci.yaml` per context, the independence check, automatic `dev`, the forms `deploy` and `rollback`. **Built 2026-12-25** in the small form: contexts are released one by one, without "include required contexts" (A4b), and `ci.yaml` knows only `dev` and `deploy` until A6 and B1 | M | A merge appears in `dev`; a `ci.yaml` that uses another context is refused; a context set to `manual` waits for the form; a second merge during a deploy is not lost; a rollback during a long automatic run starts at once, and the automatic run is made up for; a broken build leaves the old version running and the run red |
| A2b | Remove the old cluster stack: `marketplace` Applications, Vault, External Secrets, canary, backup job, edge-only staging. **Built 2026-12-25** | M | Every service renders as before apart from the Secret name; no live file names a deleted one |
| A3 | Migrations leave the service (section 3). **Built 2026-12-25** and proven on kind, where the refusals were tried for `identity` only; the full e2e is still open: three roles per database, own image, Job, credential and ServiceAccount; generated passwords; SQL check; the same in compose. 13 units. Changes the specs `deploy-runtime` and `go-root-module`, amends ADR-0016 | L | As the service role, `DROP TABLE` and a write to the version table are refused in every database; all store tests pass as the service role; the service image holds no SQL; a service pod cannot read the migration credential; full e2e is green |
| A6 | Environment as a template: own namespace and stores, no hard-coded `marketplace`, seller and admin apps. **Built 2026-12-25** for `dev` with the admin app and proven on kind; a small preview works beside it, the full one was not tried. Seller and buyer follow with their contexts | L | `dev` runs from the template; no rendered manifest names another namespace; the admin app accepts the seeded login |
| A7 | `staging` as the second copy: volumes, own secrets, `ENV=staging`, required-settings check. **Built 2026-12-25** in the small form and proven on kind, with the form `switch` in Gitea: the switch, the services of `dev` without the admin app, `manual` only. The staging mode of `ai` waits until `ai` runs in an environment. The proof uses a registered user, because ordering is not in `dev` | L | An order of `dev` is absent in `staging`; deleting the Postgres pod keeps data; `dev` cannot read a staging secret; a missing setting is named before anything is deployed; a commit to `state.yaml` switches it off and on and keeps its data; switching off during a `pending` release is refused |
| A8 | Promotion to `staging`. **Built 2026-12-25** in the small form and proven on kind by the command and by the form with `further`: by the form or the command only, with the commit, images, migrations and settings revision that are healthy in `dev`; no smoke scenario and no web app. `growth` and `edge` replace `ordering` in the proof, because it is not in `dev` | M | `ordering` moves alone; a caller before its provider is refused with the provider named; two contexts that need each other go together; the staging web pages call only staging hosts |
| A9 | CI apart from deploy (owner, 2026-12-26): a merge tests, builds and keeps the green build in `ci/builds`, one image name per environment, and deploys nothing; the form only writes the hash; a runner of its own for deploys; `admin` in `staging`. **Built 2026-12-26**, proven on kind and with the forms in Gitea. It replaces these parts of sections 1 to 4: merged code reaches `dev` by itself, one runner, a deploy that tests and builds (steps 1 to 3), a form that cancels the automatic run, a web app that is refused in `staging`. Every context is `manual`, `auto` stays possible | M | A merge changes no environment; a deploy runs no test and no build; without a green build it is refused; a form starts while the CI runs |
| A10 | Replaced by A10 to A16 in [full-cluster-e2e.md](full-cluster-e2e.md) (owner, 2026-12-26): the full set of services, and e2e in `staging` before `healthy`. Approved. It also replaces what section 6 says about when e2e runs and that it does not run in `staging`, the condition of B2, the payment row of section 4 (mock provider in `staging`), the count of releases in section 2 and the statements that analytics is not deployed | - | See there |
| **B. Tests** | | | |
| B1 | E2e cluster map, runner option, hidden conflicts fixed | M | Every scenario in one cluster; `ordering` passes twice in a row in an environment with only its services |
| B2 | Clusters pass alone; their result is needed for `staging`; until then `staging` accepts only `manual` | L | Each required cluster is green on its own; promotion without a green result is refused |
| B3 | Unit tests that read outside their unit are moved or declared | M | The check finds none undeclared, and no context reads another |
| B4 | E2e files move into contexts | L | Same scenario count before and after; all gates green |
| **C. UI** | | | |
| C1 | Import rule, cycles removed, seller and admin split inside the apps | L | The exception list is shorter; screens unchanged |
| C2 | ADR and pilot context | M | Editing the pilot rebuilds only the apps that use it |
| C3 | Remaining contexts | L | One PR per context |
| **D. Work per context** | | | |
| D1 | A worktree and environment for one context that borrows the rest from `dev` | M | `ordering` is edited and tried without building another context |

**Order:** A1, A2, A4, A5, A2b, A3, A6, A7, A4b, A8. A3 waits until the loop works, because it is large and nothing in A4 or A5 needs it; it must be done before
`staging` exists, and before A6 so that the template is written once. B1 does not touch the deploy path; it waits only for the test rework (`test/types-*`), which moves scenarios to lower levels; B2 follows A8. The others come after that.

**Open branches with migrations.** `feat/password-reset`, `feat/order-visibility`, `feat/seller-uploads`, `feat/leftover-erasure` and `perf/eval-next-task-200ms` add SQL
at the old path. Whichever of them merges after A3 moves its files to `contexts/<context>/migrations/<unit>/`.

**First useful point: A5.** Merged code deploys itself per context to `dev`. **Stop there with the owner:** look at the measured memory and settle the design of `staging` before A6.
Until A3 is done, the service still owns its database in `dev`; there is no real data in it.

## 9. Effect on `plans/after-track-d`

- C1 there (staging gateway secret) is replaced by A7. C3 (seller and admin on the cluster) goes into A6. C5 (uploads) must be re-cut after A7.
  C2 (network policies) follows A7. D7 edits the same GitOps files as A2 and A6: do it before A2 or fold it in.
- Its waves 2 to 7 work in `contexts/`. They can run beside this plan, but not use Docker heavily at the same time.

## 10. Risks and open proofs

| Point | Handling |
|---|---|
| Memory: Docker has 12.6 GB. `dev`, `staging`, ArgoCD and an e2e run may not fit together | Measured on 2026-12-25, see below: both environments fit, a full e2e beside the cluster does not. Run `cluster-down` before a full e2e; it keeps the data of the environments. `staging` is switched by a commit to `envs/staging/state.yaml`, never by a direct scale (section 4) |
| The forms `deploy`, `rollback` and `switch` with their new fields | Ran in Gitea on 2026-12-26 from `main`: `switch` off and on (30 s, 60 s, claims kept), `deploy` with `further` (80 s), a wrong name refused, `rollback` of `audit` to the settings before (15 s) and refused without an earlier release |
| The full preview beside `dev`, and the full e2e after A3, did not run | Open in the tasks of A6 and A3 |
| Switching off while a database is dirty is accepted, and after `on` that service gets no pod | Decided by the owner on 2026-12-25: off stays allowed and prints a warning; `on` ends early and names database, version, service and runbook. Proven on kind on 2026-12-26 |
| `cluster-down` only stops the kind node | Shown on 2026-12-26: images, Secrets, topics, offsets and users survived a stop and a start (`infra/cluster/README.md` "Stop, start, delete") |
| The laptop sleeps, or the cluster is off | The poller catches up later; a deploy stopped half way stays `pending` and the next run finishes or restores it |
| Host-mode runner under launchd: access to Docker and toolchains | First step of A1. If it fails, the same script runs from a terminal |
| Equal code gives an equal image id | Not by itself: Docker wrote the build time into the image, so new SQL alone restarted the service. Fixed on 2026-12-25 for Go services: no provenance record and fixed times; two builds without a cache give the same id |
| Rollback failure across a migration was read in the library, not run | A4 proves it with a real second migration |
| golang-migrate acts as the owner role through its connection | Shown on kind: the tables belong to `<unit>_owner` |
| A missing grant shows only at run time | Store tests run as the service role from A3 on |
| Test duration after a change in shared code is unknown | Measured in A4; tests may move to after the deploy to `dev` for shared changes |
| Cluster assignment of scenarios was made from paths and declared services | B1 and B2 correct it by running |
| Cancelling a run on a host-mode runner stops its child processes and containers | Shown in A5: the whole process group ends within a second. A container started with `docker run` stays; test containers have their own reaper |
| Gitea keeps only one waiting job per concurrency group, so a merge can cancel the waiting first job of a form | Shown in A5: the release job of a form always runs and is in no group |
| A name search is enough to tell which RPCs and fields a caller uses | A4 tries it on real older commits; a wrong hit only deploys more than needed |
| ArgoCD reading chart and settings at an older commit of the same repository | First step of A2, with two contexts on different commits |

### Measured on kind (2026-12-25)

Memory of the kind node (`docker stats`), a short time after each step and without load:

| State | Node | Pods of the environments |
|---|---|---|
| Cluster with ArgoCD, no environment | 1.45 GiB | |
| `dev` on | 1.9 to 2.0 GiB | 440 MiB: Redpanda 253, admin 72, Postgres 63, the five Go services 6 to 15 each |
| `dev` and `staging` on | 2.53 GiB | `staging` 363 MiB |
| `staging` off again | 2.14 GiB | |
| `dev` and a small preview | 2.50 GiB | |

Both environments may stay on. **A full e2e does not fit beside the cluster**: when a compose stack of 41 containers started, the Docker VM had 391 MB free and a load of 43, both sides got timeouts, and pods and the control plane
of kind restarted. Run `make -C infra/cluster cluster-down` before a full e2e: it stops the cluster and keeps the data, and `cluster-up` starts it again. A stop and a start are not measured yet.

| Step | Time |
|---|---|
| `make cluster-up` | 2 min |
| First release of five contexts to `dev`, tests included | 15 min 36 s, of these about 11 min tests |
| Release of `growth`; of `growth` and `edge`; of `audit` with only new SQL | 250 s; 376 s; 93 s |
| First promotion of the stores; of four contexts | 39 s; 43 s |
| Promotion of `growth`; of `edge` and `growth` | 29 s; 32 s |
| Rollback of `growth` in `staging` | 26 s |
| Switch `staging` off; on | 4 s; 43 s |
| Release with wrong SQL until the old version is back, tests included | 297 s |

Not measured: the highest value during a build or a deploy, 10 minutes of idle time, and the free disk. Postgres and Redpanda still have no memory limit.

## 11. Later, on a real cloud

The script, release files, clusters and rules stay. What changes: registry address, hosted git and runners, namespaces become clusters,
stores become managed services, and public hosts get TLS and access control.
