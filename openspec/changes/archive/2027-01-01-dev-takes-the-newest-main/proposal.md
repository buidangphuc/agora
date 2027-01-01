## Why

Sessions test on their own and merge without waiting for each other. A second merge queued behind the whole run of the first, whose e2e covered only its own contexts, and an older run could meet a newer `main` without images, which gave a red e2e for nothing.

## What Changes

- A run of `main` that is no longer the newest stops before the next context, in `pipeline.py ci` and `pipeline.py auto`. The job `automatic` does not start after a superseded build.
- The parallel stage of its e2e is cut; the serial stage ends as usual.
- Released contexts stay listed on the machine until an e2e of them ended, and the next run tests them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities
- `context-releases`: the newest `main` wins, untested releases are remembered.

## Impact

`tools/devenv/pipeline.py`, `release_e2e.py`, `deploy.py`, `gitea.py`, `.gitea/workflows/ci.yaml`, `docs/asdlc`, `infra/cluster/README.md`.

## Non-goals

Staging, the forms, `push.py`, the checks of a branch, more runners, parallel deployments.

## Non-functional requirements

- Gitea is asked at most every 5 seconds, with a limit of 10 seconds. No answer never stops a release.

## Data classification

internal: commit ids and context names.

## Threat model

| Asset | Threat (STRIDE) | Mitigation |
|---|---|---|
| Release of `dev` | Denial of service: an unreachable or wrong Gitea stops every release | No answer is no newer `main`; the address is a Gitea of this machine |
| Proof that a release was tested | Tampering: a broken list hides an untested release | The list is on the machine of the runner only; it is replaced as one file |
| Shared state of `dev` | Tampering: a cut serial scenario leaves a changed setting | The serial stage is never cut |
