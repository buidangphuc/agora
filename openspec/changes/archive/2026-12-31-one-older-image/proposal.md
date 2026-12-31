## Why

- The registry kept every image that was ever released (9.4 GB) and the kind node every image that it ever ran (16 GB), because kind switches its own cleaning off. The disk of Docker was full on 2026-12-31.

## What Changes

- After every automatic release `tools/devenv/old_images.py` keeps, per service and environment, the running image, one older one to go back to and the newest build. It deletes the others from the registry and the cluster.
- A release, a promotion and a rollback look first whether their images are in the registry.
- A rollback reaches one release back. An older version comes back through a revert on `main`.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv`, the last step of the workflow `ci`, the runbook of the rollback. No service changes.

## Non-functional requirements

- The cleaning takes under two minutes and never waits for a build: it leaves the work to the next release.

## Data classification

No personal data: image names and digests of the local registry.

## Threat model

- The tool deletes only names `<environment>/agora-*` of environments that have release files. Without an answer of Gitea, the cluster or the registry it deletes nothing.
- A push and the cleaning exclude each other with a lock file on this machine, because the registry cannot collect garbage beside a push.
