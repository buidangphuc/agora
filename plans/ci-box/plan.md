# The gate in a container, started by Gitea

Status: waits for the approval of the owner (2026-12-28). Goal: round 4 of `plans/core-entities` uses it.

## 1. Why

Seen on 2026-12-28, while round 3 was in the gate:

- **The environment is not fixed.** `repo` and `tests-asdlc` were green, then red half an hour later on a small change: the shell found the LibreSSL of macOS before OpenSSL 3.
- **Two gates share the machine without knowing it.** The merge of PR 200 started the workflow `ci` on the Mac. It ran `go`, `python` and `web` for over an hour next to the gate of round 3. Load average reached 49, and tests with a time limit went red.
- **Work is done twice.** The tree of that merge was the tree that had just passed all ten jobs.
- **Too much runs.** Round 3 changed one proto file, and the job `go` ran 217 packages, because a change under `contracts` or `packages/go` selects every Go unit. `repo` (up to 7 minutes) and `tests-asdlc` (up to 12) run for every change.
- **Containers cost the most.** 82 of those 217 packages start their own Postgres or Redpanda. They took 85% of the summed test time (5,327 of 6,238 seconds, on a busy machine).
- A job sees the whole home folder of the owner, with its credentials.

## 2. Target

```
branch --push--> Gitea ci/agora gate/<branch> --workflow gate--> queue (one at a time) --> container agora-ci --> result per job
                                                                                                                      |
git push to GitHub <-- hook pre-push reads .git/agora-gate/<commit> <-------------------------------------------------+
```

- One Linux image holds every tool of the gate with a fixed version.
- One script, `tools/asdlc/ci_box.sh <job>...`, runs `ci_local.sh` in that image. The gate of a branch, the CI after a merge and a run by hand all use it. It also works when Gitea is off.
- One queue: the gate of a branch and the CI after a merge never run at the same time.
- The list of runs, the log of each job and the button to run again are in the Gitea UI, in the way of GitHub Actions.

**Done when** a branch is pushed with one command, all ten jobs run in the container, the hook lets that commit through to GitHub, the same commit gives the same result twice, and the Mac stays usable meanwhile.

**Not in scope:** separate git repositories (shared code would need published versions, and one change over several folders several PRs), another machine or a VPS (the image makes it possible later), fewer checks for the code that did change, deploys.

## 3. Facts checked

- Tests that start real Postgres and Redpanda pass inside a container with `--network host` and the Docker socket: `shop/internal/app` 25.9 s, `shop/internal/store` 7.0 s, `packages/go/pkg/testkit` 30.4 s, with 4 CPUs and 3 GB. `plans/context-deploy` had refused a job container because it cannot reach 127.0.0.1; the host network solves that.
- Docker has 11.7 GB. The kind node with `dev` and `staging` uses 5.9 GB of it. Today the compilers run outside Docker; in the container they need memory inside it.
- The runner of Gitea has capacity 1 and runs on the host. It stays so: the workflow step starts the container.

Not checked yet: `web`, `python`, `tdd`, `tests-asdlc` and `repo` on Linux, the speed of a checkout on a Mac folder, and the size of the image. Package 1 answers these before anything depends on them.

## 4. Decisions of the owner (2026-12-28)

