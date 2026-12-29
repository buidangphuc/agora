# Change: fewer-hand-scripts

Approved by the owner on 2026-12-29.

## Why

A full change needed 24 commands by hand. Several repeated what the CI of each part already does, and the checks of the whole repository ran only when somebody started them. They need seconds, not minutes, once the slow YAML loader is gone.

## What Changes

- The CI runs the checks of the whole repository on every branch, and the tests of the tools and manifests when those changed. New Go lines are linted.
- `git push` waits for the CI. `push.py` is the hook, and the stamps of the gate are gone.
- A new worktree gets its dependencies from a git hook. `make proto` generates for Go and the apps.
- `platform` is released to `dev` by itself.
- Counts are compared with the base in place of a number that somebody raises.
- Gone: `ci_local.sh`, the gate and e2e scripts of a wave, the initiative route with its scripts, skills and agents, `agora_env.py promote` and the Kubernetes previews.

## Capabilities

### Modified Capabilities
- `ci-per-part`, `flow-guards`, `repo-coherence`, `context-releases`, `local-ci-platform`, `local-cluster-image-wiring`, `deploy-runtime`
- `go-platform-sdk`, `go-root-module`, `proto-single-source`, `model-registry`, `finetune`, `demand-forecast-job`, `tracking-consent`, `identity-auth-contract`, `identity-handoff-contract`

## Impact

`.gitea/workflows/ci.yaml`, `tools/ci`, `tools/devenv`, `tools/githooks`, `tools/asdlc`, `infra/docker/ci`, `infra/gitops`, `infra/cluster`, `.claude`, `docs/asdlc`. The job images must be built again before the first run: `make -C infra/cluster ci-up`.

## Non-goals

- Real Postgres and Kafka in the CI.
- Checks for `contexts/ai/finetune`.
- An image build on a branch.

## Non-functional requirements

- The job `repo` ends within a minute, the job `tools` within five, on the clean runner.

## Data classification

Commit ids, branch names and source code. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| GitHub | A commit without a green CI is pushed | The hook asks Gitea for the run of exactly this commit; `main` is refused |
| Password of Gitea | It is printed by the hook | It is sent in a header from the environment, never in an argument or in the output |
| Stores of `dev` | A merge changes them without a press of a form | Released first and alone; nothing follows when it fails; there is no real data |
| Local machine | A checkout runs a script | Only for a new worktree beside the main checkout, from the branch that is checked out |
