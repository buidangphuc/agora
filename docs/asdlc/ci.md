# The gate (ASDLC v2)

`tools/asdlc/ci_local.sh [job...]` runs every check on this machine. There is no hosted CI: run it before a PR and paste its
summary there. Nothing else forces it. It prints one PASS, FAIL or SKIP line per job and fails when a job fails; a SKIP does not fail, so read the reason.
The rules of every phase and what enforces them: [README.md, section 2a](README.md#2a-rules-by-phase).

```bash
BASE=origin/main tools/asdlc/ci_local.sh                     # all default jobs, against the PR base
tools/asdlc/ci_local.sh repo tests-asdlc                      # some jobs
UNITS="order search" tools/asdlc/ci_local.sh go               # some units (map key, final id or shared id); UNITS=all for every one
tools/asdlc/ci_local.sh --docker-tools security web           # gitleaks, trivy, semgrep from images; also build the web and finetune images
```

`BASE` defaults to `origin/main`; an unknown ref exits with 2. `ALLOW_DIRTY=1` lets `tdd` ignore uncommitted changes.

## Jobs

| Job | What it runs | Fails the gate |
|---|---|---|
| specs | `spec_job.sh`: `openspec validate --strict`, `spec_lint.py`, `spec_sync.py` per changed `openspec/changes/<id>` (`--strict` only when every task is checked or the change moved to `archive/`; a spec-only change gets a report); names not matching `^[a-z0-9][a-z0-9-]*$` are skipped with a warning; `cross_change_check.py` per changed `plans/*/slices.yaml` | yes |
| features | `make -C e2e features-check` (`features.py --strict`): valid manifests, every `covered_by` and named test exists, a test module runs every scenario, every scenario outside `@ops` has an `automated` entry, every app entry with `covered_by` names a backend besides `gateway` or sets `no_backend`, every line of `e2e/not-on-the-cluster.yaml` names a real scenario and a reason. It prints the number of scenarios per release | yes |
| repo | `units.py --check` (`units.yaml` against the tree, and the counts of units, manifests, features, compose services and codegen files against `tools/asdlc/floor.yaml`); `repo_doctor.py` (calls and deployment facts of `units.yaml`, ADR-0020); `spec_proofs.py` (every main spec of `openspec/specs` has a Purpose, and every test, scenario and file of a VERIFIED BY line exists at the place given, see below); `sql_check.py` (the SQL of new migrations, see below); `validate_plan.py` per changed `plans/*/` with slices (packets are required once `LOCK.md` is `status: approved`; packets of one wave may share the e2e `pyproject.toml` with a warning, and `--audit` then accepts only pytest marker additions there); `asdlc_config.py --check` (also fails when a routing glob matches no tracked file or a risk tag routes fewer files than the floor); `tools/devenv/pipeline.py check` (every context that runs in an environment has a valid `ci.yaml`, and no context uses code of another one); the manifest tests of `infra/gitops/tests` (need `yq`, `helm`, `kubectl`) | yes |
| proto | `buf lint`; `buf breaking` against the base | yes |
| tests-asdlc | pytest for `tools/asdlc/tests` (also `deploy.py`, the CI, the e2e of a promotion and the forms in `.gitea/workflows`), `tools/seed/tests`, the e2e scripts and `infra/observability/tests` (Docker; `promtool`; the Playwright Chromium build, `make -C e2e install`); the guard-hook test; the red_first test | yes |
| tdd | `red_first.sh` and `no_self_mock.py` against the base, see below | yes |
| security | gitleaks (`.gitleaksignore` fingerprints), trivy fs (HIGH and CRITICAL, unfixed ignored, reviewed false positives in `.trivyignore.yaml`), semgrep | gitleaks and trivy yes; semgrep is advisory until its rule pack has a clean baseline |
| go | per changed Go unit: stubs, `gofmt -l`, `go vet`, `go test -race` (a data race that a test runs into fails the job) with real containers and 20 minutes per package; also the shared Go packages, and the tests of `contracts` when it changes (they generate the other languages with the remote BSR plugins, so they need network). A changed `.go` or `.py` file under `contexts` or `edge`, tests excepted, runs only the root package of the `contracts` tests, which scans that code for refusal reasons and event types. `OPENSEARCH_TEST_URL` enables the search index tests | yes |
| python | per changed Python unit, in throwaway `uv` environments from its `uv.lock`: lint, types, tests, eval gates, and for `ai` the Redis tests against a throwaway container (or `REAL_REDIS_URL`) and a start on the core dependencies only. recsys `test-host` and `eval` need Java 17, and the erasure tests of `ai` and recsys start throwaway containers; `--docker-tools` also builds the finetune image | yes |
| web | `npm ci` once, then proto, check and build per changed app and for `packages/web`; `--docker-tools` also builds the app images | yes |
| mutation | not a default job. mutmut (ai), gremlins (Go), Stryker (buyer) on the changed files; read the scores | never |
| security-review | not a default job. `claude -p "/security-review"` | never |

A change to docs only selects no unit for `go`, `python` and `web`: `README.md`, `AGENTS.md`, `CLAUDE.md`, `CHANGELOG.md` and the `.md` files
under a `docs/` directory. `FEATURES.yaml` counts as docs too: the job `features` checks it. Any other `.md` counts as code, because some are read at run time (`apps/buyer/content/legal`,
`contexts/ai/langfuse-setup/evaluators`). The unit tests that check a README, and the seller test that looks for a removed text in every
`.yaml` of the app (`removedText.test.ts`), then run with the next code change of the unit, or with `UNITS="<unit>"`. `deploy.py` uses the same rule: such a change releases nothing.

A job that selects no unit is a SKIP; a unit named in `UNITS` that no selected job tests is a FAIL; a missing `buf`, `claude`, or both `gitleaks` and `trivy`
(without `--docker-tools`) is a SKIP with a message; without `uv` the python job is a FAIL.

## The CI after a merge

The workflow `ci` in the local Gitea runs on `main`, not on a PR. For each context with changed code it runs this script with the jobs `go`, `python` and `web` for the changed services,
builds their images and keeps the green build. It does not run `specs`, `features`, `repo`, `proto`, `tests-asdlc`, `tdd` or `security`: what they check is checked only here, before the merge. It deploys nothing. Details: `infra/cluster/README.md` "Builds"; the way to `dev` and `staging`: [release.md](release.md).

## Spec proofs

`spec_proofs.py` reads the VERIFIED BY lines of the main specs, so a PR that renames, moves or deletes a test changes the proof line in
the same PR. Read the body of the test that you name: it must prove the scenario. When the behaviour is gone, remove the scenario with
an OpenSpec change. A requirement that an open change modifies or removes is printed as pending and does not fail, because the archive
replaces it.

- `spec_proofs.py --unnamed` lists the lines that name no test (a command, a manual check). They do not fail; an empty line does.
- `spec_proofs.py --specs openspec/changes/<id>/specs` checks the proof lines of a change before its archive.
- A `describe`, `Feature` or `Rule` name may stand in front of a title, but the rest must be a real test or scenario. A title that is only
  a variable (`it.each(...)("%s")`) proves nothing by itself: name a string of its table. A quoted text of several words after a
  directory, or after the words test, scenario or e2e, is a proof too and must exist.
- It proves that the name exists, not that the test is right: that stays with the reviewer.

## Migration SQL

`sql_check.py --base <merge-base>` reads `contexts/<context>/migrations/<unit>/*.sql`, also uncommitted files.

- A file that the base does not hold at the same path is new and is checked in full, up and down. It is refused when it changes rights (`GRANT`, `REVOKE`,
  default privileges), handles roles, owners or extensions, uses `SECURITY DEFINER` or `COPY ... PROGRAM`, updates or deletes without `WHERE`, or holds a statement
  that cannot run in one transaction (`BEGIN`, `COMMIT`, `VACUUM`, `CONCURRENTLY` and similar). Function and `DO` bodies are read too, and the strings in a body that has `EXECUTE`; comments, messages of `RAISE` and other strings are not.
  Roles, rights and extensions belong in the database bootstrap (`infra/compose/postgres-init`).
- A file that the base holds must not be edited, renamed or deleted: add a new migration. Its SQL is not checked again. This holds for the initial file of a database too: the next change of a schema is `0002_<name>`.
- A new file is named `<number>_<name>.up.sql` or `.down.sql`, with a higher number than every file of its folder in the base.
- A file that moves in from another folder counts as new, so it is checked in full, and the two rules above start with its new path.

## tdd

`red_first.sh` runs the new tests at the base, where they must fail, and at the head, where they must pass, in two temporary worktrees.

- It regenerates gitignored proto code in both, from a copy of `buf.gen.yaml` with the remote plugins rewritten to local ones
  (`protoc-gen-go`, `protoc-gen-go-grpc`, `protoc-gen-connect-go`, `protoc-gen-es`, `protoc-gen-connect-es`). A failure there is `FAIL: buf generate failed in <module>`, never "red at head".
- Python tests run with the `.venv/bin/python` of the module or a directory above it, else `REDFIRST_PYTHON`, else `python3`.
- A test changed only to follow a dependency or a move is declared with the commit trailer `Red-First-Exempt: <glob> -- <reason>`:
  it skips the base run, must pass at the head, and is reported EXEMPT.
- It fails on uncommitted test or code changes (`--allow-dirty`) and on code changes without tests (`--allow-empty`).
- The worktrees have no compose stack: a test that needs a running Postgres, Redis or Kafka shows as "red at head". Run it
  against a dev environment (`agora_env.py`) and record the result.

## Human approval points

Merging a PR is the human approval; the gate only informs it. After it, a deploy to `dev` and a promotion to `staging` are two more, each a press of a form.
Full-stack e2e (`agora_env.py e2e`), the e2e of a promotion (`release_e2e.py`), live-cluster checks and anything that needs real secrets are not part of the gate.
