# CI per part

Each part of the repository (a context, `edge/gateway`, an app, `contracts`, the shared packages) says what it checks. A branch runs only the checks of the parts that it changed, in clean containers of the local Gitea. GitHub only stores the code.
The rules of every phase and what enforces them: [README.md, section 2a](README.md#2a-rules-by-phase).

```
commit -> tools/ci/push.py -> Gitea: plan -> go, python, web (clean containers) -> green: the commit is stamped, the push to GitHub opens
merge on GitHub -> Gitea (within a minute): checks, only when the tree was not green on the branch -> build images -> release dev -> e2e on dev
red e2e: the release stays in dev; fix it with the next PR
```

## Your day

1. Commit. The tree must be clean, and the branch is not `main`.
2. `python3 tools/ci/push.py --github`. It pushes to Gitea, waits for the run of `ci` (at most an hour, `--timeout`), prints its address and each job, writes `ci PASS` for the commit and pushes to GitHub. Without `--github` GitHub is left alone.
3. Red job? Open the printed address (`http://localhost:3030/ci/agora/actions`, user `ci`, password in `~/.config/agora/gitea-password`). Each part has its own `=== <folder>` block, and the last line names the red ones. Fix, commit, run step 2 again.
4. After a rebase or an amend, run step 2 again: the branch in Gitea is only a copy for the CI, and the push replaces it.

The hook `pre-push` (`tools/githooks/install.sh`) refuses a push to any remote but the Gitea of this machine while the commit has no `ci PASS`. A branch that changes only documents needs nothing: `README.md`, `AGENTS.md`, `CLAUDE.md`, `CHANGELOG.md`,
`.md` files under `docs/`, `plans/` and `openspec/`, and `FEATURES.yaml`. A change of only `tools`, `infra` or `e2e` starts no check job but still needs the run. A commit whose subject starts with `wip` is a backup and passes.

To run one part by hand, with the script of the job (it needs the tools of that job on this machine: `gitleaks`, and `buf` with the `protoc-gen-*` plugins for Go):

```bash
python3 tools/ci/parts.py plan                          # which parts this branch changed
python3 tools/ci/parts.py run go contexts/shop          # or: run python contexts/ai/ai, run web apps/buyer
```

## `ci.yaml`

It sits beside the code of a part. `checks` names a kind and what it runs; `environments` is only for contexts and apps ([release.md](release.md)).

```yaml
checks:
  go: default                  # gofmt, go vet, go test -race
  python:                      # commands for each unit folder below this file
    forecast:
      - uv sync -q --frozen --extra dev --python 3.12
      - uv run --no-sync python -m pytest tests -q
environments:
  dev: { deploy: auto }
  staging: { deploy: manual }
```

`web: default` is `npm run check`; the `next build` runs with the image after the merge. A list of commands replaces `default`.

- A file of a part starts that part. Documents start nothing.
- A change of `packages/go`, `contracts`, `go.mod` or `go.sum` also compiles all Go code with its tests (`go vet ./...`). A change of `packages/web`, `contracts`, `package.json` or `package-lock.json` also type checks every app.
  The tests of the other parts do not run: a changed behaviour shows on `dev`.
- Each checked part is searched for secrets (gitleaks on the commits of the branch), and the first job searches all of them, also outside the parts.
- The first job of every run refuses an image that is not fixed: `python3 tools/ci/images.py check` (a digest on each, one version of each program).
- `contexts/ai/finetune` has no checks yet.

The clean runner runs one job at a time, with 6 CPUs, 5 GB, no Docker socket and no folder of the Mac. Its images are `agora-ci-go:local` and `agora-ci-apps:local` (`infra/docker/ci`), its cache the volume `agora-ci-cache`. Setup: [infra/cluster/README.md](../../infra/cluster/README.md#ci).

## Tests that need a store

A job starts no Postgres and no Kafka. `testkit.Redpanda` is there a Kafka in memory (`kfake`); tests of Postgres and of a real broker are skipped. When SQL, locks, migrations or money change, run the tests of what you changed, with Docker:

```bash
GO_SDK_REQUIRE_DOCKER=1 make test UNIT=contexts/ordering/order
GO_SDK_REQUIRE_DOCKER=1 go test ./packages/go/pkg/consume/...      # a package that is no unit
```

Nothing checks that you did. The stubs must be there (`make proto`).

## What nothing checks by itself

`specs`, `features`, `repo`, `tests-asdlc`, `tdd`, trivy and semgrep run in no CI and guard no push. The scripts stay. Run the ones that your change can break:

```bash
tools/asdlc/ci_local.sh specs features repo                  # BASE defaults to origin/main; an unknown ref exits with 2
UNITS="order search" tools/asdlc/ci_local.sh go              # also: proto tests-asdlc tdd security python web
tools/asdlc/ci_local.sh --docker-tools security              # gitleaks, trivy, semgrep from images
```

It prints PASS, FAIL or SKIP for each job and writes no stamp. Read the reason of a SKIP.

| Job | What it runs |
|---|---|
| specs | `openspec validate --strict`, `spec_lint.py`, `spec_sync.py` per changed change; `cross_change_check.py` per changed `plans/*/slices.yaml` |
| features | `make -C e2e features-check` |
| repo | `units.py --check`, `repo_doctor.py`, `spec_proofs.py`, `sql_check.py`, `validate_plan.py`, `asdlc_config.py --check`, `pipeline.py check`, the tests of `infra/gitops/tests` |
| proto | `buf lint`, `buf breaking` (the CI of `contracts` runs both too) |
| tests-asdlc | tests of `tools/asdlc`, `tools/seed`, the e2e scripts and `infra/observability`, the guard hook, `red_first` |
| tdd | `red_first.sh`, `no_self_mock.py` |
| security | gitleaks, trivy fs (HIGH and CRITICAL), semgrep (advisory) |
| go, python, web | the changed units on this machine, with real containers |
| mutation, security-review | on request only; they never fail |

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

Merging a PR is the human approval. After it `dev` is released by itself. A promotion to `staging` is a press of a form, only to prepare a deploy to production.
