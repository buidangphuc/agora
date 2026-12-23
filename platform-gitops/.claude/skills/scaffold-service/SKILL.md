---
name: scaffold-service
description: >-
  Scaffold a new service into the platform-gitops repo (ArgoCD + the generic
  charts/service Helm chart). Use when adding GitOps/deployment for a new
  marketplace service on the local kind stack — it generates services/<svc>.yaml,
  registers the image tag in envs/local.yaml, and (when the service needs
  secrets) appends it to the Vault SERVICES list. Handles http / grpc / worker
  variants and optional ingress. Triggers: "thêm service vào gitops", "tạo chart
  cho service mới", "scaffold gitops service", "new service chart", "deploy service
  mới lên kind", "đăng ký service với argocd/vault".
---

# Scaffold a platform-gitops service

This repo deploys via **ArgoCD + one generic Helm chart** (`charts/service`). A new
service is NOT a new chart and NOT a new Application: the ApplicationSet `argocd/apps/appset-services.yaml`
renders `charts/service` for every file in `services/`. Adding a service = **3 small edits**, which this skill generates.

## 1. Gather inputs

Ask the user for anything not given (infer sensible defaults; confirm the name):

| Input | Meaning | Default |
|---|---|---|
| `name` | service name, e.g. `team-ai` (also the k8s Service + Vault role) | required |
| `kind` | `http` (has an HTTP port + optional ingress) / `grpc` (gRPC port) / `worker` (no inbound port) | `http` |
| `containerPort` | the port the container listens on (e.g. `50060` gRPC, `8000` http) | `8080` |
| `grpcPort` | extra gRPC port when the service also serves gRPC alongside http (optional) | none |
| `ingress` | expose via nginx ingress? host, e.g. `marketplace.localtest.me` | off |
| `secrets` | needs Vault secrets (DB creds, config)? | on for stateful, off for mock/stateless |
| `jwtShared` | pull the RS256 signing key (`JWT_PRIVATE_KEY` + `JWT_KID`) from `svc/shared/jwt` — identity only (ADR-0006) | off |
| `env` | inline literal env vars (map) | `{}` |

Read `services/team-search.yaml` (a clean reference) and `charts/service/values.yaml`
(the full knob surface) before generating, so the output matches current conventions.

## 2. Generate `services/<name>.yaml`

Include a block only when relevant (omit `grpcPort`, `ingress`, `networkPolicy` if unused). Leave out `ENV` and
`KAFKA_BROKERS` (`global.env` of the env file), the image repository (registry + name) and every value equal to the
code default; `tests/test_config_agreement.py` fails on them.

```yaml
name: <name>
containerPort: <containerPort>
service:
  port: <containerPort>
grpcPort: <grpcPort>
healthPath: /healthz
resources:
  requests: { cpu: 50m, memory: 64Mi }
  limits: { cpu: 250m, memory: 256Mi }
env:
  <KEY>: "<value>"
probes:
  livenessService: liveness
migrate:
  enabled: <database>
secrets:
  enabled: <secrets>
  jwtShared: <jwtShared>
networkPolicy:
  allowFrom: [<caller>]
ingress:
  enabled: true
  host: <ingressHost>
  path: /
```

### Autoscaling (optional)

To make a service scale under load, add `resources` (HPA needs a CPU **request**) and an
`autoscaling` block. Requires metrics-server in the cluster. When enabled, the Deployment
drops its static `replicas` and the HPA owns the count.

```yaml
resources:
  requests: { cpu: 100m, memory: 128Mi }
  limits:   { cpu: 500m, memory: 512Mi }
autoscaling:
  enabled: true
  minReplicas: 1
  maxReplicas: 4
  targetCPUUtilizationPercentage: 50
  # targetMemoryUtilizationPercentage: 70   # optional
  # behavior: { scaleDown: { stabilizationWindowSeconds: 60 } }  # faster scale-down
```

Verify after deploy: `kubectl -n <ns> get hpa <name>` (TARGETS shows `cpu: X%/50%`).

Variant rules:
- **worker**: omit `service`, `grpcPort`, `healthPath`, `ingress` (no inbound). Keep `env`, `secrets`.
- **grpc**: set `grpcPort` = the gRPC port; `containerPort`/`service.port` may be the HTTP/health port (e.g. team-ai: containerPort 8000, grpcPort 50060). If gRPC-only, set both to the gRPC port and drop `healthPath`.
- **http**: set `healthPath: /healthz`; add `ingress` only if externally reachable.
- `healthPath` and `grpcPort` + `livenessService` are alternatives; team-ai is the only service with both ports.

## 3. Register the image tag — `envs/local.yaml`

Add the service under `images:` so `charts/service` resolves its tag:

```yaml
images:
  ...
  <name>: local
```

## 4. Register with Vault (only if `secrets.enabled: true`)

Append `<name>` to the space-separated `SERVICES` string in
`platform/vault-config/vault-config.yaml` (the ConfigMap, ~line 30). The seed Job then
creates `svc/<name>/config`, a read policy, and a k8s auth role named `<name>`. If the
service needs config keys beyond the defaults, note them for the user to add to the
`vault kv put "svc/${svc}/config" ...` block.

Skip this step entirely for `secrets.enabled: false` services (mock/stateless) — they
don't get an ExternalSecret.

## 5. Validate

Render the chart to catch errors before ArgoCD sees them:

```bash
helm template <name> charts/service -f envs/local.yaml -f services/<name>.yaml | head -40
```

If `kubeconform` is available, pipe through it (`| kubeconform -strict -summary`).
Every synchronous caller is in `calls` of `platform-core/docs/contexts.yaml` and in `networkPolicy.allowFrom` of the called
service. The env file switches the policies on or off. Then run `python -m pytest platform-gitops/tests -q` from the repo root.

## 6. Ship it

`make -C deploy images` pushes the image and writes its tag, `make -C deploy gitops-push` publishes to the local Gitea,
ArgoCD syncs. Then `kubectl -n marketplace rollout status deploy/<name>`.

## Reference facts (this repo)

- Gateway upstreams: to route the gateway to a new backend, also add
  `UPSTREAM_<X>_ADDR: "<name>:<port>"` to `services/team-gateway.yaml` env.
- Service DNS inside the cluster: `<name>.<namespace>.svc` (short `<name>` within the same ns).
- Ingress hosts in use: `marketplace.localtest.me` (frontend), `api.localtest.me` (gateway).
- The chart's full knob surface is `charts/service/values.yaml` — never invent keys; use those.
