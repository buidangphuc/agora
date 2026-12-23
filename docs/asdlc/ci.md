# CI gates (ASDLC v2)

Workflows live at the repo root (`.github/workflows/`); the old nested per-repo workflows were ported into `services-ci.yml` and removed.

## Jobs (`asdlc-gates.yml`, on `pull_request` and `workflow_dispatch`, `contents: read`)

| Job | What it runs | Blocks |
|---|---|---|
| specs | `scripts/asdlc/spec_job.sh` (also used by `ci_local.sh`): `openspec validate --strict`, `spec_lint.py`, `spec_sync.py` per changed `openspec/changes/<id>` — `--strict` only when every task in `tasks.md` is checked or the change is moved to `archive/` in the PR (spec-only PRs get a non-strict report); names not matching `^[a-z0-9][a-z0-9-]*$` are skipped with a warning (PR-controlled, never interpolated into `run:`); `cross_change_check.py` per changed `plans/*/slices.yaml` | yes |
| features | `make -C platform-e2e features-check` | yes |
| repo | locally first `units.py --check` (the unit map `units.yaml` against the tree, and the counts of units, manifests, features, compose services and codegen files against the floor `scripts/asdlc/floor.yaml`; in CI the `tests-asdlc` job proves the same through `test_units.py`), `repo_doctor.py` (includes the calls and the deployment facts of `units.yaml`, ADR-0020), `validate_plan.py` (each `plans/*/` with slices; task packets required only once `LOCK.md` is `status: approved`; widened write-set entries, as `- <path> (widened at build, ...)` or nested under a `widened (...):` header, count as paths; same-wave packets may share `platform-e2e/pyproject.toml` with a warning, and `--audit` then accepts only pytest marker additions there), `asdlc_config.py --check` (also fails when a routing glob matches no tracked file or a risk tag routes fewer files than the floor), `check_gates.py` | yes |
| proto | `buf lint`; `buf breaking` against the PR base | yes |
| tests-asdlc | pytest for `scripts/asdlc/tests`, `platform-e2e/scripts/tests`, guard-hook test, red_first test | yes |
| tdd | `red_first.sh --only go,python` (base = merge-base with PR base), `no_self_mock.py --base`. Installs deps first: `go mod download` per changed Go module, `uv export --frozen --all-extras --dev` for uv-managed dirs (`uv.lock`), else `pip install -r requirements.txt` / `-e .[dev]`, for changed Python test dirs (not `platform-e2e`); buf is installed so red_first can regenerate gitignored proto code (`buf generate`, nearest `buf.gen.yaml`) in its base and head worktrees, plus pinned `protoc-gen-go` / `protoc-gen-go-grpc` / `protoc-gen-connect-go`: red_first generates from a temp copy of `buf.gen.yaml` with remote BSR plugins rewritten to these local binaries (and `protoc-gen-es` / `protoc-gen-connect-es` from `<module>/node_modules/.bin` locally); remote plugins with no local binary (python/java/kotlin) are dropped with a note (`RED_FIRST_KEEP_REMOTE=1` keeps them), so unauthenticated BSR rate limits cannot fail it. A `buf generate` failure is reported as `FAIL: buf generate failed in <module>` for that module's tests, never as "red at head". A test changed only to follow a dependency bump is declared with a commit trailer `Red-First-Exempt: <glob> -- <reason>`: it skips the base run but must pass at head, and is reported EXEMPT. Python tests run with the module's `.venv/bin/python` (nearest `pyproject.toml` dir, else the repo's top-level dir, taken from the head checkout and used only if it imports pytest), else `REDFIRST_PYTHON`, else `python3`; `ci_local.sh` no longer forces one shared interpreter. **TypeScript tests are skipped in CI** (no `node_modules`; a notice is printed): run `scripts/asdlc/red_first.sh` locally for TS. Fails on uncommitted test/code changes (`--allow-dirty`) and on impl changes with no tests (`--allow-empty`); `metrics/**`, docs, plans and specs are not implementation | yes |
| security | gitleaks (`.gitleaksignore` fingerprints), trivy fs (HIGH/CRITICAL, ignore-unfixed; reviewed false positives in `.trivyignore.yaml`), semgrep | gitleaks, trivy yes; semgrep advisory (`continue-on-error`: rule pack not yet baselined on this polyrepo; promote once clean) |
| mutation | advisory (W5-4), only on manual dispatch or PR label `mutation`: mutmut (team-ai), gremlins (Go), Stryker (team-frontend); threshold 40%, score in job summary | never |
| go, python, web | only in `ci_local.sh`, and run by default there: the suites of the units of `units.yaml` that changed vs `BASE`, one after another. go: stubs, `gofmt -l`, `go vet`, `go test` (Docker needed), plus the Go SDK. python: the `services-ci.yml` commands in throwaway `uv` venvs. web: `npm ci` once, then proto, check and build per app and `fe-platform` | local only |
| security-review | `anthropics/claude-code-action` `/security-review`, only when secret `ANTHROPIC_API_KEY` exists | never |

`services-ci.yml`: team-ai (`team-ai-uv`: ruff, pyright, `check_env_example`, pytest with coverage, real-Redis rate-limit test against a redis service container, eval gate; `team-ai-core-only`: `uv sync --frozen --no-dev` + `import main`; the list mirrors `team-ai/docs/agents/project.md`), platform-recsys, platform-finetune, platform-forecast, platform-modelserve, py-modelregistry, with `paths:` filters.

## Run locally

- Default (no act): `scripts/asdlc/ci_local.sh [job...]` (jobs: specs features repo proto tests-asdlc tdd security go python web; all of them by default). Prints a PASS/FAIL/SKIP table; `BASE=<ref>` sets the PR base (default `origin/main`); an unknown ref fails with exit code 2. `UNITS="order search"` names the units of go, python and web (map key, final id or shared id; one that no selected job tests is a FAIL), `UNITS=all` takes every one; a job that selects no unit is a SKIP.
- Missing tools are SKIPped with a message. gitleaks/trivy/semgrep via official images: `ci_local.sh --docker-tools security`.
- Known limit (tdd): red_first runs base and head in temp worktrees with no compose stack, so tests that need Postgres, Redis or Kafka (Python fixtures or Go tests without testcontainers) can fail at head as well as base and show as "red at head". Run them against a dev env (`agora_env.py`) and record the result; a red-at-head verdict on such a test is not proof the change is wrong.
- act: `act -l` lists jobs; `act pull_request -j features --container-architecture linux/amd64`. Jobs needing `fetch-depth` history (tdd, proto, specs) are better run with `ci_local.sh`.

## Human approval points

- Pushing the workflows and marking the jobs as **required checks** in branch protection (repo settings) is a human step; nothing here is enforced until then.
- Merging a PR is the human approval; CI only gates it.

## Cannot run in CI

- Full-stack e2e (docker compose + Playwright against the running stack): run locally with `make -C platform-e2e` targets; CI only checks the manifests (`features-check`), not the scenarios.
- Live-cluster checks (kind/ArgoCD), and anything needing real secrets.
- `security-review` and Anthropic-backed engines need `ANTHROPIC_API_KEY`.
