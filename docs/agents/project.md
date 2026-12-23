# Project facts for agents

## Feedback loops
<!-- read by: diagnosing-bugs, tdd -->
- **Go service unit**: `(cd <unit> && go test ./...)` — fastest red/green. `packages/go`, every Go unit (`contexts/<context>/<unit>`, `edge/gateway`) and the tests of `contracts` are packages of the one root module (`go.mod`, ADR-0023) and share the stubs in `packages/go/gen`, which `make proto` writes for the whole contract (offline: replace the `remote:` plugins by local ones, as `scripts/asdlc/ci_local.sh go` does).
- **Frontend unit**: `(cd <app> && npx vitest run <file>)` for `apps/buyer` (:3000), `apps/seller` (:3001) or `apps/admin` (:3002) — colocated `*.test.ts(x)`; run `npm ci` once at the repo root (one npm workspace, ADR `docs/frontend/adr/FE-0009-one-npm-workspace.md`) and `npm run proto` once, in any app (it generates `packages/web/contract` for all three; also in every fresh worktree). Iterate with `npx vitest run <paths>` + `npx tsc --noEmit`, then one `npm run check` and `npm run build` per touched app.
- **web**: `npm ci` at the repo root, then `(cd packages/web && npm run check)`; after a `tokens`/`ui` change run `npm run catalog`. The apps use the packages from source, so also run `npm run check` in all three. In a `packages/web` script never use `npm run --workspaces`: it includes `packages/web` itself and recurses without end; name packages with `-w`.
- **featurestore**: `(cd contexts/ai/featurestore && uv run --frozen --all-extras --python 3.12 pytest -q)`.
- **recsys**: `make -C contexts/ai/recsys install compile lint check-env test-host` (`.venv` from `uv.lock`, Python 3.11 as the image; modelregistry comes from `packages/python/modelregistry`) — CI uses Python 3.10; Spark tests (`make test`, `make eval`) need Java 17 on `PATH`.
- **modelregistry**: `cd packages/python/modelregistry && uv run --frozen --all-extras --python 3.10 pytest -q` — offline, local MLflow file store; CI also runs `ruff check .` and `mypy src` (py3.10).
- **finetune**: `cd contexts/ai/finetune && uv sync --frozen --python 3.11 --extra dev --extra cpu && make test` — CPU, no GPU, no dataset download.
- **Feature env (e2e of one change or initiative)**: `PY=platform-e2e/.venv/bin/python; $PY scripts/devenv/agora_env.py up <id> --slices plans/<id>/slices.yaml --src <worktree>` then `$PY scripts/devenv/agora_env.py e2e <id> <.feature paths>` — its own compose project `<id>` (own infra, images `:<id>`, host ports +30000 on 127.0.0.1) next to main; `up` builds every service whose build dir differs from the worktree's merge-base with `origin/main` (committed, uncommitted and untracked files; shared inputs come from `inputs:` in `units.yaml`: a change to the proto source, the Go SDK, a root `go.mod`/`go.sum`, `infra/docker/go.Dockerfile` or its `.dockerignore` rebuilds every Go image; the proto source also rebuilds the three apps and `ai`) plus the `--slices` owners and `--services`, one build per image; every env runs `platform-e2e/compose/standing.yaml` (short timers, RAG off, the LLM and embedding fakes), so an env with `ai` also needs the `llm-fake` image: name it in `--services` once; `--overlay` adds to the overlays recorded for the env instead of replacing them; `--with a,b` is repeatable; with `--slices`, `recsys` + `mlflow` (and their init/migrate deps) join the run set when a slice is owned by `recsys`, or its id or the `platform-e2e/tests/e2e/...` paths in its OpenSpec change match `*rgp*`/`*recsys*`/`*recommend*` (`slice_extras` in `agora_env.py`); every started service's `<name>-init` job (e.g. `minio-init` for `mlflow`) joins the run set; a `localhost`/`127.0.0.1:<port>` value in compose env or a known code default pulls in the service that publishes that port (e.g. `listing` `STORAGE_ENDPOINT` pulls in `minio`); `e2e` takes test paths relative to `platform-e2e/` or to the repo root; `--slices`/`--services` resolve against the `--src` tree; the env override points `localhost:<main port>` values (compose env and known code defaults such as `listing` `STORAGE_ENDPOINT`/`STORAGE_PUBLIC_BASE_URL`) at the env's host ports and sets `RPK_BROKERS=127.0.0.1:9092` on redpanda; when `recsys` is in the env, the first `up` posts consented, clustered view/click/add_to_cart events through the env gateway (6 clusters x 40 listings, far above recsys `TOP_N=50`; 120 visitors with 8 items each, one new item per round with a pause between rounds so the `leave-last-new-item-v1` holdout has test events; published listings first, padded to 240 with stable synthetic ids) so a later featurestore + recsys run (rgp teardown) passes the structural gate, then waits up to `--seed-wait` seconds (default 420, 0 skips) for the analytics Parquet export (every 300 s) to hold the seed (`wait-seed <id>` waits again later); `e2e-env`/`e2e` export the env's ports and container names for every harness knob with a mainx default (KYC_*, AUE_REDIS_PORT, VERIFICATION/FLIPT/SELLER/ORDER containers, ...); `plan` shows what it builds and runs, `down <id>` removes containers, volumes and images (including `platform-e2e:<id>`).
- **Main env (full e2e)**: `$PY scripts/devenv/agora_env.py promote` rebuilds only services changed on `origin/main` since the last promote (compose project `mainx`, images `:local`, source exported to `~/.cache/agora-env/main-src`), then `$PY scripts/devenv/agora_env.py e2e main --all`.
- **Preview env (pre-merge CI/CD stand-in)**: `$PY scripts/devenv/agora_env.py preview up <id> --slices plans/<id>/slices.yaml --src <worktree> [--ui]` then `preview e2e <id> [paths]` (default `-m smoke`) — ArgoCD on kind (`make -C infra/cluster preview-cluster-up`, created on demand) deploys namespace `e2e-<id>` from `infra/gitops/preview/appset-e2e.yaml` with the prod chart; the initiative file lives only in local Gitea (`envs/e2e/initiatives/<id>/`); `preview down <id>` prunes it.
- **Frontend e2e base URLs**: buyer `BASE_URL` (:3000), seller `SELLER_BASE_URL` (:3001), admin `ADMIN_BASE_URL` (:3002); page objects pick the app (`app = "seller"`, `base_url_setting = "admin_base_url"`).
- **Spec↔e2e for a change**: `platform-e2e/.venv/bin/python platform-e2e/scripts/spec_sync.py <change> [--strict]` — uncovered scenarios and tasks/FEATURES/.feature cross-check.

