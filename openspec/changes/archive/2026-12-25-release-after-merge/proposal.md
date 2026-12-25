initiative: context-deploy

## Why

A release still needs somebody who types a command. This is package A5 of `plans/context-deploy/plan.md` in its small form: a merge releases itself to
`dev`, and a button in Gitea releases or rolls back one context.

## What Changes

- One main workflow in `.gitea/workflows` starts after each merge. `tools/devenv/pipeline.py` finds the contexts that differ and releases them one by one.
- Each context that runs in `dev` has a `ci.yaml` beside its code that says `auto` or `manual`.
- Two forms, `deploy` and `rollback`. They stop a running automatic run and start a new one when they are done.
- The gate refuses an unknown key in `ci.yaml` and a context that uses the code of another one.
- `deploy.py` refuses to start when the environment does not run.

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv`, `.gitea/workflows`, `contexts/*/ci.yaml`, `edge/gateway/ci.yaml`, the `repo` job of the gate.

## Non-goals

- `staging`, e2e clusters and smoke scenarios in `ci.yaml` (A4b, A6, B1), and "include required contexts" (needs the compatibility check of A4b).
- Python services and web apps.

## Non-functional requirements

- An automatic run without a changed context tests and builds nothing.
- A form request starts without waiting for a running automatic run.

## Data classification

No data beyond source code and image tags.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| This machine | A form field is run as a shell command | The fields are lists, and the workflow passes them as environment variables |
| `dev` | A form releases code that was not merged | Every workflow checks out `main` |
| `dev` | An automatic run brings back a version that was rolled back | It releases a context only when a commit after the newest tried one changes it |
