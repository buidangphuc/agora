# platform-gitops

Desired-state (GitOps) repo for the marketplace: ArgoCD pulls from here and converges the
cluster (auto-sync, prune, self-heal on every Application). It is the **deployment plane
only**. There is no business code, no service, no proto and no database owned here. It
holds ArgoCD Applications, one generic Helm chart, per-env values and raw platform
manifests. It is not a deployed service; it is read by ArgoCD in the local kind cluster
(`deploy/`), and the staging/prod overlays are not live anywhere, except the staging overlay on the local kind cluster (see "Staging and prod").

## Layout

| Path | What it holds |
|---|---|
| `argocd/preview/` | E2E preview ApplicationSets (namespace `e2e-<id>` per initiative), watched by `deploy/argocd/preview-root-app.yaml` only. |
| `envs/e2e/` | E2E preview overlay: `values.yaml` (registry), `services.yaml` (no Vault/NetworkPolicy/HPA), `initiatives/` (local Gitea only). |
| `argocd/apps/` | Child ArgoCD Applications, synced by the root app-of-apps. Per-service Apps (`team-*.yaml`), infra/platform Apps, Helm-chart Apps (vault, external-secrets, keda, metrics-server, argo-rollouts), and `appset-services.yaml` (ApplicationSet for staging/prod). |
| `charts/service/` | The **only** Helm chart. Renders Deployment (or Argo Rollout), Service, Ingress, NetworkPolicy, HPA or KEDA ScaledObject, and ServiceAccount + SecretStore + ExternalSecret. The knob surface is `charts/service/values.yaml`. A new service is not a new chart. |
| `envs/local/values.yaml` | `global.registry` plus the `images:` tag map (one key per image, `local`). CI bumps these. |
| `envs/services/<svc>.yaml` | Invariant per-service baseline for the 16 `team-*` services. Used by the ApplicationSet only. |
| `envs/{staging,prod}/` | `values.yaml` (registry + image tags), `services.yaml` (env-wide overlay: probe timing), `services/<svc>.yaml` (per-service overlay). |
| `platform/` | Raw manifests, no Helm (`recsys`, `featurestore`, `modelserve`, `team-analytics`, `search-indexer`, `finetune`, `mlflow`, `forecast` carry a `kustomization.yaml`: manifests have tagless images, `images[].newTag` is the deployed tag, written by `push-images.sh` next to `envs/local/values.yaml`): `infra` (redpanda, opensearch, minio, valkey, flipt, qdrant), `postgres`, `backup`, `monitoring` (Prometheus), `recsys`, `featurestore`, `modelserve` (router + tei-fake runtimes, local-registry images), `search-indexer`, `team-analytics`, `vault-config`, `finetune`, `mlflow`, `langfuse` (official Helm chart inflated by `kustomize build --enable-helm`, namespace `langfuse`, ClusterIP only, secrets from Vault via ExternalSecret; needs the ClickHouse operator and `kustomize.buildOptions: --enable-helm` in argocd-cm), `forecast`, `ingress-nginx` (controller ConfigMap with the `handoff_redacted` access-log format). |
| `scripts/check_identity_seed.py` | The only script check shipped in this repo. |
| `tests/` | pytest manifest checks, among them `test_ga4_relay_manifests.py`, `test_mlflow_manifests.py`, `test_langfuse_manifests.py` and `test_handoff_log_redaction_manifests.py`. |
| `.claude/skills/scaffold-service/` | Agent skill for adding a service. |

The root app-of-apps (`marketplace-root`, path `argocd/apps`, recursive) is **not in this
repo**: it is `deploy/argocd/root-app.yaml`. Gitea (`gitea.localtest.me`, repo
`ci/platform-gitops`) is created by `deploy/gitea/`; Applications read it in-cluster at
`http://gitea-http.gitea.svc.cluster.local:3000/ci/platform-gitops.git`, branch `main`.

