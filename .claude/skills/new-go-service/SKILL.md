---
name: new-go-service
description: Scaffold a new Go gRPC service at contexts/<context>/<name> by copying contexts/audit/audit (ADR-0016 layout: app, config, rpc, domain package, store with migrations; auth, tracing and health from packages/go; codegen from `contracts`; one root Go module, ADR-0023). Use when adding a brand-new backend service. Covers the service code, the local stack and the GitOps settings of both environments, the CI file and the forms. Triggers also: "thêm service vào gitops", "scaffold gitops service".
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
- **Is a new service justified?** Apply the decision rule in `AGENTS.md` §6 (ADR-0020, amended by
  ADR-0026: responsibility is a reason when a named person answers for the data, it has its own rate of change and an identifier
  of its own; name each cut transaction and what a user can still do while the service is down) first. No named reason to split that outweighs the reasons to keep together → stop and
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

   **Events (if any).** Add `<name>.events` and every dead-letter topic (also `identity.events.<name>.dlq` for `UserErased`) in
   both `infra/compose/topics.txt` and `infra/gitops/platform/infra/redpanda.yaml` (dead letters in the 7-day loop, and the
   producer and consumer comment). Consumer groups are `<name>.<purpose>`. A unit that consumes a contract event goes into
   `consumedOverKafka` in `contracts/event_types_contract_test.go`. A unit with an outbox exports telemetry (the three OTEL
   settings in compose) and names its outbox table in `docs/runbooks/alerts.md`; new tables go into `DATA_ARCHITECTURE.md`.
   → verify: `go test ./contracts/...`; `infra/gitops/tests/test_config_agreement.py` is green.

5. **Register in the stack.** Add the service to `infra/compose/services.yaml`
   (its port + env, and a build of `infra/docker/go.Dockerfile` with `UNIT`; no `container_name`). If it owns a DB, add the job
   `<name>-migrate` (copy `audit-migrate`: login `<name>_migrator`) and give the service the login `<name>_app`. Add the
   service to the port table in `AGENTS.md` §2.
   In `units.yaml`, add the unit: path under its context, runtime name, kind, port, db,
   cluster, risk tags, specs, and under `calls` every synchronous call it makes (and, in its
   callers, every call it receives) with the setting that carries the address. Add its database
   to the `SERVICES` line of `postgres-init`; update the tables in `CONTEXT_MAP.md` to match.
   A new context also gets an entry under `contexts` of `units.yaml`, and a row and the context count in the root
   `README.md`, `CONTEXT_MAP.md` and `AGENTS.md`. Add the proto package to `contracts/README.md`.
   Raise the floor: `e2e/.venv/bin/python tools/asdlc/units.py --update-floor`.
   An existing compose volume does not run `postgres-init` again (it runs on an empty data folder only), so run
   `infra/compose/postgres-init/10-create-service-databases.sh` by hand in the running `postgres` container.
   **Object storage (if any).** A new bucket goes into `minio-init` of `infra/compose/infra.yaml` and into
   `infra/gitops/platform/infra/minio.yaml`. A public bucket allows `s3:GetObject` only (`anonymous set-json`, not
   `set download`, which also allows listing); extend `tools/asdlc/tests/test_compose_minio_init.py` and
   `test_the_image_buckets_allow_only_reads`. A `STORAGE_PUBLIC_ENDPOINT` that each environment sets itself is named in
   `infra/gitops/tests/local-only-keys.yaml`.
   → verify: `docker compose config -q` is valid;
     `e2e/.venv/bin/python tools/asdlc/units.py --check` and
     `e2e/.venv/bin/python tools/asdlc/repo_doctor.py` report no error.