## Checks
<!-- read by: pre-commit-ci. Mirror CI exactly. -->
- Source: `.github/workflows/asdlc-gates.yml`, `.github/workflows/services-ci.yml`, `docs/asdlc/ci.md` (last read: 2026-10-12; services-ci re-read 2026-10-14)
- `scripts/asdlc/ci_local.sh [specs features repo proto tests-asdlc tdd security go python web]` — runs every asdlc-gates job and the unit suites locally; `BASE=<ref>` (default `origin/main`; an unknown ref exits 2), `ALLOW_DIRTY=1` for tdd with an untracked worktree, `--docker-tools` for gitleaks/trivy/semgrep.
  - specs: `scripts/asdlc/spec_job.sh <merge-base>` (openspec validate --strict, spec_lint, spec_sync, cross_change_check) — lint
  - features: `make -C platform-e2e features-check` (every `FEATURES.yaml` of `units.yaml`; fails under the counts of `scripts/asdlc/floor.yaml`) — lint
  - repo: `units.py --check`, `repo_doctor.py`, `validate_plan.py plans/<id>`, `asdlc_config.py --check` (also fails when a routing glob matches no tracked file or a risk tag routes fewer files than the floor), `check_gates.py` — lint
  - proto: `buf lint` + `buf breaking` vs base in `contracts` — lint
  - tests-asdlc: pytest `scripts/asdlc/tests platform-e2e/scripts/tests platform-core/tools/tests infra/observability/tests` (the dashboard tests start Postgres and Grafana containers), `.claude/hooks/tests/test_guard_tests.sh`, `scripts/asdlc/tests/test_red_first.sh` — test
  - tdd: `red_first.sh --only go,python --base <merge-base>`, `no_self_mock.py --base origin/<base>` — test (needs `Red-First-Exempt:` trailer for guard tests green at base)
  - security: gitleaks, trivy fs (HIGH/CRITICAL), semgrep (advisory) — security
  - go, python, web: the suites of the units that changed vs `BASE`, taken from `units.yaml`, one unit after another; `UNITS="order search"` names units (map key, final id or shared id; a named unit that no selected job tests is a FAIL), `UNITS=all` runs every one; a job that selects no unit is a SKIP. go: stubs, `gofmt -l`, `go vet`, `go test -p 2` with `GO_SDK_REQUIRE_DOCKER=1` (Docker needed), plus the Go SDK; set `OPENSEARCH_TEST_URL` to a throwaway OpenSearch for the `search` index tests, which are skipped without it. python: the services-ci commands below in throwaway `uv` venvs (set `REAL_REDIS_URL` for the ai Redis tests; recsys `eval` needs Java 17). web: `npm ci` once, then proto, check and build per app and `packages/web`; `--docker-tools` also builds the app images — test
