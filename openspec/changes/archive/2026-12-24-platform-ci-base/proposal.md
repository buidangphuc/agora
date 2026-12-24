initiative: context-deploy

## Why

- The deploy platform per context (`plans/context-deploy/plan.md`) needs a git host with workflows. Today Gitea 1.22 runs inside kind on an `emptyDir`: a pod restart loses its history, it has no workflow form and no concurrency groups, and it is gone while the cluster is off.
- `cluster-down` deletes the registry, so every cluster start needs new image builds.
- GitHub Actions is off and GitHub cannot call the laptop, so nothing reacts to a merge.
- Two programs write to `ci/gitops`, each with its own clone and push, and neither retries when the other was faster.
- The Gitea password is a constant in a public repository. With a runner that executes jobs on the host, whoever can push to Gitea can run code on the machine.

## What Changes

- Gitea 1.27 runs as a container beside the registry, on Docker volumes, as a non-root user, reachable from the host on `127.0.0.1:3030` only. The cluster reaches it under the address it uses today.
- `tools/devenv/gitea.py` is the only program that writes to Gitea. It holds `ci/gitops` (publish and preview files) and `ci/agora` (a copy of `main` of GitHub).
- A poller copies `main` from GitHub to `ci/agora` every minute, and only forward.
- One host-mode runner takes jobs of `ci/agora` only, one at a time. The workflow `runner-check` proves that a job finds Docker and the toolchains.
- The Gitea password is generated on the first start and kept in a file that only the user can read. ArgoCD reads without a password, because both repositories are public.
- `cluster-down` keeps Gitea and the registry.

## Capabilities

### New Capabilities
- `local-ci-platform`

### Modified Capabilities
- `local-cluster-image-wiring`

## Impact

`infra/cluster`, `infra/gitops` (feature manifest), `tools/devenv`, `.gitea/workflows`. No service, contract, data or event change. The ingress host `gitea.localtest.me` goes away; the web page of Gitea is `http://localhost:3030`.

## Non-goals

- No deploy logic, release file or `ci.yaml`: packages A2 to A5 of the plan.
- No change to how images are built or tagged.

## Non-functional requirements

- A merge reaches `ci/agora` within two minutes while the machine is awake.
- The history of Gitea survives a restart of Docker and a new cluster.

## Data classification

Public source code and local settings. One generated password (internal), never printed, passed as an argument or committed.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| The host, through the runner | Somebody on the network pushes a workflow | Gitea is published on loopback only; registration is off; the password is generated |
| The host, through the runner | A pod of the cluster pushes a workflow | Pods hold no Gitea password; ArgoCD reads anonymously |
| The host, through the runner | Code of a fork runs | The poller copies only `main`; the runner is registered for `ci/agora` only |
| The password | It leaks through the process list, a log or a git configuration | It is passed in the environment and is never part of a URL |
| `ci/agora` | Rewritten history | The poller pushes without force and fails when the copy diverged |
