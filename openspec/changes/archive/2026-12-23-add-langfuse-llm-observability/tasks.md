Two tracks run in parallel once group 1 is done. Their write sets are disjoint:
- **Code track:** groups 2–6, per repo.
- **e2e track:** group 7, platform-e2e only.

Heavy builds and stack runs go through `buildlock.sh`, one at a time.

## 1. Foundations (sequential, first)

- [x] 1.1 Pin the Langfuse server image version, the Helm chart version and the Python SDK version. Pick the newest
  stable v4 that has `/api/public/v2/evaluators`, evaluation rules and LLM connections with a custom base URL. Confirm
  the tool name and argument names the LLM-as-a-judge sends to the provider. Record the versions and the tool schema in
  design.md D4/D9. Verify: `docker run --rm <image> ... --version`, or the image label, shows the pinned version.
- [x] 1.2 Write `platform-core/docs/ADR/0019-langfuse-llm-observability.md` with the MLflow/Langfuse split, the judge
  exception and the no-raw-identifier rule. Verify: `platform-langfuse/tests/test_adr.py` passes.
- [x] 1.3 Scaffold `platform-langfuse/` as a uv project (`langfuse_setup` package, Python matching the repo's Python
  version, non-root alpine Dockerfile). Add `README.md` and `FEATURES.yaml` (owner of `llm-judge-evaluation`). Register
  the dir in `AGENTS.md`, `CODEOWNERS` and `metrics/baseline.json`. Verify: `uv run pytest` runs (empty green) and
  `repo-doctor` reports no missing registration.

## 2. Infra compose (platform-core)

- [x] 2.1 Add `langfuse-web` (host 127.0.0.1:3030), `langfuse-worker`, `postgres-langfuse`, `clickhouse` and
  `redis-langfuse` under profile `langfuse`, with pinned images, healthchecks in each image's own shell, non-root users,
  headless init env with dev constants, and a lowered worker poll interval. Verify: `test_infra_config.py::
  test_profile_off_by_default` and `::test_stores_are_dedicated` pass, and `local-compose-infra` pin/healthcheck tests stay
  green.
- [x] 2.2 Make `minio-init` create bucket `langfuse-events` idempotently. Verify: a second `minio-init` run exits 0.
- [x] 2.3 Measure the footprint: start only `--profile langfuse` and record idle `docker stats` total ≤ 4 GiB in the
  README. Verify: the number is recorded.

## 3. Mock judge provider (platform-e2e/fakes/llm_fake)

- [x] 3.1 Add tool-call replies (non-streaming and streaming) with the `judge_score` directive searched across the whole
  request, default 0.8, and 400 for an invalid value. Model `judge` honours `/_mode`. Verify:
  `fakes/llm_fake/tests/test_judge_reply.py` (default, out of range, no tools unchanged) passes, and the existing fake
  tests stay green.

## 4. Bootstrap and experiment (platform-langfuse)

- [x] 4.1 Write the four evaluator prompts in `evaluators/*.md`: data-tag wrapping, a 0..1 score and a reason, plus the
  no-context rule for `groundedness`. Write `datasets/chat-mock.jsonl` with 10–15 hand-written Vietnamese shopping
  questions and their expectations. Verify: a unit test loads every prompt and checks it has `{{input}}` and `{{output}}`
  and the ignore-instructions line.
- [x] 4.2 Implement `python -m langfuse_setup bootstrap`. It checks health, then reconciles the LLM connection
  `llm-fake` (model `judge`), the four evaluators, the four rules (tag `chat`, service `team-ai`, root generation, 100%) and
  the dataset upsert. It matches by name, updates only on a definition-hash diff, and never deletes. Verify:
  `test_bootstrap.py` passes against a recorded or fake API, including `test_unreachable_fails_without_secrets`.
- [x] 4.3 Implement `python -m langfuse_setup experiment --dataset --run-name`. It uses a gateway test buyer, streams
  each item with `X-Request-Id exp-<run>-<item>`, links traces to the run, waits ≤ 300 s for scores and prints a JSON
  summary. It refuses an existing run name before sending. Verify: `test_experiment.py` passes, including
  `test_duplicate_run_name_refused`.
- [x] 4.4 Add the `langfuse-bootstrap` service to the root `docker-compose.services.yaml` (profile `langfuse`, depends on
  `langfuse-web` healthy, uses the dev keys). Verify: `docker compose --profile langfuse run --rm langfuse-bootstrap` exits
  0 twice in a row on a fresh stack.

