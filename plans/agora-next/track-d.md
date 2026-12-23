# Track D: final design

Approved by the owner on 2026-12-23 ("change everything, full refactor by bounded context"). Every row of section 6 uses the recommended option. This file replaces section 5a of `plan.md`.

Tree reviewed: `next/integration` at b2380c96b, read-only. No image was built, no stack started, no test suite run. 

## 1. Verdict

**Track D is right in direction. As written, it moves most of the duplication instead of removing it.** Keep the goal and change the order: delete, make one source per fact, then move each unit once.

| Step | Verdict | Change |
|---|---|---|
| D1 unit map | **Keep, widen** | It must hold names, ports, database, cluster kind and risk tags, not only paths. Moving all units today leaves `repo_doctor` at rc=0, and `features --strict` valid with 28 automated features instead of 761. Risk tags for payment, identity, proto and prod also disappear while `asdlc_config --check` prints OK. |
| D2 move and rename | **Keep, restructure** | Four move PRs instead of about 14. Each unit gets its path, runtime name and Go import changed once, in the same PR but in separate commits. Drop D2.4 as its own pass. |
| D3 one Go module | **Keep, make mandatory, merge into D2** | A trial build passed and binaries did not grow. Done after D2, it would repair 85 Go build files and then delete them. Remove "D3 can be dropped". |
| D4 sharing into referral | **Keep** | It is more than "one migration and one route": also one erasure consumer, one DLQ, one database, about 49 outside files and an ADR. |
| D5 squash migrations | **Keep, do it before the move** | A schema diff alone is not enough. Seeds, roles, grants and the eval password marker must be compared too. |
| D6 Kafka outage | **Keep, do it before the move** | It is a live defect and needs no directory change. Fix it in the SDK, cut one last tag and bump all 16 services once. Today 15 are on v1.1.1 and only `order` is on v1.2.0. |
| Missing | **Add** | A deletion step, and a compose and GitOps cleanup step, both before any move. |

**Do NOT do these:**
- One compose file per unit, or `extends` fragments.
- A compose-to-Helm generator. It would carry `SEED_ADMIN_ENABLED` and the mock backends into manifests.
- `go.work`, or `replace` lines.
- One uv workspace for Python.
- A shared Python config or redis package.
- Renaming the `@fe-platform/*` npm scope (716 files, no gain).
- Finer Go build-dependency tracking before the pilot shows a need.
- Any compatibility layer.
- Any further service merge.

## 2. Final tree

```
apps/{buyer,seller,admin}
contexts/
  identity/{identity,verification}   catalog/{listing,search}
  ordering/order                     payment/payment
  growth/{promotion,referral}        community/engagement
  messaging/{chat,notification}      audit/audit
  ai/{ai,eval,recsys,modelserve,featurestore,finetune,langfuse-setup}
  analytics/{analytics,forecast}
edge/gateway
contracts/                  .proto, buf.yaml, one buf.gen.yaml for Go
packages/go/                former SDK + gen/ (gitignored, shared by all Go units)
packages/web/{contract,gateway-server,session,ui,tokens,config,checks,analytics,template}
packages/python/modelregistry
infra/{compose,docker,observability,gitops,cluster}
e2e/  docs/  openspec/  plans/  metrics/
tools/{asdlc,devenv,seed,gates}
units.yaml  compose.yaml  go.mod  go.sum  Makefile  package.json  package-lock.json
AGENTS.md  CLAUDE.md  README.md  asdlc.config.yaml  + root dotfiles
```

**Naming rule.** One id per unit is used for all of these:

| Item | Form |
|---|---|
| Compose service, DNS name, Kubernetes name | `<id>` |
| Database | `<id>_db` |
| Address variable | `UPSTREAM_<ID>_ADDR` |
| Consumer group | `<id>.<purpose>` |
| Erasure DLQ | `identity.events.<id>.dlq` |
| Service principal | `service-<id>` |
| Error domain | `<id>` |
| Image | `agora-<id>` |

- Use `agora-`, not `agora/`: today's cleanup regex has no slash, so `agora/x` would never be collected.
- `team-domain` becomes `listing`. `team-ai` stays `ai` and `team-analytics` stays `analytics`, because no proto, topic or address uses "assistant" or "warehouse".

