# CI per context, e2e on dev

Status: approved by the owner on 2026-12-28, to be built in one go with parallel lanes. Nothing of it reaches `main` before the PR of round 3 (`int/round-3`) is merged. Goal: round 4 of the core entities plan uses it.

This replaces the first draft (one image with every tool, `ci_box.sh`, the ten jobs in one container, a choice of packages through `go list`, real databases in the gate).

## 1. Why

Seen on 2026-12-28, while round 3 was in the gate:

- **CI takes too long for what it finds.** One changed proto file made the job `go` run 217 packages. 82 of them start their own Postgres or Redpanda and took 85% of the summed test time (5,327 of 6,238 seconds, on a busy machine).
- **Work is done twice.** The CI after a merge tests again. In 16 of the last 20 merges the merged tree was the tree of the branch.
- **Two runs share the machine without knowing it.** The CI after PR 200 ran for over an hour next to the gate of the next branch: load average 49, tests with a time limit went red.
- **The environment is not fixed.** Jobs use the tools of the Mac; `repo` and `tests-asdlc` went red when the shell found LibreSSL before OpenSSL 3. A job also sees the home folder of the owner.

## 2. Target

It works like a company setup, with containers on the Mac in place of virtual machines. GitHub only stores the code.

```
push to Gitea -> light CI of what changed, each job in a clean container -> green: the push to GitHub opens
merge         -> build images -> automatic deploy to dev
dev           -> e2e of the changed contexts, on the Postgres and Kafka that always run there -> red: fix with the next PR
staging       -> off; a clean copy for the day a deploy to production is prepared
```

## 3. Decisions of the owner

- **D1. The repository is a container for its parts.** Each context, `edge/gateway`, each app, `packages` and `contracts` owns its CI in its own `ci.yaml`. A change inside one part runs only the CI of that part.
- **D2. Jobs are independent of the Mac.** Each job runs in its own container, which is removed at the end. It sees no home folder, no tools and no logins of the Mac.
- **D3. CI is light.** Format, lint, types, compile, tests of logic. It starts no Postgres and no Kafka.
- **D4. Real Postgres and Kafka are tested on the environment, by e2e.** They run there all the time and keep their data. A fault found there is fixed at once with a new PR; it does not block a push.
- **D5. `dev` is enough for tests** while there is no production. `staging` gets no routine e2e and stays off.
- **D6. Docker stays at 12 GB.** The kind node used 5.9 GB of it on 2026-12-28.
- **D7. From round 4 only a result of this CI opens the push to GitHub.** `ci_local.sh` on the Mac stays for a quick look and writes no stamp.

- **D8. The checks of the whole repository are off** (2026-12-28): `specs`, `features`, `repo`, `tests-asdlc`, `tdd` and the other jobs of `ci_local.sh` no longer guard a push. The scripts stay for use by hand. `buf lint` and `buf breaking` belong to the CI of `contracts`. The search for secrets (gitleaks) moves into the CI of each part.
- **D9. Images are fixed** (2026-12-28): one version for each image, pinned by digest, and a check that refuses another one.

## 4. How it works

### CI of a branch

- One generic workflow in `.gitea/workflows`, because Gitea reads workflows only there. It finds the parts that changed and starts their jobs. What a part runs is in its `ci.yaml`, next to `environments`.
- The runner starts the containers itself: `gitea-runner` has a Docker mode, with a network per job and limits through `container.options`. `container.docker_host: "-"` keeps the Docker socket out of the job. No script of our own is needed for this.
- One small image per kind of job (Go, Python, web), from the base images that the repository already uses, plus the few tools a job needs, such as `buf`.
- **Change of shared code** (`packages`, `contracts`, `go.mod`): the full CI of the shared part; the other parts only compile, their tests included. That finds a type or a function that no longer fits. It does not find changed behaviour: `dev` does.
- **Checks of the whole repository** do not run (D8). A change of only `tools`, `infra`, `e2e` or documents starts no job and may be pushed.
- One heavy job at a time, also between a branch and a merge.

### Tests that need a store

- **Kafka:** `kfake` of franz-go, a Kafka in the memory of the test, replaces Redpanda where the test passes with it. This adds a dependency. About 70 test files start Redpanda today.
- **Postgres, and Kafka tests that `kfake` cannot run** (such as the 7 files that stop and start the broker, without those of testkit): the tests stay in the repository and are skipped in CI. The log names how many were skipped.
- They run by hand, only for the package that changed, when SQL, locks, migrations or money change: `GO_SDK_REQUIRE_DOCKER=1 make test UNIT=<path of the unit>`, or `go test` on the package. This is discipline: CI does not check it.

### After a merge

- Build the images of what changed. Tests run first only when the merged tree is not the tree that passed on the branch.
- Building needs Docker, so it stays on the host runner, apart from the jobs of D2.
- Then the contexts that are set to `auto` go to `dev`. `pipeline.py auto dev` does this already; every `ci.yaml` says `manual` today.

### E2e on dev

- After the deploy, `release_e2e.py` runs the scenarios of the released services and the `@smoke` ones against `dev`. It already picks scenarios by service; today only a promotion calls it.
- Red scenarios run once more. Still red: the run is red and names them. **The release stays in `dev`** and is fixed forward. The automatic return to the last healthy release stays for pods that do not get healthy.
- `dev` needs settings that only `staging` has today: higher rate limits (`gateway`) and short time windows (`identity`, `listing`, `order`, `payment`, `referral`, `search`).
- The promotion to `staging` keeps its e2e. It is used only when a deploy to production is prepared.

