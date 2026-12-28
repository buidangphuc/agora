# Change: ci-per-part

Plan: `plans/ci-box/plan.md`, approved by the owner on 2026-12-28.

## Why

The CI ran every test with real Postgres and Kafka containers, on the Mac, with its tools and its home folder. One changed proto file ran 217 Go packages, the CI after a merge tested the same tree again, and two runs shared the machine.

## What Changes

- Each part says in its `ci.yaml` what it checks. A branch runs only the checks of the parts it changed, in clean containers without the Docker socket. Shared code also compiles the other parts.
- The checks start no store. Real Postgres and Kafka are tested by the e2e on `dev`.
- `tools/ci/push.py` pushes to the local Gitea, waits and stamps the commit. The hook asks for that one result. `ci_local.sh` writes none, and its repository checks guard no push.
- After a merge the images are built, `dev` is released by itself and its e2e runs. A red e2e keeps the release. `staging` stays off until a deploy to production is prepared.
- Every third-party image is pinned by digest, one version each.

## Capabilities

### New Capabilities
- `ci-per-part`

### Modified Capabilities
- `local-ci-platform`
- `context-builds`
- `context-releases`
- `release-e2e`
- `flow-guards`

## Impact

`.gitea/workflows`, `tools/ci`, `tools/devenv`, `tools/asdlc/gate_stamp.sh`, `infra/docker/ci`, every `ci.yaml`, `infra/gitops/envs/dev`, the test fixtures of `packages/go`. Once after the merge: build the two job images, `gitea.py up`, `gitea.py runner-install`.

## Non-goals

- Checks for `contexts/ai/finetune`.
- A replacement in CI for the checks of the whole repository (`specs`, `features`, `repo`, `tests-asdlc`, `tdd`, `security`).

## Non-functional requirements

- One job in a clean container at a time, with at most 6 CPUs and 5 GB.
- A branch that changes no part starts only the `plan` job.

## Data classification

Commit ids, image tags and source code. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Machine of the owner | Code of a branch runs in CI and reads the home folder or starts containers | The checks run in a container without the Docker socket and without a folder of the host |
| GitHub | A secret is published by a push | gitleaks per checked part. A change outside every part is not searched |
| `main` and `dev` | Code that no store test ran reaches them | e2e on `dev`, then a new PR. Accepted: there is no production and no real data |
| Images | A tag is moved to other content | Every third-party image is pinned by digest |