- **D1. Memory:** Docker stays at 12 GB. `staging` is off while it is not needed and is switched on for a promotion (the form `switch`). The container gets 6 CPUs and 6 GB.
- **D2. Each folder is treated as its own repository.** The repository only stores the code. The 15 folders that already have a `ci.yaml` (11 contexts, `edge/gateway`, three apps) own their CI, and `packages/go`, `packages/web` and `contracts` get one too.
  - `ci.yaml` gains `test`: the jobs of the folder (`go`, `python`, `web`) and the stores they need (`services: [postgres, kafka]`), next to `environments`. The workflow file is one and generic: it reads these files and starts one job per folder that changed.
  - **A change inside one folder runs only that folder.** `pipeline.py check` already refuses code of one context that uses another one, so this is safe.
  - **A change of shared code** (`packages`, `contracts`, `go.mod`) runs its own folder, and of the other folders only the Go packages that import what changed (`go list`). This is the usual case today: of the last 20 merges with code, 12 touched shared code and 17 more than one folder.
  - **What belongs to the whole repository** (`specs`, `features`, `repo`, `tdd`, `security`) is one light job per branch. `tests-asdlc` runs only when the tools change. A job without a changed input is `SKIP (no input changed)`, which the hook accepts.
  - **After a merge:** a folder whose content already passed the gate is not tested again, only built.
- **D3. The push:** from round 4 only a result from the container opens it. `ci_local.sh` on the Mac stays for a quick look and writes no stamp. The branches of round 3 keep their stamps from the Mac.
- **D4. Real databases stay in the gate, but shared** (proposal, answers "a normal CI has no Kafka"). The job of a folder starts one Postgres and each test gets its own database, like `services:` of GitHub Actions. Redpanda starts only in a folder that names it. Reason to keep them: SQL, migrations, locks and the order of events are the behaviour under test, and a fake does not have them.

The Docker socket gives a job control over Docker. So this fixes the environment and hides the home folder; it is no protection against hostile code. Only this repository runs here.

## 5. Packages

1. **Image and script.** `infra/docker/ci.Dockerfile` (Go, Node 22, uv with Python 3.10 to 3.12, Java 17, buf and its plugins, helm, yq, kubectl, OpenSSL 3, promtool, Chromium, openspec, gitleaks, trivy, semgrep), versions pinned. `ci_box.sh`: its own checkout of the commit, mounted at the same path, caches in named volumes, limits, the shared build lock taken outside.
   → verify: all ten jobs give the same result in the container as on the Mac for one commit of `main`; a test that fails on Linux is fixed, not skipped.
2. **CI per folder.** `test` in each `ci.yaml` with its check in `pipeline.py`, the choice of folders and packages (D2) in one script with tests, used by `ci_local.sh`; the shared Postgres (D4) in `packages/go/pkg/testkit`.
   → verify: on the last 20 merges, every test that fails with the change removed is in the selection; an edit of one leaf package runs only that package and its importers.
3. **Gate through Gitea.** Workflow `.gitea/workflows/gate.yaml` on `gate/**` and by form; a command that pushes the commit, waits, prints the results and writes the stamps with their origin; old `gate/*` branches are removed.
   → verify: a red test on a branch stops the push to GitHub, and its fix opens it.
4. **CI after a merge.** `tools/devenv/ci.py` tests in the container and follows D2.
   → verify: a merge with a green tree builds its images without running tests; a merge with another tree tests first.
5. **Rules and docs.** Hook, `docs/asdlc/ci.md`, `docs/asdlc/README.md` section 2a, `infra/cluster/README.md`, the skill `wave-build` with its `gate.sh`.
   → verify: the hook refuses a commit with stamps from the Mac only.

Packages 1 and 2 can be built at the same time; 3 to 5 follow. One PR.

## 6. Risks

| Risk | Answer |
|---|---|
| The selection misses a test | It errs to more: an unknown file selects everything, and `UNITS=all` runs all by form. A full run once before each promotion to `staging` |
| Disk: image and caches may take 10 to 20 GB (estimate); 32 GB are free on the Mac | Measured in package 1; caches get a size limit, old images of the gate are removed |
| Slower than today | Measured in package 1. The gate ran up to four things at once and went red; one at a time with few reds is the aim, not a record |
| A checkout on a Mac folder is slow for `node_modules` | Dependencies go to a volume of Docker |
| Gitea or the runner is off | `ci_box.sh` runs by hand and writes the same stamp |
| The change breaks the gate in the middle of round 3 | Nothing on `main` changes before both PRs of round 3 are merged |