- Unit map: `units.yaml` is the only list of units (path, runtime name, port, database, cluster kind, risk, calls, specs); read it with `scripts/units.py` (Python) or `scripts/unit_path.sh <id>` (shell), never by globbing directories or matching name prefixes. After adding units, features or routed files, raise the floor with `scripts/units.py --update-floor`; lower it only for a deliberate deletion, in the same commit.
- services-ci (path-filtered):
  - ai: `uv sync --frozen --dev --all-extras && uv run --all-extras python -m scripts.gen_proto && uv run --all-extras pytest -q && uv run --all-extras python -m scripts.run_eval --min-score 0.8` — test
  - recsys (py3.10): `uv sync --frozen --all-extras && make compile lint check-env test-host eval` — lint/test
  - modelserve (py3.12): `make install lint test` — lint/test
  - modelregistry (py3.10): `uv sync --frozen --all-extras`, then `uv run --no-sync` with `ruff check .`, `mypy src`, `pytest -q` — lint/types/test
  - finetune (py3.11): `uv sync --frozen --extra dev --extra cpu && uv run --no-sync pytest tests -q` — test
  - forecast (py3.12): `uv sync --frozen --extra dev && uv run --no-sync pytest tests -q` — test
  - Path filter also covers `contexts/ai/finetune/**`, `contexts/analytics/forecast/**` and `packages/python/modelregistry/**`.
- Frontend apps (path-filtered, one workflow each: `.github/workflows/buyer-ci.yml`, `seller-ci.yml`, `admin-ci.yml`): `npm ci --ignore-scripts` at the repo root, then `npm run proto && npm run check && npm run build` in the app (`check` = biome + tsc + `fe-checks tokens` + `fe-checks boundaries` from `@fe-platform/checks` + vitest), plus `docker build -f <app>/Dockerfile .` from the repo root — lint/test/build
- packages/web (`.github/workflows/web-ci.yml`): `npm ci` at the repo root, then `npm run check && npm run build -w @fe-platform/app` in `packages/web/` (`check` includes the workspace, app CSS and React patch guards in `packages/web/scripts/*.test.mjs`) — lint/test
- platform-gitops (no CI job): `python3 -m unittest discover -s infra/gitops/tests` (needs `yq` and PyYAML) — test
- Every Python project declares dependencies only in `pyproject.toml` and pins them in `uv.lock`; after a change run `uv lock` in the project. Images, CI and Make targets install with `uv sync --frozen`.
- Local-only (no CI job; run for touched repos): Go `go vet ./... && go test ./...`.
- Cannot run in CI: full-stack e2e, live-cluster checks, anything needing secrets (`ANTHROPIC_API_KEY`).

