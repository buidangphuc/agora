# infra/gitops

Desired state (GitOps) of the marketplace: `make -C infra/cluster gitops-push` publishes this directory to the local Gitea as `ci/gitops`, and ArgoCD pulls from there and converges the
cluster (auto-sync, prune, self-heal on every Application). It is the **deployment plane
only**. There is no business code, no service, no proto and no database owned here. It
holds ApplicationSets, one generic Helm chart, per-env values and raw platform
manifests. It is not a deployed service; it is read by ArgoCD in the local kind cluster
(`infra/cluster/`). Two things run there: the environment `dev` and the e2e previews. There is no staging and no prod.

## Layout

| Path | What it holds |
|---|---|
| `preview/` | E2E preview ApplicationSets (namespace `e2e-<id>` per initiative), watched by `infra/cluster/argocd/preview-root-app.yaml` only. |
| `services/<svc>.yaml` | **The one settings file of a service** deployed by the chart: ports, probes, sizing, env, policy callers, ingress. No `ENV`, broker address, image repository or value equal to a code default. |
| `envs/dev/`, `envs/e2e.yaml` | What differs per environment: registry, `global.env` (`ENV`, `KAFKA_BROKERS`), policy switches. `envs/dev/` also has `stores.yaml` (the stores it runs) and `services/<svc>.yaml` (one file per service that runs in `dev`). |
| `envs/e2e/initiatives/`, `envs/dev/releases/` | Preview and release files, written to the local Gitea only. |
| `chart/` | The **only** Helm chart. Renders Deployment, migrate Job, Service, Ingress, NetworkPolicy, and HPA or KEDA ScaledObject (no environment turns autoscaling on, and no cluster has KEDA). The knob surface is `chart/values.yaml`. A new service is not a new chart. |
| `dev/` | The ApplicationSets of `dev`: they read the release files in Gitea and pin chart and settings to the commit named there (`infra/cluster/README.md` "Releases per context"). |
| `platform/` | Raw manifests, no Helm: the stores (`postgres`, `infra`) and folders that are kept but that **nothing deploys** (machine learning, data, monitoring). `platform/README.md` says which. |
| `tests/` | pytest manifest checks, among them `test_config_agreement.py` (code, compose, values and the key names of the Secrets agree; `local-only-keys.yaml` is the reviewed list of compose keys that stay out), `test_ga4_relay_manifests.py`, `test_mlflow_manifests.py` and `test_handoff_log_redaction_manifests.py`. |

The root Applications are in `infra/cluster/argocd/`: `dev-root-app.yaml` watches `dev/`, `preview-root-app.yaml` watches `preview/`. Gitea (`http://localhost:3030`, repo
`ci/gitops`) is started by `tools/devenv/gitea.py`; Applications read it in-cluster at
`http://gitea-http.gitea.svc.cluster.local:3000/ci/gitops.git`, branch `main`.

## Add a service

Skill `new-go-service`, step 8. Minimum edits:

1. `services/<svc>.yaml`: name, ports, `env`, `secrets.enabled` with `secrets.keys`, `migrate.enabled` with `migrate.image`, `networkPolicy.allowFrom`. The previews pick the file up.
2. If it needs a database: `SERVICES` in `platform/postgres/postgres.yaml`, the same list as in `infra/compose/postgres-init`.
3. Gateway routing: add `UPSTREAM_<X>_ADDR` to `services/gateway.yaml`.
4. A new synchronous call goes to `calls` in the root `units.yaml` and to `allowFrom` of the called service; the tests compare them.
5. To run it in `dev`: `envs/dev/services/<svc>.yaml` (`infra/cluster/README.md` "Releases per context", limits).

Never `kubectl apply` or `helm upgrade` by hand.

## Env precedence

Later wins. The container and the migrate Job both read `global.env`, and `env` of the service overrides it.

| Environment | Layers after `chart/values.yaml` |
|---|---|
| dev | `services/<svc>.yaml`, `envs/dev/values.yaml`, `envs/dev/services/<svc>.yaml`, then the image tags of the release file |
| e2e preview | `services/<svc>.yaml`, `envs/e2e.yaml`, `envs/e2e/initiatives/<id>/<svc>.yaml` |

The image is `<global.registry>/agora-<name>:<images.agora-<name>>` unless a service sets `image.repo`.

## Migrations

With `migrate.enabled` the chart renders the PreSync Job `<svc>-migrate`. It runs `<global.registry>/<migrate.image>`, the migration image of the context, with the name of the service as
its argument. The tag is `migrate.tag`, else the tag of that image in `images`, else `defaultTag`. The Job has its own ServiceAccount and reads only the Secret `<svc>-migrate`; rendering fails
without `secrets.enabled`. No pod of a service and no Job mounts a token of the cluster.

The Deployment carries the migration tag in the annotation `agora/migrations`. ArgoCD ignores hooks when it compares, so without the annotation a release with only new SQL would look
unchanged and the Job would not run. The annotation is not on the pod template, so no pod restarts.

`networkPolicy.enabled` in the environment file is the switch for all services. It is off in `dev` and in the previews (local is exempt, ADR-0010). With the switch on, each service admits its `allowFrom`, plus the ingress controller when its ingress is on.

`probes.livenessService` (gRPC services only) names the health service the livenessProbe checks (for example `liveness`); empty means overall health.