## Deployed apps

Sync waves: 0 infra, 1 operators (vault, external-secrets, keda, argo-rollouts), 2 vault-config
/ prometheus / postgres backup, 4 services.

| Group | Applications |
|---|---|
| Services (wave 4, chart `charts/service`) | 16 Apps: `team-identity`, `team-domain`, `team-search`, `team-engagement`, `team-order`, `team-payment`, `team-chat`, `team-notification`, `team-referral`, `team-verification`, `team-sharing`, `team-audit`, `team-gateway`, `team-frontend`, `team-ai`, `team-promotion` |
| Raw-manifest apps (wave 4) | `team-analytics` (`platform/team-analytics`), `search-indexer`, `mlflow` (`platform/mlflow`), `platform-finetune` (`platform/finetune`, scheduled), `forecast` (`platform/forecast`, CronJob 02:45 UTC, reads PVC `analytics-data` read-only, writes valkey DB 3), `featurestore` (CronJob 02:15 UTC: materialize, parity, dataset; PVC `featurestore-data`), `platform-recsys` (CronJob 03:00 UTC, reads that PVC read-only, refuses stale/absent datasets; `platform/recsys/nearline.yaml` adds the `platform-recsys-nearline` Deployment, analytics.events to valkey DB 0). Qdrant (`platform/infra/qdrant.yaml`) holds the ALS vectors team-ai serves |
| Infra (wave 0) | `infra-shared` (`platform/infra`), `platform-modelserve` (`platform/modelserve`), `infra-postgres` (`platform/postgres`), `ingress-nginx-config` (`platform/ingress-nginx`, namespace `ingress-nginx`), `metrics-server` 3.12.2 |
| Wave 2 | `infra-postgres-backup` (`platform/backup`), `prometheus` (`platform/monitoring`), `vault-config` |
| Operators (wave 1) | `vault` 0.28.1, `external-secrets` 0.10.4, `keda` 2.14.0, `argo-rollouts` 2.37.3 |

## Add a service

Follow `.claude/skills/scaffold-service/SKILL.md`. Minimum edits:

1. `argocd/apps/<svc>.yaml`: Application with two sources (`ref: values` plus `path: charts/service`), inline `values:` (name, image.repo, ports, env, `secrets.enabled`), `valueFiles: $values/envs/local/values.yaml`.
2. `envs/local/values.yaml`: add `images.<svc>: local` (otherwise the chart falls back to `defaultTag: local`).
3. If it needs secrets: append it to `SERVICES` in `platform/vault-config/vault-config.yaml`. If it needs a database: also `SERVICES` in `platform/postgres/postgres.yaml`.
4. For staging/prod (the skill does not cover this): add `envs/services/<svc>.yaml`, an element in the `list` generator of `appset-services.yaml`, and image tags in `envs/staging/values.yaml` and `envs/prod/values.yaml`.
5. Gateway routing: add `UPSTREAM_<X>_ADDR` to `argocd/apps/team-gateway.yaml`.

Then push to Gitea (`make -C deploy gitops-push`). Never `kubectl apply` or `helm upgrade` by hand.

## Env precedence

Local Applications use `$values/envs/local/values.yaml` plus their own inline `values:`. The
ApplicationSet (`marketplace-services`) uses, later wins:

1. `charts/service/values.yaml`
2. `envs/<env>/values.yaml` (registry, image tags)
3. `envs/services/<svc>.yaml`
4. `envs/<env>/services.yaml`
5. `envs/<env>/services/<svc>.yaml` (optional, `ignoreMissingValueFiles`)
6. inline `image.repo` (`<envRegistry>/<svc>`) and `pullPolicy: IfNotPresent`

`probes.livenessService` (gRPC services only) names the health service the livenessProbe checks (for example `liveness`); empty means overall health.

## Staging and prod

