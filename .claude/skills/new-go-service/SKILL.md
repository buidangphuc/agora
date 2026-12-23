---
name: new-go-service
description: Scaffold a new Go gRPC service at contexts/<context>/<name> by copying contexts/audit/audit (ADR-0016 layout: app, config, rpc, domain package, store with migrations; auth, tracing and health from packages/go; codegen from the platform-core contract; one root Go module, ADR-0023). Use when adding a brand-new backend service. Pairs with the gitops-scaffold-service skill (Helm/ArgoCD infra) — this does the service code.
disable-model-invocation: true
---

# Scaffold a new Go service

Create `contexts/<context>/<name>/`, a package tree of the root Go module (`go.mod`, ADR-0023), in the shape of
the existing ones (`contexts/audit/audit`, `contexts/ordering/order`). **Read `AGENTS.md` first** and obey §3
(service owns its DB; talks to others only via gRPC; contract lives in
platform-core). This skill scaffolds the **service code**; run
`gitops-scaffold-service` for the Helm/ArgoCD infra, and `proto-change` /
platform-core for the contract.

## Inputs to confirm with the user
- **Is a new service justified?** Apply the decision rule in `AGENTS.md` §6 (ADR-0020)
  first. No named reason to split that outweighs the reasons to keep together → stop and
  add a package to a service of the same context. A justified split is recorded in a new ADR
  in `platform-core/docs/ADR/`.
- **context** — which context of `platform-core/docs/CONTEXT_MAP.md` it belongs to, and
  which services it calls or is called by.
- **name** (e.g. `wishlist`) → the one id of the unit: directory, compose service, DNS name and chart name. Derived from it:
  database `wishlist_db`, address `UPSTREAM_WISHLIST_ADDR`, consumer groups `wishlist.<purpose>`, principal
  `service-wishlist`, image `agora-wishlist`.
- **gRPC port** — next free port after the highest one in use (see the port table in `AGENTS.md` §2; don't
  collide).
- **proto package** — `platform/<name>/v1` (must already exist or be added in
  platform-core via the `proto-change` skill first).
- Does it **own a DB**? (→ `internal/store` with its `migrations/`) and does it
  **emit Kafka events** or **consume** any? (ADR-0002 / §5).

## Steps → verify

> The seed is `contexts/audit/audit`: the smallest service with a database, in the ADR-0016 layout.
> The rules behind it are in ADR-0016 and `packages/go/README.md`.

1. **Copy the seed.** Copy its tracked files (`git ls-files contexts/audit/audit`) to `contexts/<context>/<name>/`, then:
   - Replace the import path `agora/contexts/audit/audit` with `agora/contexts/<context>/<name>`, and `audit` / `50066`
     with the new name and port (next free in `AGENTS.md` §2) in `.env.example`, `internal/app` and the layout test.
   - Add no `go.mod`, `buf.gen.yaml` or Dockerfile: the root module, `packages/go/gen` and `infra/docker/go.Dockerfile` serve every unit.
     Run `make proto UNIT=contexts/<context>/<name>`, then `go mod tidy` at the root if you added a dependency.
   - Empty `FEATURES.yaml` and rewrite `README.md`; both describe the audit service.
   → verify: `git grep --untracked -n "audit\|50066" -- contexts/<context>/<name>` returns nothing;
     `go vet ./contexts/<context>/<name>/... && go test ./contexts/<context>/<name>/...` green.

2. **Replace the audit RPCs with your contract.** Swap in your service's proto package
   `platform/<name>/v1` (add it in platform-core first via the `proto-change`
   skill if it doesn't exist). Keep the layering: `internal/rpc` (wire adapter) →
   `internal/<domain>` (logic) → `internal/store` (Postgres). Never hand-edit `packages/go/gen`
   (the `guard-generated` hook blocks it).
   → verify: handlers implement the generated server; `make check UNIT=contexts/<context>/<name>` green.

3. **Scope-gate every RPC.** Each RPC that mutates or exposes protected data gets
   `auth.RequireScopes(...)` from `packages/go`. Its auth interceptor already
   resolves the forwarded principal — trust `x-principal-*`, never verify the JWT
   here (only the gateway does, `AGENTS.md` §4).
   → verify: `auth-scope-reviewer` subagent reports CLEAN.

4. **Own your DB (if any).** Replace `internal/store/migrations/` with one initial migration
   (`golang-migrate`); without a database drop `internal/store` and the `migrate up` branch. Reach other
   services' data over gRPC via `internal/upstream/` clients — never their DB
   (§3 rule 3).
   → verify: migrations apply; no other service's connection string appears.

5. **Register in the stack.** Add the service to `docker-compose.services.yaml`
   (its port + env, its DB if it owns one, and a build of `infra/docker/go.Dockerfile` with `UNIT`; no `container_name`) and to the port table in `AGENTS.md` §2.
   In `units.yaml`, add the unit: path under its context, runtime name, kind, port, db,
   cluster, risk tags, specs, and under `calls` every synchronous call it makes (and, in its
   callers, every call it receives) with the setting that carries the address. Add its database
   to the `SERVICES` line of `postgres-init`; update the tables in `CONTEXT_MAP.md` to match.
   Raise the floor: `platform-e2e/.venv/bin/python scripts/units.py --update-floor`.
   → verify: `docker compose config -q` is valid;
     `platform-e2e/.venv/bin/python scripts/units.py --check` and
     `platform-e2e/.venv/bin/python scripts/repo_doctor.py` report no error.

6. **FEATURES.yaml + gateway route.** Add the capability to
   `contexts/<context>/<name>/FEATURES.yaml`; if browser-facing, add a route in `team-gateway`
   (gateway orchestrates + sets deadlines, holds no business logic — §3 rule 2).
   → verify: `contract-boundary-reviewer` subagent reports CLEAN.

7. **Tests.** Keep the app, config, layout and store tests and replace the RPC tests of
   `internal/rpc` with one per RPC of the new contract.
   → verify: `make check UNIT=contexts/<context>/<name>` green.

## Then
- Run `gitops-scaffold-service` to add the Helm sub-chart + ArgoCD wiring.
- If this service introduced/changed any proto, that change belongs in
  platform-core — use the `proto-change` skill.