## 5. What this gives up

| Given up | Consequence |
|---|---|
| Postgres tests in CI | Two people changing one order, a double charge, data left after an erasure: e2e rarely finds these. If nobody runs the tests of the package by hand, the fault stays |
| Behaviour of other contexts after a change of shared code | Found on `dev`, after the merge |
| A `main` that passed everything | `main` can be broken until the next PR. Accepted: there is no production and no real data |
| A clean environment for e2e | On 2026-12-26 the owner had put e2e on `staging`, because local work leaves bad data in `dev`; D5 replaces that. A scenario creates its own accounts and listings; one that is red because of old data is a fault of the scenario |
| Long time windows in `dev` | With the values of `staging`, an unpaid order ends after 45 s and a delivered one completes after 12 s, also for a person who tries the app by hand |

## 6. Packages

1. **Trial with `shop`.** A runner in Docker mode with the Go image, and the light CI of `shop`.
   → verify: green for one commit of `main`; a broken test makes it red; the job sees neither the home folder nor the Docker socket; time, memory and image size are written here.
2. **Every part.** `ci.yaml` of each part with its check in `pipeline.py`, the generic workflow, the Python and web images, `kfake` in `packages/go/pkg/testkit`, the skip of tests that need a store.
   → verify: a change in one context starts only its jobs; a changed function in `packages/go` that breaks a context makes the compile red; no job starts Postgres or Kafka.
3. **Push and merge.** A command that pushes to Gitea, waits and writes the stamps; the hook asks only for the jobs that the change needs; no second test after a merge of the same tree.
   → verify: a red job stops the push to GitHub and its fix opens it; a merge with a tested tree only builds.
4. **`dev`.** `auto` in the `ci.yaml` files, the settings for e2e, the e2e after a deploy.
   → verify: a merge reaches `dev` without a press of a form; a broken flow makes the run red and names the scenario.
5. **Rules and docs.** An OpenSpec change for `local-ci-platform` and the specs of the release; `docs/asdlc/ci.md`, `release.md`, `README.md` section 2a, `infra/cluster/README.md`, the skills `wave-build` and `release`.
   → verify: `specs`, `features` and `repo` are green.

The first trial answered package 1 for `shop` on 2026-12-28: `go vet` and the tests took 36 s with an empty build cache, with 6 CPUs, 2.4 GB at the peak, no network, no home folder and no Docker socket; 36 tests that need a store were skipped. So all packages are built at the same time.

## 7. Measured on 2026-12-28

The first run in Gitea with every part and an empty cache was green in 21 minutes, on a machine that did other work too: `plan` 6 s, `go` 13.5 min (217 packages), `python` 5 min, `web` 2.5 min.
Go per part: `shop` 4 s, `audit` 7 s, `payment` 14 s, `ordering` 19 s, `community` 25 s, `catalog` 30 s, `growth` 34 s, `messaging` 39 s, `contracts` 53 s, `packages/go` 62 s, `ai` 71 s, `edge/gateway` 92 s, `analytics` 143 s, `identity` 207 s (bcrypt at the full cost under the race detector).
Images: Go 1.4 GB, web and Python 1.2 GB.

Not checked yet:

- The steps after a merge (`build`, `automatic`) and the e2e on `dev`: they run only on `main`, so the first merge is their first run. It releases to `dev` everything that changed since the last release there.
- Whether the e2e is stable on `dev` when its data stays from run to run.

Known limits:

- `contexts/ai/finetune` has no CI: its libraries take about 4 GB.
- A change of `contracts` compiles Go and web, not Python.
- The build of images after a merge runs on the host runner, so it can run beside the job of a branch.

## 8. Left to the builder, not discussed with the owner

- **Tests that need a store** are skipped because the job has no Docker: testkit skips them unless `GO_SDK_REQUIRE_DOCKER` is set.
- **Web:** CI runs lint, types and tests; the full `next build` runs with the image after the merge.
- **A red e2e** does not stop the deploy of another context.
- **`main` is compared with its last green commit,** not with the merge before it, so a red merge is tested again with the next one.
- **Secrets:** each part searches its own commits, as the owner asked, and the first job searches all new commits, because `tools`, `infra` and `e2e` have no part.

## 9. Interfaces between the lanes

- **`ci.yaml`** of a part: `checks: {go: default, python: {<unit>: [commands]}, web: default}` next to `environments`. A part without an environment (`packages/go`, `packages/python/modelregistry`, `packages/web`, `contracts`) has only `checks`.
- **`tools/ci/parts.py plan`** prints for `$GITHUB_OUTPUT`: `base`, `go`, `python`, `web`, `compile_go`, `compile_web`. On `main` it prints nothing to test when the second parent of the merge has the same tree and green checks in Gitea; when it cannot read the status, it tests.
- **`tools/ci/parts.py run KIND PART...`** runs the checks in the job container; every part runs, and one red part makes the job red at the end.
- **Workflow `ci.yaml`:** on every branch `plan`, then `go`, `python`, `web`; on `main` also `build` and `automatic`.
- **Runner** `clean`: Docker mode, network `agora-ci`, no Docker socket, one job at a time. In that network Gitea is `http://agora-gitea:3000`. Cache volume: `agora-ci-cache`, mounted at `/cache`.
- **Stamp:** `.git/agora-gate/<commit>` holds `ci PASS`. The hook asks for that one line. `tools/ci/push.py` writes it.
- **`dev`:** `deploy.py` ends red and keeps the release when the e2e is red; `pipeline.py auto` runs one e2e for all contexts it released.