### Old to new, all tracked top-level items

| Old | New |
|---|---|
| `team-frontend`, `-seller`, `-admin` | `apps/buyer`, `apps/seller`, `apps/admin` |
| `team-domain`, `team-search` | `contexts/catalog/{listing,search}` |
| `team-identity`, `team-verification` | `contexts/identity/…` |
| `team-order`; `team-payment`; `team-audit`; `team-engagement` | `contexts/{ordering/order, payment/payment, audit/audit, community/engagement}` |
| `team-chat`, `team-notification` | `contexts/messaging/…` |
| `team-promotion`, `team-referral` | `contexts/growth/…` |
| `team-sharing` | merged into `contexts/growth/referral` |
| `team-ai`, `team-eval` | `contexts/ai/{ai,eval}` |
| `platform-{recsys,modelserve,featurestore,finetune}` | `contexts/ai/…` |
| `platform-langfuse` | `contexts/ai/langfuse-setup` |
| `team-analytics`, `platform-forecast` | `contexts/analytics/{analytics,forecast}` |
| `team-gateway` | `edge/gateway` |
| `platform-e2e` | `e2e/` |
| `platform-core/packages/{proto,go-sdk,py-modelregistry}` | `contracts/`, `packages/go/`, `packages/python/modelregistry` |
| `platform-core/infra` | `infra/compose` (compose file, `postgres-init`) and `infra/observability` |
| `platform-core/docs` | `docs/adr`, `docs/architecture`. **Delete** ROADMAP and INFRASTRUCTURE_ARCHITECTURE; merge AGENT_GUIDE into AGENTS.md |
| `platform-core/docs/contexts.yaml` | `units.yaml` |
| `platform-core/tools` | `seed-marketplace.sh`, `seed_full_marketplace.py` and tests to `tools/seed`. **Delete** the rest after one last grep |
| `platform-core/templates`, `make`, `Makefile`, `.githooks`, `README.md`, `.gitignore` | **deleted**; the `new-go-service` skill copies `audit` instead |
| `platform-core/FEATURES.yaml` | `contracts/FEATURES.yaml`, whole. Do not split it now |
| `platform-gitops` | `infra/gitops`. Its runbooks go to `docs/runbooks`; its scaffold skill merges into `new-go-service` |
| `deploy` | `infra/cluster`. **Delete** `docs/` and `services.map`; merge the two image scripts |
| `fe-platform/packages/*` | `packages/web/*` |
| `fe-platform` config files, `scripts`, `templates/app` | `packages/web/` root, `packages/web/scripts`, `packages/web/template` |
| `fe-platform/docs` | `docs/frontend`, with ADRs renumbered `FE-0001` to `FE-0010` |
| `fe-platform/{examples,infra}`, `.changeset`, release scripts | **deleted** (decision 3) |
| `scripts` | `tools/asdlc`, `tools/devenv`; `rollback.sh` to `infra/cluster` |
| `gates` | `tools/gates` |
| `docs` | stays. Replace the 16 generated runbooks and their generator with one per-unit runbook |
| `docker-compose.yaml`, `docker-compose.services.yaml` | `compose.yaml`, `infra/compose/services.yaml` |
| `.dockerignore` | `contexts/ai/recsys/Dockerfile.dockerignore`, with its two pinned tests |
| `.github` | **deleted** (decision 4) |
| `sonar-project.properties` | **deleted** |
| `openspec` | stays; `platform-finetune/openspec` folds into it |
| `plans`, `metrics` | stay as history |
| `package.json`, `package-lock.json`, `asdlc.config.yaml`, `.claude`, `.mcp.json`, `.env.example`, `.gitignore`, `.gitleaks.toml`, `.trivyignore.yaml`, `AGENTS.md`, `CLAUDE.md`, `README.md`, `CODEOWNERS` | stay at root, paths rewritten |
| `.gitleaksignore` | stays, and is **not** rewritten: its entries are commit fingerprints |

## 3. Single source of truth

