initiative: context-deploy

## Why

Every environment follows `main` of `infra/gitops` today: one changed setting or image tag restarts every service it touches, in all contexts at once. The
goal of the platform is a deploy per bounded context. This is package A2 of `plans/context-deploy/plan.md`, cut down to what shows the GitOps flow
(owner, 2026-12-24: the laptop platform serves to try out GitOps; a real cloud will be set up differently).

## What Changes

- One release file per context and environment, `envs/<env>/releases/<context>.yaml`, with the image tags and the commit of the settings.
- `tools/devenv/deploy.py <env> <context>...` pushes the images, writes the files and waits for ArgoCD.
- The environment `dev`: namespace `agora-dev`, own Postgres and Redpanda, and at first four contexts: `audit`, `growth`, `identity` (without `verification`) and `edge`.
- The chart can read an existing Secret (`secrets.existingSecret`). The Secrets of `dev`, with the generated signing key of `identity`, are created with the cluster.

## Capabilities

### New Capabilities
- `context-releases`

## Impact

`infra/gitops` (`dev/`, `envs/dev/`, chart), `infra/cluster`, `tools/devenv`. The marketplace, staging and preview environments do not change.

## Non-goals

- No tests, builds, compatibility check, rollback command or automatic run: packages A4 and A5.
- No web app, https, search or payment in `dev`, and no Vault: they follow with the contexts that need them.
- No webhook from Gitea to ArgoCD. The command asks ArgoCD to read Git.

## Non-functional requirements

- A release of one context is done in under a minute when its images exist.
- `dev` with these contexts, ArgoCD and the cluster use less than 2.5 GB.

## Data classification

No user data. Local database passwords as in the other local environments; the signing key is generated and stays in the cluster.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Signing key of `identity` | It is committed | It is generated in the cluster; a test refuses a private key in the files of `dev` |
| Other environments | A release reaches them | A release file is read by the ApplicationSet of its environment only; no address of `dev` names another namespace |
| Stores | A removed release file deletes data | The ApplicationSet of the stores keeps its resources |