## Tracker
<!-- read by: to-tickets -->
- System: local-only — work items are OpenSpec changes (`openspec/changes/<id>/tasks.md`) grouped by initiatives (`plans/<id>/`); PRs on GitHub `buidangphuc/agora`.

## Docs
<!-- read by: domain-modeling, research -->
- Glossary: N/A (none yet) | ADRs: `platform-core/docs/ADR/` | Architecture: `platform-core/docs/` | Process: `docs/asdlc/ASDLC-v2.md`, `docs/asdlc/ci.md` | Runbooks: `docs/runbooks/` | Specs: `openspec/specs/`

## Hot paths
<!-- read by: everyone. Things that look alike but must not be confused. -->
- `.github/workflows/` at repo root is the only live CI; there are no nested per-repo workflows.
- Two compose stacks: main (`mainx`, built only from `origin/main` by `agora_env.py promote`) and one feature env per change/initiative (project = its id). Build worktree code into a feature env, never into `:local` — a stale image gives a wrong-reason red.
- A change worktree (`../agora-<change>/`) lacks gitignored artifacts (stubs, node_modules, `platform-e2e/.venv` symlink — never commit it); red_first temp worktrees report false "red at head" for stub-dependent tests.
- `plans/`: initiatives (ASDLC) plus `plans/mlops/` (older free-form plan). ASDLC process docs: `docs/asdlc/`.
- Two ADR series: `platform-core/docs/ADR/` (ADR-NNNN) and `docs/frontend/adr/` (FE-NNNN, the web apps and packages).
- Frontend FEATURES ownership: entries routed under `/seller` or `/sell` live in `apps/seller/FEATURES.yaml`, under `/admin` in `apps/admin/FEATURES.yaml`, the rest in `apps/buyer/FEATURES.yaml`; `features.py` reads the `FEATURES.yaml` of every unit of `units.yaml` and fails on one outside it.
- `order_facts` is the only revenue source; never sum money from `tracking_events` or GA4.
- The recsys image builds from the monorepo root (`docker build -f contexts/ai/recsys/Dockerfile .`; compose `context: .`) so it can copy modelregistry; building from `contexts/ai/recsys/` fails.
- The three frontend images also build from the monorepo root, each with its own `<app>/Dockerfile.dockerignore` allow-list, as recsys has; there is no root `.dockerignore`. They copy `packages/web/contract/src/generated`, so run `npm run proto` first.
- Images of the Go units build from the monorepo root with `infra/docker/go.Dockerfile` and `UNIT=<unit directory>`; its context is the allow-list `infra/docker/go.Dockerfile.dockerignore`, so a new Go directory outside `packages/go`, `contexts/` and `edge/` needs a line there. `analytics` has its own Dockerfile and allow-list in its directory, because DuckDB needs CGO. They copy `packages/go/gen`, so run `make proto` first. The images set no `GRPC_PORT`; compose and the chart do.
- The finetune image builds from `contexts/ai/finetune/` and gets modelregistry only through the compose `additional_contexts` entry `modelregistry`; a plain `docker build` still succeeds but has no registry library, and `python main.py run` fails closed on import.
- `.proto` files live only in `contracts` (ADR-0021). The ai image gets them through the compose `additional_contexts` entry `contract`; a plain `docker build contexts/ai/ai` fails, use `make -C contexts/ai/ai docker-build`.
- MLflow stores metric names with `@` encoded as `_at_` (`ndcg@10` → `ndcg_at_10`); modelregistry decodes on read, so callers use `@` and never put `_at_` in a metric name.

## Cleanup
<!-- read by: dev-cleanup -->
- `IMAGE_RE='team-[a-z-]+|platform-[a-z-]+|agora-[a-z-]+|tei-fake'`
- `KEEP_TAG_RE='^local$'` (main env images; feature env images are tagged with the env id)
- Feature envs: `platform-e2e/.venv/bin/python scripts/devenv/agora_env.py ls` / `down <id>`; `gc --apply` drops unused agora images with a non-`local`, non-live tag and build cache older than 72h.
- Docker volumes are stack data: never removed by cleanup.