| Concern | The one place | Copies today | How the rest follows |
|---|---|---|---|
| Unit name, path, port, DB, cluster kind, calls, risk | `units.yaml` | About ten hand-kept deploy lists that already disagree, plus agent docs | Tools read it; remaining lists are checked against it |
| Go dependency versions | root `go.mod` | 16 service modules (23,534 lines of `go.mod` and `go.sum`), plus the SDK's own | Deleted |
| Go build recipe | `infra/docker/go.Dockerfile` | 16 Dockerfiles, 338 lines | 15 deleted; `analytics` keeps its own (CGO, DuckDB) |
| Go codegen | `contracts/buf.gen.yaml` | 21 files, 565 lines; 223 generated files, 54 distinct | Deleted; one shared package |
| Lint, test, build commands | root `Makefile`, `UNIT=` | 16 Makefiles | Deleted |
| Config defaults | service code | 104 of 259 Go compose entries; 64 of 138 Go Helm entries | Deleted from both, except `UPSTREAM_*` and the gateway's observability URLs |
| Local env | `infra/compose/services.yaml` | 14 migrate blocks (155 lines), `ENV=local` x32 | YAML anchors |
| Cluster settings per unit | `infra/gitops/services/<id>.yaml` | 16 inline Applications (1,025 lines), 367 of 368 values identical | Deleted; one ApplicationSet |
| Compose and Helm agreement | neither generates the other | Required keys missing for 6 services | One test: each required or compose key is in Helm, Vault or a short local-only list |
| Topics and retention | `infra/compose/topics.txt` | 43 in compose, 27 in GitOps | Compose mounts it; one test compares the GitOps job |
| Database list | `units.yaml` | Three lists, with `listing` against `team_domain` | Checked |
| Risk routing | `risk:` in `units.yaml`, plus patterns in `asdlc.config.yaml` | A second list in `decide.py` | Delete `DEFAULT_ROUTES`; compare matched **files**, not rule counts |
| Schema | one initial migration per service, in `internal/store/migrations` | 167 up migrations in two locations | D5 |
| Local gate | `tools/asdlc/ci_local.sh` | 6 unused workflows (681 lines); no Go suite in any gate | Add Go, Python and web jobs, then delete the workflows |
| Run commands | `docs/agents/project.md` | 12 files document a compose command that fails | READMEs link to it |
| Browser analytics, consent, auth form helpers | `packages/web/{analytics,session}` | About 1,400 source and 4,900 test lines, buyer against seller | One web PR after the move |
| Python versions | each project's `uv.lock` | Also `requirements.txt` in most | Separate PR; not needed for the move |

## 4. Local run and Kubernetes

### Local

```
compose.yaml                       name: agora; includes the two files below
infra/compose/infra.yaml           postgres, redis, redpanda, opensearch, qdrant, minio, flipt, mlflow
                                   profiles: observability, langfuse
infra/compose/services.yaml        every unit, migrate job and batch job; anchors on top
infra/compose/{topics.txt,postgres-init/}
e2e/compose/standing.yaml          always-on e2e settings; agora_env default
e2e/compose/<scenario>.yaml        only what one scenario applies or what conflicts
tools/devenv/agora_env.py          the only wrapper; main = project `agora`, features = their id
```

- `docker compose up -d --build` must work alone. Today port 3001 is published by both Grafana and the seller app, and the `platform-e2e` test runner starts by default.
- Move Grafana to 3003. Delete the runner service and RabbitMQ. Add a lint for duplicate host ports.
- Delete the nine leftover per-unit, e2e and Triton compose files. The Verdaccio one goes with npm publishing.
- No `container_name`. Remove each one when its unit is renamed, not earlier, so addresses are rewritten once.

### Kubernetes

Deferred, so keep it small and call it unverified.

```
infra/gitops/                      exactly what is published to Gitea
  apps/services.yaml               one ApplicationSet; git generator over services/*.yaml, so no list
  apps/<infra>.yaml  preview/  platform/  tests/
  chart/                           the one chart
  services/<id>.yaml               one file per unit
  envs/{local,e2e}.yaml            registry, image tags, global.env, policy on/off
  envs/staging/                    kind canary for gateway and buyer only
infra/cluster/                     kind, gitea, argocd bootstrap, one image script
```

- The preview ApplicationSets already use the git files generator, so the mechanism is not new.
- Recreate the kind cluster after the rename; never sync a rename in place.

### Example: `referral`