`appset-services.yaml` generates one Application per (cluster x service) for clusters labelled
`envScoped=true`, with `envName` (staging|prod) and `envRegistry` labels. The local kind
cluster is unlabelled, so the ApplicationSet generates **zero** apps locally. Staging and prod
registries are placeholders (`staging-registry.example.com`, `registry.example.com`) and no
real staging/prod cluster is provisioned. Infra and raw-manifest apps are local-only. Prod pins
tags `"1.0.0"`; staging uses `staging`. Design: archived OpenSpec change `add-staging-prod-overlays`.
`argocd/apps/appset-staging-kind.yaml` (sync wave 5) runs the staging overlay on the local kind cluster,
namespace `marketplace-staging`, for `team-gateway` and `team-frontend` only.

## E2E preview (pre-merge, CI/CD stand-in)
`argocd/preview/appset-e2e.yaml` holds two ApplicationSets (`e2e-infra`, `e2e-services`) driven by
`envs/e2e/initiatives/<id>/env.yaml`. Each file yields namespace `e2e-<id>`: the infra manifests listed
in its `infraInclude` (namespace-agnostic `platform/infra`, `platform/postgres`) and one Application per
service with `charts/service`, layered `envs/e2e/values.yaml`, `envs/services/<svc>.yaml`,
`envs/e2e/services.yaml` (no Vault, no NetworkPolicy, no HPA), `envs/e2e/initiatives/<id>/<svc>.yaml`
(image tag, env, ingress `e2e-<id>.localtest.me` / `api.e2e-<id>.localtest.me`). Initiative files are
written only to the local Gitea by `scripts/devenv/agora_env.py preview up|down`, never committed here;
`deploy/gitea/publish-gitops.sh` leaves them in place. They are watched by the `e2e-root` app
(`deploy/argocd/preview-root-app.yaml`), not by `marketplace-root`.

## Canary (Argo Rollouts)

Opt-in per service with `rollout.enabled` (default false: plain Deployment). When true the chart
renders a canary `Rollout` plus an `AnalysisTemplate` gating promotion on Prometheus RED
metrics (error rate, p95, min RPS); the HPA then targets the Rollout. Enabled only for
`team-gateway` in staging and prod overlays, with different step cadence and thresholds
(prod: 10/25/50/100%, 300s pauses, error rate 0.02). Design: archived change `add-canary-deploys`.

## Secrets and Vault

Services with `secrets.enabled` get a ServiceAccount, a `SecretStore` (Vault kubernetes auth, role = service name) and an
`ExternalSecret` that extracts `<svc>/config` from the `svc` kv-v2 mount into Secret `<svc>-env`.
`secrets.jwtShared` (team-identity only, ADR-0006) also pulls `JWT_PRIVATE_KEY` and `JWT_KID`
from `shared/jwt`. `vault-config` runs a Job that seeds auth, policies and `svc/<name>/config`
for every name in its `SERVICES` list. `svc/team-identity/config` also holds `REFRESH_TOKEN_HMAC_SECRET`, generated once
and kept on re-runs; every deployed environment needs its own value there before team-identity starts.
On an existing cluster sync `vault-config` and refresh the ExternalSecret before publishing the team-identity image, or its pods
crash-loop for up to one hour (`refreshInterval: 1h`): `docs/runbooks/refresh-token-key-rollout.md`.

Local-only, never a prod practice: Vault runs in **dev mode with root token `root`**
(`argocd/apps/vault.yaml`, in memory, re-seeded on start), the seed script in
`vault-config.yaml` embeds a dev JWT keypair, and `platform/postgres` creates roles with
`<svc>_pass` passwords and an `emptyDir` volume.

## Cluster up and down

The local kind cluster is part of the `deploy/` plane and **should stay stopped** unless you
need it (cluster e2e or smoke): it contends for resources and caused flakes (root `README.md`).

