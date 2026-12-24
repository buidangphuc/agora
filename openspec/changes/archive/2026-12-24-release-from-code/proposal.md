initiative: context-deploy

## Why

`deploy.py` releases images that somebody built by hand, tests nothing, and leaves a broken version in the release file. This is package A4 of
`plans/context-deploy/plan.md` in its small form: test, build, restore and rollback.

## What Changes

- A release starts from a commit. The changed services of the context are tested with the gate and built; the others keep their images.
- A release file has `commit`, `status` (`pending`, `healthy`) and, per service, the tag of the image that runs the migrations.
- A release that does not get healthy is replaced by the last healthy one. `--rollback` returns to the one before the current.
- The chart runs the migration Job from its own tag (`migrate.tag`).

## Capabilities

### Modified Capabilities
- `context-releases`

## Impact

`tools/devenv`, `infra/gitops` (`dev/`, chart). Without `migrate.tag` the chart renders as before.

## Non-goals

- The compatibility check between contexts, the repair of a dirty database, the check for one-transaction migrations and the smoke scenarios. They stay in the plan as A4b.
- Python services and web apps: a release with one of them is refused.
- Automatic runs and the form: package A5.

## Non-functional requirements

- A release without a code change does not run a test or a build.
- Builds use the shared build lock.

## Data classification

No data beyond source code and image tags.

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| `dev` | Untested or uncommitted code is released | The run refuses uncommitted changes and stops at a failing test |
| Database | A rollback runs an old migration image and fails, or undoes a schema | The newest migration image stays; migrations only go up |