I ran this shape in the scratchpad: `docker compose config` with include, anchors and an overlay returned rc=0, and `helm template` gave the same six resource kinds as today.

```yaml
# units.yaml
referral:
  path: contexts/growth/referral      # the context is read from the path
  kind: go
  port: 50062
  db: true
  cluster: chart                      # chart | manifest | none
  risk: []
  calls: {}
```
```yaml
# infra/compose/services.yaml
x-go-env: &go-env {ENV: local, KAFKA_BROKERS: "redpanda:9092", GRPC_REFLECTION_ENABLED: "true"}
x-migrate: &migrate
  restart: "no"
  command: ["migrate", "up"]
  depends_on: {postgres: {condition: service_healthy}}
services:
  referral-migrate:
    <<: *migrate
    image: agora-referral:local
    environment: &referral-env
      <<: *go-env
      DATABASE_URL: postgres://referral_svc:referral_pass@postgres:5432/referral_db?sslmode=disable
  referral:
    image: agora-referral:local
    build: {context: ., dockerfile: infra/docker/go.Dockerfile, args: {UNIT: contexts/growth/referral}}
    restart: on-failure:5
    depends_on:
      referral-migrate: {condition: service_completed_successfully}
      redpanda-init: {condition: service_completed_successfully}
    environment: {<<: *referral-env, GRPC_PORT: 50062}
```
```yaml
# infra/gitops/services/referral.yaml
name: referral
containerPort: 50062
service: {port: 50062}
grpcPort: 50062
resources: {requests: {cpu: 50m, memory: 64Mi}, limits: {cpu: 250m, memory: 256Mi}}
env: {GRPC_PORT: "50062"}
probes: {livenessService: liveness}
migrate: {enabled: true}
secrets: {enabled: true}
networkPolicy: {allowFrom: [gateway]}
```
```dockerfile
# infra/docker/go.Dockerfile   (NOT built yet; the pilot proves it)
FROM golang:1.26 AS build
WORKDIR /src
COPY . .
ARG UNIT
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./$UNIT/cmd/...
FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/ /
USER nonroot:nonroot
ENTRYPOINT ["/server"]
```

- `gateway` must rename `cmd/gateway` to `cmd/server` for this entrypoint.
- `global.env` needs **two** chart edits, `_container.tpl` and `migrate-job.yaml`. With only the first, the migrate job rendered an empty `ENV` in my trial.
- A Go unit then holds only `cmd/`, `internal/`, `.env.example`, `FEATURES.yaml` and `README.md`, plus `tests/` where it has one.

## 5. Order

One PR open at a time, except step 0, which is owner work.

| # | Step | Size | Verify | Stop if |
|---|---|---|---|---|
| 0 | **Clear the way.** Merge tracks A to C. Archive the 16 finished OpenSpec changes and settle the 10 with open tasks. Take feature envs down with the old code | M | No open change; no feature env | An eval change is undecided |
| 1 | **Delete and correct.** Items marked deleted above, except those needed until steps 6 to 9. Fix wrong agent docs. Default `BASE` to `origin/main` and fail on an unknown base | M | All gates; grep for each deleted name | Something still uses a deleted item |
| 2 | **Unit map (D1).** `units.yaml`, one loader, tools read names and paths, a floor file of expected counts, auth-routing gaps fixed, Go, Python and web jobs in `ci_local.sh` | L | Red test: move and rename one unit in a scratch tree; counts and matched risk files stay equal, a missing unit fails | Any count drops without an error |
| 3 | **One config source.** 3a compose cleanup, 3b GitOps cleanup, as two PRs | M+M | 3a: `docker compose config` before and after differs only by the intended deletions, then smoke e2e. 3b: `helm template` equal except listed keys | An unexplained diff |
| 4 | **D6 and the last SDK tag.** Fix, tag, bump all 16 | M | Red test: broker stops between handling and commit; the service stays up and commits later. 16 unit suites | The v1.2.0 jump breaks a service |
| 5 | **D4 and D5.** Merge sharing; one initial migration per service | L | Old and new database: schema with privileges, plus seeded rows, are equal | Any difference in grants or seeds |
| 6 | **Pilot.** Root `go.mod`, `packages/go`, shared generated package, `go.Dockerfile`; move and rename `audit`, then `order` | L | Image size; cold build, one-line rebuild and SDK-edit rebuild, each against today; order e2e | The one-line rebuild is clearly slower with cache mounts |
| 7 | **Remaining Go units, `edge/gateway`, `contracts/`** | L | Zero-hit grep for old names, floor counts, all Go suites and images, smoke e2e | Same |
| 8 | **Apps, `packages/web`, Python units** | L | Web checks and builds, Python suites, smoke per app | Same |
| 9 | **`infra/`, `e2e/`, `docs/`, `tools/`.** Remove dead alias code in `agora_env`; one full e2e; remove old `team-*:local` images; rebuild the code index | M | Zero-hit grep for `team-`, `platform-*` and `fe-platform/` paths outside history; full e2e green | Full e2e red |

