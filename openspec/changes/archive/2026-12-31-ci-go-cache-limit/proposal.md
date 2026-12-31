## Why

- The build results of Go in the cache of the CI grew to 9.8 GB in eight hours. Go drops a result only after five days without use, so busy days fill the disk of Docker.

## What Changes

- After its checks the job `go` deletes the results that were not used for the longest time until 5 GB stay.

## Capabilities

### Modified Capabilities
- `local-ci-platform`

## Impact

`tools/ci/parts.py`. A branch that needs a deleted result builds it again.

## Non-functional requirements

- The deletion reads one folder and takes seconds.

## Data classification

No personal data: build results of this repository.

## Threat model

- Only a cache below `/cache` is touched, so a run on a Mac leaves the cache of its user alone.
