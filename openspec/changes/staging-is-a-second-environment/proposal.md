initiative: context-deploy

## Why

An environment is a folder since `environment-template`, but there is only one, and nothing can switch it off: publishing writes `state.yaml` back, and a release to an environment that is off is
called healthy without a pod. This is package A7 of `plans/context-deploy/plan.md` in its small form: `staging` is the second folder, with a switch in Git and a check of its settings.

## What Changes

- `envs/<env>/state.yaml` in `ci/gitops` is the only switch. Publishing keeps its value, and it does not count as a setting. `deploy.py <env> --running on|off` and the form `switch` commit it and wait.
- A deploy or a rollback switches its environment on first and waits for the stores. An automatic run leaves an environment that is off alone and never switches one on. No release is healthy while its environment is off.
- `envs/staging/`: the stores and services of `dev` without `admin`, `ENV: staging`, its own hosts, no seeded admin, off at first. Contexts are released there by the form only.
- `deploy.py` names every setting that the code requires and the environment does not give before it tests or builds. The repository suite checks the same for every environment.
- `deploy.py` refuses a context while the stores of the environment are not healthy. A `pending` release `platform` of a cancelled run is waited for.
- A release that is written back after a failure is `pending` until it runs.

## Capabilities

### Modified Capabilities
- `context-releases`
- `local-cluster-image-wiring`: publishing also keeps the state of an environment

## Impact

`tools/devenv` (`deploy.py`, `gitea.py`, `pipeline.py`, new `required_settings.py`), `infra/gitops/envs/staging`, the `ci.yaml` of `audit`, `growth`, `identity` and `edge`, `.gitea/workflows`.
Builds on `environment-template`, which is archived first.

## Non-goals

- Promotion of the commit that is healthy in `dev` (A8). Until then a deploy to `staging` tests and builds from `main`, with the same code path as `dev`.
- Automatic releases to `staging` (B2). The staging mode of `ai`, which runs in no environment.
- `admin` in `staging`, because a web app is built a second time there (A8).
- Claims for MinIO, OpenSearch and Valkey, which no environment runs. Changes to the manifest of Redpanda.
- Network policies between namespaces. A pod of `dev` can reach the Postgres of `staging`, and only the password stops it. It can also reach Redpanda, which has no authentication, and the gRPC ports of the services;
  there only the separate addresses keep the environments apart.
- The settings that a Python service requires; `deploy.py` refuses these services.

## Non-functional requirements

- Switching off frees the memory of the environment: no pod runs, and claims, Secrets and release files stay.
- The settings check reads files only and needs no cluster and no Go toolchain.

## Data classification

Generated passwords and keys of a local cluster. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Secrets of `staging` | A pod of `dev` reads them | A pod can name only Secrets of its own namespace, no object of an environment is in another namespace, and nothing grants rights on the cluster; tests render all of it |
| Secrets of `staging` | They equal those of `dev` | The script generates them for each namespace; a test compares the two |
| Topics and gRPC ports of `staging` | A pod of `dev` reads or writes `identity.events` or calls a service of `staging` | Accepted on the laptop: nothing in `dev` has an address of `staging`, which a test checks; nothing stops a pod that uses one |
| Strict mode | A development fallback runs in `staging` | `ENV: staging`, no mock data, no seed, and every key of the strict mode is checked before a release |
| Settings files | Somebody commits a value of a secret key | A test reads every settings file |
| A release | The environment is switched off in the middle of it | Both writes look at the other one in the same commit: off is refused while a release or a restore is pending, and a pending release is refused while it is off |