```bash
make -C deploy cluster-up     # kind + registry + ingress + argocd + gitea + app-of-apps
make -C deploy images         # retag local images (agora-<name> or <name>) -> registry, content tag sha-<12>; writes envs/local/values.yaml + platform/*/kustomization.yaml
make -C deploy gitops-push    # publish this directory to LOCAL Gitea via a scratch clone (no commit/push in the agora repo); ArgoCD syncs
make -C deploy status         # ArgoCD apps + marketplace pods
make -C deploy argocd-ui      # https://localhost:8083
make -C deploy smoke          # platform-e2e against the cluster ingress
make -C deploy cluster-down
```

See `deploy/README.md`. Flow: `make -C deploy images`, then `release-tag` bumps the tag in `envs/<env>/values.yaml`,
`gitops-push` publishes to Gitea, ArgoCD syncs. CI does not bump tags.

## Check and verify

- `python3 scripts/check_identity_seed.py`: fails if any manifest enables `SEED_ADMIN_ENABLED` or carries a `SEED_ADMIN_PASSWORD` literal. No CI is wired in this repo; run it before pushing.
- Render a service before pushing: `helm template <svc> charts/service -f envs/local/values.yaml --set name=<svc> ...` (per the skill; optional `kubeconform`).
- `FEATURES.yaml`: none in this repo. Verification is the cluster smoke (`make -C deploy smoke`). Changes go through OpenSpec (`openspec/changes/<id>`) per the root README's ASDLC.

## Known gaps

- Local per-service Applications carry **inline values**, while `envs/services/<svc>.yaml` is a copy of them for the ApplicationSet. The two can drift; nothing checks it.
- `platform-modelserve` runs the tei-fake stand-in for TEI (no real embeddings), so semantic quality on the cluster is fake by design.
- `envs/staging/values.yaml` and `envs/prod/values.yaml` lack tags for `team-referral`, `team-verification`, `team-sharing`, `team-audit`, `team-promotion` (all are in the ApplicationSet list). The chart falls back to `defaultTag: local`.
- Service lists are duplicated by hand in four places: `argocd/apps/`, `appset-services.yaml` (16 `team-*`, incl. frontend), `vault-config.yaml` `SERVICES` (18: 15 `team-*` without frontend, plus `ga4-relay`, `mlflow`, `platform-finetune`), `postgres.yaml` `SERVICES` (13 `team-*`). Vault-only (not in postgres): `team-gateway`, `team-ai`, `ga4-relay`, `mlflow`, `platform-finetune`.
- The scaffold skill omits `envs/services/` and the ApplicationSet list.
- `team-frontend-seller` (3001) and `team-frontend-admin` (3002) have a baseline in `envs/services/` and staging/prod overlays (own ingress host, `COOKIE_SECURE: "true"`, checked by `tests/test_frontend_cookie_secure_manifests.py`), but no `argocd/apps/` Application, no entry in `appset-services.yaml` or `appset-staging-kind.yaml`, and no image tag in `envs/*/values.yaml`, so nothing deploys them yet. The admin ingress is not limited to VPN/IP (ADR-0006 open risk).
- Hand-off code redaction in ingress logs: `envs/services/team-frontend.yaml` and `team-frontend-seller.yaml` carry the `server-snippet` that logs `/auth/handoff` with `code=REDACTED` (ingress `annotations`, rendered by `charts/service/templates/ingress.yaml`), but those baselines feed only the ApplicationSet; the local inline `argocd/apps/team-frontend.yaml` has no such annotation. `platform/ingress-nginx/values.yaml` (controller Helm values with the same `log_format`) is referenced by nothing in this repo; only `configmap.yaml` is applied.
- `platform-gitops` has no entry in the root `AGENTS.md` repo map, and no helm/kubeconform/ArgoCD diff check is wired.

## Links

Root `AGENTS.md` (rules); `deploy/README.md`; ADR-0006 (JWT issuer key) and ADR-0010 (zero-trust interim, NetworkPolicy) in `platform-core/docs/ADR/`.