6. **FEATURES.yaml + gateway route.** Add the capability to
   `contexts/<context>/<name>/FEATURES.yaml`; if browser-facing, add a route in `gateway`
   (gateway orchestrates + sets deadlines, holds no business logic — §3 rule 2). The gateway also needs the config field and
   `Validate` entry, `upstreamAddrs`, the client, the forwarder, handler and reflection list, the cockpit roster row and
   `testdata/cockpit.golden.json`, and for read RPCs the list `readRPCs` of `internal/edge/write_once_test.go` (money and stock
   writes: `moneyAndStockWrites`). The upstreams that the gateway tests expect come from `units.yaml`.
   The apps generate the contract from the list in `packages/web/contract/buf.gen.yaml`; add the package there. A procedure
   that visitors may call needs its scope in `PUBLIC_SCOPES` (config default, `edge/gateway/README.md` and
   `docs/architecture/SECURITY_AND_RELIABILITY.md`).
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
   - Every caller is in `calls` of `units.yaml` and in `allowFrom`; a route of the gateway needs `UPSTREAM_<NAME>_ADDR` in
     `infra/gitops/services/gateway.yaml`. Set `cluster: chart` for the unit in `units.yaml`.
   → verify: `helm template <name> infra/gitops/chart -f infra/gitops/services/<name>.yaml -f infra/gitops/envs/e2e.yaml` renders;
     `e2e/.venv/bin/python -m pytest infra/gitops/tests -q` is green.

9. **Run it in `dev` and `staging`.** Both run every service of the chart, so a service in only one place is a red gate.
   (g) = `infra/gitops/tests`, job `repo`; the others are in `tools/asdlc/tests`, job `tests-asdlc`.

   | Needed | Enforced by |
   |---|---|
   | The unit in `units.yaml`, with `cluster: chart` | `units.py --check`, `repo_doctor.py` (`repo`) |
   | `infra/gitops/services/<name>.yaml` (step 8) | `test_every_go_unit_is_deployed_or_named_as_left_out` (g), `repo_doctor.py` |
   | `<name>` in both `SERVICES` lists, with a database | `repo_doctor.py`; `test_database_services_equal_the_postgres_seed` (g) |
   | `infra/gitops/envs/dev/services/<name>.yaml` and the same file in `staging`, with `secrets: {enabled: true}` when it has keys | `test_staging_is_strict_and_has_no_mock_data` (g): both lists equal the chart services |
   | A value for each setting that the code requires, also those of the strict mode in `staging` | `test_every_environment_has_the_settings_its_services_require` (g); `deploy.py` refuses the release |
   | Public addresses are the https hosts of the environment | `test_public_hosts_belong_to_the_environment_and_use_https` (g) |
   | A new kind of secret key in `GENERATED` of `infra/cluster/env-secrets.sh` | `test_the_secrets_of_dev_are_generated_once` (g); `deploy.py` stops and names the key |
   | Short windows of `e2e/compose/standing.yaml` also in the `staging` file | `test_staging_has_the_limits_and_windows_of_the_e2e` (g) |
   | New context: `contexts/<context>/ci.yaml` with `manual` for `dev` and `staging` | `tools/devenv/pipeline.py check` (`repo`) |
   | New context: its name in the options of `.gitea/workflows/{ci,deploy,rollback}.yaml` | `test_a_merge_starts_the_ci`, `test_a_form_offers_exactly_the_contexts_of_the_environment` (both name the missing one) |
   | `FEATURES.yaml` with an entry per scenario; `services` of existing entries name the unit where they check it | `features.py --strict` for the entries; the right `services`: `feature-reviewer` |
   | A store that no environment has yet: in `stores.yaml` of both, with a claim, a probe and a memory limit | `test_the_stores_of_dev_exist`, `test_every_store_has_one_writer_a_ready_probe_and_a_memory_limit` (g) |
   | Memory of two more pods fits in the Docker VM | nothing: measure it (`infra/cluster/README.md` "Staging") |

   Some tests of `tools/asdlc/tests` name units (`CALLERS` of `test_unit_names.py`, the unknown context of `test_deploy.py`).

   → verify: `tools/asdlc/ci_local.sh features repo tests-asdlc` is green. The first release is `platform`, then in one call `audit`,
     `identity`, the new service, `edge` and the contexts it changes (`deploy.py staging audit identity shop edge admin`). A new service and `edge`
     always go to `staging` in one call: the e2e scenarios of the service run through the gateway. After the merge the workflow `ci` builds the service; release it with the skill
     `release`: first `dev`, then `staging`. Its first promotion that is red is removed, because there is nothing to go back to.

## Then
- If this service introduced/changed any proto, that change belongs in
  `contracts` — use the `proto-change` skill.
