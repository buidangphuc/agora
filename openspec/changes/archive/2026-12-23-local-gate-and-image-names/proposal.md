## Why

Hosted CI has not run since 2026-11-06, and `tools/asdlc/ci_local.sh` already runs the same checks, so the six workflow files
are a second, unused copy of the gate. The local registry names an image after its service while compose names it `agora-<unit>`,
so the push script has to guess the source image from two prefixes.

## What Changes

- `.github/workflows` is deleted. `ci_local.sh` is the gate and covers every job of the workflows: the manifest tests run in the
  job `repo`, the Redis tests of the ai unit get a throwaway container, and mutation testing and the security review are
  advisory jobs that run on request.
- The registry repository of every service is `agora-<unit>`: the chart, `images:` of the environment files, the push and the
  rollback script use it. A source image is `<key>:local` or the one `imageSources` names; the prefix search is gone.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `model-registry`: the gate, not a workflow, runs the library checks.
- `finetune`: the gate, not a workflow, runs the offline tests.
- `demand-forecast-job`: the gate, not a workflow, has the check of the forecast unit.
- `local-cluster-image-wiring`: the key of an image is `agora-<unit>`, and the script no longer searches by prefix.

## Impact

- `tools/asdlc/ci_local.sh`, `infra/gitops/chart`, `infra/gitops/envs`, `infra/cluster/images/images.sh`, `infra/cluster/rollback.sh`,
  `tools/devenv/agora_env.py`.
- The kind cluster is created again after this change; an image pushed under an old name is not found.

## Non-goals

Required checks on `main`, a time limit per job, and the build of images in the gate without `--docker-tools`.

## Non-functional requirements

- Correctness: every command of the deleted workflows has a counterpart in `ci_local.sh`.
- Operability: one command, one summary, on the developer's machine.

## Data classification

No data is collected or stored.

## Threat model

- A change merged without the gate: no hosted check stops it. The summary of `ci_local.sh` in the PR is the evidence, and a human merges.
- A stale image under an old repository name: the chart asks for `agora-<unit>`, so the pod fails to pull instead of running old code.