## E2E preview (pre-merge, CI/CD stand-in)
`preview/appset-e2e.yaml` holds two ApplicationSets (`e2e-infra`, `e2e-services`) driven by
`envs/e2e/initiatives/<id>/env.yaml`. Each file yields namespace `e2e-<id>`: the infra manifests listed
in its `infraInclude` (namespace-agnostic `platform/infra`, `platform/postgres`) and one Application per
service with `chart`, layered `services/<svc>.yaml`, `envs/e2e.yaml` (no NetworkPolicy, no HPA),
`envs/e2e/initiatives/<id>/<svc>.yaml`
(image tag, migration tag, whether it reads a Secret, env from the compose files with `e2e/compose/preview.yaml`, ingress `e2e-<id>.localtest.me` /
`api.e2e-<id>.localtest.me`). Initiative files are
written only to the local Gitea by `tools/devenv/agora_env.py preview up|down`, never committed here;
`infra/cluster/gitea/publish-gitops.sh` leaves them in place. They are watched by the `e2e-root` app
(`infra/cluster/argocd/preview-root-app.yaml`).

## Secrets

With `secrets.enabled: true` the container reads the Secret `<svc>-env` of its own namespace, and the migrate Job reads `<svc>-migrate` (`envFrom`). The chart creates neither, and no value is in git.
`infra/cluster/db-secrets.sh <namespace> <service>...` generates the database part of a namespace and adds only what is missing:

| Secret | Keys |
|---|---|
| `postgres-passwords` | `postgres` (the superuser), `<unit>_migrator` and `<unit>_app` of every database in `units.yaml`, `eval_ro` |
| `<svc>-env` | `DATABASE_URL` with the login `<svc>_app`, which reads and writes rows |
| `<svc>-migrate` | `DATABASE_URL` with the login `<svc>_migrator`, which changes the schema as `<svc>_owner` |

`secrets.keys` in `services/<svc>.yaml` names the keys the Secret holds; `test_config_agreement.py` compares them with the code.

- `dev`: `infra/cluster/dev-secrets.sh` creates the Secrets before the first sync. It calls `db-secrets.sh` and adds every other key that `secrets.keys` of the service names, with a random `ERASURE_TOMBSTONE_SECRET`, `LOG_KEY_FP_SECRET`
  and `REFRESH_TOKEN_HMAC_SECRET` and a generated signing key, and stops at a key it cannot generate. `gateway` has no Secret in `dev`, so it uses the local default of `LOG_KEY_FP_SECRET`.
- Previews: `agora_env.py preview up` calls `db-secrets.sh` for `e2e-<id>`. A service without a database reads no Secret there; the keys that are not of the database come from the preview file.

`platform/postgres` reads the passwords from `postgres-passwords`. It runs the same bootstrap as `infra/compose/postgres-init` (a test compares the two) when its data folder is empty, and the Job
`postgres-users` runs it again after each sync, which also sets the passwords again. The volume is an `emptyDir`: a new Postgres pod starts with empty databases.
Nothing migrates them by itself, and the services still show Synced and Healthy. Start a sync of each service with a database; it runs the migrate Job again:
`kubectl -n argocd patch application dev-<svc> --type merge -p '{"operation":{"sync":{}}}'` (not yet tried on a cluster).
For a new unit run `db-secrets.sh` first: the bootstrap stops when a password is missing.

## Cluster up and down

The local kind cluster is part of the `infra/cluster/` plane and **should stay stopped** unless you
need it: it contends for resources and caused flakes. Commands, releases and rollback: `infra/cluster/README.md`.

## Check and verify

- `python3 tests/check_identity_seed.py`: fails if any manifest enables `SEED_ADMIN_ENABLED` or carries a `SEED_ADMIN_PASSWORD` literal. The gate runs it through the tests below.
- Render a service before pushing: `helm template <svc> chart -f services/<svc>.yaml -f envs/e2e.yaml` (optional `kubeconform`).
- `e2e/.venv/bin/python -m pytest infra/gitops/tests -q` (from the repo root): manifest and agreement tests. `FEATURES.yaml` lists them.

## Known gaps

- An order cannot be placed over plain `http`: `crypto.randomUUID` exists only in a secure context.
- `promotion`, `referral` and `ga4-relay` need an `ERASURE_TOMBSTONE_SECRET` that never changes: with a new one a service no longer recognises the users it erased before. `dev-secrets.sh` generates it once for `promotion` and `referral`; nothing deploys `ga4-relay`.
- `modelserve` names the tei-fake stand-in for TEI (no real embeddings).
- `eval` is not deployed (its empty database exists), so `UPSTREAM_EVAL_ADDR` of the gateway names a Service that does not exist and eval routes fail.
- `payment` has no payment provider and `notification` no mail sender in the cluster: `MOCK_DATA` stays out of manifests, and a requested account mail ends on `identity.events.notification-mail.dlq`.
- MinIO of the cluster has no `kyc-documents` bucket and no KMS key, so KYC uploads fail; compose creates the bucket with encryption.
- One list is still kept by hand: `SERVICES` in `platform/postgres/postgres.yaml`. The tests compare it with `units.yaml` and compose.
- `buyer`, `seller` (3001) and `admin` (3002) have a file in `services/`, but not in `envs/dev/services/`, so only a preview runs one of them (`buyer`). An environment that serves one over https sets `COOKIE_SECURE: "true"`. The admin ingress is not limited to VPN/IP (FE-0006 open risk).
- Nothing applies `platform/ingress-nginx`: the Ingresses of `buyer` and `seller` use its log format `handoff_redacted`, so it has to be applied with the first environment that keeps these annotations. A preview drops them, so its access log is not redacted and shows hand-off codes.
- No kubeconform or ArgoCD diff check is wired.

## Links

Root `AGENTS.md` (rules); `infra/cluster/README.md`; ADR-0006 (JWT issuer key) and ADR-0010 (zero-trust interim, NetworkPolicy) in `docs/adr/`.
