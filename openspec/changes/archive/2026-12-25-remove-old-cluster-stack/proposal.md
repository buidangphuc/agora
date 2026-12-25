initiative: context-deploy

# Remove the old cluster stack

## Why

kind has three ways to run the services: the `marketplace` stack, an edge-only staging beside it, and `dev` with its releases per context. Only `dev` and the
previews are used. The `marketplace` stack brings Vault, External Secrets, Argo Rollouts and hand-made image tags, and every change to the chart, the secrets or
the migrations has to carry them. The next packages split the migrations from the services and turn `dev` into a template, so the old stack goes first.

## What Changes

- **BREAKING**: the `marketplace` stack is deleted: the root Application and `infra/gitops/apps`, `envs/local.yaml`, Vault and its seed, the database backup, `images.sh`,
  `smoke.sh`, `rollback.sh` and their Make targets, `cluster-up` among them.
- **BREAKING**: the old staging (`envs/staging`, `gateway` and `buyer` only) is deleted, and with it the canary: the `Rollout`, the `AnalysisTemplate` and their values.
- The chart has one form for secrets: `secrets.enabled` reads the Secret `<service>-env` of the namespace. `existingSecret`, `jwtShared` and the Vault values go away.
  `secrets.keys` in the settings of a service names the keys of that Secret; the tests compare it with the code.
- `dev` uses that form: its Secrets are now called `<service>-env`.
- The nine folders for machine learning, data and monitoring in `infra/gitops/platform` stay. A README says that nothing deploys them.
- `dev`, the previews and compose work as before.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `deploy-runtime`: one form for secrets, no canary, environment files of `dev` and the previews only, manifests that are kept but not deployed.
- `local-cluster-image-wiring`: no image script, no smoke script, no Applications per folder.
- `context-releases`: the Secrets of `dev` are called `<service>-env` and are generated once.
- `backup-dr`: all requirements are removed.
- `analytics-demand-forecast`, `frontend-cookie-secure`, `feature-flags`, `gateway-log-privacy`, `session-refresh`, `analytics-warehouse-erasure`, `recs-on-cluster`, `featurestore-cluster-job`,
  `model-registry`, `go-platform-sdk`, `go-root-module`: they no longer name the deleted files.

## Impact

- `infra/gitops`, `infra/cluster`, their tests and documents, the skills `release` and `new-go-service`, the agent `incident-triager`.
- A kind cluster that was created before this change has to be created again (`cluster-down`, `dev-cluster-up`): its Secrets have the old names, and a release made before
  the change asks for them, so `--rollback` cannot go back to such a release.
- There is no scheduled database backup on the cluster any more. No environment holds data that must survive.
- `infra/gitops/platform/ingress-nginx` stays as a file, because the settings of `buyer` and `seller` use its log format. Nothing applies it until one of them is deployed.

## Non-goals

- The environment template, the new staging, and generated database passwords (A3, A6, A7).
- Removing the manifests for machine learning, data and monitoring.

## Non-functional requirements

- The rendered manifests of a preview do not change, and those of `dev` change only in the name of the Secret.

## Data classification

No personal data. The change removes one copy of the committed development signing key (compose keeps the other) and the constant credentials of Vault.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Secrets of `dev` | A value reaches git or a log | The script writes them straight to the cluster and prints names only; tests check both |
| Hand-off codes in the access log | An environment serves `buyer` or `seller` without the redacted log format | The settings of both name the format and the ConfigMap stays in the repository; the READMEs say that it must be applied first. How nginx reacts without it was not tried. A preview runs `buyer` without the format, as before this change, and the READMEs say so |
| Data of an environment | There is no backup any more | Only environments that can be reset exist; the removed requirement says what a later one needs |
