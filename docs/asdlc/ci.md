# CI

Each part of the repository (a context, `edge/gateway`, an app, `contracts`, the shared packages) says what it checks. A branch runs only the checks of the parts that it changed, in clean containers of the local Gitea. GitHub only stores the code.
The rules of every phase and what enforces them: [README.md, section 2a](README.md#2a-rules-by-phase).

```
git push -> hook -> Gitea: plan -> repo, tools, go, python, web (clean containers) -> green: the push to GitHub goes on
merge on GitHub -> Gitea (within a minute): checks, only when the tree was not green on the branch -> build images -> release dev -> e2e on dev
red e2e: the release stays in dev; fix it with the next PR
```

## Your day

1. Commit, then `git push`. The hook `pre-push` (`tools/githooks/install.sh` turns it on) pushes the commit to Gitea, prints the address of the run, waits (at most an hour) and names each job. Green: the push goes on. An agent starts it in the background.
2. Red? Open the printed address (user `ci`, password in `~/.config/agora/gitea-password`). Each check has its own `=== <name>` block, and the last line names the red ones. Fix, commit, push again.
   A job that is red without a fault of the branch is started again there; the next `git push` takes its new result.
3. A commit that has a result is not run again. After a rebase or an amend the next push starts a new run.

Nothing runs for a branch that changes only documents (`README.md`, `AGENTS.md`, `CLAUDE.md`, `CHANGELOG.md`, `.md` files under `docs/`, `plans/` and `openspec/`, and `FEATURES.yaml`; the merge checks them),
and for a commit whose subject starts with `wip`, which is a backup. A push to `main` is refused.

| Job | When | What |
|---|---|---|
| `plan` | always | every image has a digest and one version; gitleaks on the new commits; which parts changed |
| `repo` | always | the checks of the whole repository, about 15 s: unit map and counts, drift, borders of the contexts, proof lines, new migrations, risk routing, feature manifests, mocks of our own services, dashboards, changed specs |
| `tools` | `tools`, `infra`, `e2e`, `.gitea`, `.claude`, a Dockerfile, a `ci.yaml` or a map of the root changed | the tests of the tools, the seed, the e2e scripts and the manifests, about 90 s; trivy, which only warns |
| `go`, `python`, `web` | a part of that kind changed | the `checks` of its `ci.yaml` |

By hand, with the script of the job (it needs the tools of that job on this machine):

```bash
python3 tools/ci/parts.py plan                          # which parts this branch changed
e2e/.venv/bin/python tools/ci/parts.py repo             # with e2e/.venv/bin first on PATH
python3 tools/ci/parts.py run python contexts/ai/ai     # or: run go contexts/shop, run web apps/buyer
```

## `ci.yaml`

It sits beside the code of a part. `checks` names a kind and what it runs; `environments` is only for contexts and apps ([release.md](release.md)).

```yaml
checks:
  go: default                  # gofmt, go vet, golangci-lint on the new lines, go test -race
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
- `contexts/ai/finetune` has no checks yet.

The clean runner runs one job at a time, with 6 CPUs, 5 GB, no Docker socket and no folder of the Mac. Its images are `agora-ci-go:local`, `agora-ci-apps:local` and `agora-ci-tools:local` (`infra/docker/ci`; `make -C infra/cluster ci-up` builds them, also after a change), its cache the volume `agora-ci-cache`. After its checks the job `go` keeps 5 GB of build results there and deletes those that were not used for the longest time. Setup: [infra/cluster/README.md](../../infra/cluster/README.md#ci).

## Tests that need a store

A job starts no Postgres and no Kafka. `testkit.Redpanda` is there a Kafka in memory (`kfake`); tests of Postgres and of a real broker are skipped. When SQL, locks, migrations or money change, run the tests of what you changed, with Docker:

```bash
make check UNIT=contexts/ordering/order
GO_SDK_REQUIRE_DOCKER=1 go test ./packages/go/pkg/consume/...      # a package that is no unit
```

Nothing checks that you did; the hook only reminds you when SQL, `payment` or `ordering` changed.

## What no job checks

- Tests that need Postgres, a real broker or another container: above. So do the tests of `infra/observability`.
- `e2e/scripts/tests/test_failure_screenshot.py` needs a browser and `test_finetune_import_secrets.py` downloads a scanner; `tools/ci/parts.py` names them.
- `contexts/ai/finetune`: `make -C contexts/ai/finetune test`.
- An image: it is built after the merge. `repo_doctor.py` finds only a contract folder that an app image misses.

## Counts

`units.py --check --base <commit>` compares the units, manifests, features per status, compose services, codegen files and routed files of each risk tag with the base. A wanted fall needs a commit with the trailer `Counts-Fall: <reason>`.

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

## Human approval points

Merging a PR is the human approval. After it `dev` is released by itself. A promotion to `staging` is a press of a form, only to prepare a deploy to production.
