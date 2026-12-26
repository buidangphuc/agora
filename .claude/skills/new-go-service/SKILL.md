---
name: new-go-service
description: Scaffold a new Go gRPC service at contexts/<context>/<name> by copying contexts/audit/audit (ADR-0016 layout: app, config, rpc, domain package, store with migrations; auth, tracing and health from packages/go; codegen from `contracts`; one root Go module, ADR-0023). Use when adding a brand-new backend service. Covers the service code, the local stack and the GitOps settings file (chart values, image tag, Vault). Triggers also: "thêm service vào gitops", "scaffold gitops service".
disable-model-invocation: true
---

# Scaffold a new Go service

Create `contexts/<context>/<name>/`, a package tree of the root Go module (`go.mod`, ADR-0023), in the shape of
the existing ones (`contexts/audit/audit`, `contexts/ordering/order`). **Read `AGENTS.md` first** and obey §3
(service owns its DB; talks to others only via gRPC; contract lives in
`contracts`). This skill scaffolds the service code, the compose entry and the
GitOps settings file; run `proto-change` /
`contracts` for the contract.

## Inputs to confirm with the user
- **Is a new service justified?** Apply the decision rule in `AGENTS.md` §6 (ADR-0020)
  first. No named reason to split that outweighs the reasons to keep together → stop and
  add a package to a service of the same context. A justified split is recorded in a new ADR
  in `docs/adr/`.
- **context** — which context of `docs/architecture/CONTEXT_MAP.md` it belongs to, and
  which services it calls or is called by.
- **name** (e.g. `wishlist`) → the one id of the unit: directory, compose service, DNS name and chart name. Derived from it:
  database `wishlist_db`, address `UPSTREAM_WISHLIST_ADDR`, consumer groups `wishlist.<purpose>`, principal
  `service-wishlist`, image `agora-wishlist`.
- **gRPC port** — next free port after the highest one in use (see the port table in `AGENTS.md` §2; don't
  collide).
- **proto package** — `platform/<name>/v1` (must already exist or be added in
  `contracts` via the `proto-change` skill first).
- Does it **own a DB**? (→ `internal/store`, and its SQL in `contexts/<context>/migrations/<name>/`) and does it
  **emit Kafka events** or **consume** any? (ADR-0002 / §5).

## Steps → verify

> The seed is `contexts/audit/audit`: the smallest service with a database, in the ADR-0016 layout.
> The rules behind it are in ADR-0016 and `packages/go/README.md`.

1. **Copy the seed.** Copy its tracked files (`git ls-files contexts/audit/audit`) to `contexts/<context>/<name>/`, then:
   - Replace the import path `agora/contexts/audit/audit` with `agora/contexts/<context>/<name>`, and `audit` / `50066`
     with the new name and port (next free in `AGENTS.md` §2) in `.env.example`, `internal/app` and the layout test.
   - Add no `go.mod`, `buf.gen.yaml` or Dockerfile: the root module, `packages/go/gen` and `infra/docker/go.Dockerfile` serve every unit.
     Run `make proto`, then `go mod tidy` at the root if you added a dependency.
   - Empty `FEATURES.yaml` and rewrite `README.md`; both describe the audit service.
   → verify: `git grep --untracked -n "audit\|50066" -- contexts/<context>/<name>` returns nothing;
     `go vet ./contexts/<context>/<name>/... && go test ./contexts/<context>/<name>/...` green.

