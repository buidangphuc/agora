initiative: context-deploy

## Why

`dev` is written out by hand: its name is in the ApplicationSets, the root Application, the secrets script and `deploy.py`. A second environment would be a copy of all of
them. This is package A6 of `plans/context-deploy/plan.md`: an environment becomes a folder, and `dev` is the first one.

## What Changes

- `infra/gitops/envs/<env>/` holds `stores.yaml`, `state.yaml`, `values.yaml` and `services/<svc>.yaml`. One pair of ApplicationSets reads every such folder. What all environments share is in `envs/common.yaml`.
- The value `running` of the service chart and a small chart around the store manifests can render an environment without pods. `state.yaml` sets it. It is read at the head of
  `ci/gitops`, not at the commit of the release.
- Postgres keeps its data on a claim, and a migration Job waits until Postgres answers.
- `infra/cluster/env-secrets.sh <env>` replaces `dev-secrets.sh`. `deploy.py` runs it before it tests anything, and stops when it names a key that nobody can generate.
- `deploy.py` releases web apps. The addresses of a web app come from the settings of the environment. `admin` runs in `dev`, over https, with a generated first admin.
- `make cluster-up` replaces `make dev-cluster-up`.

## Capabilities

### Modified Capabilities
- `context-releases`
- `deploy-runtime`
- `session-refresh`

## Impact

`infra/gitops` (chart, `envs`, `environments`, `platform`), `infra/cluster`, `tools/devenv/deploy.py`, `tools/devenv/pipeline.py`, `.gitea/workflows`, `apps/admin/ci.yaml`.
Release files from before this change cannot run or be rolled back to; `infra/cluster/README.md` says how to remove them.

## Non-goals

- `staging`, the form that switches an environment on and off, and the rules for a deploy to an environment that is off (A7). Until then publishing writes `state.yaml` back from the repository.
- `seller`, `buyer`, `catalog`, `ordering` and `payment` in `dev`. Python services.
- `BUYER_APP_URL` of `notification` and the host of `buyer` stay `marketplace.localtest.me` in `services/`, because the previews read them there. Neither service runs in an
  environment yet. The first one that does needs its own host in `envs/<env>/services/`; `test_public_hosts_belong_to_the_environment_and_use_https` fails without it.
- Claims for MinIO and OpenSearch, and memory limits for Redpanda.

## Non-functional requirements

- Adding an environment changes no ApplicationSet, no script and no Makefile.
- A web app is built once per environment, because its addresses are part of the build.

## Data classification

Generated passwords and keys of a local cluster. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Secrets of an environment | A value shows in output, in a process list or in Git | The script passes values through pipes only; a test searches the output and the arguments of every call |
| An environment | A pod talks to the database or broker of another one | Every address is a short name inside the own namespace; a test renders every service and every store |
| The admin app of `dev` | A known password | The password is generated in the Secret `identity-env`; no manifest enables the seed or holds a value |
| Session cookies | They travel over http | The ingress of an environment redirects to https, and `COOKIE_SECURE` is set |
