initiative: context-deploy

## Why

A deploy to `staging` builds from `main`, so it can get a version that never ran in `dev`. Nothing compares the contracts of a context with those that already run there, and a failed migration is
reported without its database and version. This is package A8 of `plans/context-deploy/plan.md`, with the wiring of A4b, both in the small form of section 3.

## What Changes

- `deploy.py staging <context>...` promotes: the newest healthy release of `dev` is written to `staging` with the same commit, settings revision, image tags and migration tags. Nothing is tested or built.
  `platform` of `staging` is still released from `main`, in a call of its own. One table in the code, `PROMOTED_FROM`, says which environment gets its releases from which one.
- Before a promotion or a rollback in such an environment the contracts are compared. All refusals are in one message, with the call that names the missing contexts too. `dev` is not compared.
- A failed migration is reported with its database and version, in every environment. While a database is dirty, a release or rollback of its context is refused before the tests. Nothing repairs it.
- `deploy.py` does not cut off a migration that still runs when its waiting time ends. A repeated try that only finds the database dirty does not count as running.
- `--running off` warns when a database is dirty, and `--running on` ends early with the database, its version and the services that do not come back.
- The forms `deploy` and `rollback` have a text field for further contexts.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv/deploy.py`, `.gitea/workflows/deploy.yaml` and `rollback.yaml`, the runbooks. Builds on `migrations-leave-the-service`, `environment-template`, `staging-is-a-second-environment` and
`contracts-fit-a-promotion`, which are archived first.

## Decisions

- **Settings of a promotion: the `configRevision` of the release in `dev`.** `deploy.py` publishes `infra/gitops` of the commit it releases and pins that revision, and the revision holds the folders of all
  environments. So the settings of `staging` belong to the time of the promoted commit, and a setting that is changed later on `main` changes nothing. The newest revision would mix old code with new settings.
  The price: a setting that only `staging` uses needs a new release of the context in `dev` before it can be promoted.
- **A rollback is refused too** when contracts do not fit, and the message names the contexts that must go back with it.
- **A `pending` release of another context stops the call** in an environment that receives promotions. ArgoCD follows the head of the release files, so a `pending` one can run, and a restore of only one context of a
  group could leave contracts that do not fit. The group is always finished or restored together.
- **The calls between units come from `units.yaml` at the commit of each context**, not from the checkout: `main` can have dropped a call that a promoted version still makes.
- **A context that was never healthy is removed when its group fails**, in every environment: the others go back, and it cannot stay with contracts that no longer fit. ArgoCD then deletes its pods and its migration Job. Its database stays.
- **A failed rollback in `dev` blocks the promotion** of that context, because the newest healthy release is the one that the owner left. A new release in `dev` ends it.
- **Switching off is not refused while a database is dirty** (owner, 2026-12-25): the memory must be free when it is needed. The warning before it and the error after `on` say what is broken.
- **`on` ends at the first look at the databases** and does not wait for the others: a service that depends on a broken one, as the gateway on `identity`, would use up the whole time. ArgoCD starts them without the command.
- **`platform` is not mixed with a promotion**, because it comes from another commit.

## Non-goals

- `buf breaking`, adding contexts automatically, automatic promotion, a smoke scenario, a repair of a dirty database.
- Promotion of web apps: their addresses are compiled in for one environment. `deploy.py` refuses it.
- A check of events between contexts.

## Non-functional requirements

- A promotion needs no Docker build and no test run.

## Data classification

Commit ids, image tags and the version numbers of databases. No personal data.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Shell of the runner | A context name with shell code in the text field | The field reaches the command as an environment variable in quotes, and `deploy.py` accepts only known contexts |
| Logs | The SQL of a migration or a password is printed | Version and dirty mark are read over the local socket of the Postgres pod. The end of the log of an active Job is only searched for one fixed text; neither is printed |
| Data of an environment | A tool resets a dirty database and applies SQL twice | Nothing writes to the database; the owner decides with the runbook |
