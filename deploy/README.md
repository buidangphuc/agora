# deploy/ — local GitOps CI/CD plane

Simulates the **deployment plane** (not AWS data services) so CI/CD is realistic and
runnable locally. GitOps: git is the source of truth; **ArgoCD pulls** and converges
the cluster. CI only builds images + bumps tags in `platform-gitops`.

## Map: local ↔ AWS
| Role | AWS | Local |
|---|---|---|
| Orchestrator | EKS | **kind** (`marketplace`) |
| Registry | ECR | **registry:2** `localhost:5001` |
| Edge / LB | ALB | **ingress-nginx** (host `*.localtest.me`) |
| CD engine | ArgoCD | **ArgoCD** (ns `argocd`) |
| Git host (desired state) | GitHub / CodeCommit | **Gitea** (`gitea.localtest.me`, repo `ci/platform-gitops`) |
| Data infra | RDS / MSK / OpenSearch / S3 | Postgres / Redpanda / OpenSearch / MinIO (in-cluster) |

## Bring it up
```bash
make -C deploy cluster-up     # kind + registry + ingress + argocd + gitea + app-of-apps
make -C deploy preview-cluster-up   # same plane, but only the e2e preview ApplicationSets (scripts/devenv/agora_env.py preview up)
make -C deploy images         # retag local images (agora-<name>:local or <name>:local) -> registry with a sha-<12> tag, bump gitops tags
make -C deploy gitops-push    # publish platform-gitops to LOCAL Gitea via scratch clone (never commits/pushes the agora repo); ArgoCD auto-syncs
make -C deploy status         # argocd apps + pods
make -C deploy argocd-ui      # ArgoCD UI (admin / printed password)
make -C deploy smoke          # platform-e2e against the cluster ingress
make -C deploy release-tag    # retag with the commit sha + bump the tags of envs/staging/values.yaml or envs/local.yaml (TAG=<sha> RELEASE_ENV=staging|local DRY_RUN=1)
make -C deploy status-staging # staging overlay on kind (ns marketplace-staging)
make -C deploy smoke-staging  # wait for the staging overlay to be Healthy, then platform-e2e smoke
make -C deploy cluster-down
```

## Layout
```
deploy/kind/        kind cluster + registry + ingress + argocd bootstrap
deploy/gitea/       Gitea git host + repo/token/app-of-apps bootstrap
deploy/argocd/      root app-of-apps Application
deploy/images/      images.sh: retag, push and tag bump; reads the image list from ../platform-gitops/envs/local.yaml
../platform-gitops/ desired-state repo (one Helm chart + services/ + envs/ + argocd/apps)
```

Vault is configured declaratively by the `vault-config` ArgoCD app
(`platform-gitops/platform/vault-config`, a PostSync Job); there is no manual
bootstrap script. To add a service, see `platform-gitops/README.md`.

## GitOps flow
`make -C deploy images` (push to the local registry) → `release-tag` (bump the tag in
`platform-gitops/envs/staging/values.yaml`) → `gitops-push` (local Gitea) → ArgoCD auto-sync →
cluster (+ PostSync e2e smoke)`. CI does not bump platform-gitops.
Never `kubectl apply`/`helm upgrade` by hand — change `platform-gitops` instead.