After that, as separate PRs: shared web analytics, and Python lock cleanup.

Rules for steps 6 to 9:
- Path and runtime name are separate commits, so a failure can be located.
- Leave the `tdd` job out of move PRs, or use the existing `Red-First-Exempt` trailer.
- `agora_env` must treat `go.mod`, `go.sum`, `packages/go`, `contracts` and `go.Dockerfile` as inputs of every Go image. Otherwise e2e runs on stale images.
- The contracts PR needs the old path on the base side of `buf breaking`.
- `outbox.UpgradeSQL` can only be deleted after step 7.

## 6. Owner decisions

| # | Question | Recommendation |
|---|---|---|
| 1 | `contexts/<context>/<unit>` (approved) or flat `services/<unit>`? | **Keep contexts.** Flat has one real advantage: re-assigning a unit never changes its path. Coupling is the same either way. Read the context from the path so it is stated once. This stays cheap to change until step 6 |
| 2 | The 10 OpenSpec changes with open tasks, 6 of them eval work now parked | Finish the four with one open task. Drop or finish the other six before step 6; do not carry them through the rename |
| 3 | Drop npm publishing (ADR-0004, part of ADR-0009)? | **Yes.** No outside consumer found in the tree |
| 4 | Delete `.github/workflows`? | **Yes**, after step 2 puts their jobs in the local gate |
| 5 | Delete prod overlays, the real-cluster ApplicationSet and the per-service staging files? | **Yes.** 25 of 34 only set `ENV`. Keep the kind canary, because the release skill uses it. The deploy-runtime spec must change first |
| 6 | Langfuse in the cluster? | **No**, compose only. This changes the open `add-langfuse` proposal |
| 7 | Remove RabbitMQ and the rule "background jobs go to RabbitMQ"? | **Yes.** No service has a client. Amend ADR-0002 to Kafka only |
| 8 | RAG on or off in the default e2e stack? | **Off**, as `agora_env` does today. The e2e README says the opposite and must be corrected |
| 9 | One last pushed SDK tag for step 4? | **Yes** |

New ADRs needed: one that supersedes ADR-0018 and amends 0016, 0020 and 0021, and one for the sharing merge.

## 7. Weak points in this proposal

- **Docker build time is unmeasured.** The single Dockerfile depends on cache mounts working well on this laptop. Step 6 exists to find out, and stopping there leaves two units in a different layout until you decide.
- **More work before the first move.** Steps 1 to 5 delay the visible result. In return, much less is moved and tested repeatedly.
- **Larger move PRs.** They mix path, name and import causes. Separate commits help but do not remove the risk.
- **An SDK or root `go.mod` edit rebuilds every Go image, one after another.** I accept that; it is the price of one version everywhere.
- **Compose and Helm stay two files.** I chose a check over a generator. After removing defaults, `ENV` and the broker address, about 49 of 138 Go Helm entries remain, 35 of them `UPSTREAM_*`; the matching is approximate.
- **The Kubernetes design is not proven.** I rendered one service only. By reading, six Go services lack required settings in the cluster today; step 3b should list them, but only a real cluster run proves the fix.
- **Topic auto-creation is disputed.** Go clients request it, but a comment in the compose file says it is unreliable. Keep creating topics explicitly.
- **`contexts/ai/ai`, `payment/payment` and `audit/audit` read badly.** That is the cost of decision 1 plus one name per unit.
- **`standing.yaml` is unproven** until one full e2e run passes with it.