## 5. Pseudonymous user id (team-ai)

- [x] 5.1 Add the setting `LANGFUSE_USER_ID_HMAC_KEY`. Settings validation fails when Langfuse is enabled and the key is
  empty. Verify: `test_llm_langfuse.py::test_enabled_without_hmac_key_fails` passes.
- [x] 5.2 Make the tracker emit the HMAC-SHA256 hex of the principal id as the Langfuse user id, so no raw principal id
  appears in the trace metadata or tags. Verify: a unit test asserts the HMAC value and the absence of the raw id, and the
  existing tracker tests stay green.
- [x] 5.3 Add the HMAC key to `platform-e2e/compose/llm-fake-langfuse.override.yaml`. Verify: `ai/llm_tracing.feature`
  passes after the 7.2 update.
- [x] 5.4 Update the existing team-ai tests that enable Langfuse (`test_config.py`, `test_application_lifespan.py`) to set
  the HMAC key. Delete the stale `team-ai/ops/compose/langfuse.yaml` and `langfuse.env.example` and any reference to
  them. Point `team-ai/.env.example` at `http://localhost:3030` and add `LANGFUSE_USER_ID_HMAC_KEY=`. Verify: the team-ai
  unit suite is green and `grep -r ops/compose/langfuse team-ai` finds nothing.

## 6. GitOps (platform-gitops), written, then removed

- [x] 6.1 Add `platform/langfuse/kustomization.yaml` (pinned chart via `helmCharts`, `ingress.enabled=false`, all secrets
  as `existingSecret` refs), `externalsecret.yaml`, a bootstrap `Job` using a project key from Vault, and
  `argocd/apps/langfuse.yaml`. Verify: `tests/test_langfuse_manifests.py` (no ingress / ClusterIP only, no literal
  secrets, ArgoCD source path) passes with `kustomize build --enable-helm`.

- [x] 6.2 2026-12-23, owner decision "Langfuse in compose only": the requirement "Langfuse is deployable cluster-internal
  through gitops" with its three scenarios is dropped, and `platform-gitops/platform/langfuse`, `argocd/apps/langfuse.yaml` and
  `tests/test_langfuse_manifests.py` are deleted. The compose stack is unchanged.

## 7. e2e track (platform-e2e)

- [x] 7.1 Add `compose/langfuse-local.override.yaml`. It layers on `llm-fake.override.yaml` and points team-ai at
  `http://langfuse-web:3000` with the dev keys and the HMAC key. Document it in `compose/README.md`. Verify:
  `docker compose ... config` renders.
- [x] 7.2 Update `ai/llm_tracing.feature` and its steps. The trace contains the HMAC of the buyer id and not the raw id.
  Update team-ai `FEATURES.yaml` for the modified acceptance line. Verify: the scenario is green on the llm-fake overlay.
- [x] 7.3 Add `ai/llm_judge.feature` (`@langfuse @destructive`) with scenarios `langfuse_up`, `bootstrap_creates_judges`,
  `bootstrap_idempotent`, `chat_trace_judged`, `judge_score_steered`, `judge_failure_isolated`, `traces_need_project_key` and
  `experiment_run_scored`. Add the steps, which poll the Langfuse public API with a 120 s/300 s budget and apply and
  restore the overlay in setup and teardown. Add the matching `platform-langfuse/FEATURES.yaml` acceptance lines. Verify:
  red before groups 2–5 land. 2026-12-23: `eval-binary-judges` renamed four of these scenarios; their old names have a proof
  line in the spec and an entry in `platform-langfuse/FEATURES.yaml`.

## 8. Converge

- [x] 8.1 Run `make -C platform-e2e features-check` and `spec-check CHANGE=add-langfuse-llm-observability`. Run
  `llm_judge.feature` with `-m langfuse` on the stack (only langfuse profile, team-ai, llm-fake, gateway, identity) and
  check it is green.
- [x] 8.2 Check chat first-token p95 with Langfuse on vs off on the local stack (difference ≤ 50 ms) and record it in
  `platform-langfuse/README.md`.
- [x] 8.3 Run docs-sync: README port tables (3030), `AGENTS.md`, and the `platform-langfuse` README with a quickstart
  (up, bootstrap, chat, open UI, run experiment). Run `repo-doctor` clean.