2. **Replace the audit RPCs with your contract.** Swap in your service's proto package
   `platform/<name>/v1` (add it in `contracts` first via the `proto-change`
   skill if it doesn't exist). Keep the layering: `internal/rpc` (wire adapter) →
   `internal/<domain>` (logic) → `internal/store` (Postgres). Never hand-edit `packages/go/gen`
   (the `guard-generated` hook blocks it).
   → verify: handlers implement the generated server; `make check UNIT=contexts/<context>/<name>` green.

3. **Scope-gate every RPC.** Each RPC that mutates or exposes protected data gets
   `auth.RequireScopes(...)` from `packages/go`. Its auth interceptor already
   resolves the forwarded principal — trust `x-principal-*`, never verify the JWT
   here (only the gateway does, `AGENTS.md` §4).
   → verify: `auth-scope-reviewer` subagent reports CLEAN.

4. **Own your DB (if any).** Put one initial migration (`golang-migrate`, an `.up.sql` and a `.down.sql`) in
   `contexts/<context>/migrations/<name>/`; the service never applies it. Keep `TestMigrationFolder` in `internal/store`.
   Without a database drop `internal/store`. Reach other
   services' data over gRPC via `internal/upstream/` clients — never their DB
   (§3 rule 3).
   → verify: migrations apply; no other service's connection string appears.

5. **Register in the stack.** Add the service to `infra/compose/services.yaml`
   (its port + env, and a build of `infra/docker/go.Dockerfile` with `UNIT`; no `container_name`). If it owns a DB, add the job
   `<name>-migrate` (copy `audit-migrate`: login `<name>_migrator`) and give the service the login `<name>_app`. Add the
   service to the port table in `AGENTS.md` §2.
   In `units.yaml`, add the unit: path under its context, runtime name, kind, port, db,
   cluster, risk tags, specs, and under `calls` every synchronous call it makes (and, in its
   callers, every call it receives) with the setting that carries the address. Add its database
   to the `SERVICES` line of `postgres-init`; update the tables in `CONTEXT_MAP.md` to match.
   Raise the floor: `e2e/.venv/bin/python tools/asdlc/units.py --update-floor`.
   → verify: `docker compose config -q` is valid;
     `e2e/.venv/bin/python tools/asdlc/units.py --check` and
     `e2e/.venv/bin/python tools/asdlc/repo_doctor.py` report no error.

6. **FEATURES.yaml + gateway route.** Add the capability to
   `contexts/<context>/<name>/FEATURES.yaml`; if browser-facing, add a route in `gateway`
   (gateway orchestrates + sets deadlines, holds no business logic — §3 rule 2).
   → verify: `contract-boundary-reviewer` subagent reports CLEAN.

7. **Tests.** Keep the app, config, layout and store tests and replace the RPC tests of
   `internal/rpc` with one per RPC of the new contract.
   → verify: `make check UNIT=contexts/<context>/<name>` green.

8. **Deploy it (GitOps).** One settings file; there is no new chart, because the ApplicationSets of the previews and of
   `dev` render `infra/gitops/chart` with it. Read
   `infra/gitops/services/search.yaml` and `infra/gitops/chart/values.yaml` (every knob) first, then write
   `infra/gitops/services/<name>.yaml`:

   ```yaml
   name: <name>
   containerPort: <port>
   service: {port: <port>}
   grpcPort: <port>
   resources:
     requests: {cpu: 50m, memory: 64Mi}
     limits: {cpu: 250m, memory: 256Mi}
   env: {GRPC_PORT: "<port>"}
   probes: {livenessService: liveness}
   migrate: {enabled: true, image: agora-<context>-migrations}
   secrets: {enabled: true, keys: [DATABASE_URL]}
   networkPolicy: {allowFrom: [<caller>]}
   ```

   - Leave out `ENV` and `KAFKA_BROKERS` (`global.env` of the env file), the image repository and every value equal to a code
     default. Omit a block the service does not use (`migrate` without a database, `secrets` without secrets).
   - HTTP only: `healthPath: /healthz` in place of `grpcPort` and `probes`; `ingress: {enabled: true, host: <host>, path: /}` only
     when it is reached from outside. A worker has no `service`, `grpcPort`, `healthPath` or `ingress`.
   - Autoscaling: `autoscaling: {enabled: true, minReplicas: 1, maxReplicas: 4, targetCPUUtilizationPercentage: 50}`; it needs a CPU request.
   - `secrets.keys` names every key the service reads from the Secret `<name>-env`. The migrate Job reads only `<name>-migrate`; `infra/cluster/env-secrets.sh`
     creates both. With a database, append `<name>` to `SERVICES` in
     `infra/gitops/platform/postgres/postgres.yaml`.
   - To run it in `dev`: `infra/gitops/envs/dev/services/<name>.yaml` with `secrets: {enabled: true}`; a key other than `DATABASE_URL` also
     goes into `infra/cluster/env-secrets.sh`. A new context needs a `ci.yaml` and an entry in both forms (`infra/cluster/README.md`).
   - Every caller is in `calls` of `units.yaml` and in `allowFrom`; a route of the gateway needs `UPSTREAM_<NAME>_ADDR` in
     `infra/gitops/services/gateway.yaml`. Set `cluster: chart` for the unit in `units.yaml`.
   → verify: `helm template <name> infra/gitops/chart -f infra/gitops/services/<name>.yaml -f infra/gitops/envs/e2e.yaml` renders;
     `e2e/.venv/bin/python -m pytest infra/gitops/tests -q` is green. After the merge the workflow `ci` builds it; then release it with `e2e/.venv/bin/python tools/devenv/deploy.py dev <context>`.

## Then
- If this service introduced/changed any proto, that change belongs in
  `contracts` — use the `proto-change` skill.
