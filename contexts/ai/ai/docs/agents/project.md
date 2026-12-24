# Project facts for agents

ai: the AI service of the agora platform. Redis and recommendations are mandatory; gRPC, the rate limit, quota and taxonomy persistence are always on. Four switches remain: `CHAT_BACKEND`, `RAG_ENABLED`, `AI_USE_SCOPE_REQUIRED`, `DOCS_ENABLED`.

## Feedback loops
<!-- read by: diagnosing-bugs, tdd -->
- Unit/integration: `uv run --all-extras pytest -q` (offline: fakeredis, memory recommendations and RAG seams, `GRPC_PORT=0`)
- Eval gate: `uv run --env-file .env.example --all-extras python -m scripts.run_eval --min-score 0.8`
- Real-infra tests are env-gated. Fakes hid real bugs (stream trimming, `XDEL`), so adapter/lifecycle changes also run these:
  - `REAL_REDIS_URL=redis://localhost:6379/15 uv run --all-extras pytest -q -p tests.plugins.real_redis tests/unit/modules/test_rate_limit.py tests/unit/modules/test_quota.py` (the plugin turns every `FakeRedis` into a client on that database; point it at other fakeredis-based test files for the recommendation, session or taxonomy stores)

## Checks
<!-- read by: pre-commit-ci. Mirror CI exactly. -->
- Source: `check_python` of `tools/asdlc/ci_local.sh` (run `UNITS=ai tools/asdlc/ci_local.sh python`)
- `uv sync --frozen --dev --all-extras`
- `uv run --all-extras python -m scripts.gen_proto` (generates the git-ignored gRPC stubs; run before pyright/pytest)
- `uv run ruff format --check app tests scripts`
- `uv run ruff check app tests scripts`
- `uv run --all-extras pyright --project pyproject.toml`
- `uv run --all-extras python -m scripts.check_env_example` (`.env.example` matches Settings)
- `uv run --all-extras pytest -q --cov=app --cov-report=term-missing --cov-fail-under=80`
- `uv run --env-file .env.example --all-extras python -m scripts.run_eval --min-score 0.8`
- `uv run --no-dev --env-file .env.example python -c "import main; print('ok')"` (in a throwaway Python 3.12 venv filled by `uv sync --frozen --no-dev`; the stubs come from the `gen_proto` step above)
- `REAL_REDIS_URL=redis://localhost:6379/15 uv run --all-extras pytest -q -p tests.plugins.real_redis tests/unit/modules/test_rate_limit.py tests/unit/modules/test_quota.py` (without `REAL_REDIS_URL` the script starts a throwaway Redis container, and skips these tests when docker is missing)
- Local only (not in CI): `SKIP=commitizen uv run pre-commit run --all-files --hook-stage pre-commit`

## Tracker
<!-- read by: to-tickets -->
- None: agora has no tracker. Changes are planned as OpenSpec changes under `../../../openspec/changes/` (archived to `openspec/changes/archive/`, specs in `../../../openspec/specs/`).

## Docs
<!-- read by: domain-modeling, research -->
- Architecture: `docs/agents/architecture.md` (read before touching bootstrap/platform/business/transport boundaries or adding a feature)
- AI: `docs/agents/ai-engineering.md` (LLM/prompt/RAG/eval/completions)
- ADRs: `docs/adr/`
- Usage: `docs/usage.md`

## Hot paths
<!-- read by: everyone. Things that look alike but must not be confused. -->
- `app.state.resources` is the deliberate controller seam: views and servicers read services there.
- `app/core/telemetry.py` (no OTel import) vs `app/core/telemetry_otel.py` (optional extra).
- `.env.example` is checked against Settings by `scripts/check_env_example.py`.
- `app/transport/grpc/_pb/` is generated from `contracts` by `scripts/gen_proto.py` and git-ignored; regenerate it after pulling proto changes.
- `serve_grpc` (`app/bootstrap/grpc.py`) is not a `BootstrapAddon`: it starts after the services are composed and stops before resources close.
- Env keys that Settings no longer has (old gitops feature flags) are ignored when they come from the OS environment, and fail validation in a `.env` file.
